# SERVER-E — PostgreSQL, repositories, transactions, verrous et migrations

## Objectif

Ce chapitre explique comment FoodShop conserve ses données métier et protège leur cohérence. Il
part du code Go réellement présent au commit `33a845bc821da41fdac774da97b1072aede9125e`.
Les détails propres au checkout, aux réclamations ou aux factures resteront dans leurs chapitres
métier ; ici, nous étudions les mécanismes communs.

```text
Go
 ↓
pgx / pgxpool
 ↓
Repository
 ↓
SQL paramétré
 ↓
PostgreSQL
 ↓
Row(s) puis Scan
 ↓
Modèle Go
```

Pour une mutation composée :

```text
BEGIN
  ↓
lectures et validations autoritaires
  ↓
verrous + écritures + contraintes
  ↓
COMMIT si tout réussit
ROLLBACK dès qu'une étape échoue
```

## 1. PostgreSQL est l'autorité de persistance

PostgreSQL conserve les utilisateurs, entreprises, produits, stocks, commandes, factures,
réclamations et paramètres. Le navigateur peut valider un formulaire et le service Go peut
appliquer une règle métier, mais seule la base tranche finalement l'unicité, les relations et les
invariants déclarés dans le schéma.

À cette baseline, FoodShop utilise :

| Élément | Inventaire constaté |
|---|---:|
| Driver | `github.com/jackc/pgx/v5` version `v5.10.0` |
| Pool HTTP | `pgxpool.Pool` |
| Fichiers `*repository.go` | 54 |
| Migrations SQL actives | 77 |
| Numérotation | `001` à `076`, avec `011` et `011_1` |

La dépendance se trouve dans [`api/go.mod`](../../api/go.mod). La création des connexions est
centralisée dans [`api/internal/database/postgres.go`](../../api/internal/database/postgres.go).

## 2. `pgx` : le pont entre Go et PostgreSQL

FoodShop emploie les concepts suivants :

| Concept | Rôle |
|---|---|
| `pgx.Conn` | une connexion directe, adaptée à une opération contrôlée comme les migrations |
| `pgxpool.Pool` | un ensemble de connexions réutilisables par le serveur concurrent |
| `pgx.Tx` | une transaction PostgreSQL |
| `pgx.Row` | le résultat différé d'une requête qui attend au plus une ligne |
| `pgx.Rows` | un curseur sur plusieurs lignes |
| `pgconn.CommandTag` | le résultat d'une commande, notamment son nombre de lignes affectées |

### Connexion directe

`database.Connect` construit le DSN puis retourne une seule `*pgx.Conn`. Le runner de migrations
et les outils qui vérifient les migrations l'utilisent : leur travail est séquentiel et ciblé. Une
connexion directe n'est pas le mécanisme général de traitement des requêtes HTTP.

### Pool de connexions

`database.ConnectPool` parse le même DSN, construit un `pgxpool.Config`, crée le pool et exécute
un `Ping`. Le pool permet aux requêtes concurrentes de partager un ensemble borné de connexions :

```text
requête HTTP A ─┐
requête HTTP B ─┼──> pgxpool ───> PostgreSQL
requête HTTP C ─┘
```

Une requête n'occupe pas nécessairement une connexion pendant toute sa durée. Une transaction,
en revanche, reste liée à la connexion acquise jusqu'à son `Commit` ou son `Rollback`.

### `DB_MAX_CONNS`

La variable est optionnelle. Absente, elle laisse la valeur par défaut calculée par `pgxpool`.
Présente, elle doit être une suite ASCII de chiffres, sans signe ni espace, représentant un entier
strictement positif compatible avec `int32`; la valeur devient `poolConfig.MaxConns`. Une valeur
invalide bloque le démarrage au lieu d'être ignorée. Le code ne justifie aucune valeur universelle :
le dimensionnement dépend de PostgreSQL, de la charge et des mesures d'exploitation.

## 3. Le repository, frontière de persistance

