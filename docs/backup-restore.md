# Sauvegarde FoodShop

## Périmètre

La sauvegarde B1 couvre uniquement la base PostgreSQL `foodshop`. Elle ne couvre pas
`STORAGE_ROOT`, les images produits, les PDF de factures ni le logo vendeur. Une
sauvegarde DB n'est donc pas une sauvegarde complète de FoodShop.

## Architecture locale macOS

- Script : `scripts/backup-postgres.sh`
- Contrôle : `scripts/check-postgres-backup.sh`
- Dumps : `~/Library/Application Support/FoodShop/backups/postgresql/dumps`
- Logs : `~/Library/Application Support/FoodShop/backups/logs/postgresql-backup.log`
- Credentials : `~/Library/Application Support/FoodShop/backup.pgpass`
- LaunchAgent : `~/Library/LaunchAgents/com.foodshop.postgres-backup.plist`

Les répertoires sont privés (`0700`), les dumps, manifestes et credentials sont en
`0600`, les scripts utilisent `umask 077` et le LaunchAgent fixe également son
`Umask` à `63` (octal `077`) pour protéger ses sorties. Les secrets ne sont ni
versionnés ni écrits dans les logs.

Le script refuse de démarrer si `backup.pgpass` est absent, illisible ou n'est pas
exactement en `0600`.

## Format et validation

Le dump utilise le format custom de PostgreSQL 17 avec `-Fc`, `--no-owner`,
`--no-privileges` et `--no-password`. Les outils Postgres.app sont appelés par leur
chemin absolu.

Chaque exécution écrit d'abord un fichier `.dump.tmp` dans le répertoire final. Le
fichier doit être non vide et passer `pg_restore --list`. Un manifeste SHA-256
temporaire est ensuite créé. Le dump puis le manifeste sont renommés sur le même
filesystem. Un backup n'est valide que si le couple `.dump`/`.dump.sha256` existe,
que le hash correspond et que `pg_restore --list` réussit.

Une erreur ne publie aucun nouveau backup valide, ne lance pas la rétention et ne
supprime jamais le dernier backup valide.

## Exécution

Exécution normale :

```sh
./scripts/backup-postgres.sh
```

Si un backup valide existe déjà pour la date civile courante en `Europe/Zurich`,
l'exécution normale journalise `SKIP` et ne crée rien. Pour créer explicitement un
second backup le même jour :

```sh
./scripts/backup-postgres.sh --force
```

Simulation de la rétention, sans suppression :

```sh
./scripts/backup-postgres.sh --retention-dry-run
```

Contrôle du dernier backup :

```sh
./scripts/check-postgres-backup.sh
```

Codes du contrôle :

- `0` : sain, backup âgé de 24 heures au maximum et aucun candidat invalide ;
- `1` : avertissement, âge supérieur à 24 heures et inférieur ou égal à 36 heures ;
- `2` : critique, aucun backup valide, âge supérieur à 36 heures ou candidat invalide.

Le test mensuel de restauration n'est pas encore configuré en B1.

## Verrou et rétention

Le répertoire `.backup.lock` est acquis atomiquement. Il contient uniquement PID,
timestamp et hostname. Si le PID existe encore, la deuxième exécution échoue. Si le
PID n'existe plus, le lock est signalé comme ancien mais n'est jamais supprimé
automatiquement : une inspection humaine est requise.

Après un backup réussi, la rétention conserve l'union suivante :

- le backup valide le plus récent de chacun des 7 derniers jours civils ;
- le plus récent de chacune des 4 semaines ISO précédentes ;
- le plus récent de chacun des 12 mois civils précédents.

Seuls les fichiers correspondant strictement à
`^foodshop-[0-9]{8}-[0-9]{6}\.dump$` et leur manifeste exact sont candidats à la
suppression. Les fichiers temporaires, logs, répertoires et fichiers étrangers sont
ignorés.

## LaunchAgent

L'exemple `ops/macos/com.foodshop.postgres-backup.plist.example` programme une
exécution à 03:00 heure locale et active `RunAtLoad`. Le contrôle quotidien empêche
un doublon lors d'une connexion ou d'un rechargement du job.

Vérifier le job installé :

```sh
launchctl print "gui/$(id -u)/com.foodshop.postgres-backup"
```

Le désactiver puis le retirer :

```sh
launchctl bootout "gui/$(id -u)" "$HOME/Library/LaunchAgents/com.foodshop.postgres-backup.plist"
```

Un LaunchAgent nécessite une session utilisateur. Après une veille, un événement
`StartCalendarInterval` manqué est exécuté au réveil. Après un arrêt ou sans session,
`RunAtLoad` déclenche le script à la prochaine ouverture de session.

## Restauration

Le job quotidien ne restaure jamais de base. Une restauration doit être volontaire,
après validation SHA-256 et `pg_restore --list`, dans une base temporaire distincte.
Le test périodique de restauration appartient à H8-E19-B3. Ne jamais tester une
restauration directement dans `foodshop`.

## Backup complet DB et fichiers runtime

Le backup complet associe dans une même génération logique le dump PostgreSQL et
`STORAGE_ROOT`, actuellement situé dans
`~/Library/Application Support/FoodShop/storage`. Il est piloté par :

- `scripts/backup-foodshop.sh` : orchestration, verrou, publication et rétention ;
- `scripts/backup-storage.sh` : manifest, archive et validation du storage ;
- `scripts/check-foodshop-backup.sh` : statut du dernier set complet.

Les sets sont publiés dans :

