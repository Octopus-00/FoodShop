# SERVER-P — Tests Go, HTTP et PostgreSQL

## Objectif

Les tests du backend FoodShop ne forment pas une seule catégorie. Certains vérifient une
fonction pure en mémoire, d'autres font traverser une requête au routeur, et d'autres encore
créent une vraie base PostgreSQL pour éprouver le SQL, les transactions et les verrous. Ce
chapitre apprend à reconnaître ces niveaux, à comprendre ce qu'ils prouvent et à choisir le
bon niveau pour une nouvelle règle.

Les nombres et exemples ci-dessous ont été relevés au commit
`b30235d65e62354e8e0e170c4b73c6cfdd3ddeb1`.

## Inventaire du HEAD

| Élément | Nombre |
|---|---:|
| Fichiers Go | 564 |
| Fichiers Go de production | 246 |
| Fichiers `*_test.go` | 318 |
| Fonctions `Test...` | 1 149 |
| Fonctions `Benchmark...` | 1 |
| Fonctions `Example...` | 0 |
| Packages Go contenant des tests | 39 |
| Packages Go sans test | 2 |

Les deux packages sans fichier de test sont
[`api/cmd/migration-check`](../../api/cmd/migration-check) et
[`api/internal/auth/passwordpolicy`](../../api/internal/auth/passwordpolicy). Le package
`passwordpolicy` est néanmoins exercé indirectement par les tests des flux qui l'utilisent ;
cela ne remplace pas automatiquement un test direct de ce package.

Le dépôt contient aussi 97 fichiers nommés `*_integration_test.go`. Ce suffixe est un indice,
pas une frontière technique imposée par Go : certains tests PostgreSQL vivent dans un fichier
sans ce suffixe, et certains tests d'intégration assemblent plusieurs couches sans base réelle.

## La carte générale

```text
                   Tests Backend
                        │
        ┌───────────────┼────────────────┐
        ↓               ↓                ↓
     Unitaires         HTTP          PostgreSQL
        │               │                │
    helpers          httptest        testdb
    services         router          migrations
    money             auth           repositories
    quantity          JSON           transactions
        │               │                │
        └───────────────┴────────────────┘
                        ↓
                 Workflows métier
```

La classification utile dans FoodShop est la suivante :

| Famille | Ce qu'elle prouve | Ce qu'elle ne prouve pas seule |
|---|---|---|
| Unitaire | Calcul, validation ou orchestration isolée avec dépendances remplacées | SQL, contraintes et verrous PostgreSQL |
| HTTP | Transport, route, middleware, auth, CSRF, JSON et contrat de réponse | Persistance réelle si le repository est faux |
| PostgreSQL | SQL réel, contraintes, transactions, ordre, erreurs et verrous | Routage HTTP, sauf si le test assemble aussi le routeur |
| Intégration métier | Cohérence d'un workflow traversant plusieurs composants | Toutes les variantes périphériques si elles ne sont pas exercées |
| Migration | Schéma produit, preflight, rollback et compatibilité d'upgrade | Comportement complet de l'application |
| Infrastructure / opérations | Storage, worker, mailer, métriques, health et configuration | Invariants métier sans scénario dédié |

Une suite peut appartenir à plusieurs lignes. Par exemple
[`admin_claims_integration_test.go`](../../api/internal/http/admin_claims_integration_test.go)
est à la fois HTTP, PostgreSQL et intégration métier.

## Lancer les tests

Le module Go commence dans [`api/go.mod`](../../api/go.mod). Les commandes suivantes se
lancent donc depuis `api/` :

```bash
cd api
go test ./...
```

`./...` demande à Go de découvrir récursivement tous les packages du module, de compiler leur
code et leurs tests, puis d'exécuter leurs fonctions `Test`, leurs initialisations et leurs
sous-tests. Il n'exécute pas les benchmarks par défaut. Sans opt-in PostgreSQL, les suites DB
se déclarent ignorées avec `t.Skip` ; un `go test ./...` vert ne signifie donc pas que les tests
PostgreSQL ont tourné.

