# PROD-02 — Serveur Linux, filesystem et systemd

## Objectif et statut

Cette procédure définit la cible Linux reproductible de FoodShop. Le dépôt contient l'unité
systemd et un script de préparation du filesystem, mais aucune commande de ce chapitre n'a encore
été validée sur le VPS réel.

La cible recommandée est Debian 13 stable sur `amd64`. Ubuntu Server 24.04 LTS reste une
alternative supportée lorsque le fournisseur ou l'exploitant la maîtrise mieux. FoodShop ne
dépend pas d'une distribution précise : il attend Linux, les certificats CA, les données IANA de
fuseaux horaires, PostgreSQL 17 et la connectivité SMTP.

## Identités et privilèges

Le processus utilise un compte système statique, sans UID imposé :

```text
user  = foodshop
group = foodshop
home  = /var/lib/foodshop
shell = /usr/sbin/nologin
```

Ce compte n'a aucun login interactif ni groupe supplémentaire. L'administrateur SSH est un
compte nominatif distinct utilisant `sudo`. Le runtime ne déploie pas les releases, ne change pas
sa configuration, n'administre pas systemd et ne lit pas ses journaux pour son propre compte.

## Layout

```text
/opt/foodshop/
├── releases/<git-sha-complet>/
│   ├── foodshop-server
│   ├── migration-check
│   ├── bootstrap-admin
│   └── migrations/
└── current -> releases/<git-sha-complet>

/srv/foodshop/client/
├── releases/<git-sha-complet>/browser/
└── current -> releases/<git-sha-complet>/browser

/var/lib/foodshop/storage/
/etc/foodshop/foodshop.env
/var/backups/foodshop/
```

Le SHA Git complet est l'identifiant de release. Les outils d'exploitation restent dans chaque
release afin d'utiliser exactement le code et l'inventaire de migrations correspondants. Les
releases sont immuables pour le runtime. Root crée et bascule les liens `current` par renommage
atomique ; le provisioning ne crée jamais de lien sans release valide.

## Propriétés et modes

| Élément | Owner | Group | Mode | Écriture |
|---|---|---|---:|---|
| Racine backend | root | foodshop | `0750` | root |
| Dossiers d'une release backend | root | foodshop | `0550` | root |
| Binaires backend | root | foodshop | `0550` | root |
| Migrations | root | foodshop | `0440` | root |
| Dossiers frontend | root | caddy | `0750` | root |
| Fichiers frontend | root | caddy | `0640` | root |
| Storage | foodshop | foodshop | `0750` | foodshop |
| Fichiers créés dans le storage | foodshop | foodshop | `0600` effectif | foodshop |
| `/etc/foodshop` | root | foodshop | `0750` | root |
| `foodshop.env` | root | foodshop | `0640` | root |
| Backups locaux | root | root | `0700` | processus de backup privilégié |

Le script [`deploy/linux/provision-foodshop.sh`](../../deploy/linux/provision-foodshop.sh) crée le
compte et ces répertoires sans secret, release, symlink ou installation de service. Il ne crée pas
le groupe `caddy`. Si ce groupe est absent, les dossiers frontend restent temporairement
`root:root`; réexécuter le script après l'installation de Caddy applique `root:caddy`.

Le script ne crée pas `foodshop.env`. S'il existe déjà, il corrige uniquement son owner et son
mode, sans remplacer son contenu.

## Configuration runtime

Les trois exécutables de production acceptent désormais l'absence de `.env`. Un fichier présent
reste une source locale de valeurs par défaut. Toute erreur autre que l'absence réelle — lecture,
permission ou syntaxe — arrête la commande. `godotenv.Load` ne remplace pas les variables déjà
présentes : l'environnement du processus reste prioritaire.

En production, systemd fournit la configuration avec :

```ini
EnvironmentFile=/etc/foodshop/foodshop.env
```

Le modèle sans secret reste [`deploy/production.env.example`](../../deploy/production.env.example).
Les variables Caddy doivent être injectées dans le service Caddy séparément : Caddy ne doit jamais
lire le fichier contenant les credentials PostgreSQL et SMTP de FoodShop.

## Working directory et migrations

`foodshop-server`, `migration-check` et `bootstrap-admin` cherchent `migrations/` relativement au
dossier courant. La release place donc ce dossier à côté des binaires et l'unité fixe :

```ini
WorkingDirectory=/opt/foodshop/current
```

`migration-check` applique les migrations manquantes. `bootstrap-admin` vérifie seulement
l'inventaire du schéma. Le serveur exécute encore le même runner à son démarrage ; après un
`migration-check` réussi, ce second passage est sans effet.

## Unité systemd

L'unité versionnée est [`deploy/systemd/foodshop.service`](../../deploy/systemd/foodshop.service).
Elle utilise `Type=simple`, `User=foodshop`, le listener loopback configuré par l'environnement,
`Restart=on-failure`, une temporisation de dix secondes et une limite de cinq démarrages en cinq
minutes. `SIGTERM` déclenche le shutdown HTTP interne de dix secondes ; systemd accorde vingt
secondes avant la terminaison forcée.

