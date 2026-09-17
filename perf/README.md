# FoodShop performance harness

Ce harness prépare des mesures reproductibles et isolées. Il ne constitue pas
une preuve de capacité. Les runs à 250, 500 et 1 000 VU appartiennent aux phases
suivantes. C1 autorise seulement `1` à `10` VU pendant au plus `30s` sans opt-in
`PERF_ALLOW_HEAVY=YES`.

## Frontières de sécurité

- PostgreSQL doit être local et la base doit correspondre à
  `foodshop_perf[_suffix]`.
- `PERF_ALLOW_RESET` doit être exactement égal à `PERF_DB_NAME`.
- le storage doit être dédié et contenir `foodshop-perf` dans son chemin ;
- aucune donnée, adresse ou boîte mail réelle n'est utilisée ;
- SMTP pointe vers Mailpit ou un équivalent local, jamais Internet ;
- les résultats finaux passent par Caddy. Le port Go `:8080` sert seulement aux
  métriques privées et au diagnostic.

Copier les valeurs utiles de `.env.example` dans l'environnement du terminal.
Ne pas créer de `.env` contenant des secrets dans `perf/`.

## Outils

La machine auditée possède Go 1.25.1, PostgreSQL 17.11, Caddy 2.11.4, Python
3.9, `ps`, `lsof`, `top`, `vm_stat`, `sysctl`, `curl` et `jq`. k6 et Mailpit
ne sont pas installés. Installer k6 depuis le binaire signé/officiel ou le
gestionnaire de paquets approuvé sur l'hôte, puis conserver la sortie exacte de
`k6 version` dans chaque rapport. Le harness n'installe aucun service système.

## Reset et dataset

Depuis la racine :

```sh
set -a
. perf/local.env
set +a
python3 perf/scripts/reset.py
```

`reset.py` refuse les noms ou hôtes non dédiés, supprime/recrée uniquement la
base explicitement autorisée, applique les migrations `001` à `071`, appelle le
seed catalogue existant puis le seed performance. Il réinitialise aussi le
storage dédié.

Le dataset contient :

- 1 200 produits PACKAGE_V2 (300 `PIECE`, 300 `COLIS`, 300 `BOUTEILLE`,
  300 `KG`), 10 catégories et 40 sous-catégories pour chaque audience ;
- 1 000 Individuals, 200 comptes Company et 100 Employees (`*.foodshop.perf.invalid`) ;
- 200 sociétés et une permission Company par Employee ;
- 1 300 sessions valides préparées directement dans la DB isolée, dont 1 000 sessions Individual distinctes ;
- un hash Argon2id synthétique commun et reproductible, jamais utilisé en prod ;
- 300 commandes synthétiques individuelles PACKAGE_V2 pour liste/détail ;
- trois produits « hot » avec stock `1 000 000` ;
- 24 petites images PNG personnalisées et le placeholder pour les autres.

Les tokens clairs nécessaires à k6 sont écrits avec mode `0600` dans
`perf/runtime/sessions.json`, dossier ignoré par Git. Le stockage des images est
exclusivement `PERF_STORAGE_ROOT`. `perf/runtime/dataset.json` fournit aussi les
100 IDs distincts et l'ID du produit hot, sans configuration manuelle. Les quatre
premiers IDs distincts désignent les fixtures à image personnalisée utilisées
par `images-direct.js`.

Les sessions DB évitent 1 000 logins simultanés et ne modifient ni Argon2 ni le
rate limiter `30/IP` et `10/identifiant` sur 15 minutes. Les scénarios mutation
envoient le cookie session, le cookie CSRF et `X-CSRF-Token` réels. Les clés
`Idempotency-Key` Checkout sont uniques par commande.

Les scénarios refusent un numéro de VU supérieur au nombre d'identités du type
demandé. Ils ne réutilisent jamais silencieusement une session avec un modulo.
Le dataset C4 ajoute 300 Individuals aux populations historiques C1–D3 ; les
produits, images, commandes historiques, comptes Company et Employees restent
inchangés.

Le passage au dataset PACKAGE_V2 modifie les unités, les poids par
conditionnement et les montants des commandes synthétiques. Les résultats de
performance produits avec ce seed ne sont donc pas directement comparables aux
campagnes C1–D3/C4 basées sur l'ancien dataset. Une nouvelle baseline explicite
est nécessaire avant toute comparaison chiffrée.

## Topologie et lancement

