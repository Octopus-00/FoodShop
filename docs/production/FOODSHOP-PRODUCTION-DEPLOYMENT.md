# FOODSHOP-PRODUCTION-DEPLOYMENT

**État : 30 septembre 2026 --- Production --- PROD-01 déployé**

Document d'exploitation du VPS FoodShop. Aucun mot de passe, clé privée,
secret SMTP ou secret PostgreSQL n'est inclus.

## 1. Architecture validée

``` text
Internet
  -> Firewall Infomaniak (22/80/443)
  -> nftables (22/80/443)
  -> Nginx
       |
       +-> Routes Angular (/admin, /shop, /login, ...)
       |      -> /var/www/foodshop
       |      -> fallback SPA : /index.html
       |
       +-> API publique (/api/*)
              -> retrait du préfixe /api
              -> API Go : 127.0.0.1:8080
                    -> PostgreSQL 17 : 127.0.0.1:5432
```

PostgreSQL et l'API Go ne sont pas exposés directement à Internet. Depuis
PROD-01, `/api` constitue la frontière publique entre le navigateur et
Nginx ; le backend Go conserve ses routes internes historiques sans ce
préfixe.

## 2. VPS et sécurité

-   Debian 13, 4 vCPU AMD EPYC-Genoa, 3.8 GiB RAM, disque 79 GiB.
-   Swap : 2 GiB ; `vm.swappiness=10`.
-   Contrôle final : 6 % du disque utilisé, \~550 MiB RAM utilisés, swap
    inutilisé.
-   NTP actif et synchronisé, serveur en UTC.
-   SSH : clé publique uniquement ; root SSH interdit ; mot de passe SSH
    interdit.
-   Compte applicatif `foodshop` : `/opt/foodshop`, shell
    `/usr/sbin/nologin`.
-   Fail2Ban actif.
-   nftables : politique INPUT `drop`, ports publics 22, 80, 443
    uniquement.

## 3. PostgreSQL

-   PostgreSQL 17.11, cluster `17/main`.
-   Base `foodshop`, propriétaire `foodshop`.
-   Écoute localhost uniquement sur 5432.
-   Authentification TCP locale `scram-sha-256`.
-   Rôle applicatif sans privilèges superuser/create role/create
    DB/replication/bypass RLS.
-   État validé : **43 tables** et **77 migrations**, de
    `001_extensions` à `076_add_product_import_idempotency`.
-   Les migrations sont vérifiées/appliquées avant l'ouverture HTTP.

## 4. Releases et service Go

Release active :

``` text
/opt/foodshop/current -> /opt/foodshop/releases/20260929-01

/opt/foodshop/releases/20260929-01/
├── foodshop-api
├── bootstrap-admin
└── migrations/
```

Go : `go1.25.1 linux/amd64`.

SHA-256 serveur initial :
`469004ceef9c240a8d8c308fa526ff67bf06d76b193221bee49dcd048397bee7`

Service : `/etc/systemd/system/foodshop-api.service`.

Paramètres clés : `User=foodshop`,
`WorkingDirectory=/opt/foodshop/current`,
`EnvironmentFile=/etc/foodshop/foodshop.env`, `Restart=on-failure`,
`NoNewPrivileges=true`, `ProtectSystem=strict`, `ProtectHome=true`.

État : `enabled`, `active (running)`.

## 5. Configuration production

Fichier : `/etc/foodshop/foodshop.env`, permissions `640 root:foodshop`.

Valeurs non secrètes principales :

``` text
FOODSHOP_ENV=production
DB_HOST=127.0.0.1
DB_PORT=5432
DB_NAME=foodshop
DB_USER=foodshop
DB_SSLMODE=disable
HTTP_ADDR=127.0.0.1:8080
COOKIE_SECURE=true
STORAGE_ROOT=/var/lib/foodshop/storage
SMTP_HOST=mail.infomaniak.com
SMTP_PORT=587
SMTP_USERNAME=noreply@zozan-shop.ch
SMTP_FROM_ADDRESS=noreply@zozan-shop.ch
SMTP_FROM_NAME=FoodShop
SMTP_STARTTLS=true
SMTP_AUTH=true
APP_PUBLIC_URL=https://zozan-shop.ch
CONTACT_RECIPIENT_EMAIL=contact@zozan-shop.ch
```

`DB_PASSWORD` et `SMTP_PASSWORD` restent secrets.

## 6. Angular, Nginx et API

Angular 20.3.x. Build déployé dans `/var/www/foodshop`.

Build PROD-01 actif :
- bundle principal : `main-DZPES7OP.js`
- SHA-256 `index.html` :
  `dce3223bb75abf5dc2fc51d2750a74567cbd07231266ae26da93c25090adc87f`
- SHA-256 `main-DZPES7OP.js` :
  `0c30e407516e170dee0df85c59d70479e3065e7d6b63d66809237d8fd3104f81`
