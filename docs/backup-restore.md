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

Le dump DB utilise le rôle dédié `foodshop_backup` sur `127.0.0.1:5432/foodshop`
avec SCRAM-SHA-256 et une entrée correspondante dans `backup.pgpass`. Le script
fixe ces paramètres, conserve `--no-password` et borne la connexion à 10 secondes :
un secret absent ou incorrect ne déclenche ni invite interactive ni repli vers
`ood`, `localhost` ou le socket local. Le rôle possède `CONNECT`, `USAGE public`
et `SELECT` sur les tables et séquences, y compris via les privilèges par défaut
des futurs objets créés par `ood`. Les migrations créées par un autre propriétaire
nécessiteront leurs propres grants. Le privilège PostgreSQL `PUBLIC TEMP` reste
inchangé ; il ne donne pas accès en écriture aux tables métier.

Le test de restauration utilise toujours `ood` pour créer et supprimer sa base
temporaire. Son entrée historique dans `backup.pgpass` doit donc rester présente.
Le rôle de sauvegarde n'a ni `CREATEDB` ni droits de restauration.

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

## Test mensuel de restauration

Le test de restauration est distinct du backup quotidien. Il restaure le dernier set
complet valide dans une base PostgreSQL temporaire générée par le script et extrait
`storage.tar` dans un répertoire temporaire privé. Il ne modifie jamais la base
`foodshop`, le `STORAGE_ROOT` actif ou le set source. L'API et le worker peuvent donc
rester actifs pendant ce contrôle.

Script et contrôle :

```sh
./scripts/test-foodshop-restore.sh
./scripts/test-foodshop-restore.sh --set foodshop-YYYYMMDD-HHMMSS
./scripts/test-foodshop-restore.sh --force
./scripts/check-foodshop-backup.sh
```

`--set` accepte uniquement un identifiant de set strict, jamais un chemin. `--force`
contourne uniquement l'idempotence mensuelle. L'option manuelle
`--keep-on-failure` conserve la base et le storage temporaires pour diagnostic, mais
supprime toujours le fichier de credentials temporaire. Elle ne doit pas être placée
dans un scheduler.

### Contrôles effectués

Le script acquiert d'abord le verrou global `.foodshop-backup.lock`, puis valide le
set complet avant toute création de base. Il dérive du dump les tables, migrations,
compteurs essentiels, contraintes `NOT VALID`, clés étrangères et séquences
attendues. Le format metadata B2 actuel ne contient pas encore ces attentes ; il ne
faut donc jamais comparer la restauration à la DB active, qui peut avoir changé
depuis la capture.

La restauration utilise `pg_restore --exit-on-error --single-transaction
--no-owner --no-privileges`. Elle vérifie ensuite la migration terminale, la liste
exacte des tables, les compteurs, les contraintes, les indexes, les séquences et les
extensions. Les neuf contraintes `CHECK NOT VALID` actuellement présentes sont une
dette de schéma connue : le test compare leur inventaire exact au dump et n'impose
pas arbitrairement zéro.

Le storage est extrait uniquement sous un répertoire privé créé avec `mktemp -d`.
Les chemins de l'archive sont contrôlés avant extraction. Le manifest restauré doit
correspondre exactement au manifest du set. Les références `products.image_path`,
`invoices.pdf_path`, `seller_settings.logo_path` et
`invoices.seller_logo_path` sont ensuite confrontées aux fichiers extraits. Les
entrées `file_deletion_outbox` pending sont distinguées des vrais orphelins. Les SHA
stockés des PDF et logos sont vérifiés ; les images produit, qui ne possèdent pas de
SHA métier, sont couvertes par leur présence et par le SHA du manifest.

Le transport interne des références utilise une sortie `psql` non alignée et sans
titres, avec trois colonnes TSV strictes : type de référence, chemin relatif et SHA
hexadécimal. Le séparateur TAB est défini directement par `--field-separator` et les
NULL sont représentés explicitement par `\N`. Le SHA est volontairement vide pour
une image produit et obligatoire pour un PDF ou un logo. Une ligne mal formée, un
type inconnu, un chemin vide ou contenant un caractère de contrôle, ou un NULL
inattendu est refusé. Le caractère `|` reste une donnée ordinaire du chemin et n'est
jamais réécrit.

