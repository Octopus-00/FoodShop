# SERVER-Q — Audit final d'exhaustivité documentaire

## Verdict

L'audit porte sur le HEAD `90d0a4683abdd82aed46484aa770bbcbfd551f63`. Il ne mesure pas une
couverture de lignes de code : il vérifie si une personne peu expérimentée peut identifier la
responsabilité d'un fichier, retrouver son chapitre et suivre les mécanismes importants.

Le périmètre contient **681 fichiers backend pertinents suivis par Git**. Après lecture croisée de
SERVER-B à SERVER-P et contrôle des fichiers complexes, la matrice finale contient :

| Coverage | Fichiers |
|---|---:|
| COMPLETE | 326 |
| SUFFICIENT | 355 |
| PARTIAL | 0 |
| MISSING | 0 |
| **Total** | **681** |

Ce résultat n'affirme pas que chaque ligne de code est paraphrasée. Les 355 fichiers
`SUFFICIENT` sont des modèles, wrappers, migrations courtes, tests ciblés ou configurations dont
le rôle est couvert par un chapitre de groupe. Les fichiers `MODERATE` et `COMPLEX` sont classés
`COMPLETE`; aucun fichier complexe n'a été abaissé artificiellement en `SUFFICIENT`.

Aucun complément Q1/Q2 n'est nécessaire : les chapitres métier et SERVER-P couvrent les zones
qui auraient autrement été partielles. La matrice détaillée est dans
[SERVER-Q — Matrice des fichiers](SERVER-Q-matrice-fichiers.md).

## Méthode

1. Inventorier les fichiers suivis par Git, en excluant les copies historiques inactives, fichiers
   locaux ignorés et artefacts runtime.
2. Recompter Go, tests, packages, migrations, repositories, routes et commandes depuis le HEAD.
3. Associer chaque fichier à un domaine et à un document principal.
4. Évaluer la complexité par lecture de la taille et des mécanismes : transactions, locks,
   concurrence, sécurité, argent, SQL, HTTP, filesystem, temps et idempotence.
5. Relire individuellement les 50 productions et 50 tests aux scores les plus élevés.
6. Rechercher les contradictions connues, liens cassés, routes/tables fantômes, chemins locaux et
   données sensibles.
7. Recalculer la matrice après les corrections documentaires.

## Inventaire vérifié

| Élément | Nombre |
|---|---:|
| Fichiers Go | 564 |
| Go production | 246 |
| `*_test.go` | 318 |
| Fonctions `Test...` | 1 149 |
| Fonctions `Benchmark...` | 1 |
| Fonctions `Example...` | 0 |
| Packages Go | 41 |
| Packages avec tests | 39 |
| Packages sans tests | 2 |
| Fichiers `*repository.go` | 54 |
| Migrations SQL actives | 77 |
| Routes dans `router.go` | 123 |
| Routes pprof ajoutées | 11 |
| Routes effectives du serveur | 134 |

Les deux packages sans test direct sont `api/cmd/migration-check` et
`api/internal/auth/passwordpolicy`. Le benchmark unique mesure le middleware de métriques HTTP.

## Packages

