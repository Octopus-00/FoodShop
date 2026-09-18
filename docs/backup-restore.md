# Sauvegarde PostgreSQL FoodShop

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