```text
~/Library/Application Support/FoodShop/backups/sets/
└── foodshop-YYYYMMDD-HHMMSS/
    ├── database.dump
    ├── database.dump.sha256
    ├── storage.tar
    ├── storage.tar.sha256
    ├── storage.manifest.tsv
    ├── metadata.json
    └── COMPLETE
```

L'archive `storage.tar` n'est pas compressée : les images et PDF sont déjà
compressés. Ses membres sont relatifs à `STORAGE_ROOT`. Le manifest TSV est trié de
manière déterministe et contient pour chaque fichier son chemin relatif normalisé en
Unicode NFC, sa taille et son SHA-256.

### Cohérence et publication

Le déroulement est le suivant :

1. acquisition du verrou global `.foodshop-backup.lock` ;
2. manifest du storage avant capture ;
3. dump PostgreSQL par le mode orchestré de `backup-postgres.sh` ;
4. archive et validation complète du storage ;
5. manifest du storage après capture ;
6. comparaison stricte des deux manifests ;
7. validation des SHA, de `pg_restore --list`, de l'archive et de ses fichiers ;
8. écriture de `metadata.json`, puis de `COMPLETE` en dernier ;
9. renommage atomique du répertoire `.foodshop-….tmp` vers son nom final.

L'API reste active. Cette cohérence repose sur les écritures de fichiers atomiques,
la référence DB créée après le fichier, l'outbox de suppression, l'immutabilité des
PDF officiels et le double manifest. Si le storage change pendant la capture, aucun
set final n'est publié et aucune rétention n'est exécutée.

Le verrou contient uniquement un PID, un timestamp et le hostname. Un verrou ancien
n'est jamais supprimé automatiquement. Le backup refuse également de démarrer si
l'espace ne permet pas la capture avec 1 GiB de marge ou si moins de 10 % du volume
resterait disponible.

### Exécution et statut

```sh
./scripts/backup-foodshop.sh
./scripts/backup-foodshop.sh --force
./scripts/backup-foodshop.sh --retention-dry-run
./scripts/check-foodshop-backup.sh
```

Une exécution normale renvoie `SKIP` lorsqu'un set complet valide existe déjà pour
la journée civile en Europe/Zurich. `--force` crée une nouvelle génération. Le mode
dry-run affiche les décisions de rétention sans supprimer de set.

Le statut annonce `backup_type=COMPLETE_SET` pour un set complet. Tant qu'aucun set
complet n'existe, il délègue au contrôle B1 et annonce
`backup_type=LEGACY_DB_ONLY`. Ses codes restent :

- `0` : sain et âgé de 24 heures au maximum ;
- `1` : avertissement au-delà de 24 heures ;
- `2` : critique au-delà de 36 heures ou en présence d'un set final invalide.

Le log complet est
`~/Library/Application Support/FoodShop/backups/logs/foodshop-backup.log`. Il ne
contient aucun credential. Les répertoires sont en `0700`, les artefacts et logs en
`0600`, avec `umask 077`.

### Rétention couplée et backups B1

La rétention conserve l'union du set complet valide le plus récent pour chacun des
7 derniers jours, des 4 semaines ISO précédentes et des 12 mois précédents. Elle
supprime toujours un répertoire de set entier. Les temporaires, sets incomplets et
fichiers étrangers sont préservés.

Les dumps historiques dans `backups/postgresql/dumps/` restent disponibles comme
backups DB seuls. `backup-postgres.sh` conserve son fonctionnement autonome, son
option `--force` et sa propre rétention B1.

### Restauration d'un fichier du storage

Une restauration est toujours volontaire :

1. vérifier `COMPLETE`, `metadata.json`, les SHA et la lisibilité de l'archive ;
2. vérifier que le chemin recherché est présent dans `storage.manifest.tsv` ;
3. extraire uniquement ce fichier sous un répertoire temporaire privé ;
4. comparer son SHA avec le manifest ;
5. contrôler la référence DB attendue ;
6. remplacer le fichier cible atomiquement après validation humaine.

Ne jamais extraire une archive directement au-dessus du storage actif.

### Restauration complète conceptuelle

Une restauration complète exige l'arrêt de l'API et du worker de suppression. Le
dump doit être restauré dans une base temporaire et l'archive dans un nouveau
répertoire temporaire. Tous les chemins, tailles, SHA et liens DB/fichiers doivent
être contrôlés avant un basculement coordonné. L'ancienne DB et l'ancien storage
doivent être conservés jusqu'à validation. L'automatisation du test de restauration
appartient à H8-E19-B3.

### Scheduler unique

Le LaunchAgent conserve le label historique `com.foodshop.postgres-backup` afin
d'éviter l'installation parallèle de deux jobs. Il lance `backup-foodshop.sh`,
toujours à 03:00 avec `RunAtLoad` et `Umask 077`. Le script PostgreSQL autonome reste
disponible pour une exécution manuelle.

### Limites et chiffrement

Le backup local est sur le même SSD que la source : il protège contre une suppression
ou corruption logique, mais pas contre panne du disque, perte ou vol de la machine.
FileVault était désactivé lors de l'implémentation B2 ; les permissions Unix ne
remplacent pas le chiffrement du disque. FoodShop ne l'active jamais automatiquement.

La prochaine couche recommandée est une copie hors machine chiffrée. Restic est un
candidat pour ses snapshots, sa déduplication, son chiffrement et ses contrôles
d'intégrité, mais il n'est ni installé ni configuré par B2.