| Package | Prod | Tests | Responsabilité | Doc | Complete | Sufficient | Partial | Missing |
|---|---|---|---|---|---|---|---|---|
| `api/cmd/dev-seed-catalog` | 1 | 2 | commande exécutable | SERVER-O | 1 | 2 | 0 | 0 |
| `api/cmd/dev-seed-catalog-volume` | 1 | 1 | commande exécutable | SERVER-O | 2 | 0 | 0 | 0 |
| `api/cmd/dev-seed-users` | 1 | 1 | commande exécutable | SERVER-O | 1 | 1 | 0 | 0 |
| `api/cmd/migration-check` | 1 | 0 | commande exécutable | SERVER-E | 0 | 1 | 0 | 0 |
| `api/cmd/server` | 1 | 1 | commande exécutable | SERVER-B | 1 | 1 | 0 | 0 |
| `api/internal/auth` | 6 | 10 | authentification et mots de passe | SERVER-D | 10 | 6 | 0 | 0 |
| `api/internal/auth/passwordpolicy` | 1 | 0 | règles de mot de passe | SERVER-D | 0 | 1 | 0 | 0 |
| `api/internal/catalog` | 8 | 9 | catalogue et validation panier | SERVER-G | 10 | 7 | 0 | 0 |
| `api/internal/catalogaudience` | 1 | 1 | audiences | SERVER-G | 0 | 2 | 0 | 0 |
| `api/internal/categories` | 4 | 4 | catégories | SERVER-G | 5 | 3 | 0 | 0 |
| `api/internal/claims` | 5 | 4 | réclamations | SERVER-M | 8 | 1 | 0 | 0 |
| `api/internal/clientip` | 1 | 1 | IP cliente | SERVER-D | 0 | 2 | 0 | 0 |
| `api/internal/companies` | 18 | 20 | entreprises et employés | SERVER-F | 16 | 22 | 0 | 0 |
| `api/internal/config` | 1 | 4 | configuration | SERVER-B | 1 | 4 | 0 | 0 |
| `api/internal/contact` | 3 | 3 | contact visiteur | SERVER-O | 2 | 4 | 0 | 0 |
| `api/internal/dashboard` | 4 | 3 | dashboard | SERVER-C | 0 | 7 | 0 | 0 |
| `api/internal/database` | 2 | 1 | connexion PostgreSQL | SERVER-B | 0 | 3 | 0 | 0 |
| `api/internal/deliverydays` | 4 | 4 | jours de livraison | SERVER-N | 3 | 5 | 0 | 0 |
| `api/internal/deliveryexceptions` | 4 | 3 | exceptions de livraison | SERVER-N | 2 | 5 | 0 | 0 |
| `api/internal/filedeletion` | 2 | 2 | outbox fichiers | SERVER-H | 4 | 0 | 0 | 0 |
| `api/internal/http` | 2 | 37 | routeur | SERVER-C | 22 | 17 | 0 | 0 |
| `api/internal/invoices` | 12 | 7 | factures et PDF | SERVER-L | 12 | 7 | 0 | 0 |
| `api/internal/mailer` | 1 | 1 | SMTP | SERVER-O | 2 | 0 | 0 | 0 |
| `api/internal/migrations` | 1 | 11 | runner/migrations | SERVER-E | 9 | 3 | 0 | 0 |
| `api/internal/observability` | 3 | 3 | health, métriques, pprof | SERVER-O | 4 | 2 | 0 | 0 |
| `api/internal/orders` | 61 | 92 | commandes | SERVER-K | 81 | 72 | 0 | 0 |
| `api/internal/packaging` | 6 | 5 | emballages Company | SERVER-H | 3 | 8 | 0 | 0 |
| `api/internal/passwordtokens` | 6 | 5 | invitations/reset | SERVER-D | 6 | 5 | 0 | 0 |
| `api/internal/products` | 25 | 23 | produits/import | SERVER-G | 32 | 16 | 0 | 0 |
| `api/internal/profile` | 4 | 4 | profil client | SERVER-F | 0 | 8 | 0 | 0 |
| `api/internal/promotions` | 10 | 8 | promotions | SERVER-H | 14 | 4 | 0 | 0 |
| `api/internal/ratelimit` | 1 | 1 | limitation mémoire | SERVER-D | 0 | 2 | 0 | 0 |
| `api/internal/schedule` | 5 | 4 | horaires Shop | SERVER-N | 3 | 6 | 0 | 0 |
| `api/internal/sessions` | 3 | 4 | sessions/CSRF | SERVER-D | 5 | 2 | 0 | 0 |
| `api/internal/settings` | 4 | 4 | vendeur | SERVER-N | 5 | 3 | 0 | 0 |
| `api/internal/shopexceptions` | 4 | 3 | exceptions Shop | SERVER-N | 5 | 2 | 0 | 0 |
| `api/internal/stock` | 9 | 9 | stock/mouvements | SERVER-H | 5 | 13 | 0 | 0 |
| `api/internal/storage` | 2 | 2 | fichiers | SERVER-H | 3 | 1 | 0 | 0 |
| `api/internal/subcategories` | 4 | 4 | sous-catégories | SERVER-G | 5 | 3 | 0 | 0 |
| `api/internal/testdb` | 1 | 1 | bases de test | SERVER-P | 1 | 1 | 0 | 0 |
| `api/internal/users` | 13 | 16 | utilisateurs | SERVER-F | 11 | 18 | 0 | 0 |