Go mémorise le résultat d'un package quand ses entrées n'ont pas changé. Un résultat peut alors
apparaître comme `(cached)`. Pour forcer une nouvelle exécution :

```bash
go test -count=1 ./...
```

Le dépôt ne codifie actuellement `-count=1` dans aucun script ou commande documentaire : c'est
un outil ponctuel de diagnostic, pas une gate FoodShop enregistrée.

Pour limiter le travail à un package :

```bash
go test ./internal/orders
```

Pour sélectionner un test par expression régulière :

```bash
go test ./internal/orders -run '^TestCheckoutCoordinatorStopsAfterThreeNumberCollisions$'
```

`-v` affiche les noms des tests et sous-tests ainsi que leurs logs :

```bash
go test -v ./internal/orders -run '^TestCalculateCompanyDeliveryDate'
```

Le détecteur de courses est documenté dans le dépôt, notamment sous la forme
`go test -race ./...` et pour des packages Checkout/HTTP. Il instrumente les accès mémoire
concurrents ; il ralentit sensiblement l'exécution et ne remplace pas les tests de concurrence
PostgreSQL.

Les suites DB s'activent explicitement :

```bash
FOODSHOP_RUN_DB_TESTS=1 go test ./...
```

Cette commande requiert une instance PostgreSQL de test joignable avec la configuration locale.
Sans `FOODSHOP_RUN_DB_TESTS=1`, [`testdb.Create`](../../api/internal/testdb/isolated.go) appelle
`t.Skip`. L'absence d'opt-in ne fait donc pas échouer la suite.

## Anatomie d'un test Go

Un test commence par une fonction exportée selon la convention Go :

```go
func TestParseQuantity(t *testing.T) {
    // préparation, appel, vérifications
}
```

`testing.T` porte l'état du test : échec, logs, sous-tests, helpers et nettoyages. `Fatal` ou
`Fatalf` marque l'échec et arrête le scénario courant, ce qui convient lorsqu'une précondition
manque. `Error` ou `Errorf` marque l'échec mais continue, ce qui permet de rapporter plusieurs
écarts indépendants.

### Sous-tests et tables de cas

195 fichiers utilisent `t.Run`. Un test piloté par table décrit chaque scénario par un nom, une
entrée et une sortie attendue, puis parcourt la table. On en trouve un exemple simple dans
[`quantity_test.go`](../../api/internal/stock/quantity_test.go) et de nombreux exemples métier
dans [`money_test.go`](../../api/internal/orders/money_test.go).

```go
tests := []struct {
    name  string
    input string
    want  Quantity
}{
    {name: "one", input: "1", want: 1},
    {name: "ten", input: "10", want: 10},
}
for _, test := range tests {
    t.Run(test.name, func(t *testing.T) {
        // Act, puis Assert
    })
}
```

Le bloc est un exemple pédagogique condensé, pas une copie littérale. La méthode mentale reste :

1. **Arrange** : construire les entrées et les dépendances ;
2. **Act** : appeler une seule action observable ;
3. **Assert** : comparer résultat, erreur et effets.

FoodShop n'impose pas ces mots en commentaires dans chaque test.

### Helpers et nettoyage

102 fichiers appellent `t.Helper()`. Une fonction marquée helper déplace le lieu d'erreur vers
l'appelant utile, plutôt que vers la ligne interne de l'outil d'assertion ou de fixture.

49 fichiers emploient `t.Cleanup()`. Le nettoyage est enregistré dès que la ressource existe et
s'exécute même après un `Fatal`. C'est essentiel pour fermer une connexion, supprimer une base
temporaire ou restaurer un état.

Le dépôt utilise surtout la bibliothèque standard. Les comparaisons sont écrites directement ou
avec `reflect.DeepEqual` dans 46 fichiers. Il n'importe ni `google/go-cmp` ni `testify` dans le
code de test. Les éventuelles traces de `testify` dans `go.sum` sont transitives et ne constituent
pas une convention de la suite.

### Erreurs