Un repository connaît le SQL, l'ordre des colonnes à scanner et la manière d'interpréter les
résultats PostgreSQL. Un handler HTTP connaît le protocole HTTP. Les confondre rendrait à la fois
le transport et la persistance difficiles à tester.

Inventaire des 54 fichiers `*repository.go` :

| Domaine | Nombre |
|---|---:|
| Orders | 17 |
| Companies | 6 |
| Products | 4 |
| Promotions | 3 |
| Catalog, Packaging, Stock | 2 chacun |
| Categories, Claims, Dashboard, Delivery days, Delivery exceptions | 1 chacun |
| File deletion, Invoices, Password tokens, Profile, Schedule | 1 chacun |
| Sessions, Settings, Shop exceptions, Subcategories, Users | 1, 1, 1, 1, 4 |
| **Total** | **54** |

### Exemple simple : Categories

Dans [`api/internal/categories/repository.go`](../../api/internal/categories/repository.go), la
liste suit ce trajet :

```text
Repository.List(ctx, audience)
  → Query avec audience dans $1
  → pgx.Rows
  → boucle rows.Next()
  → scanCategory(rows)
  → []Category
```

Le SQL ordonne les catégories par `display_order`, puis `id`. `scanCategory` doit recevoir les
destinations exactement dans l'ordre de `categoryColumns`. Ajouter une colonne au `SELECT` sans
aligner le `Scan` produit une erreur ou, si des types sont compatibles, peut associer une valeur au
mauvais champ.

## 4. Les trois opérations SQL courantes

### `QueryRow`

`QueryRow` convient lorsqu'une seule ligne est attendue. La création d'une catégorie fait un
`INSERT ... RETURNING`, puis scanne directement la catégorie créée. L'absence de ligne est révélée
au moment de `Scan`, souvent par `pgx.ErrNoRows`.

### `Query`

`Query` produit plusieurs lignes. Le pattern correct est : ouvrir `Rows`, différer sa fermeture,
boucler avec `Next`, scanner chaque ligne, puis consulter `rows.Err()`. Les listes Categories,
Products, Stock ou Claims suivent ce principe.

### `Exec`

`Exec` sert lorsqu'aucun rowset n'est nécessaire. Il renvoie un `CommandTag`. Par exemple, les
transitions de commande contrôlent `RowsAffected()` pour exiger qu'exactement une ligne ait changé.

`RowsAffected() == 0` n'a pas une signification universelle. Selon le `WHERE`, cela peut vouloir
dire « absent », « version devenue obsolète », « état préalable incorrect » ou « aucune ligne ne
correspond à la condition ». Le repository doit connaître le contrat de sa propre requête.

### `RETURNING`

PostgreSQL peut rendre immédiatement les valeurs produites par un `INSERT` ou un `UPDATE` : `id`,
`updated_at`, montant restant, ou ligne complète. FoodShop évite ainsi une seconde lecture et reçoit
la valeur réellement choisie par la base, par exemple un identifiant généré ou `NOW()`.

## 5. SQL paramétré et SQL dynamique

Les valeurs externes passent par `$1`, `$2`, etc. :

```sql
SELECT id, name
FROM categories
WHERE customer_type = $1
ORDER BY display_order, id
```

Le driver transmet séparément le texte SQL et les valeurs. Une valeur ne devient donc pas un
fragment exécutable du SQL.

FoodShop construit aussi quelques requêtes dynamiques, notamment les filtres et le sens du curseur
Admin Orders dans [`api/internal/orders/admin_orders.go`](../../api/internal/orders/admin_orders.go).
La règle visible dans le code est la suivante :

```text
valeur utilisateur              → paramètre $n
fragment de structure SQL       → constante ou choix fermé contrôlé par Go
```

Le nombre de filtres peut déterminer le numéro d'un paramètre. Le sens `<` ou `>` et l'ordre
`ASC`/`DESC` proviennent d'une branche interne fermée, jamais d'une chaîne injectée telle quelle
depuis la requête HTTP.

## 6. `NULL`, nombres exacts et temps