## Commandes exécutables

| Commande | Fichiers Go | Responsabilité | Documentation | Coverage |
|---|---:|---|---|---|
| `cmd/server` | 2 | composition, migrations, pool, workers, listeners et shutdown | SERVER-B/O/P | COMPLETE |
| `cmd/migration-check` | 1 | appliquer/vérifier le runner hors serveur | SERVER-E/O | SUFFICIENT |
| `cmd/dev-seed-catalog` | 3 | dataset catalogue de développement | SERVER-O/P | COMPLETE |
| `cmd/dev-seed-catalog-volume` | 2 | volume catalogue/performance | SERVER-O/P | COMPLETE |
| `cmd/dev-seed-users` | 2 | comptes de développement | SERVER-O/P | COMPLETE |

## Migrations et SQL

Les **77 migrations actives** vont de `001_extensions.sql` à
`076_add_product_import_idempotency.sql`. La numérotation contient `011` et la sous-version
`011_1`; le Runner les ordonne numériquement avant de consulter `schema_migrations`. Les fichiers
`*.backup` et `api/migrations_backup_before_runner/` ne sont pas des migrations actives et ne sont
pas dans la matrice.

Le SQL significatif hors migrations se trouve surtout dans les 54 repositories, les fixtures de
318 fichiers de test et les scripts de backfill/backup. SERVER-E explique Query/Exec/Scan,
transactions, erreurs PostgreSQL, verrous et migrations; SERVER-P explique les fixtures SQL et
bases temporaires; les chapitres métier décrivent les requêtes autoritaires de leur domaine.

Les tests de migration ciblent les upgrades récents, preflights et rollbacks. La documentation ne
prétend pas qu'un fichier de test individuel existe pour chacune des 77 migrations.

## Scripts, déploiement et backfill

| Groupe | Inventaire | Lecture/écriture | Document principal |
|---|---:|---|---|
| Scripts backup/restore/monitor | 7 | lecture et écritures contrôlées; restore dans cible temporaire | SERVER-O |
| Tests de scripts | 5 | fixtures temporaires et validations de sûreté | SERVER-O/P |
| Backfill `customer_type` | script + test + manifest + SHA | mutation uniquement après validation du manifest | SERVER-O |
| Caddy/deploy | Caddyfile, README, test, env example | configuration TLS, same-origin et proxy | SERVER-O |
| LaunchAgents macOS | 3 exemples | planification backup, restore-test et monitor | SERVER-O |
| Harness performance | 16 fichiers suivis | seed/reset contrôlés et mesures k6 | SERVER-O |

Les valeurs réelles de `.env`, les sauvegardes runtime et les datasets runtime ignorés sont exclus.
La documentation couvre les noms et rôles de DB, runtime, cookies, SMTP, storage, bind privé,
URL publique, timezone et cutoff sans reproduire de credential.

## Documentation existante avant SERVER-Q

Avant les deux documents Q, `docs/backend/` contient **16 fichiers Markdown**, **12 012 lignes**,
**318 liens Markdown**, **14 diagrammes Mermaid**, 100 rubriques d'exercices, 9 rubriques de quiz
et 44 rubriques de TP. SERVER-B→P forme un parcours continu : bootstrap, HTTP, sécurité, base,
domaines métier, exploitation, puis tests.

## Coverage par type

| Type | Total | Complete | Sufficient | Partial | Missing |
|---|---|---|---|---|---|
| Domain workflows | 77 | 34 | 43 | 0 | 0 |
| Entry/config | 8 | 5 | 3 | 0 | 0 |
| HTTP/Handlers | 45 | 34 | 11 | 0 | 0 |
| Infrastructure | 7 | 6 | 1 | 0 | 0 |
| Migrations | 77 | 12 | 65 | 0 | 0 |
| Models/DTO | 26 | 4 | 22 | 0 | 0 |
| Money/Quantity | 7 | 4 | 3 | 0 | 0 |
| Repositories | 54 | 26 | 28 | 0 | 0 |
| Scripts/config | 33 | 14 | 19 | 0 | 0 |
| Services | 22 | 11 | 11 | 0 | 0 |
| Tests | 325 | 176 | 149 | 0 | 0 |

## Coverage par feature

