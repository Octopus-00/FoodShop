# Déploiement de production FoodShop

La production actuelle utilise **Nginx 1.26.3**. Sa configuration candidate,
ses tests et la procédure de bascule atomique sont documentés dans
[`deploy/nginx/README.md`](nginx/README.md). Le `Caddyfile` ci-dessous est
conservé comme architecture historique et référence alternative ; il ne doit
pas être installé à la place du site Nginx pendant SEO-01F-B2/B3.

## Référence historique Caddy

La première topologie de production utilise un seul Caddy devant un seul
processus Go et une base PostgreSQL privée. Angular et l'API partagent la même
origine. Caddy doit être en version 2.10.0 ou ultérieure, car `request_body
max_size` est utilisé pour refuser les corps trop volumineux avant Go.

## Préparation

Construire Angular depuis `client/` avec `CI=1 npm run build`. Le build est
produit dans `client/dist/foodshop-client/browser`, puis copié dans une release
immuable. Le lien courant servi par défaut est :

```text
/srv/foodshop/client/current
```

Il peut être remplacé avec `FOODSHOP_ANGULAR_ROOT`. `FOODSHOP_DOMAIN` est le
nom DNS public réel ; aucune valeur par défaut n'est fournie. Caddy obtient et
renouvelle le certificat, accepte TLS 1.2/1.3 et redirige automatiquement HTTP
vers HTTPS. Le port 80 doit rester accessible pour la redirection et le
challenge ACME.

Valider avant rechargement :

```sh
caddy validate --config deploy/Caddyfile --adapter caddyfile
caddy adapt --config deploy/Caddyfile --adapter caddyfile --pretty
python3 -m unittest deploy/caddy_config_test.py
```

Le binaire Caddy n'est pas une dépendance des tests Go ou Angular. Le test
Python vérifie statiquement le contrat du dépôt ; `caddy validate` reste une
gate obligatoire sur l'hôte de déploiement.

## Routage

Les espaces API réels sont `/auth`, `/catalog`, `/contact`, `/admin`,
`/orders`, `/profile` et `/shop`. Toutes leurs mutations sont envoyées à Go.
Pour `GET` et `HEAD`, une requête qui annonce `Accept: text/html` est une
navigation Angular ; toute autre valeur atteint Go. Cette règle résout les
collisions suivantes :

- `GET /contact` HTML est Angular, `POST /contact` est Go ;
- `/admin/...` HTML est Angular, les appels JSON et mutations sont Go ;
- `/orders`, `/profile` et `/shop/...` HTML sont Angular ;
- les lectures API de ces espaces ont un `Accept` non HTML et sont envoyées à
  Go ; une route API inconnue obtient donc le 404/405 de Go, jamais Angular.

Les uploads `PUT /admin/products/{id}/image` et
`PUT /admin/settings/seller/logo` acceptent au maximum 6 MiB au proxy. Les
autres mutations API sont limitées à 64 KiB. Go conserve ses limites plus
strictes et reste l'autorité finale.

Les réponses API conservent leurs propres `Cache-Control`. Caddy ne sert ni
`STORAGE_ROOT`, ni images privées, ni PDF directement. Les bundles Angular
hashés reçoivent un cache immutable d'un an ; `index.html` est toujours
revalidé.

## Frontière réseau et IP cliente

Go écoute exclusivement sur loopback. Les valeurs de production sont :

```text
HTTP_ADDR=127.0.0.1:8080
TRUSTED_PROXY_CIDRS=127.0.0.0/8,::1/128
```

Caddy supprime `X-Real-IP`, `X-Forwarded-For` et `Forwarded` reçus, puis écrit
un unique `X-Real-IP` depuis le pair Internet. Go n'utilise ce header que
parce que la connexion Caddy → Go vient de loopback.

Le firewall expose uniquement TCP 80 et 443. Il bloque l'accès public à 8080
et à PostgreSQL. Le stockage reste privé. Aucun port SMTP entrant n'est
ouvert : Go initie seulement des connexions sortantes vers le fournisseur.

`/health`, `/ready` et `/metrics/runtime` ne sont pas publics. Caddy utilise
`/health` directement comme health check de l'upstream loopback. Un
orchestrateur ou outil de monitoring local peut appeler `/ready` et
`/metrics/runtime` directement sur l'adresse loopback de l'API, sans session
métier FoodShop.