Le code utilise surtout des pointeurs pour les colonnes optionnelles : `*string`, `*int64`,
`*time.Time` ou `*bool`. Le catalogue scanne par exemple la sous-catégorie optionnelle dans
`*int64` et `*string`. Les modèles Claims utilisent des identifiants de propriétaire optionnels.
Certains appels utilisent aussi les types `pgtype` lorsque leur contrat de scan le demande. Le
dépôt ne repose pas principalement sur `database/sql.Null*`.

Les migrations emploient `NUMERIC` pour les quantités et montants exacts. Le code les lit souvent
avec `::text`, puis les confie aux primitives métier ; cela évite un passage par `float64`.

Les types temporels ont des sens distincts :

| Type SQL | Exemple de concept |
|---|---|
| `TIMESTAMPTZ` | instant de création, mise à jour, expiration |
| `DATE` | jour civil de livraison ou d'exception |
| `TIME` | heure locale d'ouverture ou de fermeture |

Le schéma utilise `JSONB` pour `product_import_executions.result_json`, créé par la migration 076.
La contrainte associée exige un objet JSON. Ce stockage persiste le résultat d'une exécution
idempotente ; il ne remplace pas les tables relationnelles du catalogue.

## 7. Erreurs PostgreSQL

- `pgx.ErrNoRows` signifie que la requête était valide, mais n'a produit aucune ligne. Le repository
  peut le traduire en « introuvable » ou en conflit selon l'opération.
- `*pgconn.PgError` expose notamment un code SQLSTATE et le nom d'une contrainte. Les repositories
  l'emploient pour reconnaître une violation attendue, par exemple une unicité.
- Une erreur de contexte peut signaler une annulation ou l'expiration d'une deadline.
- Les autres erreurs restent techniques.

Les détails PostgreSQL ne doivent pas traverser jusqu'au client. Le service ou le handler traduit
une situation connue en erreur publique stable et rend une réponse neutre pour le reste.

Toutes les opérations reçoivent un `context.Context`. Une annulation HTTP peut donc être propagée
au driver et à PostgreSQL. Cela permet l'interruption ; cela ne garantit pas qu'une requête s'arrête
instantanément à l'instruction près.

## 8. Les contraintes sont la dernière ligne d'intégrité

Les migrations combinent plusieurs protections :

| Contrainte | Exemple réel |
|---|---|
| `PRIMARY KEY` | identifiants des entités |
| `FOREIGN KEY` | `order_items.order_id` vers `orders.id` |
| `UNIQUE` | une seule issue par claim, un seul usage par couple avoir/facture |
| `CHECK` | stock non négatif, quantité positive, statuts autorisés |
| `NOT NULL` | données indispensables à une ligne valide |

```text
validation Angular
       +
validation handler/service Go
       +
contraintes PostgreSQL
```

Ces couches sont complémentaires. Une vérification Go suivie d'un `INSERT` ne suffit pas à garantir
l'unicité : deux requêtes peuvent vérifier simultanément puis écrire. La contrainte `UNIQUE` est
alors l'arbitre atomique.

### Indexes

Un index accélère les accès correspondant à ses colonnes et à leur ordre. Certains indexes servent
aussi une contrainte d'unicité. Exemples :

- les numéros de commande et de facture sont uniques ;
- `idx_orders_created_at_id` soutient la pagination par curseur `(created_at, id)` ;
- les indexes Claims soutiennent les listes par commande, statut et date ;
- les indexes partiels Credit Notes soutiennent l'ordre FIFO des avoirs encore disponibles.

Un index n'accélère pas toute requête par magie : sa pertinence dépend du filtre, de l'ordre et des
données.

## 9. Transactions : tout ou rien

Une transaction regroupe plusieurs étapes en une unité atomique :

```text
BEGIN
  A
  B
  C
COMMIT

si B échoue : ROLLBACK de A et B
```

Le pattern courant est :