| Feature | Total | Complete | Sufficient | Partial | Missing |
|---|---|---|---|---|---|
| Auth | 39 | 21 | 18 | 0 | 0 |
| Catalog/Products | 83 | 52 | 31 | 0 | 0 |
| Claims | 9 | 8 | 1 | 0 | 0 |
| Communication/Ops | 53 | 28 | 25 | 0 | 0 |
| Core/Infra | 154 | 49 | 105 | 0 | 0 |
| Invoices | 27 | 17 | 10 | 0 | 0 |
| Orders | 131 | 72 | 59 | 0 | 0 |
| Settings/Delivery | 53 | 22 | 31 | 0 | 0 |
| Stock/Promotions/Packaging | 55 | 29 | 26 | 0 | 0 |
| Tests | 2 | 1 | 1 | 0 | 0 |
| Users/Companies | 75 | 27 | 48 | 0 | 0 |

## Les 50 fichiers de production les plus complexes

La liste est un classement pédagogique, pas une mesure cyclomatique. Tous ont été recoupés avec
leur chapitre principal et sont `COMPLETE`.

| # | Path | Feature | Primary Doc | Coverage |
|---|---|---|---|---|
| 1 | `api/internal/claims/repository.go` | Claims | SERVER-M | COMPLETE |
| 2 | `api/internal/claims/service.go` | Claims | SERVER-M | COMPLETE |
| 3 | `api/internal/invoices/pdf_renderer.go` | Invoices | SERVER-L | COMPLETE |
| 4 | `api/internal/products/repository.go` | Catalog/Products | SERVER-G | COMPLETE |
| 5 | `api/internal/claims/admin_http.go` | Claims | SERVER-M | COMPLETE |
| 6 | `api/cmd/dev-seed-catalog-volume/main.go` | Communication/Ops | SERVER-O | COMPLETE |
| 7 | `api/internal/products/handler.go` | Catalog/Products | SERVER-G | COMPLETE |
| 8 | `api/internal/products/import_apply_repository.go` | Catalog/Products | SERVER-G | COMPLETE |
| 9 | `api/internal/products/import_validate.go` | Catalog/Products | SERVER-G | COMPLETE |
| 10 | `api/internal/products/admin_publication.go` | Catalog/Products | SERVER-G | COMPLETE |
| 11 | `api/cmd/dev-seed-users/main.go` | Communication/Ops | SERVER-O | COMPLETE |
| 12 | `api/cmd/dev-seed-catalog/main.go` | Communication/Ops | SERVER-O | COMPLETE |
| 13 | `api/cmd/server/main.go` | Core/Infra | SERVER-B | COMPLETE |
| 14 | `api/internal/products/service.go` | Catalog/Products | SERVER-G | COMPLETE |
| 15 | `api/internal/orders/money.go` | Orders | SERVER-I | COMPLETE |
| 16 | `api/internal/products/import_validate_handler.go` | Catalog/Products | SERVER-G | COMPLETE |
| 17 | `api/internal/migrations/runner.go` | Core/Infra | SERVER-E | COMPLETE |
| 18 | `api/internal/subcategories/repository.go` | Catalog/Products | SERVER-G | COMPLETE |
| 19 | `api/internal/http/router.go` | Core/Infra | SERVER-C | COMPLETE |
| 20 | `api/internal/orders/admin_orders.go` | Orders | SERVER-K | COMPLETE |
| 21 | `api/internal/sessions/service.go` | Auth | SERVER-D | COMPLETE |
| 22 | `api/internal/categories/repository.go` | Catalog/Products | SERVER-G | COMPLETE |
| 23 | `api/internal/subcategories/handler.go` | Catalog/Products | SERVER-G | COMPLETE |
| 24 | `api/internal/shopexceptions/repository.go` | Settings/Delivery | SERVER-N | COMPLETE |
| 25 | `api/internal/orders/order_repository.go` | Orders | SERVER-K | COMPLETE |
| 26 | `api/internal/orders/models.go` | Orders | SERVER-K | COMPLETE |
| 27 | `api/internal/invoices/issuer.go` | Invoices | SERVER-L | COMPLETE |
| 28 | `api/internal/catalog/http_handler.go` | Catalog/Products | SERVER-G | COMPLETE |
| 29 | `api/internal/passwordtokens/repository.go` | Auth | SERVER-D | COMPLETE |
| 30 | `api/internal/observability/http_metrics.go` | Core/Infra | SERVER-O | COMPLETE |
| 31 | `api/internal/promotions/repository.go` | Stock/Promotions/Packaging | SERVER-H | COMPLETE |
| 32 | `api/internal/categories/handler.go` | Catalog/Products | SERVER-G | COMPLETE |
| 33 | `api/internal/companies/admin_employees_repository.go` | Users/Companies | SERVER-F | COMPLETE |
| 34 | `api/internal/packaging/ledger_repository.go` | Stock/Promotions/Packaging | SERVER-H | COMPLETE |
| 35 | `api/internal/promotions/handler.go` | Stock/Promotions/Packaging | SERVER-H | COMPLETE |
| 36 | `api/internal/orders/checkout_service.go` | Orders | SERVER-J | COMPLETE |
| 37 | `api/internal/filedeletion/repository.go` | Stock/Promotions/Packaging | SERVER-H | COMPLETE |
| 38 | `api/internal/catalog/repository.go` | Catalog/Products | SERVER-G | COMPLETE |
| 39 | `api/internal/orders/customer_repository.go` | Orders | SERVER-J | COMPLETE |
| 40 | `api/internal/invoices/handler.go` | Invoices | SERVER-L | COMPLETE |
| 41 | `api/internal/settings/handler.go` | Settings/Delivery | SERVER-N | COMPLETE |
| 42 | `api/internal/sessions/repository.go` | Auth | SERVER-D | COMPLETE |
| 43 | `api/internal/promotions/admin_handler.go` | Stock/Promotions/Packaging | SERVER-H | COMPLETE |
| 44 | `api/internal/orders/checkout_http_dto.go` | Orders | SERVER-J | COMPLETE |
| 45 | `api/internal/orders/catalog_repository.go` | Orders | SERVER-J | COMPLETE |
| 46 | `api/internal/testdb/isolated.go` | Tests | SERVER-P | COMPLETE |
| 47 | `api/internal/orders/checkout_retry.go` | Orders | SERVER-J | COMPLETE |
| 48 | `api/internal/stock/repository.go` | Stock/Promotions/Packaging | SERVER-H | COMPLETE |
| 49 | `api/internal/schedule/repository.go` | Settings/Delivery | SERVER-N | COMPLETE |
| 50 | `api/internal/storage/image.go` | Stock/Promotions/Packaging | SERVER-H | COMPLETE |