### Profiling privé pendant un benchmark

Les handlers standard Go `net/http/pprof` sont disponibles uniquement en accès
direct sur l'API loopback. **Ne jamais exposer `/debug/pprof` sur Internet.**
Caddy refuse publiquement tout le préfixe `/debug` avec une réponse 404 neutre.
Les profils contiennent des noms de fonctions, piles d'exécution et détails
d'allocation internes ; ils ne sont pas une surface publique.

Depuis l'hôte de production, où `HTTP_ADDR=127.0.0.1:8080` :

```sh
curl --fail --output /tmp/foodshop-cpu.pprof \
  'http://127.0.0.1:8080/debug/pprof/profile?seconds=30'
go tool pprof /tmp/foodshop-cpu.pprof

curl --fail --output /tmp/foodshop-heap.pprof \
  'http://127.0.0.1:8080/debug/pprof/heap'
go tool pprof /tmp/foodshop-heap.pprof

curl --fail \
  'http://127.0.0.1:8080/debug/pprof/goroutine?debug=1'
```

Une trace est plus coûteuse et doit rester courte, sur une fenêtre contrôlée :

```sh
curl --fail --output /tmp/foodshop-trace.out \
  'http://127.0.0.1:8080/debug/pprof/trace?seconds=5'
go tool trace /tmp/foodshop-trace.out
```

Les profils `mutex` et `block` sont enregistrés, mais leur sampling n'est pas
activé en permanence. Un diagnostic dédié pourra temporairement appeler
`runtime.SetMutexProfileFraction` ou `runtime.SetBlockProfileRate` dans une
version contrôlée, puis retirer cette activation. PERF-C observera séparément
CPU processus, RSS et descripteurs ouverts avec les outils de l'hôte, ainsi que
PostgreSQL via `pg_stat_activity`. `pg_stat_statements` reste non installé.

## Variables de production

Le fichier `production.env.example` inventorie la configuration. Il s'agit
d'un modèle sans secret et il ne doit pas être chargé avant remplacement de
tous les placeholders. Les mots de passe PostgreSQL et SMTP appartiennent au
gestionnaire de secrets de l'hébergement. Les variables Caddy
`FOODSHOP_DOMAIN` et `FOODSHOP_ANGULAR_ROOT` sont injectées dans le service
Caddy séparément : l'utilisateur `caddy` ne doit pas pouvoir lire
`/etc/foodshop/foodshop.env` ni les secrets de l'API.

La création des comptes, répertoires et permissions Linux ainsi que
l'installation future de l'unité systemd sont décrites dans
[`PROD-02`](../docs/production/PROD-02-serveur-linux-systemd.md). Aucun Caddy
local n'est installé par cette préparation du dépôt.

`DB_MAX_CONNS` est optionnelle. Lorsqu'elle est absente, pgxpool conserve son
dimensionnement par défaut. Lorsqu'elle est présente, elle fixe le maximum du
pool PostgreSQL principal de chaque instance et doit être un entier décimal
strictement positif compatible avec `int32`. La valeur opérationnelle doit
respecter le budget PostgreSQL global : avec l'architecture actuelle, `N`
instances peuvent consommer jusqu'à `N × (DB_MAX_CONNS + 1)`, car chaque
instance conserve également une connexion dédiée aux migrations.

La politique HSTS initiale est `max-age=86400`, sans `includeSubDomains` ni
`preload`. Après validation durable de TLS et inventaire des sous-domaines,
elle pourra passer à `max-age=31536000`.

Le backup Linux coordonné, son timer, le provisioning du compte dédié et le
runbook de restauration sont décrits dans
[`PROD-04`](../docs/production/PROD-04-backup-linux-et-restauration.md) et
[`PROD-05`](../docs/production/PROD-05-disaster-recovery.md). Aucun repository
restic ou credential réel n'est créé par le dépôt.

La CSP autorise actuellement les styles inline générés par Angular et les
polices réellement chargées depuis `fonts.gstatic.com`. Elle n'autorise pas
`unsafe-eval`. Le self-hosting des polices permettra de réduire cette surface
plus tard.