130 fichiers de test utilisent `errors.Is`. Ce mécanisme vérifie une catégorie stable, y compris
quand l'erreur est enveloppée :

```go
if !errors.Is(err, ErrProductNotFound) {
    t.Fatalf("expected product not found, got %v", err)
}
```

Comparer le texte entier serait fragile et confondrait contrat métier et formulation interne.
Les tests HTTP, eux, peuvent vérifier exactement le `code` JSON public et parfois le message
quand tous deux font partie du contrat externe.

## Tests unitaires et dépendances remplacées

Un test unitaire FoodShop n'ouvre pas de vraie base. Les interfaces de service permettent de
fournir une structure fake manuelle qui enregistre ses appels et renvoie des valeurs programmées.
Le dépôt utilise aussi des fonctions injectées pour le temps, les numéros, les tokens ou une
étape de workflow. Il n'emploie pas de bibliothèque de mocks.

```text
production                         test
Service → interface Repository     Service → fakeRepository
                    même contrat
```

Dans [`claims/service_test.go`](../../api/internal/claims/service_test.go), les doubles gardent
l'état des appels transactionnels. Pour lire un scénario complexe :

1. repérer les retours préparés dans le fake ;
2. relever la commande passée au service ;
3. suivre l'ordre attendu des opérations ;
4. vérifier le résultat ou `errors.Is` ;
5. vérifier commit, rollback et absence d'appel après l'erreur.

Le pattern d'erreur est volontaire : une dépendance renvoie une erreur donnée, puis le test
vérifie si le service doit la propager, la traduire en erreur métier ou déclencher un rollback.

### Money et Quantity

[`orders/money_test.go`](../../api/internal/orders/money_test.go) protège l'arithmétique exacte,
les bornes, les overflows, les arrondis TTC et les montants marginaux. Il évite qu'un changement
apparemment local transforme un centime, un taux de TVA ou une soustraction financière.

[`orders/quantity_test.go`](../../api/internal/orders/quantity_test.go) protège le parsing exact,
l'échelle historique, les quantités PACKAGE_V2 et leurs limites. Les tests de quantité des autres
domaines, comme [`stock/quantity_test.go`](../../api/internal/stock/quantity_test.go), vérifient
ensuite leurs contrats propres.

Ces tests sont rapides et déterministes. Ils prouvent les calculs Go, pas le type PostgreSQL ni
les contraintes de colonne.

## Tester la couche HTTP

Les tests HTTP utilisent majoritairement :

```text
httptest.NewRequest
        ↓
handler ou vrai router
        ↓
httptest.NewRecorder
        ↓
status + headers + body
```

99 fichiers créent des requêtes avec `httptest.NewRequest`, et 102 utilisent un
`ResponseRecorder`. Aucun port réseau n'est requis : le handler reçoit directement la requête
en mémoire.

Un test de handler direct, par exemple
[`claims/admin_http_test.go`](../../api/internal/claims/admin_http_test.go), isole le décodage,
la commande envoyée au service, le mapping DTO et les erreurs. Un test de routeur, par exemple
[`http/router_test.go`](../../api/internal/http/router_test.go), ajoute la sélection méthode/chemin,
les middlewares, l'identité, les permissions, le CSRF et les paramètres de chemin.

### Identité, session et CSRF

Selon le niveau, les tests injectent une identité dans le contexte, fournissent un faux
authenticator ou créent réellement une session dans la base temporaire. Les tests de routeur
vérifient les priorités de refus : absence de session, rôle insuffisant, mutation sans CSRF, puis
appel autorisé.

[`sessions/csrf_test.go`](../../api/internal/sessions/csrf_test.go) vérifie directement les tokens.
Les tests routeur couvrent cookie absent, header absent, valeurs multiples ou discordantes et
paire valide. Cette combinaison protège à la fois la primitive et son câblage HTTP.

### JSON strict et erreurs publiques