## Les 50 tests les plus complexes

SERVER-P explique leur architecture de test; le chapitre métier explique l'invariant. Tous sont
`COMPLETE`.

| # | Path | Feature | Primary Doc | Coverage |
|---|---|---|---|---|
| 1 | `api/internal/claims/repository_integration_test.go` | Claims | SERVER-P + SERVER-M | COMPLETE |
| 2 | `api/internal/claims/service_test.go` | Claims | SERVER-P + SERVER-M | COMPLETE |
| 3 | `api/internal/http/orders_checkout_integration_test.go` | Core/Infra | SERVER-P + SERVER-C | COMPLETE |
| 4 | `api/internal/orders/checkout_service_postgresql_adversarial_test.go` | Orders | SERVER-P + SERVER-J | COMPLETE |
| 5 | `api/internal/products/import_apply_integration_test.go` | Catalog/Products | SERVER-P + SERVER-G | COMPLETE |
| 6 | `api/internal/products/repository_integration_test.go` | Catalog/Products | SERVER-P + SERVER-G | COMPLETE |
| 7 | `api/internal/http/router_test.go` | Core/Infra | SERVER-P + SERVER-C | COMPLETE |
| 8 | `api/internal/claims/admin_http_test.go` | Claims | SERVER-P + SERVER-M | COMPLETE |
| 9 | `api/internal/sessions/service_test.go` | Auth | SERVER-P + SERVER-D | COMPLETE |
| 10 | `api/internal/orders/credit_settlement_integration_test.go` | Invoices | SERVER-P + SERVER-L | COMPLETE |
| 11 | `api/internal/migrations/claim_replacements_materialization_integration_test.go` | Core/Infra | SERVER-P + SERVER-E | COMPLETE |
| 12 | `api/internal/http/admin_claims_integration_test.go` | Core/Infra | SERVER-P + SERVER-C | COMPLETE |
| 13 | `api/internal/orders/order_repository_integration_test.go` | Orders | SERVER-P + SERVER-K | COMPLETE |
| 14 | `api/internal/migrations/taxonomy_reorder_integration_test.go` | Core/Infra | SERVER-P + SERVER-E | COMPLETE |
| 15 | `api/internal/orders/admin_order_packaging_integration_test.go` | Orders | SERVER-P + SERVER-K | COMPLETE |
| 16 | `api/internal/migrations/credit_notes_materialization_integration_test.go` | Core/Infra | SERVER-P + SERVER-E | COMPLETE |
| 17 | `api/internal/catalog/repository_integration_test.go` | Catalog/Products | SERVER-P + SERVER-G | COMPLETE |
| 18 | `api/internal/promotions/handler_test.go` | Stock/Promotions/Packaging | SERVER-P + SERVER-H | COMPLETE |
| 19 | `api/internal/orders/checkout_service_integration_test.go` | Orders | SERVER-P + SERVER-J | COMPLETE |
| 20 | `api/internal/orders/checkout_http_adversarial_test.go` | Orders | SERVER-P + SERVER-J | COMPLETE |
| 21 | `api/internal/http/catalog_integration_test.go` | Core/Infra | SERVER-P + SERVER-C | COMPLETE |
| 22 | `api/internal/products/handler_test.go` | Catalog/Products | SERVER-P + SERVER-G | COMPLETE |
| 23 | `api/internal/orders/admin_order_validation_credit_integration_test.go` | Orders | SERVER-P + SERVER-K | COMPLETE |
| 24 | `api/internal/products/service_test.go` | Catalog/Products | SERVER-P + SERVER-G | COMPLETE |
| 25 | `api/internal/deliverydays/repository_integration_test.go` | Settings/Delivery | SERVER-P + SERVER-N | COMPLETE |
| 26 | `api/internal/invoices/pdf_renderer_test.go` | Invoices | SERVER-P + SERVER-L | COMPLETE |
| 27 | `api/internal/orders/checkout_retry_test.go` | Orders | SERVER-P + SERVER-J | COMPLETE |
| 28 | `api/internal/promotions/http_integration_test.go` | Stock/Promotions/Packaging | SERVER-P + SERVER-H | COMPLETE |
| 29 | `api/internal/products/handler_integration_test.go` | Catalog/Products | SERVER-P + SERVER-G | COMPLETE |
| 30 | `api/internal/orders/checkout_service_test.go` | Orders | SERVER-P + SERVER-J | COMPLETE |
| 31 | `api/internal/invoices/pdf_service_test.go` | Invoices | SERVER-P + SERVER-L | COMPLETE |
| 32 | `api/internal/orders/catalog_repository_integration_test.go` | Orders | SERVER-P + SERVER-J | COMPLETE |
| 33 | `api/internal/claims/credit_owner_serialization_integration_test.go` | Claims | SERVER-P + SERVER-M | COMPLETE |
| 34 | `api/internal/subcategories/repository_integration_test.go` | Catalog/Products | SERVER-P + SERVER-G | COMPLETE |
| 35 | `api/internal/schedule/repository_integration_test.go` | Settings/Delivery | SERVER-P + SERVER-N | COMPLETE |
| 36 | `api/internal/orders/money_test.go` | Orders | SERVER-P + SERVER-I | COMPLETE |
| 37 | `api/internal/catalog/service_test.go` | Catalog/Products | SERVER-P + SERVER-G | COMPLETE |
| 38 | `api/internal/products/import_idempotency_integration_test.go` | Catalog/Products | SERVER-P + SERVER-G | COMPLETE |
| 39 | `api/internal/orders/invoice_validation_integration_test.go` | Invoices | SERVER-P + SERVER-L | COMPLETE |
| 40 | `api/internal/promotions/repository_test.go` | Stock/Promotions/Packaging | SERVER-P + SERVER-H | COMPLETE |
| 41 | `api/internal/orders/checkout_pricing_test.go` | Orders | SERVER-P + SERVER-I | COMPLETE |
| 42 | `api/internal/http/products_router_test.go` | Core/Infra | SERVER-P + SERVER-C | COMPLETE |
| 43 | `api/internal/orders/customer_repository_integration_test.go` | Orders | SERVER-P + SERVER-J | COMPLETE |
| 44 | `api/internal/observability/http_metrics_test.go` | Core/Infra | SERVER-P + SERVER-O | COMPLETE |
| 45 | `api/internal/orders/admin_order_delivered_integration_test.go` | Orders | SERVER-P + SERVER-K | COMPLETE |
| 46 | `api/internal/migrations/claims_foundation_integration_test.go` | Core/Infra | SERVER-P + SERVER-E | COMPLETE |
| 47 | `api/internal/products/promotion_price_integration_test.go` | Catalog/Products | SERVER-P + SERVER-G | COMPLETE |
| 48 | `api/internal/filedeletion/repository_integration_test.go` | Stock/Promotions/Packaging | SERVER-P + SERVER-H | COMPLETE |
| 49 | `api/internal/packaging/ledger_repository_integration_test.go` | Stock/Promotions/Packaging | SERVER-P + SERVER-H | COMPLETE |
| 50 | `api/internal/categories/repository_integration_test.go` | Catalog/Products | SERVER-P + SERVER-G | COMPLETE |