```go
tx, err := db.Begin(ctx)
if err != nil { /* traiter */ }
defer tx.Rollback(ctx)

// lectures, validations et écritures

if err := tx.Commit(ctx); err != nil { /* traiter */ }
```

Dans pgx, appeler `Rollback` après un `Commit` terminé renvoie `pgx.ErrTxClosed` et n'annule pas le
commit. Plusieurs repositories utilisent ce `defer` comme filet de sécurité ; certains filtrent
explicitement `pgx.ErrTxClosed` lorsqu'ils doivent observer l'erreur du rollback.

Le `Commit` rend les mutations de la transaction visibles selon les règles PostgreSQL et confirme
leur durabilité. Le `Rollback` évite qu'une opération métier reste à moitié appliquée : par exemple,
une modification de stock ne doit pas survivre si l'insertion de son mouvement échoue.

### `TransactionStore`

Orders et Claims utilisent un store lié à une transaction :

```text
Service
  → Begin
  → TransactionStore contenant pgx.Tx
  → plusieurs méthodes repository sur la même transaction
  → Commit ou Rollback
```

Ainsi, les étapes partagent le même instant transactionnel et les mêmes verrous sans exposer les
détails HTTP au repository.

### Inventaire des frontières transactionnelles

| Domaine | Opérations représentatives | Pourquoi |
|---|---|---|
| Orders | checkout, édition et transitions Admin, règlement par avoir | cohérence commande, stock, facture et événements |
| Claims | création, décision, préparation et livraison du remplacement | état, outcome, matérialisation et événements atomiques |
| Products | création, mise à jour, image, publication, import/export | produit, stock, publications et outbox cohérents |
| Taxonomy | réordonnancement, édition, suppression | ordre unique et relations parent/enfant |
| Promotions | création, édition, suppression par audience | publication et promotion cohérentes |
| Users / Companies | création, activation, associations | comptes, invitations et relations atomiques |
| Stock / Packaging | ajustement et ledger | solde et mouvement indissociables |
| Settings | remplacement d'identité/logo | singleton, version et outbox |
| Password tokens | émission et consommation | token, compte et événements de sécurité |
| Invoice PDF | réservation et finalisation de l'artefact | état du fichier et version de facture |
| File deletion | réservation d'une tâche outbox | empêcher une double réservation |
| Migrations | une transaction par migration | schéma et registre appliqués ensemble |

## 10. Isolation et concurrence

La majorité des `Begin` utilisent les options par défaut de pgx/PostgreSQL, donc `READ COMMITTED`.
FoodShop complète ce niveau par des verrous explicites et des contraintes. Quelques lectures de
configuration et de snapshot choisissent explicitement `REPEATABLE READ`, en lecture seule :
Delivery Days, Schedule, Shop Exceptions, export Products et validation d'import Products.
L'application d'un import Products déclare explicitement `READ COMMITTED` en lecture-écriture.

Deux requêtes peuvent agir en même temps. Les deux familles de protection sont :

| Approche | Principe | Exemples FoodShop |
|---|---|---|
| pessimiste | verrouiller avant de décider | stock, commande, claim, produit, relations d'entreprise |
| optimiste | comparer une version attendue | `expected_updated_at`, `expected_version` |

### Verrous de lignes

| Verrou | Sens simplifié | Usages représentatifs |
|---|---|---|
| `FOR UPDATE` | réserve la ligne pour une mutation | Product, Stock, Order, Claim, Replacement, Credit Note, Settings |
| `FOR SHARE` | stabilise une ligne lue contre certaines mutations | taxonomie/taux pendant le checkout, paramètres vendeur pendant l'émission, packaging actif |
| `FOR KEY SHARE` | protège surtout l'existence/la clé référencée | facture source d'un avoir, produit d'un remplacement, facture au paiement |

`FOR UPDATE SKIP LOCKED` apparaît dans l'outbox de suppression de fichiers. Si plusieurs workers
réservent une tâche, un worker ignore la ligne déjà verrouillée et peut en prendre une autre. Ce
mécanisme rend le traitement multi-worker possible ; il ne prouve pas que le déploiement actuel
lance plusieurs workers.