Les handlers ont des tables de cas pour le mauvais `Content-Type`, les champs inconnus, les clés
dupliquées, un second objet ou des octets après le document, les corps trop grands et les valeurs
invalides. Des exemples sont visibles dans
[`products/import_validate_handler_test.go`](../../api/internal/products/import_validate_handler_test.go),
[`orders/checkout_http_handler_test.go`](../../api/internal/orders/checkout_http_handler_test.go)
et [`contact/handler_test.go`](../../api/internal/contact/handler_test.go).

Une assertion HTTP complète peut porter sur :

- le statut ;
- `Content-Type` et les cookies ou headers utiles ;
- la forme JSON exacte ;
- `error.code` et le message public ;
- l'absence de détails techniques ou de secrets.

Les tests d'inventaire et de méthode dans `internal/http` protègent la présence des routes, leurs
méthodes et leurs middlewares. Ils évitent qu'une route sensible soit montée sans authentification
ou sans CSRF.

### Carte sécurité HTTP

| Sujet | Exemples de preuves |
|---|---|
| Login | payload strict, identifiant canonique, fake hash, cookie de session |
| Logout et `/auth/me` | révocation, identité et contrat de réponse |
| Permissions | guards middleware et matrices de rôles |
| CSRF | token, cookie/header, mutations routeur |
| Password tokens | hash, expiration, usage unique et concurrence PostgreSQL |
| Rate limit | quotas, fenêtres et horloge contrôlée |
| Client IP | `RemoteAddr`, proxy de confiance et headers non fiables |
| Limites de corps | JSON et multipart trop grands |

[`auth/login_ratelimit_test.go`](../../api/internal/auth/login_ratelimit_test.go) contrôle IP et
identifiant indépendamment. Les tests `clientip` distinguent l'adresse distante, un proxy déclaré
de confiance et un header transmis par une source non fiable. Les fenêtres temporelles utilisent
des instants ou des horloges injectés plutôt qu'une longue attente réelle.

Cette couverture constitue une non-régression ciblée ; elle ne doit pas être présentée comme un
audit de sécurité complet.

## Les tests PostgreSQL isolés

Un fake ne peut pas prouver la validité d'une requête SQL, le code d'une contrainte, le blocage
d'un verrou ou l'atomicité d'un commit. Les tests PostgreSQL parlent donc à une vraie instance et
créent une base par test au moyen de
[`internal/testdb/isolated.go`](../../api/internal/testdb/isolated.go).

51 fichiers s'appuient actuellement sur ce mécanisme et l'opt-in DB.

```text
connexion à la base admin postgres
              ↓
nom foodshop_test_<purpose>_<16 hex>
              ↓
vérification d'absence
              ↓
CREATE DATABASE ... TEMPLATE template0 ENCODING 'UTF8'
              ↓
vérification current_database()
              ↓
Runner des migrations demandé
              ↓
pool du test → fixtures → assertions
              ↓
fermeture du pool
              ↓
contrôle du nom possédé → DROP DATABASE exact
```

Le suffixe vient de huit octets de `crypto/rand`, encodés en 16 caractères hexadécimaux. Le
`purpose` doit être en minuscules et respecter une longueur bornée. `template0` fournit une base
propre indépendante des objets éventuellement ajoutés à `template1`, et l'encodage UTF-8 est
fixé explicitement.

`Create` exécute le vrai Runner lorsque le répertoire de migrations est fourni. Chaque fixture
voit donc le schéma correspondant au scénario : schéma courant avec `../../migrations`, ou état
historique construit dans les tests de migration.

### Protections du nettoyage

Le cleanup ne construit jamais une cible large. Avant le `DROP DATABASE`, `CheckTarget` exige :

- le nom exact mémorisé comme créé par cette exécution ;
- la correspondance avec `^foodshop_test_[a-z][a-z0-9]{0,15}_[0-9a-f]{16}$` ;
- l'identité exacte entre cible et propriété ;
- une cible différente de `foodshop`.

Le nom est encore validé et cité comme identifiant SQL avant un `DROP DATABASE` exact, sans
wildcard, `--force` ou `--if-exists`. `RejectUnowned` applique la même logique en l'absence de nom
possédé : une ancienne fixture qui viserait arbitrairement une base est refusée en mode fermé.
[`isolated_test.go`](../../api/internal/testdb/isolated_test.go) fige ces refus, notamment pour
`foodshop`, un faux nom conforme et une propriété discordante.