## Revue des workflows critiques

### Bootstrap, HTTP et sécurité

SERVER-B suit `main.go` depuis la configuration jusqu'au shutdown : connexion de migration, pool,
repositories, services, handlers, worker File Deletion, listener public, listener privé et arrêt.
SERVER-C recense exactement 123 patterns de `router.go`; SERVER-O ajoute les 11 patterns pprof.
Le contrôle direct du HEAD retrouve 50 GET, 45 POST, 16 PUT, 9 DELETE et 3 PATCH.

SERVER-D couvre login, Argon2id et fake hash, sessions, cookies production/local, CSRF, logout,
`/auth/me`, tokens password, rate limits, résolution d'IP et permissions. Les contrats Auth,
Catalog, Checkout, Admin Orders, Claims, Invoice et Settings ont été échantillonnés contre les
handlers et le routeur : méthodes, chemins, auth et CSRF correspondent au HEAD.

### Database et autorités

SERVER-E couvre `pgx`, pool, 54 repositories, transactions, locks, concurrence optimiste,
migrations et SQLSTATE. SERVER-P complète par `testdb`, ses noms possédés, migrations temporaires
et cleanup strict. Les documents distinguent systématiquement validation UX frontend, autorité
métier Go et contrainte finale PostgreSQL.

### Users, Companies et catalogue