- SHA-256 `styles-NNLVLSZR.css` :
  `4aac62bedbadf01f975086e2f436739f9b5d6a054c77fa62c699124521692223`

Nginx 1.26.3 ; virtual host `/etc/nginx/sites-available/foodshop`.

Le fallback SPA utilise :

``` nginx
location / {
    try_files $uri $uri/ /index.html;
}
```

### Séparation SPA / API - PROD-01

Avant PROD-01, Nginx envoyait tout `/admin/*` vers Go. Cette règle entrait
en collision avec les routes Angular Admin : une navigation interne
fonctionnait, mais un rafraîchissement direct de `/admin`,
`/admin/orders` ou `/admin/products` pouvait retourner `404 page not found`.

La frontière publique est maintenant `/api/*` :

``` nginx
location /api/ {
    proxy_pass http://127.0.0.1:8080/;

    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

Le `/` final de `proxy_pass` retire `/api/` avant transmission :

``` text
Navigateur                   Nginx                 Go
/api/auth/me          ->     retire /api     ->    /auth/me
/api/admin/orders     ->     retire /api     ->    /admin/orders
/api/catalog/products ->     retire /api     ->    /catalog/products
```

Les routes Angular restent inchangées : `/admin`, `/admin/orders`,
`/admin/products`, `/admin/users`, `/shop`, `/shop/orders`, `/login`.

Les endpoints opérationnels exacts `/health`, `/ready` et
`/metrics/runtime` restent accessibles directement. Les endpoints
historiques exacts `/contact`, `/profile`, `/shop/company-status` et
`/shop/employee-companies` ont été conservés pendant la transition.

### Commits PROD-01

``` text
764c12e70f8131123a1aec2b397bcbb9355be4af
fix(web): separate SPA routes from API namespace