### Verrous consultatifs

FoodShop appelle `pg_advisory_xact_lock` pour :

- sérialiser l'activation Admin afin de préserver les invariants entre administrateurs ;
- sérialiser une exécution Product Import V2 sur sa clé logique d'idempotence.

Le verrou est attaché à la transaction et à une clé choisie par l'application, plutôt qu'à une
ligne précise.

### Ordre des verrous et deadlocks

Un deadlock peut apparaître ainsi :

```text
requête A : verrou X, attend Y
requête B : verrou Y, attend X
```

Checkout trie les articles par `ProductID` avant de les traiter. Le repository d'import Products
trie aussi les IDs puis verrouille les produits par `id ASC` et les publications dans un ordre
stable. Cet ordre déterministe réduit les inversions de verrous. PostgreSQL peut encore détecter et
annuler un deadlock ; le tri n'est pas une preuve générale d'absence de deadlock.

## 11. Concurrence optimiste

De nombreuses mutations transportent un `expected_updated_at`. Le serveur verrouille ou met à jour
la ligne en vérifiant que l'instant courant correspond encore à celui lu par le client.

| Domaine | Version attendue | Résultat si elle est périmée |
|---|---|---|
| Products et publications | `expected_updated_at` | conflit produit |
| Users et Companies | `expected_updated_at` | conflit de modification/activation |
| Categories et Subcategories | `expected_updated_at` | conflit de taxonomie |
| Settings | `expected_updated_at` | aucune ligne retournée, traduit en conflit |
| Delivery/Shop exceptions | `expected_updated_at` | zéro ligne affectée, conflit |
| Orders Admin | `expected_updated_at` | transition ou édition refusée |
| Imports Products | `expected_updated_at` par produit existant | diagnostic `stale_product` |

Delivery Days et Schedule nomment leur champ `expected_version`, mais sa représentation réelle est
également un `time.Time` issu de `updated_at`. Le `schema_version` du format JSON Product et la
`template_version` des factures sont des versions de contrat/artefact, pas des compteurs de
concurrence. Aucun compteur entier générique de version de ligne ne remplace `updated_at` ici.

FoodShop combine parfois les deux stratégies : il compare la version attendue puis verrouille la
ligne au sein de la transaction. Elles répondent à des risques différents.

## 12. Migrations SQL

Une migration est une étape versionnée qui transforme le schéma. Les 77 fichiers de
[`api/migrations`](../../api/migrations) couvrent `001_extensions.sql` à
`076_add_product_import_idempotency.sql`. Les fichiers appliqués constituent l'histoire du schéma ;
on ajoute normalement une nouvelle migration pour le faire évoluer au lieu de réécrire une étape
déjà exécutée sans stratégie dédiée.

### Nommage et ordre

Le nom commence par une version numérique, un `_`, puis une description. `011_1` est une
sous-version historique placée après `011` et avant `012`. Le runner ne fait pas un simple tri
lexicographique : `migrationOrder` sépare version principale et sous-version numérique.

### Registre

La table `schema_migrations`, historiquement introduite par la migration 033, contient le nom de
version appliqué. Le bootstrap du runner crée la table si elle n'existe pas et enregistre
`033_create_schema_migrations` avec `ON CONFLICT DO NOTHING`. Le registre mémorise les versions,
pas un checksum du contenu des fichiers.

### Algorithme du runner

[`api/internal/migrations/runner.go`](../../api/internal/migrations/runner.go) effectue :

```text
bootstrap de schema_migrations
  → découverte des fichiers .sql
  → ordre par migrationOrder
  → pour chaque version absente :
       lecture du fichier
       BEGIN
       exécution du SQL
       INSERT de la version dans schema_migrations
       COMMIT
```

Le SQL et son enregistrement sont dans la même transaction. Si l'un échoue, cette migration est
rollbackée. Les migrations précédemment commitées restent appliquées : l'ensemble complet du
runner n'est pas une transaction unique.