SERVER-F suit User, Role, CustomerType, Company, Main Account, Employee, permissions et Profile.
SERVER-G suit Product, Publication, Audience, Taxonomy, PACKAGE_V2, historique LEGACY, images,
Catalogue, validation panier et Import/Export. La frontière Import est exacte : Angular lit le
fichier avec `file.text()` et transmet le texte; le backend Go parse et valide le JSON.

### Promotions, Stock, Packaging et Storage

SERVER-H distingue Product PACKAGE_V2 de Company Packaging. Il couvre effective price, seuil et
période Promotion, Stock, expected quantity, Movement et concurrence. La règle transversale reste :
Checkout vérifie la disponibilité; la validation Admin reverrouille, revalide puis décrémente.

Storage couvre root, clés relatives, path safety, images, PDF, logo, outbox et worker. Le ledger
Packaging, ses balances et mouvements Company restent séparés du stock Product.

### Money, Checkout et Admin Orders

SERVER-I conserve l'ordre exact : montants de ligne exacts, somme HT, arrondi HT au CHF 0.05,
TVA par groupe au centime, TTC brut puis arrondi cash final. `big.Int`, overflows, Quantity et
PACKAGE_V2 sont explicités sans calcul flottant.

SERVER-J suit owner, canonicalisation, hash d'idempotence, transaction, locks, pricing, minimum,
delivery, snapshots, numéro, events et retry. SERVER-K suit liste/cursor, détail, mutations,
repricing, validation atomique Stock/Movement/Invoice/Event, transitions, paiement et annulation.

### Invoices et Claims