669e7a36e5b1a7957515781ab666049c991a9043
fix(dev): correct API proxy rewrite
```

Le second commit corrige le proxy local Angular/Vite : la propriété
supportée est `rewrite`, et non la fonction `pathRewrite` utilisée lors
de la première implémentation.

### Validations PROD-01

Tests locaux :
- navigation Accueil -> Login : OK ;
- connexion Admin -> `/admin` : OK ;
- rafraîchissement `/admin` : OK ;
- rafraîchissement `/admin/orders` : OK ;
- rafraîchissement `/admin/products` : OK ;
- proxy local `/api/auth/me` -> Go `/auth/me` : 401 attendu.

Tests de production :
- `/api/auth/me` -> 401 JSON Go ;
- `/api/catalog/categories` sans session -> 401 JSON Go ;
- `/admin` -> 200 HTML Angular ;
- `/admin/orders` -> 200 HTML Angular ;
- `/admin/products` -> 200 HTML Angular ;
- ancien `/auth/me` -> 200 HTML Angular, donc plus de collision avec Go ;
- `/ready` -> 200 JSON `{"status":"ready"}` ;
- test navigateur Safari/Chrome : correction validée.

## 7. DNS, HTTPS et mail

DNS Infomaniak : `ns41.infomaniak.com`, `ns42.infomaniak.com`.

`zozan-shop.ch` et `www.zozan-shop.ch` pointent vers `179.237.106.135`,
TTL 5 min. Les entrées MX/SPF/DKIM/DMARC n'ont pas été modifiées.

Certbot 4.0.0 ; certificat pour domaine principal + www. Renouvellement
automatique validé par `certbot renew --dry-run`. HTTP redirige en 301
vers HTTPS.

SMTP Infomaniak : `mail.infomaniak.com:587`, STARTTLS + AUTH. Boîte
`noreply@zozan-shop.ch`, alias `contact@zozan-shop.ch`. L'envoi réel de
l'invitation admin a validé SMTP.

## 8. Administrateur production

Le premier administrateur a été créé avec `bootstrap-admin`.

SHA-256 outil :
`afbc79e3cf3a25ce779a12119c6f6d1e90c15f1075e51fd105006caf8c1eafcb`

Invitation reçue, mot de passe défini via l'application, connexion
réelle réussie en HTTPS. Cookie production : `__Host-foodshop_session`,
`Secure=true`.

## 9. Sauvegardes

Répertoires : `/var/backups/foodshop/postgres` et
`/var/backups/foodshop/storage`. Répertoires 700 root:root ; archives
600 root:root.

PostgreSQL : dump format custom. Une sauvegarde a été **réellement
restaurée** dans `foodshop_restore_test` : 43 tables, 77 migrations, 1
utilisateur. La base temporaire a ensuite été supprimée et la production
est restée `ready`.

Script : `/usr/local/sbin/foodshop-backup` (700 root:root). Il
sauvegarde PostgreSQL, valide avec `pg_restore --list`, archive le
stockage, valide l'archive et applique une rétention locale de 14 jours.

Timer : `foodshop-backup.timer`, `OnCalendar=*-*-* 03:15:00`,
`Persistent=true`, `RandomizedDelaySec=10m`. État : enabled +
active(waiting). Exécution manuelle systemd : SUCCESS.

### Sauvegarde pré-déploiement PROD-01

Avant la bascule du 30 septembre 2026 :
- sauvegarde FoodShop réussie : `20260930T101137Z` ;
- point de rollback : `/var/backups/foodshop/deployments/20260930T101149Z/` ;
- copie indépendante de l'ancien frontend ;
- copie indépendante de la configuration Nginx ;
- configuration Nginx de rollback vérifiée identique à l'active avant bascule ;
- ancien frontend conservé temporairement dans `/var/www/foodshop.old`.

Le rollback `20260930T101149Z` et `/var/www/foodshop.old` sont conservés
temporairement après validation de PROD-01.

## 10. Déploiement futur

### Frontend uniquement

1. Vérifier `git status` et le commit à déployer.
2. Exécuter les tests Angular pertinents puis le build production.
3. Calculer les SHA-256 de `index.html`, `main-*.js` et `styles-*.css`.
4. Déclencher `foodshop-backup.service` et vérifier `status=0/SUCCESS`.
5. Sauvegarder le frontend actif et la configuration Nginx.
6. Transférer le build dans un répertoire temporaire.
7. Vérifier les SHA-256 sur le VPS avant la bascule.
8. Préparer toute modification Nginx dans un fichier candidat.
9. Tester le candidat Nginx avant activation.
10. Basculer frontend + Nginx de manière coordonnée.
11. Recharger Nginx.
12. Vérifier `/ready`, `/api/auth/me`, les routes Angular et les logs.
13. Tester les rafraîchissements directs des routes Angular.
14. Conserver le rollback jusqu'à validation navigateur complète.

### Backend Go / migrations

Pour une release contenant une modification Go ou SQL :
1. compiler Go en `linux/amd64` ;
2. créer `/opt/foodshop/releases/<nouvelle-release>/` ;
3. déposer binaire + migrations sans écraser l'ancienne release ;
4. basculer `/opt/foodshop/current` ;
5. redémarrer `foodshop-api` ;
6. vérifier migrations, `/ready`, logs et parcours métier.

## 11. Rollback

Pour un problème frontend/Nginx, restaurer le frontend précédent et la
configuration Nginx sauvegardée, exécuter `nginx -t`, puis recharger
Nginx. Pour PROD-01, le point de rollback est
`/var/backups/foodshop/deployments/20260930T101149Z/` et l'ancien
frontend est également conservé dans `/var/www/foodshop.old`.

Pour un problème backend, repointer `/opt/foodshop/current` vers la
dernière release stable, redémarrer l'API, puis vérifier `/ready` et les
logs.

**Important :** un rollback binaire n'annule pas automatiquement les
migrations SQL. Toute migration non rétrocompatible exige une stratégie
de rollback et une sauvegarde testée.

## 12. Diagnostic rapide

``` bash
systemctl is-active nginx foodshop-api postgresql fail2ban
systemctl --failed
curl -s https://zozan-shop.ch/health
curl -s https://zozan-shop.ch/ready
curl -i https://zozan-shop.ch/api/auth/me
curl -I https://zozan-shop.ch/admin
curl -I https://zozan-shop.ch/admin/orders
sudo ss -ltnp
sudo journalctl -u foodshop-api -n 100 --no-pager
sudo nginx -t
sudo pg_lsclusters
systemctl status foodshop-backup.timer
sudo journalctl -u foodshop-backup.service -n 50 --no-pager
df -h /
free -h
```

## 13. Reste à faire

-   **Sauvegarde hors VPS** : reportée volontairement ; à mettre en
    place ultérieurement.
-   Supervision et alertes d'indisponibilité / échec de backup.
-   Formaliser une restauration complète d'un VPS neuf.
-   Documenter chaque future release et ses checksums.
-   Maintenir les mises à jour Debian, journaux et règles firewall.

## 14. Checklist

-   [x] SSH durci
-   [x] Firewalls local + Infomaniak
-   [x] PostgreSQL local
-   [x] API locale
-   [x] Angular + Nginx
-   [x] Namespace public `/api/*` séparé des routes SPA
-   [x] Refresh `/admin/*` validé en production
-   [x] PROD-01 déployé et validé navigateur
-   [x] 77 migrations
-   [x] DNS basculé
-   [x] HTTPS + renouvellement testé
-   [x] SMTP testé
-   [x] Admin production + connexion réelle
-   [x] Backup PostgreSQL + restauration testée
-   [x] Backup stockage
-   [x] Timer quotidien actif
-   [ ] Copie hors VPS