Une extraction unitaire choisit automatiquement un PDF avec SHA, puis un logo, puis
un membre sûr du manifest. Le SHA est comparé et un PDF est contrôlé au minimum par
ses marqueurs `%PDF-` et `%%EOF`.

### Garde-fous destructifs

La base temporaire suit exclusivement le format :

```text
foodshop_restore_test_YYYYMMDD_HHMMSS_<nombre>
```

Le script refuse une collision et ne réutilise aucune base existante. Il ne supprime
une base que si l'exécution courante l'a effectivement créée et si le nom mémorisé
respecte encore le format strict. Il n'utilise ni `dropdb --force`, ni
`dropdb --if-exists`. Un lock ancien n'est jamais supprimé automatiquement.

Le secret de `backup.pgpass` est réutilisé sans être affiché. Un `PGPASSFILE`
éphémère en `0600`, limité à `postgres` et à la base générée, est créé dans le
répertoire temporaire et toujours supprimé. Les logs et états ne contiennent ni mot
de passe, ni DSN complet.

Avant la création, l'espace est vérifié sur le volume temporaire et le volume de
données PostgreSQL. Le besoin projeté inclut 1 GiB de marge et doit laisser au moins
10 % du volume disponible.

### État, historique et monitoring

Les résultats privés sont publiés atomiquement sous :

```text
backups/restore-tests/latest.json
backups/restore-tests/latest-success.json
backups/restore-tests/history/
backups/logs/foodshop-restore-test.log
```

Les dossiers sont en `0700`, les états et logs en `0600`, et les résultats légers des
24 derniers mois sont conservés. Un succès pendant le mois civil courant en
`Europe/Zurich` entraîne un
`SKIP`. Un échec reste le dernier état visible même lorsqu'un succès antérieur du
mois existe.

Le contrôle global classe le restore test ainsi : dernier échec immédiatement
`CRITICAL`, dernier succès âgé de 31 jours au maximum `HEALTHY`, de plus de 31 à 35
jours `WARNING`, et au-delà de 35 jours `CRITICAL`. Avant la première activation,
`NOT_CONFIGURED` est accepté.

### Scheduler proposé

L'exemple `ops/macos/com.foodshop.restore-test.plist.example` utilise le label
`com.foodshop.restore-test`, le dimanche à 04:00, avec `RunAtLoad` et `Umask 077`.
Le script assure l'idempotence mensuelle et partage le lock du backup de 03:00. Ce
LaunchAgent est séparé du job de backup et doit être installé volontairement après
une première restauration réelle validée. Un mécanisme de production devra être
adapté à l'infrastructure d'hébergement ; ce scheduler cible uniquement macOS local.

## Monitoring local des backups

`check-foodshop-backup.sh` reste l'autorité unique pour les règles de santé. La
sortie historique `key=value` et ses codes restent disponibles : `0` pour
`HEALTHY`, `1` pour `WARNING` et `2` pour `CRITICAL`. L'option `--json` expose le
même résultat dans un document `format_version: 1`, avec les projections backup et
restore et une liste triée de codes `reasons`. Le monitor ne recalcule aucun seuil :
backup sain jusqu'à 24 heures, warning au-delà de 24 jusqu'à 36 heures, critique
au-delà de 36 heures ou si un set est invalide ; restore sain jusqu'à 31 jours,
warning au-delà de 31 jusqu'à 35 jours, critique au-delà de 35 jours ou après un
dernier résultat `FAIL`.