La topologie cible reste : `k6 → Caddy → Go → PostgreSQL`. Réutiliser le
`deploy/Caddyfile` validé, avec un domaine local dédié et le build Angular. Les
variables API utilisent notamment la DB et le storage performance, Mailpit sur
`127.0.0.1:1025`, `COOKIE_SECURE=true`, `HTTP_ADDR=127.0.0.1:8080` et les autres
valeurs requises par `deploy/production.env.example`.

Exemples smoke, après démarrage PostgreSQL, Mailpit, Go et Caddy :

```sh
mkdir -p perf/results/smoke-idle perf/results/smoke-catalog

k6 run -e BASE_URL=https://foodshop.perf.test -e VUS=1 -e DURATION=5s \
  --summary-export perf/results/smoke-idle/k6-summary.json perf/k6/idle.js

k6 run -e BASE_URL=https://foodshop.perf.test -e VUS=5 -e DURATION=10s \
  --summary-export perf/results/smoke-catalog/k6-summary.json perf/k6/catalog.js
```

Le chemin par défaut vise `perf/runtime/sessions.json`. Si
`PERF_SESSION_FILE` est surchargé pour Python et k6, utiliser un chemin absolu.

Scénarios disponibles :

- `idle.js` : session existante et `/auth/me`, sans connexion maintenue ;
- `catalog.js` : catégories, page produits, images explicites et think time ;
- `images.js` : GET froid `200`, puis ETag/`If-None-Match` `304` séparé ;
- `images-direct.js` : quatre GET directs `200` vers quatre images personnalisées
  issues du dataset synthétique, sans requête produits ni revalidation ETag ;
- `orders-read.js` : liste puis détail d'une commande historique ;
- `checkout-distinct.js` : futurs produits distincts ;
- `checkout-hot.js` : futur produit partagé à stock abondant.

k6 n'est pas un navigateur : les images retournées par le JSON sont donc
demandées explicitement. Les scénarios Checkout sont présents mais ne sont pas
exécutés en C1.

`images-direct.js` applique le même think time que les autres scénarios : une
pause de `THINK_TIME_SECONDS` (1 seconde par défaut) après les quatre images.
Ce scénario stable sert aux comparaisons avant/après d'optimisation SQL ;
`images.js` reste le scénario distinct qui caractérise le cache HTTP `200/304`.

## Collecte et rapport

Pendant un smoke test, lancer séparément :

```sh
python3 perf/scripts/collect.py --pid "$FOODSHOP_PID" --duration 10 --interval 1 \
  --output perf/results/smoke-catalog

python3 perf/scripts/report.py perf/results/smoke-catalog \
  --scenario catalog --vus 1 --duration 5s
```

Le collector lit directement `/metrics/runtime` sur l'API privée, capture les
gauges pgxpool, Go/GC/goroutines, HTTP par route, `pg_stat_activity`, puis CPU,
RSS et FDs avec `ps` et `lsof` sur macOS. Il calcule dans le rapport les deltas
`acquire_count`, `acquire_duration`, `empty_acquire_count`,
`canceled_acquire_count`, `new_conns_count` et la moyenne d'acquisition. Cette
moyenne ne remplace pas un p95.

Les p50/p95/p99 serveur sont des estimations par borne de bucket ; les
percentiles k6 restent la vue client précise. Le JSON et le résumé incluent SHA,
versions k6/Go/PostgreSQL/Caddy, CPU count, MaxConns effectif, scénario, VU et
durée. `perf/results/` n'est jamais versionné.

Une capture pprof reste opt-in :

```sh
python3 perf/scripts/collect.py --pid "$FOODSHOP_PID" --duration 10 \
  --output perf/results/profile-smoke --cpu-profile-seconds 5 --heap-profile
```

CPU/RSS/FDs sont externes à l'API. `pg_stat_activity` reste read-only.
`pg_stat_statements` n'est ni installé ni activé ; un diagnostic SQL détaillé
exigera une instance performance configurée séparément.

## Seuils expérimentaux et arrêts

Les seuils initiaux sont expérimentaux : catalogue JSON p95 300 ms/p99 800 ms,
image froide p95 300 ms, 304 p95 150 ms, mutation p95 500 ms, Checkout p95
750 ms/p99 2 s, erreurs techniques sous 1 %, aucun deadlock et aucune violation
stock/idempotence.

Arrêter immédiatement un run si les erreurs techniques dépassent le seuil, si
le pool reste saturé, si RSS ou goroutines croissent sans retour, en cas de
deadlock, stock négatif, timeouts massifs, swap ou throttling sévère. Ne jamais
interpréter un smoke C1 comme « FoodShop supporte X utilisateurs ».

## Tests du harness

```sh
python3 -m unittest discover -s perf/tests -v
python3 -m py_compile perf/scripts/*.py perf/tests/*.py
```