Le runtime peut écrire uniquement dans `/var/lib/foodshop/storage`. `/opt/foodshop`,
`/etc/foodshop` et `/srv/foodshop` sont explicitement read-only. Les protections activées incluent
`NoNewPrivileges`, `PrivateTmp`, `PrivateDevices`, `ProtectSystem=strict`, les protections kernel
et cgroups, la suppression de toutes les capabilities et la restriction réseau à `AF_UNIX`,
`AF_INET` et `AF_INET6`.

Ne pas ajouter `PrivateNetwork=true` : FoodShop doit joindre PostgreSQL, SMTP et DNS. Les options
`MemoryDenyWriteExecute`, `ProtectProc`, `ProcSubset` et `IPAddressDeny/Allow` restent à tester sur
le VPS. L'unité n'impose aucune dépendance `postgresql.service`, car la DB peut être distante.

Il n'existe ni `ExecStartPre=migration-check`, ni bootstrap automatique, ni `curl` post-start, ni
watchdog, ni `ExecReload`. Readiness appartient au déploiement et au monitoring.

## Journaux

stdout et stderr vont dans journald sous l'identifiant `foodshop`. Les administrateurs les lisent
avec `sudo journalctl -u foodshop`; le runtime n'a pas besoin d'appartenir à `systemd-journal`.
La rétention et la capacité du journal restent une politique globale du VPS.

Le serveur ne journalise pas les DSN, passwords SMTP ou tokens. `migration-check` publie désormais
seulement la catégorie d'échec — configuration, connexion ou migration — et ne recopie jamais
l'erreur PostgreSQL brute.

## Paquets

Obligatoires :

- `ca-certificates` pour SMTP STARTTLS et les sorties HTTPS ;
- `tzdata`, car le binaire charge notamment `Europe/Zurich` depuis la base IANA système ;
- Caddy depuis son repository officiel ;
- PostgreSQL 17 si la DB réside sur le même VPS.

Administration : `postgresql-client-17` pour backup/restore et `curl` pour les smoke tests. Les
artefacts étant précompilés, Node, Angular CLI, Go et une toolchain C ne sont pas requis au runtime.
L'état Caddy et ses certificats restent sous le home persistant `/var/lib/caddy`, géré par le
package officiel.

## Première préparation future du VPS

À exécuter seulement après revue sur Debian :

```bash
sudo deploy/linux/provision-foodshop.sh
sudo install -o root -g root -m 0644 deploy/systemd/foodshop.service \
  /etc/systemd/system/foodshop.service
sudo systemd-analyze verify /etc/systemd/system/foodshop.service
sudo systemctl daemon-reload
sudo systemctl enable foodshop
```

Ne pas démarrer avant la création du fichier de configuration, le déploiement d'une release
complète, la validation du backup et l'application contrôlée des migrations.

## Déploiement avec maintenance

1. Transférer backend et frontend dans de nouveaux dossiers portant le même SHA complet.
2. Appliquer les owners et modes sans toucher aux liens `current`.
3. Valider le backup coordonné DB + storage.
4. Annoncer puis commencer la fenêtre de maintenance.
5. Arrêter `foodshop` afin que l'ancien code ne travaille pas sur le nouveau schéma.
6. Depuis la nouvelle release, exécuter `migration-check`.
7. Au premier déploiement seulement, exécuter `bootstrap-admin` manuellement.
8. Basculer atomiquement le backend, puis démarrer et vérifier `/ready` sur loopback.
9. Basculer atomiquement le frontend, puis effectuer les smoke tests publics.

FoodShop ne promet pas de zero-downtime avec un backend unique. Le backend bascule avant le
frontend ; une évolution d'API doit rester compatible avec le frontend précédent pendant cette
courte transition.

## Retour arrière

Un retour applicatif arrête le service, repointe les deux liens vers le SHA précédent, redémarre,
puis vérifie readiness et les parcours critiques. Conserver localement la release courante et
trois releases précédentes pour le backend comme pour le frontend.

Les migrations n'ont pas de `down`. Si le nouveau schéma n'est pas compatible avec l'ancien
binaire, repointer les symlinks ne restaure pas la base. Il faut une migration corrective ou une
restauration coordonnée DB + storage depuis un backup validé.

## Validations restant obligatoires sur le VPS

- installation effective du compte, des chemins et de l'unité ;
- `systemd-analyze verify` et `systemd-analyze security` sous Debian 13 ;
- permissions Caddy sur le frontend et absence d'accès aux secrets/storage ;
- démarrage, restart sur échec, arrêt gracieux et limite de crash loop ;
- connectivité PostgreSQL, DNS et SMTP avec le hardening actif ;
- listener limité à loopback et diagnostics non publiés ;
- TLS, firewall, SSH, backup Linux, copie hors site, restore-test et monitoring externe.

Ces contrôles ouverts ne doivent pas être présentés comme READY avant leur exécution réelle.