`Shared` mutualise une fixture au sein du même `testing.TB`, tout en laissant des tests ou
sous-tests distincts obtenir des bases distinctes. Son cleanup ferme la ressource et retire la
fixture du registre local.

### Fixtures et repository réel

Les tests construisent leurs données par plusieurs moyens réels :

- `INSERT` SQL direct pour une précondition précise ;
- helper Go local comme `insert...` ou `create...` ;
- repository de production quand l'objet parent fait partie du workflow ;
- migration partielle pour tester une montée de version.

Un test repository simple suit ce chemin :

```text
testdb.Create
  → INSERT des parents obligatoires
  → appel du repository
  → SELECT de contrôle ou résultat scanné
  → assertions sur les valeurs exactes
```

[`promotions/repository_integration_test.go`](../../api/internal/promotions/repository_integration_test.go)
illustre lecture et écriture réelles. Une fixture doit rester minimale : elle explique mieux
l'invariant et réduit les causes d'échec étrangères au scénario.

## Transactions, rollback et concurrence

Un test transactionnel ne se contente pas d'attendre une erreur. Il relit l'état après celle-ci :

```text
état initial
  → workflow
  → erreur injectée ou contrainte violée
  → rollback
  → SELECT après erreur
  → aucune écriture partielle
```

[`orders/invoice_failure_integration_test.go`](../../api/internal/orders/invoice_failure_integration_test.go)
vérifie que Order, Stock, Stock Movement, Invoice et Event restent cohérents si la génération de
facture échoue. Les tests Claims font de même pour décision, outcome, Credit Note ou Replacement.

### Verrous et courses contrôlées

42 fichiers de test créent des channels. Dans les tests concurrents, ils servent de barrières :

```text
goroutine A ouvre la transaction et prend le verrou
goroutine A signale « verrou acquis »
goroutine B démarre l'opération concurrente
le test vérifie que B attend ou reçoit le conflit attendu
goroutine A commit/rollback
les deux résultats et l'état final sont vérifiés
```

Les scénarios utilisent aussi des contexts avec timeout, des timers et des sélections sur channel
pour échouer plutôt que rester bloqués indéfiniment. 31 fichiers contiennent ce type de garde
temporelle.

Exemples importants :

- [`stock/adjustment_integration_test.go`](../../api/internal/stock/adjustment_integration_test.go)
  protège l'ajustement atomique et la quantité attendue ;
- [`claims/repository_integration_test.go`](../../api/internal/claims/repository_integration_test.go)
  sérialise les quantités d'avoir et la livraison d'un remplacement ;
- [`claims/credit_owner_serialization_integration_test.go`](../../api/internal/claims/credit_owner_serialization_integration_test.go)
  coordonne création et consommation d'avoir sur le propriétaire économique ;
- [`orders/checkout_service_postgresql_adversarial_test.go`](../../api/internal/orders/checkout_service_postgresql_adversarial_test.go)
  protège les verrous métier et l'idempotence concurrente ;
- [`products/import_apply_integration_test.go`](../../api/internal/products/import_apply_integration_test.go)
  couvre l'idempotence, la sérialisation et le rollback d'Import V2.

La concurrence optimiste suit un autre contrat : deux acteurs lisent une version, le premier
écrit, puis le second présente la version périmée et reçoit un conflit. Les tests de configuration,
produits, sociétés et utilisateurs vérifient ce schéma avec `expected_updated_at`.

Les contraintes uniques doivent aussi être exercées sur PostgreSQL. Deux goroutines peuvent
passer une validation applicative avant que l'une insère ; seule la contrainte et le mapping de
l'erreur SQL garantissent alors un résultat unique.

### Non-régression SQL injection

Les fichiers suivants injectent des caractères SQL et des jokers de recherche comme données :

