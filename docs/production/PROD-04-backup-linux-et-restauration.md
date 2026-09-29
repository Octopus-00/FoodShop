# PROD-04 — Backup Linux, hors-site et restauration

## Statut

Le dépôt prépare le pipeline, mais aucun repository, credential, compte Linux,
rôle PostgreSQL, timer ou backend immuable n'est configuré sur un VPS. La mise
en production reste bloquée jusqu'à un exercice réel de backup et de restore.

## Architecture

`foodshop-backup.service` reste root uniquement pour observer puis arrêter et
redémarrer `foodshop.service`. Le coordinateur exécute la capture, PostgreSQL et
restic sous le compte sans login `foodshop-backup`. Cette séparation évite de
donner au runtime FoodShop les credentials hors-site. Le coordinateur root est
une dette limitée : une future interface de maintenance non privilégiée pourra
la supprimer.

Le verrou exclusif `/run/lock/foodshop/operations.lock` utilise `flock`. Le
provisioning installe une règle `systemd-tmpfiles` qui recrée au démarrage son
inode partagé `root:foodshop-backup` en `0660`, dans un répertoire `0750` que
le compte backup ne peut pas remplacer. Les futurs scripts de déploiement,
migration et DR doivent prendre le même verrou ; ils ne sont pas encore tous
intégrés dans cette phase.

Pendant la capture :

1. mémoriser l'état initial du service ;
2. arrêter FoodShop seulement s'il est actif ;
3. capturer migration terminale, dump PostgreSQL et Storage stable ;
4. valider et publier atomiquement le set avec `COMPLETE` en dernier ;
5. redémarrer FoodShop dans un trap, même après échec ;
6. ne jamais démarrer un service initialement inactif ;
7. envoyer ensuite le set complet vers restic ;
8. vérifier le snapshot et exécuter le check de métadonnées ;
9. écrire un reçu séparé ;
10. seulement alors appliquer la rétention distante et locale.

Le dump reste `pg_dump -Fc --compress=gzip:3 --no-owner --no-privileges
--no-password`. Le niveau 3 privilégie une pause courte sans supprimer la
compression ; il devra être mesuré sur le VPS. Le coordinateur refuse un
serveur, un `pg_dump` ou un `pg_restore` dont la version majeure n'est pas 17.

## Installation préparatoire

Paquets requis : PostgreSQL client 17, `restic`, `libarchive-tools`, `python3`,
`jq`, `acl` et `util-linux`. `bsdtar` est conservé pour préserver les contrôles
de type et de chemins déjà validés.

Les scripts sont installés en lecture seule sous
`/usr/local/libexec/foodshop-backup` par
`deploy/linux/install-foodshop-backup-tools.sh`. Le compte backup ne rejoint
pas le groupe `foodshop` et ne gagne donc pas l'accès à `foodshop.env`.

Après installation des paquets, la préparation future est :

```bash
sudo deploy/linux/provision-foodshop-backup.sh
sudo deploy/linux/install-foodshop-backup-tools.sh
sudo install -m 0644 deploy/systemd/foodshop-backup.service /etc/systemd/system/
sudo install -m 0644 deploy/systemd/foodshop-backup.timer /etc/systemd/system/
sudo install -m 0644 deploy/systemd/foodshop-restore-test.service /etc/systemd/system/
sudo install -m 0644 deploy/systemd/foodshop-restore-test.timer /etc/systemd/system/
sudo systemd-analyze verify /etc/systemd/system/foodshop-{backup,restore-test}.{service,timer}
```

L'activation reste interdite avant configuration et première exécution manuelle
réussie. L'installation n'initialise pas restic et n'active aucun timer.

Créer manuellement, sans jamais les committer :

- `/etc/foodshop-backup/backup.pgpass`, `0600`, owner `foodshop-backup` ;
- `/etc/foodshop-backup/restic-password`, `0600`, owner `foodshop-backup` ;
- `/etc/foodshop-backup/restore-test.pgpass`, `0600`, pour le rôle séparé ;
- `/etc/foodshop-backup/backup.env` depuis l'exemple non secret ;
- les credentials du backend restic dans un mécanisme séparé et restreint.