Le script `monitor-foodshop-backups.sh` appelle ce contrôle, inspecte les
LaunchAgents backup et restore ainsi que le lock global, puis agrège toutes les
causes dans un seul incident. Il ne crée, ne supprime et ne prend jamais
`.foodshop-backup.lock`. Un PID vivant signifie qu'une opération est en cours et
diffère le contrôle ; un lock illisible ou associé à un PID absent est critique. Le
monitor utilise son propre lock privé sous `backups/monitoring/.monitor.lock` pour
éviter deux exécutions simultanées.

L'état privé est publié atomiquement sous
`backups/monitoring/state.json`. Le dossier est en `0700`, l'état et le log
`backups/logs/foodshop-monitor.log` en `0600`, avec `umask 077`. Le fingerprint
SHA-256 repose uniquement sur des codes stables triés, les identifiants de set/run
et l'état des schedulers ; il ne contient ni chemin absolu, ni sortie brute, ni
credential. Un JSON d'état invalide ou d'une version inconnue provoque une erreur
interne et n'est jamais remplacé automatiquement. Il faut alors exécuter
`./scripts/check-foodshop-backup.sh --json`, inspecter le log et le fichier privé,
puis décider humainement de sa réparation.

Les notifications suivent les transitions suivantes : premier état sain silencieux,
apparition ou changement réel d'un `WARNING`/`CRITICAL`, passage en `CRITICAL`, puis
récupération avec « FoodShop backups are healthy again ». Un `WARNING` identique
n'est pas répété. Un `CRITICAL` identique est rappelé après 24 heures depuis la
dernière notification réellement réussie. Si le notifier échoue, cette date
n'avance pas et le passage suivant réessaie immédiatement. Plusieurs causes, y
compris un scheduler et un backup en panne, produisent une seule notification
compacte ; `CRITICAL` domine `WARNING`.

Le backend local utilise `/usr/bin/osascript` avec un programme AppleScript constant
et transmet titre et message comme arguments, sans interpolation dans le code. Un
succès AppleScript signifie que macOS a accepté la notification. Les permissions de
Notification Center peuvent devoir être accordées lors du premier test réel et le
mode Concentration peut masquer temporairement l'affichage sans constituer un échec
d'envoi.

Commandes manuelles :

```sh
./scripts/check-foodshop-backup.sh
./scripts/check-foodshop-backup.sh --json
./scripts/monitor-foodshop-backups.sh --dry-run
./scripts/monitor-foodshop-backups.sh --test-notification
```

`--dry-run` exécute les contrôles et montre la décision sans notification, sans log,
sans lock persistant et sans modification d'un état runtime réel.
`--test-notification` envoie uniquement une notification synthétique et ne lit ni ne
modifie `state.json`. La première exécution réelle doit être explicitement autorisée.

L'exemple `ops/macos/com.foodshop.backup-monitor.plist.example` utilise le label
`com.foodshop.backup-monitor`, `RunAtLoad`, `Umask 077` et quatre horaires civils
macOS fixes : 03:30, 09:30, 15:30 et 21:30. Il n'emploie aucun offset UTC fixe. Le
plist doit rester non installé tant que la première notification réelle et le flux
complet n'ont pas été validés.

Le log monitor est borné à 1 MiB et conserve cinq générations `.1` à `.5`. Il ne
journalise que les décisions, fingerprints et codes stables, jamais la sortie brute
du check. Cette supervision locale ne protège pas contre un Mac éteint, perdu, un
SSD mort ou la disparition du monitor lui-même. Une étape distincte devra fournir
un backup externe chiffré et un monitoring exécuté hors de cette machine.

### Limites et chiffrement

Le backup local est sur le même SSD que la source : il protège contre une suppression
ou corruption logique, mais pas contre panne du disque, perte ou vol de la machine.
FileVault était désactivé lors de l'implémentation B2 ; les permissions Unix ne
remplacent pas le chiffrement du disque. FoodShop ne l'active jamais automatiquement.

La prochaine couche recommandée est une copie hors machine chiffrée. Restic est un
candidat pour ses snapshots, sa déduplication, son chiffrement et ses contrôles
d'intégrité, mais il n'est ni installé ni configuré par B2.