- [`catalog/cart_validation_sql_injection_test.go`](../../api/internal/catalog/cart_validation_sql_injection_test.go) ;
- [`companies/repository_sql_injection_test.go`](../../api/internal/companies/repository_sql_injection_test.go) ;
- [`deliverydays/repository_sql_injection_test.go`](../../api/internal/deliverydays/repository_sql_injection_test.go) ;
- [`orders/admin_orders_filters_sql_test.go`](../../api/internal/orders/admin_orders_filters_sql_test.go) ;
- [`promotions/admin_sql_injection_test.go`](../../api/internal/promotions/admin_sql_injection_test.go) ;
- [`stock/repository_sql_injection_test.go`](../../api/internal/stock/repository_sql_injection_test.go) ;
- [`users/admin_sql_injection_test.go`](../../api/internal/users/admin_sql_injection_test.go).

Ils protègent le paramétrage SQL et l'échappement littéral de `LIKE`. Ils ne prouvent pas à eux
seuls que toute requête future du dépôt est sûre.

## Tester les migrations

Les 11 fichiers de [`internal/migrations`](../../api/internal/migrations) sont des tests
d'intégration PostgreSQL. Ils couvrent des migrations précises : Claims, Credit Notes,
settlement, Replacement, Quantity V2, seuils de promotion, ordre de taxonomie, idempotence
d'import et `orders.customer_type`.

Ils vérifient selon le cas :

- une installation depuis le schéma attendu ;
- les colonnes, types, contraintes, index et valeurs générées ;
- l'enregistrement unique dans `schema_migrations` ;
- une montée depuis une version historique ;
- un preflight refusant des données incompatibles ;
- l'absence de DDL partiel après échec.

Le HEAD ne contient pas une suite séparée prétendant couvrir exhaustivement discovery, checksum
ou chaque migration du Runner. La migration historique `011_1` est gérée par le Runner de
production, mais n'a pas un fichier de test dédié dans `internal/migrations` au HEAD étudié.

Un test de preflight prend un schéma antérieur, insère une donnée incompatible, lance la migration
attendue en échec, puis inspecte types, colonnes, contraintes, index et registre. C'est cette
inspection après l'erreur qui prouve le rollback du DDL transactionnel.

## Cartographie des workflows métier

### Checkout et idempotence

```text
requête
  → validation du propriétaire
  → clé d'idempotence
  → produits et publications
  → promotions et minimums
  → stock
  → pricing exact
  → calendrier de livraison
  → snapshots
  → numéro de commande
  → commit ou rollback
```

Les tests unitaires de Checkout emploient des fakes pour les validations, l'ordre des appels,
le pricing, les erreurs et les retries. Les tests PostgreSQL vérifient le SQL, les verrous, les
contraintes, les snapshots et l'atomicité.

L'idempotence couvre même clé/même requête, même clé/requête différente, appels concurrents,
course sur contrainte unique et réconciliation dans une nouvelle transaction. Les collisions de
numéro sont testées dans
[`invoice_collision_integration_test.go`](../../api/internal/orders/invoice_collision_integration_test.go)
et le plafond de trois collisions dans `checkout_retry_test.go`.

### Administration des commandes

La famille Orders couvre liste et curseur, détail, ajout/modification/suppression de lignes,
repricing, stock, préparation, livraison, paiement, annulation et événements. La validation
assemble les invariants les plus sensibles : statut Order, décrément de Stock, Movement, Invoice
et Event doivent avancer ensemble ou tous rester inchangés.

### Stock et promotions

Stock couvre parsing, filtre, ajustement, quantité attendue, mouvement, historique et concurrence.
Promotions couvre dates, instants équivalents entre timezones, seuil de quantité inclusif, prix
effectif, conflits et écritures concurrentes. Les cas temporels donnent des instants explicites ;
ils n'attendent pas l'horloge murale.

### Products et Import V2

Products couvre CRUD, publication par audience, PACKAGE_V2, taxonomie, image, suppression,
export et import. Import V2 sépare :

```text
validate/dry-run : parser + snapshot + plan, aucune mutation
apply            : lock + revalidation + create/update + execution idempotente
```