SERVER-L distingue snapshots Invoice, TVA, totaux, numéro, PDF, storage, autorisation, Credit Notes
et settlement. SERVER-M fixe `OPEN` comme statut initial de Claim. `PENDING` appartient au
Replacement, avant `PREPARED` puis `DELIVERED`; accept/refuse, outcome, Credit Note, stock et
livraison sont suivis séparément.

L'audit transversal des snapshots retrouve leurs autorités : OrderItem pour la vente, Invoice pour
le document financier, Claim/Replacement pour le litige, Seller snapshot pour l'émetteur,
Customer snapshot pour l'acheteur et Product snapshot pour les données historiques. Aucun chapitre
ne demande de recalculer l'historique depuis le Product courant.

### Delivery, Settings et communication

SERVER-N confirme les dates civiles, heures `HH:MM`, timestamps, timezone, jours, exceptions et
cutoff inclusif `now >= cutoff`. Le Shop Schedule est global. Le Main Account Company est soumis
aux horaires; un Employee autorisé en est actuellement exempté. Les exceptions datées sont
prioritaires. Seller Settings est global, versionné; le logo et le Seller snapshot Invoice sont
séparés de la Company cliente.

SERVER-O couvre SMTP, Mailer, Contact, emails invitation/reset, limites, logs, health, readiness,
métriques, 11 routes pprof privées, Caddy/TLS/same-origin, backups, restore-test, monitoring,
`migration-check`, backfill, seeds et performance.

## Contradictions et corrections

Les recherches ciblées n'ont trouvé aucune contradiction métier active :

- le total final est bien 54 repositories, jamais 53 dans B→P;
- Claim commence à `OPEN`; les mentions `PENDING` concernent Replacement;
- le Shop Schedule est global, jamais propre à chaque Company;
- le Main Account est soumis aux horaires et l'Employee autorisé est exempté au HEAD;
- le cutoff est inclusif;
- le frontend ne parse pas le JSON Product Import;
- Checkout vérifie le stock et Admin Validation le reverrouille, revalide et décrémente.

La correction documentaire effectuée pendant l'audit retire des SHA historiques devenus inutiles
des introductions de chapitres. Le README devient l'unique point de baseline de l'audit final.
Aucune règle métier B→P n'a dû être corrigée.

## Routes, tables et enums

Les 123 patterns de `router.go` et les 11 patterns pprof ont été recomptés. L'échantillon contractuel
couvre Auth, Catalog, Checkout, Admin Orders, Claims, Invoice et Settings. Aucune route documentée
comme active dans ces inventaires n'est absente du HEAD.

Les tables citées par les workflows critiques ont été recoupées avec les 77 migrations actives :
Users/Companies, catalog/publications, stock/movements, Orders/Items/Events, Invoices/VAT/PDF,
Claims/Outcomes/Credit Notes/Replacements, settings/calendriers, sessions/tokens et outbox. Aucune
table fantôme n'a été trouvée.

Les enums importants concordent : rôles, CustomerType, unités, OrderStatus, PaymentStatus,
OrderEventType, ClaimStatus, outcomes et ReplacementStatus. Les valeurs historiques restent
expliquées comme snapshots ou migrations, pas comme choix futurs du catalogue.

## PARTIAL, MISSING et limites

`PARTIAL = 0` et `MISSING = 0` après le cycle d'audit. Ce résultat dépend du périmètre : la matrice
ne couvre pas les copies SQL historiques non actives, les secrets locaux, les artefacts runtime ni
le frontend. `SUFFICIENT` signifie couverture de groupe adaptée à un fichier mécanique; il ne vaut
pas revue ligne par ligne.

La documentation ne remplace ni les tests, ni une revue de sécurité, ni un runbook de production.
Les nombres exacts devront être recalculés après ajout de fichiers, routes, migrations ou
repositories.

## Maintenir la documentation

Lors d'une évolution backend :

1. mettre à jour le chapitre métier qui porte l'autorité;
2. mettre à jour SERVER-C si une route change;
3. mettre à jour SERVER-E pour repository, transaction ou migration;
4. mettre à jour SERVER-O pour configuration ou exploitation;
5. mettre à jour SERVER-P si la stratégie de test change;
6. régénérer ou réauditer la matrice Q;
7. recompter Go, tests, packages, repositories, migrations et routes;
8. vérifier liens locaux, UTF-8, fences Markdown, whitespace, chemins machine et secrets.