## 13. Carte simplifiée du schéma

```mermaid
flowchart LR
  U[users] --> C[companies]
  C --> CE[company_employee_permissions]
  U --> CE
  CAT[categories] --> SUB[subcategories]
  CAT --> PUB[catalog_product_publications]
  SUB --> PUB
  P[products] --> PUB
  P --> S[stocks]
  P --> SM[stock_movements]
  U --> O[orders]
  C --> O
  O --> OI[order_items]
  O --> I[invoices]
  I --> II[invoice_items]
  O --> CL[claims]
  OI --> CL
  CL --> CO[claim_outcomes]
  CO --> CN[credit_notes]
  CO --> R[replacements]
```

Ce diagramme ne montre pas toutes les tables ni toutes les clés. Les migrations restent
l'autorité.

### Foreign keys et suppression

Les clés étrangères empêchent une référence vers un parent inexistant. Leur action de suppression
varie volontairement :

- `ON DELETE CASCADE` supprime les enfants dont la vie dépend du parent, par exemple les permissions
  d'association ou les lignes de résumé TVA d'une facture ;
- `ON DELETE RESTRICT` refuse la suppression lorsqu'un historique doit conserver son parent, par
  exemple plusieurs relations de commande, claim ou avoir ;
- `ON DELETE SET NULL` conserve l'historique tout en retirant une référence devenue optionnelle,
  par exemple certains acteurs ou produits de snapshots historiques.

### Checks représentatifs

Le schéma exige notamment des quantités positives ou non négatives selon leur sens, un stock non
négatif, des montants cohérents, une seule forme de propriétaire pour un avoir, des types d'issue
Claims limités et des heures d'ouverture ordonnées. Plusieurs contraintes historiques sont
`NOT VALID` : elles protègent les nouvelles écritures sans prétendre que toutes les lignes anciennes
ont déjà été validées.

## 14. Une même interface pour le pool et la transaction

Plusieurs repositories déclarent de petites interfaces locales :

```go
type DBTX interface {
    Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
    Query(context.Context, string, ...any) (pgx.Rows, error)
    QueryRow(context.Context, string, ...any) pgx.Row
}
```

La forme exacte varie selon le besoin : Categories ne demande que `Query` et `QueryRow`, Sessions
demande `Exec` et `QueryRow`, Claims demande les trois. Un `*pgxpool.Pool` et un `pgx.Tx` peuvent
satisfaire ces interfaces. La même fonction de lecture peut alors travailler directement sur le
pool ou à l'intérieur d'une transaction, sans dépendre d'un type surdimensionné.

Ces interfaces facilitent aussi les tests avec un fake ciblé. Elles ne simulent toutefois pas les
contraintes, niveaux d'isolation ou verrous réels de PostgreSQL.

## 15. Bases PostgreSQL isolées pour les tests

[`api/internal/testdb/isolated.go`](../../api/internal/testdb/isolated.go) protège les suites qui
mutent réellement PostgreSQL. Elles ne démarrent que si `FOODSHOP_RUN_DB_TESTS=1`.

Pour chaque test propriétaire, le helper :

```text
génère foodshop_test_<purpose>_<16 caractères hexadécimaux>
  → vérifie que ce nom n'existe pas
  → CREATE DATABASE ... TEMPLATE template0 ENCODING 'UTF8'
  → vérifie current_database()
  → applique toutes les migrations
  → ouvre le pool du test et revérifie la cible
  → exécute le test
  → ferme le pool
  → DROP de ce nom exact uniquement
```

Protections observées :

- le nom `foodshop` est explicitement refusé ;
- le format du nom généré est vérifié strictement ;
- une collision provoque un arrêt sans `DROP` ;
- le cleanup revalide que la cible est exactement la base créée par cette exécution ;
- il n'utilise ni wildcard, ni `--force`, ni suppression approximative ;
- `RejectUnowned` fait échouer les anciennes fixtures qui n'apportent pas la preuve de propriété.