Les tests vérifient la forme stricte, la limite de 10 000 produits, les identités structurées,
le plan mixte, la clé d'idempotence, l'advisory lock, les appels concurrents et le rollback de
toutes les créations, mises à jour et traces d'exécution.

### Users, Companies et Delivery

Users protège email canonique, numéros uniques, création, activation, détail, permissions et
concurrence. Companies ajoute compte principal, associations Employee, activation et transactions.

Delivery sépare jours hebdomadaires, exceptions datées, cutoff, timezone et date civile. Les
tests des calculateurs figent la frontière exacte du cutoff, la priorité des exceptions et les
changements d'heure sans dépendre de la date réelle du poste.

### Claims et Replacement

```text
Create Claim
  → quantité et snapshot historique
  → cumul concurrent sans overclaim
  → Accept ou Refuse
      ├─ Credit Note : marginal exact + owner lock
      └─ Replacement : materialize → prepare → stock → deliver
```

[`claims/repository_integration_test.go`](../../api/internal/claims/repository_integration_test.go)
contient le test de course des quantités : plusieurs transactions tentent de réclamer une même
ligne et l'état final ne dépasse pas la quantité commandée. Les scénarios Replacement vérifient
le produit de remplacement, la réservation/décrémentation du stock lors de la préparation, les
dates, les statuts et la livraison sans second mouvement de stock.

### Invoices, PDF et Credit Notes

Invoices couvre création, snapshots, groupes TVA, allocation d'arrondi cash, totaux, règlement
par avoir, readers Admin/Client et contrats HTTP. Les tests PDF vérifient des octets déterministes,
Unicode, pagination, logos PNG/JPEG, variantes de totals, versions historiques et autorisation de
téléchargement.

[`pdf_service_test.go`](../../api/internal/invoices/pdf_service_test.go) ajoute persistance,
concurrence, réutilisation d'un artefact et compensation si le repository échoue. Le dépôt
n'utilise pas de répertoire de golden files : les assertions portent sur la sortie construite,
ses propriétés et sa stabilité, sans snapshot binaire versionné.

## Storage, workers et communication

[`storage/image_test.go`](../../api/internal/storage/image_test.go) et
[`storage/document_test.go`](../../api/internal/storage/document_test.go) utilisent `t.TempDir`
pour vérifier écriture, ouverture, suppression, namespace, contenu image et refus de traversal.
19 fichiers emploient ainsi un répertoire temporaire automatiquement supprimé.

Le worker File Deletion est testé pour la réservation des tâches, `SKIP LOCKED`, le succès, le
fichier déjà absent, le retry après erreur et l'arrêt. Les tests d'intégration relient outbox DB,
worker et storage temporaire.

Le mailer n'utilise pas `httptest.NewServer` : aucun des 318 fichiers de test n'appelle cette
fonction. Le faux SMTP ouvre ponctuellement `127.0.0.1:0`, dialogue avec le client et enregistre
le message sans contacter un fournisseur externe. Contact vérifie transport strict, rate limit,
contenu du message et erreurs neutres.

Les tests d'observabilité couvrent middleware HTTP, métriques, limites de cardinalité et health.
L'unique benchmark du dépôt est
`BenchmarkHTTPMetricsMiddleware` dans
[`observability/http_metrics_test.go`](../../api/internal/observability/http_metrics_test.go).

## Déterminisme et état global

Un bon test remplace les sources instables :

| Source | Technique observée |
|---|---|
| Temps | instant explicite, fonction `now` ou clock injectée |
| Numéro de commande/facture | générateur injecté et séquence de collisions préparée |
| Token/aléa | générateur injecté ou propriétés vérifiées sans imposer une valeur secrète |
| IDs | fixtures insérées puis IDs retournés, ou valeurs locales contrôlées |
| Fichiers | `t.TempDir()` |
| Variables d'environnement | `t.Setenv()` |

Cinq fichiers utilisent `t.Setenv`, qui restaure automatiquement la variable après le test.
Aucun test n'appelle `t.Parallel()` au HEAD étudié. Ce choix évite notamment de partager sans
contrôle des variables globales, des ports ou une fixture DB ; il ne dispense pas d'écrire des
tests concurrents explicites à l'intérieur d'un scénario.