Le repository restic doit être initialisé explicitement. Le job quotidien ne
l'initialise jamais. Sa cible reste générique : S3 compatible, SFTP ou REST.

## Sets et preuves

Les nouveaux IDs sont UTC : `foodshop-YYYYMMDDTHHMMSSZ-<16 hex>`. Le metadata
v2 ajoute release, migration terminale et versions PostgreSQL, pg_dump, tar et
restic. Il ne contient jamais de DSN ou secret. Le reçu distant est écrit sous
`receipts/<backup-id>.json`, hors du set immuable.

Deux sets complets distants sont conservés localement par défaut. La valeur est
configurable et les sets sans reçu distant ne sont jamais supprimés. Le dépôt
distant suit initialement 7 daily, 4 weekly et 12 monthly.

Restic chiffre côté client, mais ne fournit pas à lui seul l'immutabilité. Le
backend doit activer versioning et, si disponible, Object Lock. Les droits de
prune devraient être séparés du credential quotidien lorsque le fournisseur le
permet.

## Configuration, clés et tests

`foodshop.env` n'entre jamais en clair dans le set. Il doit provenir d'une
source d'autorité externe ou d'une copie séparée chiffrée avec `age`. Seul le
recipient public peut vivre sur le VPS ; l'identité privée reste dans deux
emplacements break-glass indépendants.

Chaque backup exécute un check restic des métadonnées. Une lecture de données
plus coûteuse (`restic check --read-data-subset`) doit avoir un timer périodique
distinct. Le restore-test distant suit : restic restore, set temporaire, DB
temporaire, Storage temporaire, contrôle croisé, cleanup.

Un fichier référencé manquant, un SHA incorrect ou une clé active également
présente dans l'outbox est bloquant. Un fichier Storage réellement orphelin est
inventorié comme warning et ne fait plus échouer seul le test.

Le timer fourni est un défaut quotidien à 02:30 UTC, avec rattrapage et cinq
minutes maximum de dispersion. Un override doit fixer la fréquence après choix
du RPO et mesure de la fenêtre d'arrêt.

Le restore-test fourni vise le dernier snapshot FoodShop à 04:00 UTC le premier
dimanche du mois. `latest` constitue ici un choix opérationnel explicite du
timer ; une invocation manuelle peut fournir l'identifiant exact du snapshot.
Zéro résultat, plusieurs résultats retournés ou plusieurs sets complets dans le
snapshot sont refusés.

## Exploitation et supervision

Le journal systemd constitue la preuve d'exécution immédiate. Les sets locaux,
reçus distants et états atomiques `restore-tests/latest.json` et
`latest-success.json` permettent de contrôler le dernier succès, sa source, le
snapshot et son âge. `check-foodshop-backup.sh` conserve le contrôle d'âge du
dernier set valide. Aucun monitor Linux indépendant ni canal d'alerte externe
n'est installé dans cette phase : une erreur seulement présente dans journald
ne suffit pas à déclarer le backup supervisé.

Avant activation, exécuter manuellement le service, vérifier le reçu puis faire
un restore-test distant complet. Ensuite seulement, activer les timers. Les
déploiements, migrations et procédures DR devront acquérir le verrou global
avant toute mutation ; cette intégration reste à faire dans leurs scripts.

En cas d'échec, consulter `journalctl -u foodshop-backup.service`, vérifier que
`foodshop.service` a retrouvé son état initial, puis contrôler espace disque,
mode des fichiers secrets, ACL Storage, version des outils PostgreSQL et accès
au repository. Ne jamais lancer `forget --prune` manuellement avant d'avoir un
nouveau snapshot vérifié et son reçu.

## Gates VPS encore ouvertes

Les scripts, unités, exemples de configuration, provisioning et runbooks sont
prêts dans le dépôt. Restent non validés sur Debian réel : compte et ACL,
rôles PostgreSQL, `.pgpass`, secrets restic, repository distant, versioning ou
Object Lock, première capture, restauration distante, analyse systemd,
shellcheck, alerte externe et mesures RPO/RTO. Aucun de ces points n'est créé ou
activé par la préparation actuelle.

Voir [le runbook Disaster Recovery](PROD-05-disaster-recovery.md).