`template0` fournit un modèle PostgreSQL propre, indépendant d'objets ajoutés localement à
`template1`. `ENCODING 'UTF8'` fixe explicitement l'encodage attendu.

`testdb.Shared` partage la même base temporaire à l'intérieur d'un même `testing.TB`, mais des tests
distincts obtiennent des noms distincts. Le cleanup vise seulement la base détenue par le test.

## 16. Tests unitaires, intégration et migrations

Un test unitaire peut vérifier une validation, une transformation ou l'ordre des appels grâce à une
petite interface. Un test d'intégration PostgreSQL vérifie ce qu'un fake ne reproduit pas : syntaxe
SQL, types, `Scan`, contraintes, transactions, verrous et concurrence.

Le runner n'a pas de fichier de test unitaire dédié à `migrationOrder` à cette baseline. Les suites
d'intégration de migrations passent toutefois par le runner : elles vérifient l'application depuis
un schéma antérieur ou vierge, l'enregistrement unique de versions précises, les contraintes créées
et, pour plusieurs preflights en échec, l'absence d'enregistrement ainsi que le rollback du DDL.
L'ordre général et le cas `011_1` restent donc directement lisibles dans `runner.go` et exercés
indirectement par les parcours complets.

Les tests de non-régression SQL injection couvrent notamment la recherche et le curseur Admin
Orders, ainsi que des repositories Companies, Promotions, Stock et Users. Ils envoient des valeurs
comme une apostrophe, `OR 1=1`, `UNION SELECT` ou des caractères de motif, puis vérifient les effets
observables. Ils ne prouvent pas mathématiquement que toute requête future sera sûre : la discipline
`$n` et la revue de chaque fragment dynamique restent nécessaires.

## 17. Commandes de lecture et de validation

Depuis `api/` :

```bash
go test ./internal/database ./internal/migrations ./internal/testdb
go test ./...
go test -race ./...
go vet ./...
```

Les suites PostgreSQL réelles sont opt-in :

```bash
FOODSHOP_RUN_DB_TESTS=1 go test ./...
```

Cette dernière commande crée et supprime des bases temporaires. Il faut donc l'exécuter uniquement
avec une configuration locale maîtrisée et les droits PostgreSQL appropriés. Elle ne doit jamais
pointer vers la base métier active.

Pour explorer sans modifier :

```bash
find internal -name '*repository.go' | sort
find migrations -maxdepth 1 -name '*.sql' | sort -V
rg 'BeginTx|\.Begin\(' internal
rg 'FOR UPDATE|FOR SHARE|FOR KEY SHARE|SKIP LOCKED|pg_advisory' internal
```

## Exercices guidés

1. Suivez `categories.Repository.List` depuis son interface de service jusqu'à `scanCategory`.
   Relevez chaque type traversé.
2. Dans `orders/admin_orders.go`, séparez les valeurs passées comme paramètres des fragments SQL
   construits par le code. Expliquez pourquoi les premiers ne doivent jamais être concaténés.
3. Choisissez une transaction Stock. Notez la ligne verrouillée, les écritures réalisées et ce qui
   serait incohérent sans rollback.
4. Ouvrez les migrations 010, 011 et 011_1. Expliquez l'effet de la sous-version sur l'ordre.
5. Repérez un `expected_updated_at` et décrivez le scénario à deux administrateurs qui mène au
   conflit optimiste.

## À retenir

- `pgxpool` alimente le serveur concurrent ; `pgx.Conn` sert aux opérations directes ciblées.
- Un repository traduit entre SQL et modèles Go ; il ne remplace ni le service ni le handler.
- Les paramètres `$n` transportent les valeurs, tandis que les fragments dynamiques doivent rester
  dans un ensemble fermé contrôlé par le code.
- Transactions, verrous, versions attendues et contraintes se complètent pour protéger la
  cohérence.
- Chaque migration manquante s'exécute avec son enregistrement dans une même transaction.
- Les tests PostgreSQL mutables utilisent une base générée, vérifiée, migrée puis supprimée par son
  nom exact.