53 fichiers contiennent un `Skip` ou `Skipf`. Les raisons réelles sont principalement l'absence
de l'opt-in PostgreSQL. Le test SMTP peut ignorer un scénario si le transport local nécessaire
n'est pas disponible, et un scénario Packaging Admin dépend d'au moins deux types actifs. Le
dépôt n'utilise ni build tag dédié ni catégorie formelle « tests lents ».

## Lire un test complexe

Avant de suivre chaque ligne, répondre à ces questions :

1. **Quel invariant est nommé ?** Le nom du test doit annoncer le risque.
2. **Quel niveau est actif ?** Fonction pure, handler, routeur ou vraie DB ?
3. **Quelles dépendances sont fausses ?** Repérer interfaces, fonctions et horloge injectées.
4. **Quelle fixture est indispensable ?** Identifier parents SQL et état initial.
5. **Où se trouve la synchronisation ?** Channels, transactions, verrous et timeout.
6. **Quel effet final est relu ?** Résultat Go, réponse HTTP ou état PostgreSQL.
7. **Quelle absence est prouvée ?** Aucun appel, aucune ligne partielle, aucun fichier orphelin.

Cette lecture évite de confondre le mécanisme de fixture avec la règle que le test protège.

## Ajouter un nouveau test correctement

1. Formuler l'invariant et le risque de régression.
2. Choisir le niveau le plus bas capable de le prouver.
3. Employer une table si plusieurs cas partagent la même action.
4. Réutiliser une interface fake pour un service ; ne pas simuler PostgreSQL quand la preuve
   porte sur SQL, contrainte, transaction ou verrou.
5. Pour HTTP, décider si le handler direct suffit ou si route/middleware/auth/CSRF font partie du
   contrat.
6. Pour PostgreSQL, utiliser `testdb.Create` ou `testdb.Shared`, jamais la base `foodshop`.
7. Enregistrer les cleanups dès la création des ressources.
8. Contrôler temps, aléa et IDs ; ne pas utiliser de longue attente arbitraire.
9. En cas d'échec transactionnel, relire l'état après l'erreur.
10. Pour une course, coordonner l'ordre avec channels et ajouter un timeout.
11. Comparer les erreurs métier avec `errors.Is` et les réponses publiques avec leur contrat.
12. Lancer d'abord le package ciblé, puis la suite adaptée au changement.

## Commandes de validation utiles

Depuis `api/` :

```bash
# Package ciblé
go test ./internal/claims

# Test ou famille ciblée, avec les sous-tests visibles
go test -v ./internal/orders -run '^TestCheckout'

# Toute la suite sans forcer PostgreSQL
go test ./...

# Même suite en ignorant le cache
go test -count=1 ./...

# Détecteur de courses
go test -race ./...

# Suite incluant les tests PostgreSQL isolés
FOODSHOP_RUN_DB_TESTS=1 go test ./...
```

Pour une modification locale, la progression utile est ciblé → package → `./...` → race ou DB
quand le risque le justifie. La commande PostgreSQL crée et détruit de nombreuses bases isolées ;
elle doit viser une instance de test correctement configurée. Un résultat doit toujours préciser
si l'opt-in DB était actif, afin de ne pas présenter des tests ignorés comme exécutés.

## À retenir

- Les tests unitaires protègent rapidement les calculs et décisions Go.
- Les tests HTTP protègent le transport et le câblage de sécurité.
- Les tests PostgreSQL sont indispensables pour SQL, contraintes, transactions et verrous.
- `testdb` crée une base possédée, migrée et nommée strictement, puis ne supprime que cette cible.
- Les tests concurrents rendent l'ordre reproductible avec transactions, channels et timeouts.
- Une erreur transactionnelle doit être suivie d'une lecture prouvant l'absence d'état partiel.
- Le niveau de test se choisit d'après la preuve recherchée, pas d'après le nom du fichier.
