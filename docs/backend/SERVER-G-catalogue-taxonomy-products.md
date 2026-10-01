# SERVER-G — Catalogue, Taxonomy et Products

## Objectif

Ce chapitre explique le catalogue FoodShop. Il relie l'identité physique d'un produit, ses
publications pour les deux audiences, la taxonomie, le catalogue Shop, les images,
la validation du panier et l'import/export JSON.

La distinction à retenir est :

```text
Product                         Publication
identité commune               configuration dans un catalogue
référence, nom, unité          audience INDIVIDUAL ou COMPANY
TVA, conditionnement           catégorie, sous-catégorie
image, seuil de stock          prix, active
```

Le stock, les promotions et la suppression différée des fichiers ne sont présentés ici qu'à
leur point de contact. Leur fonctionnement détaillé appartient au chapitre SERVER-H. Les calculs
Money et le Checkout seront approfondis dans SERVER-I et SERVER-J.

## 1. Inventaire du domaine

Le comptage porte sur les fichiers `.go` directement présents dans chaque package. Les colonnes
Handler, Service et Repository comptent les fichiers nommés selon cette responsabilité ; dans
`products`, plusieurs cas d'usage sont volontairement répartis dans des fichiers spécialisés.

| Package | Production | Tests | Handler/HTTP | Service nommé | Repository nommé | Endpoints |
|---|---:|---:|---:|---:|---:|---:|
| `products` | 25 | 23 | 8 | 1 | 4 | 18 |
| `catalog` | 8 | 9 | 2 | 2 | 2 | 4 |
| `categories` | 4 | 4 | 1 | 1 | 1 | 5 |
| `subcategories` | 4 | 4 | 1 | 1 | 1 | 5 |
| `catalogaudience` | 1 | 1 | 0 | 0 | 0 | 0 |
| **Total** | **42** | **41** | **11** | **5** | **8** | **32** |

Sources principales :

- [`api/internal/products`](../../api/internal/products)
- [`api/internal/catalog`](../../api/internal/catalog)
- [`api/internal/categories`](../../api/internal/categories)
- [`api/internal/subcategories`](../../api/internal/subcategories)
- [`api/internal/catalogaudience`](../../api/internal/catalogaudience)
- [`api/internal/http/router.go`](../../api/internal/http/router.go)

## 2. Carte conceptuelle réelle

```text
products
├── identité commune : id, reference, name, detail, origin
├── conditionnement : unit, unit_quantity, unit_content_*, weight_kg
├── fiscalité : tax_category_id
├── image : image_path
├── stock global : stocks.product_id
└── catalog_product_publications
    ├── INDIVIDUAL
    │   └── taxonomy + price_cents + active
    └── COMPANY
        └── taxonomy + price_cents + active
             └── catalog_product_promotions (0 ou 1)
```

Un `Product` représente l'article commun. Une publication représente la manière de présenter et
de vendre cet article dans une audience. La contrainte
`UNIQUE(product_id, customer_type)` autorise au plus une publication par audience.

Cette séparation rend observables trois différences par audience : taxonomie, prix et activation.
L'image, l'unité, la catégorie fiscale et le stock restent communs au Product.

## 3. Une transition encore visible dans le schéma

La migration [`062_add_catalog_audiences_and_publications.sql`](../../api/migrations/062_add_catalog_audiences_and_publications.sql)
a introduit `catalog_product_publications`. Elle conserve cependant dans `products` les anciennes
colonnes `category_id`, `subcategory_id`, `price_cents` et `active` pour compatibilité.

| Lecture ou mutation | Autorité actuelle |
|---|---|
| Catalogue Shop | `catalog_product_publications` |
| Liste Admin moderne | publication de l'audience demandée |
| Create Admin moderne | Product + stock + publication dans une transaction |
| PATCH Admin moderne | Product commun + publication choisie |
| Activation Admin moderne | `publication.active` |
| Certaines routes/repositories historiques | colonnes legacy de `products` |

Il ne faut donc pas conclure que `products.active` est l'état global utilisé par le Shop. Le
Catalogue filtre `publication.active`, `categories.active` et `subcategories.active`, sans filtre
sur `products.active`.

## 4. Audience du catalogue

[`catalogaudience.Audience`](../../api/internal/catalogaudience/audience.go) possède exactement
deux valeurs : `INDIVIDUAL` et `COMPANY`. Le client HTTP ne choisit jamais librement cette valeur.

| Identity authentifiée | Contexte Company | Audience |
|---|---:|---|
| `USER + INDIVIDUAL` | absent | `INDIVIDUAL` |
| `USER + COMPANY` | absent | `COMPANY` |
| `EMPLOYEE + INDIVIDUAL` | Company autorisée | `COMPANY` |
| autre combinaison | — | refus |

`CustomerType` décrit le compte ; `Audience` décrit la projection Catalogue. Ils partagent le
vocabulaire PostgreSQL, mais ce sont des notions utilisées à des frontières différentes. Pour un
Employee, par exemple, le type du User reste `INDIVIDUAL` alors que l'audience résolue est
`COMPANY`.

Le middleware [`ShopStatusHandler.RequireCatalogAccess`](../../api/internal/orders/shop_status_handler.go)
relit les droits nécessaires, résout l'audience puis la place dans le contexte Go. Les handlers
Catalogue la récupèrent avec `catalogaudience.FromContext`.

## 5. Le Product commun

Les données conceptuelles importantes de `products` sont :

- `id`, clé technique `BIGINT` ;
- `reference`, identifiant métier stable ;
- `name`, `detail`, `origin` ;
- `unit`, `unit_quantity`, `unit_content_value`, `unit_content_unit`, `weight_kg` ;
- `tax_category_id`, référence vers la catégorie fiscale courante ;
- `image_path`, clé de stockage facultative ;
- `minimum_stock`, seuil partagé ;
- `created_at` et `updated_at`.

L'ID sert aux relations et aux URLs. La référence sert aux opérateurs et aux échanges JSON. Le nom
est un libellé humain, modifiable.

### Référence métier

L'index `products_reference_ci_uidx` garantit l'unicité sur `LOWER(reference)`. Les anciennes
entrées explicites sont normalisées et validées par le service. Le Create Admin moderne ne reçoit
plus de référence : PostgreSQL réserve d'abord l'ID puis produit `P` suivi de six chiffres au
minimum, sans tronquer les IDs plus longs. Une collision historique recommence avec l'ID suivant.

## 6. Unités et Package V2

Le type PostgreSQL `product_unit` contient encore :

```text
KG | G | L | ML | PIECE | BOUTEILLE | COLIS
```

Les nouvelles mutations Product n'acceptent comme unité de vente que :

```text
PIECE | COLIS | BOUTEILLE | KG
```

`G`, `L` et `ML` restent lisibles pour les Products et snapshots historiques LEGACY, et restent
possibles comme `unit_content_unit`. L'export ne renormalise volontairement pas les unités
historiques.

### Le vocabulaire du conditionnement

| Champ | Sens |
|---|---|
| `unit` | unité vendue |
| `unit_quantity` | quantité descriptive du conditionnement |
| `unit_content_value` + `unit_content_unit` | contenu affichable, toujours fournis ensemble |
| `weight_kg` | poids d'un conditionnement ; obligatoire pour une vente `KG` |
| quantité du panier | nombre entier de conditionnements en PACKAGE_V2 |
| prix de publication | prix HT par unité, ou par kg pour `KG` |

Pour `PIECE`, `COLIS` et `BOUTEILLE`, une quantité `3` signifie trois conditionnements et le poids
n'entre pas dans le prix. Pour `KG`, `3` signifie trois conditionnements ; le calcul utilise aussi
le `weight_kg` de chacun. Exemple : deux conditionnements de `1.5 kg` à 35 CHF/kg donnent une base
HT de `2 × 1.5 × 35`.

Le Product ne porte pas de colonne `pricing_model`. Le modèle est inscrit dans les snapshots
`order_items` et `invoice_items`. Les nouveaux chemins Checkout produisent `PACKAGE_V2` ; les
anciennes lignes restent `LEGACY`, avec leur quantité fractionnaire éventuelle et sans
réinterprétation.

## 7. Tax Category

`products.tax_category_id` référence `tax_categories`. Le Product ne stocke plus un second taux
de TVA courant. Create vérifie que la catégorie fiscale existe et est active. Update autorise la
conservation de la relation existante, mais une nouvelle catégorie fiscale doit être active.

Le Catalogue joint cette table et parse son taux exact. SERVER-I et les chapitres Invoice
expliqueront le calcul de TVA ; ici, le point essentiel est que la relation fiscale appartient au
Product commun, donc aux deux audiences.

## 8. Publication Catalogue

Une ligne `catalog_product_publications` contient : `product_id`, `customer_type`,
`category_id`, `subcategory_id`, `price_cents`, `active` et ses timestamps.

La clé étrangère composite
`(customer_type, category_id, subcategory_id)` empêche d'associer une publication COMPANY à une
sous-catégorie INDIVIDUAL ou à un parent incohérent. Le prix doit être strictement positif.

Exemple conceptuel conforme :

| Product | Audience | Taxonomie | Prix HT | Active |
|---|---|---|---:|---:|
| `P000123`, Jus de pomme | INDIVIDUAL | Boissons / Jus | 450 | oui |
| même Product | COMPANY | Boissons pro / Jus | 390 | oui |

L'identité, l'image, le stock et la fiscalité sont partagés ; le prix et la taxonomie divergent.

Créer une publication pour un Product existant :

```text
POST /admin/products/{id}/publications?customer_type=...
  → valider audience, prix et taxonomie active
  → BEGIN
  → verrouiller Product FOR UPDATE
  → INSERT publication
  → incrémenter products.updated_at
  → relire la projection Admin
  → COMMIT
```

Une seconde publication de la même audience devient `publication_already_exists`.

## 9. Category, Subcategory et audience

Une Category contient `id`, `name`, `active`, `display_order` et les timestamps. Une Subcategory
ajoute `category_id`. Les deux tables portent `customer_type` : chaque audience possède donc sa
propre hiérarchie.

```text
Category(customer_type, id)
  └── Subcategory(customer_type, category_id, id)
        └── Publication(customer_type, category_id, subcategory_id)
```

Les noms sont uniques sans tenir compte de la casse à l'intérieur de leur audience. Deux
audiences peuvent employer le même libellé.

### CRUD exposé

| Domaine | Routes Admin |
|---|---|
| Category | `GET/POST /admin/categories`, `PUT /admin/categories/order`, `PUT/DELETE /admin/categories/{id}` |
| Subcategory | `GET/POST /admin/subcategories`, `PUT /admin/subcategories/order`, `PUT/DELETE /admin/subcategories/{id}` |

Les lectures et mutations reçoivent l'audience via `customer_type`. Les noms sont trimés,
validés en UTF-8 et limités à 255 caractères Unicode.

### Ordre persistant

`display_order` est stocké en base. Le Catalogue trie les catégories par
`display_order, id`, puis les sous-catégories par `display_order, id`. Il ne dépend donc pas d'un
tri temporaire du frontend.

Un reorder exige la séquence complète, des IDs positifs sans doublon et exactement le même
ensemble que celui de la base.

```text
Category reorder
  → LOCK TABLE categories IN SHARE ROW EXCLUSIVE MODE
  → SELECT audience ... FOR UPDATE
  → vérifier l'ensemble exact
  → différer la contrainte UNIQUE de position
  → UPDATE depuis unnest(... WITH ORDINALITY)
  → COMMIT

Subcategory reorder
  → verrouiller le parent FOR UPDATE
  → verrouiller ses enfants FOR UPDATE
  → même vérification et même réécriture atomique
```

La suppression d'une Category ou Subcategory utilisée est refusée par les clés étrangères et
traduite en `category_in_use` ou `subcategory_in_use`. Un changement de parent d'une
Subcategory utilisée est également protégé. Les updates et deletes utilisent `updated_at` comme
version optimiste.

## 10. Routes Product Admin

Toutes les lectures exigent une session Admin. Les mutations ajoutent la vérification CSRF.

| Route | Rôle |
|---|---|
| `GET /admin/products` | liste paginée pour une audience |
| `GET /admin/products/{id}` | détail historique/compatible |
| `POST /admin/products` | créer Product, stock zéro et première publication |
| `PATCH /admin/products/{id}` | modifier commun + publication d'une audience |
| `PUT /admin/products/{id}` | update legacy conservé |
| `POST .../{id}/activate|deactivate` | activer/désactiver la publication ciblée |
| `DELETE /admin/products/{id}` | supprimer le Product physique si autorisé |
| `GET /admin/products/unpublished` | chercher les Products sans publication pour une audience |
| `POST /admin/products/{id}/publications` | publier un Product existant |
| `GET /admin/product-taxonomy` | taxonomie de sélection par audience |
| `GET /admin/tax-categories` | catégories fiscales |
| `GET/PUT/DELETE /admin/products/{id}/image` | lire/remplacer/retirer l'image |
| `GET /admin/products/export` | export JSON V1 |
| `POST /admin/products/import/validate` | dry-run V1 ou V2 |
| `PUT /admin/products/import` | appliquer V1 ou V2 |

Les trois routes Promotion sous `/admin/products/{id}/promotion` appartiennent au domaine
Promotion et seront détaillées dans SERVER-H.

## 11. Liste et détail Admin

La liste moderne suit :

```text
HTTP query
→ Handler : parsing strict
→ Service : valeurs par défaut et validation
→ Repository : COUNT + SELECT
→ DTO paginé
```

Filtres : `customer_type`, recherche, actif, catégorie, sous-catégorie, page et limite. La page
vaut 1 et la limite 40 par défaut ; la limite maximale est 100. La recherche est littérale dans
la référence et le nom, avec échappement de `LIKE`. L'ordre est `LOWER(name), id` et la pagination
utilise `OFFSET/LIMIT`.

La projection ajoute les noms et états de taxonomie, le taux fiscal, le stock courant facultatif,
le seuil critique, la présence d'image et un résumé de Promotion. Elle ne confond pas ces données
de lecture avec le Product persistant.

Le détail d'une audience assemble : Product commun + publication + Category/Subcategory + Tax
Category + stock. L'Admin voit ainsi plus de données que le Shop.

## 12. Créer un Product

Le flux moderne est :

```text
POST /admin/products?customer_type=INDIVIDUAL|COMPANY
→ JSON strict et Identity Admin
→ normaliser le Product commun
→ valider unité Package V2
→ vérifier taxonomie active de l'audience
→ vérifier Tax Category active
→ BEGIN
→ réserver ID et générer référence
→ INSERT products
→ INSERT stocks(quantity = 0)
→ créer/conserver uniquement la publication demandée
→ relire la projection
→ COMMIT
```

Le schéma transitoire impose encore les colonnes taxonomie legacy de `products`. Pour un Create
COMPANY, le repository utilise une paire INDIVIDUAL existante comme pont technique, supprime la
publication INDIVIDUAL créée par les mécanismes de compatibilité, puis insère la publication
COMPANY demandée. Ce détail ne donne aucune signification métier à cette paire bridge.

Les écritures Product, stock, éventuel mouvement initial et publication appartiennent à la même
transaction. Le formulaire moderne fixe le stock initial à zéro ; aucun mouvement artificiel
n'est créé.

## 13. Modifier et activer

Le client envoie `expected_updated_at`. Le repository :

1. verrouille le Product `FOR UPDATE` ;
2. compare la version observée ;
3. verrouille la publication ciblée ;
4. met à jour le Product commun et sa version monotone ;
5. met à jour taxonomie/prix/état de la publication ;
6. relit puis commit.

Si la version diffère, HTTP répond `409 stale_product`. Deux éditions de deux audiences restent
coordonnées par le même `products.updated_at`, car les champs communs sont réellement partagés.

| État | Portée | Effet Catalogue |
|---|---|---|
| `products.active` | legacy transitoire | aucun filtre dans la liste Shop actuelle |
| `publication.active` | une audience | masque le Product dans cette audience |
| `category.active` | une audience | masque la catégorie et ses Products |
| `subcategory.active` | une audience | masque la sous-catégorie et ses Products |

Le changement vers une nouvelle taxonomie exige une paire active. Une ancienne relation devenue
inactive peut être conservée. Un prix normal ne peut pas devenir inférieur ou égal au prix
promotionnel configuré.

## 14. Catalogue Shop

Admin Products configure le modèle. Le Catalogue n'expose que les publications consultables par
la session et le contexte Company autorisés.

| Route | Réponse |
|---|---|
| `GET /catalog/categories` | catégories actives et sous-catégories actives, ordonnées |
| `GET /catalog/products` | page de Products visibles avec prix, disponibilité et image |
| `GET /catalog/products/{id}/image` | image visible ou placeholder |
| `POST /catalog/cart/validate` | revalidation batch du panier |

### Une requête de liste

```text
session
→ RequireCatalogAccess
→ vérification Company/permission éventuelle
→ Audience dans context.Context
→ Handler parse category_id, subcategory_id, q, page, limit
→ Repository COUNT puis SELECT de l'audience
→ Service calcule la projection de prix à un instant unique
→ Handler produit le DTO Shop
```

La visibilité exige publication, Category et Subcategory actives. Le filtre recherche dans
`reference`, `name`, `detail` et `origin`, insensible à la casse et avec `%`, `_`, `\` échappés.
L'ordre disponible est fixe : `LOWER(name), id`. La pagination est numérotée, par
`OFFSET/LIMIT`, et non par cursor.

La réponse contient les IDs sous forme de chaînes, les informations de conditionnement, le prix
normal et effectif HT/TTC, une offre promotionnelle éventuelle, `available`, `has_image` et
`image_url`. Elle omet les champs d'administration comme le seuil de stock ou les versions.

Le prix effectif est le prix de publication après Promotion éventuellement applicable. La règle
détaillée appartient à SERVER-H ; les calculs exacts de Money appartiennent à SERVER-I.

`available` vient du stock : la liste indique seulement si `quantity > 0`. Le détail du ledger
Stock appartient à SERVER-H.

## 15. Images Product

PostgreSQL conserve dans `products.image_path` une clé, pas les octets. Le contenu est ouvert via
`storage.ImageStore`.

```text
publication visible
→ SELECT products.image_path
→ Product ImageService
→ ImageStore.Open(key), ou image par défaut si nil
→ http.ServeContent
```

L'URL Shop est `/catalog/products/{id}/image`; pour un Employee, `company_id` est propagé afin que
la même autorisation puisse être rejouée. La réponse utilise le vrai `Content-Type`, un `ETag`,
`Cache-Control: private, no-cache`, supporte `If-None-Match` et délègue Range/HEAD à
`http.ServeContent`. Aucune stratégie CDN n'est présente.

Au remplacement, le nouveau fichier est écrit puis la transaction verrouille le Product, change
`image_path` et inscrit l'ancienne clé dans `file_deletion_outbox`. Une suppression d'image met la
colonne à `NULL` et inscrit la clé dans le même commit. Le worker de suppression sera expliqué
dans SERVER-H.

## 16. Validation du panier

`POST /catalog/cart/validate` accepte 1 à 150 lignes uniques. Chaque ID est une chaîne décimale
canonique positive et chaque quantité est un nombre entier Package V2 positif.

Le repository construit une unique requête batch paramétrée et conserve l'ordre de la demande.
Une ligne n'est retournée que si Product, publication de l'audience, Category, Subcategory et Tax
Category sont cohérents. La disponibilité compare exactement `stocks.quantity` à la quantité
demandée.

Le résultat réel contient :

- `items`, reprojetés avec les prix effectifs correspondant à leur quantité ;
- `unavailable_product_ids`, qui regroupe sans fuite les IDs absents ou invisibles ;
- pour chaque item, `available`, les prix, l'offre et les métadonnées Catalogue actuelles.

La validation peut donc signaler un changement de prix ou une indisponibilité avant Checkout.
Elle ne crée aucune Order, ne décrémente aucun stock et ne pose aucune réservation durable.

```text
Cart validation = lecture informative à l'instant T
Checkout        = transaction autoritaire, verrous, snapshots et Order
```

Une autre transaction peut consommer le stock après une validation réussie. Le Checkout relit et
verrouille Products, Tax Categories, Promotions et Stocks selon son propre ordre.

## 17. Suppression et historique

Delete verrouille le Product, capture `image_path`, tente `DELETE products`, ajoute éventuellement
la clé à l'Outbox, puis commit. Les publications et promotions de publication sont supprimées par
cascade ; le stock et les anciennes relations suivent leurs politiques de FK.

La table `pending_order_products` référence le Product avec `ON DELETE RESTRICT`. Un Product
présent dans une Order `PENDING` ne peut donc pas être supprimé. La protection est maintenue par
les triggers de la migration 047.

Les lignes historiques `order_items`, `invoice_items` et `stock_movements` portent leurs propres
snapshots. Leurs `product_id` peuvent devenir `NULL` avec `ON DELETE SET NULL`, tandis que
référence, nom, unité, prix, TVA ou origine nécessaires restent conservés. Une ancienne Order ne
se recalcule jamais depuis le Product courant.

## 18. Import et export JSON

### Export V1

`GET /admin/products/export` produit un document JSON `schema_version: 1`, horodaté, avec le
nombre de Products. Il contient l'identité, la version `expected_updated_at`, les données communes
et toutes les publications ordonnées INDIVIDUAL puis COMPANY. Stock, Promotions et images sont
exclus.

Deux lectures s'exécutent dans une transaction `REPEATABLE READ READ ONLY`, évitant un document
hybride et un N+1.

### Parsing et dry-run

Angular transmet le texte. Le Handler Go lit au maximum 8 MiB, vérifie JSON/UTF-8, objet racine,
champs dupliqués, forme stricte et 10 000 Products au maximum, puis `encoding/json` construit le
document métier.

`POST /admin/products/import/validate` charge un snapshot des Products, publications, taxonomies,
taxes et prix promotionnels, puis construit un plan sans écriture. Il retourne `200` si le plan
est valide, `422` pour les erreurs sémantiques et `409` pour une version stale.

### Apply V1

V1 est update-only. Le repository ouvre une transaction `READ COMMITTED`, verrouille les Products
par ID croissant puis leurs publications, recharge le snapshot sous verrou, reconstruit le plan et
applique uniquement les changements valides. Une erreur rollbacke tout.

### Apply V2 et idempotence

V2 accepte `CREATE` et `UPDATE`. Un Create utilise un `import_id` local au document et reçoit son
ID/référence serveur ; un Update exige ID, référence et version. Une création porte une ou deux
publications.

Le PUT V2 exige `Idempotency-Key`. Son identité est :

```text
(admin_user_id, idempotency_key, SHA-256 exact du body)
```

Dans une transaction unique, le repository :

1. prend `pg_advisory_xact_lock` sur Admin + clé ;
2. cherche `product_import_executions` ;
3. rejoue le résultat si clé et hash sont identiques ;
4. retourne `409 idempotency_conflict` si la clé désigne un autre body ;
5. verrouille/revalide les updates ;
6. applique updates et creates ;
7. persiste le résultat minimal ;
8. commit.

L'idempotence Checkout emploie la même idée générale de répétition sûre, mais possède une autre
identité, une autre table et un autre résultat métier.

## 19. Erreurs importantes

| Situation | Code HTTP typique | Code public |
|---|---:|---|
| JSON, query, ID ou champ invalide | 400 | `invalid_request` |
| Product absent | 404 | `not_found` |
| référence déjà utilisée | 409 | conflit de référence |
| Product modifié depuis lecture | 409 | `stale_product` |
| état déjà demandé | 409 | `stale_product` |
| prix normal incompatible avec Promotion | 409 | `promotion_price_conflict` |
| publication déjà présente | 409 | `publication_already_exists` |
| clé V2 réutilisée avec un autre body | 409 | `idempotency_conflict` |
| plan d'import invalide | 422 | erreurs par chemin/champ |
| erreur technique | 500 | `internal_error` neutre |

| Taxonomy | HTTP | Code public |
|---|---:|---|
| nom invalide | 400 | `invalid_request` |
| ordre invalide | 400 | `invalid_*_order` |
| séquence concurrente différente | 409 | `*_order_conflict` |
| nom déjà pris dans l'audience | 409 | `*_name_exists` |
| ligne utilisée | 409 | `*_in_use` |
| version dépassée | 409 | `stale_*` |
| parent absent ou inactif | 404/409 selon opération | erreur métier contrôlée |

Les contraintes PostgreSQL nommées sont traduites ; les détails SQL ne traversent pas le Handler.

## 20. Tableau des transactions

| Opération | Transaction | Tables principales | Verrous importants |
|---|---|---|---|
| Create Product moderne | oui | products, stocks, publications | séquence + écritures atomiques |
| Update par audience | oui | products, publications | Product puis Publication `FOR UPDATE` |
| Activation publication | oui | products, publications | même ordre |
| Publier existant | oui | products, publications | Product `FOR UPDATE` |
| Delete Product | oui | products, outbox | Product `FOR UPDATE`, FK pending |
| Replace/Remove image | oui | products, outbox | Product `FOR UPDATE` |
| Export | oui, lecture | products, publications | snapshot REPEATABLE READ |
| Import V1/V2 | oui | products, publications, exécution V2 | IDs triés + advisory lock V2 |
| Reorder Category | oui | categories | table + lignes |
| Reorder Subcategory | oui | categories, subcategories | parent puis enfants |

## 21. Repositories et responsabilités

| Package/fichier | Responsabilité | Pool ou Tx | Lecture/écriture |
|---|---|---|---|
| `products/repository.go` | Product legacy, Tax Category, image, delete | ouvre Tx pour mutations | les deux |
| `products/admin_list_repository.go` | liste et taxonomie Admin par audience | pool | lecture |
| `products/import_validate_repository.go` | snapshot de validation import | DBTX fourni | lecture |
| `products/import_apply_repository.go` | apply V1/V2 atomique | ouvre Tx | les deux |
| `products/admin_publication.go` | publication et mutation par audience | wrappers Tx + primitives DBTX | les deux |
| `catalog/repository.go` | catégories, liste et image visible | pool | lecture |
| `catalog/cart_validation_repository.go` | projection batch du panier | pool | lecture |
| `categories/repository.go` | CRUD et reorder Category | pool, Tx selon opération | les deux |
| `subcategories/repository.go` | CRUD, parent et reorder | pool, Tx selon opération | les deux |

`catalogaudience` n'a aucun repository : il résout et transporte un vocabulaire métier.

## 22. Contraintes et migrations structurantes

| Invariant | Autorité principale |
|---|---|
| référence Product unique sans casse | index `products_reference_ci_uidx` |
| publication unique par Product/audience | `uq_catalog_product_publications_product_customer_type` |
| publication dans la bonne taxonomie | FK composite publication → Subcategory |
| nom Category unique par audience | index `(customer_type, lower(name))` |
| nom Subcategory unique par parent/audience | index composite insensible à la casse |
| ordre positif et unique | contraintes différables de migration 070 |
| Tax Category existante | FK `products.tax_category_id` |
| suppression bloquée pendant PENDING | `pending_order_products` migration 047 |
| snapshots LEGACY/PACKAGE_V2 cohérents | migration 071 |
| idempotence Import V2 | table et unique migration 076 |

Migrations à lire : 002 (enums), 006–008 (taxonomie/Product), 038–040 (taxe et snapshots),
047 (protection PENDING), 062 (audiences/publications), 070 (ordre), 071 (Quantity V2), 072
(seuil Promotion) et 076 (idempotence import).

## 23. Carte des tests

### Products

- tests Service : normalisation, unités, taxonomie/taxe active, conflits ;
- tests Handler : JSON strict, query, DTO, codes neutres ;
- tests repository PostgreSQL : transactions, concurrence optimiste, publications, delete et
  Outbox ;
- tests image : contenu, ETag, remplacement, retrait et rollback ;
- tests Import/Export : schémas, V1/V2, dry-run, apply, replay, conflit, concurrence et rollback.

### Taxonomy

- validation Unicode et versions ;
- isolation INDIVIDUAL/COMPANY ;
- create/update/delete et parents ;
- reorder complet, positions, concurrence et contraintes différables ;
- refus de suppression d'une taxonomie utilisée.

### Catalog

- résolution d'audience et isolation ;
- catégories visibles et ordre persistant ;
- filtres/recherche/pagination ;
- projection prix/promotion à un instant commun ;
- disponibilité Stock et image ;
- validation panier stricte, quantité Package V2 et requête SQL paramétrée.

Les tests d'intégration utilisent le helper PostgreSQL isolé lorsqu'ils vérifient les contraintes,
verrous ou transactions réels.

## 24. Six cas pédagogiques

### Créer un nouveau Product INDIVIDUAL

L'Admin envoie le Product commun et une publication INDIVIDUAL. Le serveur valide unité,
taxonomie et taxe, génère la référence, crée le stock zéro et la publication dans un seul commit.

### Vendre le même Product aux deux audiences

L'Admin recherche le Product dans `/admin/products/unpublished?customer_type=COMPANY`, puis crée
la publication COMPANY avec sa propre taxonomie, son prix et son état. Aucun second Product,
stock ou fichier image n'est créé.

### Déplacer une Category dans l'ordre

Le client envoie tous les IDs de l'audience dans l'ordre final. Le repository verrouille, compare
l'ensemble exact, réécrit toutes les positions atomiquement et retourne la séquence persistée.

### Une publication devient inactive

Elle disparaît du Catalogue de son audience. L'autre publication du même Product reste visible si
sa propre taxonomie et son propre état sont actifs.

### Le panier est ancien

La validation batch renvoie les données et prix courants, marque les IDs invisibles comme
indisponibles et compare le stock demandé. Le frontend peut ajuster son affichage, mais seul le
Checkout peut créer l'Order.

### Supprimer un Product déjà commandé

Une Order PENDING bloque la suppression. Quand la suppression devient permise, les snapshots des
anciennes lignes survivent même si leur `product_id` devient nul.

## 25. Pièges fréquents

- Product n'est pas Publication.
- Audience n'est pas toujours le `customer_type` du User, notamment pour Employee.
- `products.active` legacy n'est pas l'autorité de visibilité Shop.
- Category INDIVIDUAL et Category COMPANY sont des lignes distinctes.
- `G`, `L`, `ML` lisibles historiquement ne sont pas des unités de vente acceptées en création.
- `weight_kg` d'un Product KG décrit un conditionnement, pas la quantité du panier.
- `available` dans la liste ne réserve aucun stock.
- validation panier n'est pas Checkout.
- PostgreSQL conserve une clé d'image, pas les octets.
- supprimer une image en base et effacer le fichier sont deux étapes coordonnées par Outbox.
- modifier un Product courant ne réécrit pas les snapshots historiques.
- le JSON Product est parsé et validé par Go, pas par Angular.

## 26. Exercices corrigés

1. **Où changer le prix COMPANY sans toucher au prix INDIVIDUAL ?** Dans la publication COMPANY.
2. **Où changer le nom pour les deux audiences ?** Dans le Product commun.
3. **Pourquoi un Employee INDIVIDUAL voit-il COMPANY ?** Son contexte Company autorisé résout cette audience.
4. **Peut-on créer deux publications INDIVIDUAL ?** Non, l'unique Product/audience l'interdit.
5. **Que filtre le Catalogue pour la visibilité ?** Publication, Category et Subcategory actives.
6. **Quels champs sont recherchés dans le Shop ?** Référence, nom, détail et origine.
7. **Quel tri emploie la liste Shop ?** Nom insensible à la casse, puis ID.
8. **Une quantité KG de 1.5 est-elle valide en PACKAGE_V2 ?** Non, le nombre de conditionnements est entier.
9. **À quoi sert `weight_kg` pour KG ?** Au poids exact d'un conditionnement dans le calcul.
10. **Pourquoi l'export utilise-t-il REPEATABLE READ ?** Pour lire Products et publications dans un même snapshot.
11. **Le dry-run écrit-il une exécution d'import ?** Non.
12. **Quand une clé V2 produit-elle un replay ?** Même Admin, même clé et même hash du body.
13. **Pourquoi trier les IDs avant verrouillage ?** Pour donner un ordre global et réduire les deadlocks.
14. **Pourquoi `pending_order_products` existe-t-elle ?** Pour empêcher la disparition d'un Product encore nécessaire à une Order PENDING.
15. **Une Category masquée est-elle supprimée ?** Non, `active=false` la retire seulement de la projection Shop.

## 27. Quiz expliqué

1. **Vrai ou faux : le prix est commun aux audiences.** Faux, il appartient à la publication.
2. **Vrai ou faux : le stock est dupliqué par audience.** Faux, il est global au Product.
3. **Vrai ou faux : une publication peut utiliser une sous-catégorie d'une autre audience.** Faux.
4. **Vrai ou faux : la liste Shop filtre `products.active`.** Faux dans HEAD.
5. **Vrai ou faux : le Catalogue emploie un cursor.** Faux, page/limit avec OFFSET.
6. **Vrai ou faux : `q` interprète `%` fourni par l'utilisateur.** Faux, il est échappé.
7. **Vrai ou faux : une validation panier réussie réserve le stock.** Faux.
8. **Vrai ou faux : l'image personnalisée est stockée en BYTEA.** Faux, la DB conserve une clé.
9. **Vrai ou faux : une réponse image peut être 304.** Vrai avec un ETag correspondant.
10. **Vrai ou faux : V1 peut créer un Product.** Faux, l'apply V1 est update-only.
11. **Vrai ou faux : V2 peut créer et mettre à jour.** Vrai.
12. **Vrai ou faux : l'Idempotency-Key seule identifie le contenu.** Faux, le hash exact est comparé.
13. **Vrai ou faux : le reorder accepte une liste partielle.** Faux.
14. **Vrai ou faux : les snapshots anciens reprennent les changements Product.** Faux.
15. **Vrai ou faux : une Tax Category est propre à une audience.** Faux, elle appartient au Product commun.

## 28. TP guidés

### TP 1 — suivre un Create Product

1. Partez de `POST /admin/products` dans `router.go`.
2. Suivez `CreateAdmin`, `CreateAdminProductForAudience` et `createAdminForAudience`.
3. Repérez la génération de référence et le stock zéro.
4. Comparez le chemin INDIVIDUAL au bridge transitoire COMPANY.
5. Listez les écritures qui rollbackent ensemble.

**Résultat attendu :** expliquer pourquoi un Create moderne produit une seule identité physique et
une seule première publication.

### TP 2 — suivre une lecture Catalogue Employee

1. Partez de `RequireCatalogAccess` avec `company_id`.
2. Vérifiez la permission et la résolution COMPANY.
3. Suivez `ListProducts` jusqu'au SQL de `catalog.Repository`.
4. Relevez tous les prédicats de visibilité et champs de recherche.
5. Suivez la construction de `image_url`.

**Résultat attendu :** distinguer clairement Identity, contexte Company, audience et projection.

### TP 3 — suivre un Import V2 rejoué

1. Partez de `PUT /admin/products/import`.
2. Trouvez le parsing JSON côté Go et le calcul SHA-256.
3. Suivez l'advisory lock puis la lecture `product_import_executions`.
4. Comparez absent, replay et conflit.
5. Vérifiez où les mutations et le résultat sont commités ensemble.

**Résultat attendu :** expliquer pourquoi la répétition identique ne recrée aucun Product et
pourquoi le même header avec un autre document reçoit 409.

## 29. À retenir

- Product porte l'identité commune ; Publication porte catalogue, prix, taxonomie et état.
- L'audience est résolue côté serveur depuis la session et le contexte Company autorisé.
- `catalog_product_publications` est l'autorité du Catalogue actuel.
- Les nouvelles mutations utilisent PIECE, COLIS, BOUTEILLE ou KG et le contrat PACKAGE_V2.
- La taxonomie et son ordre sont persistants, isolés par audience et protégés par transactions.
- Le Catalogue expose une projection visible, différente du modèle Admin.
- La validation panier revalide sans réserver ; Checkout reste autoritaire.
- Images et historique sont protégés par clés, Outbox, contraintes et snapshots.
- Export V1 est un snapshot ; Import V1 met à jour ; Import V2 crée ou met à jour avec idempotence.

## 30. Taxonomie initiale du nouveau catalogue INDIVIDUAL

La migration `079_load_foodshop_catalog_taxonomy.sql` installe la taxonomie de départ destinée à
l'import du nouveau catalogue FoodShop : 7 Categories, 36 Subcategories, 21 traductions de
Category et 108 traductions de Subcategory. Le français reste dans `categories.name` et
`subcategories.name`; les tables de traduction contiennent uniquement `de`, `it` et `en`.

Cette migration est volontairement stricte. Elle exige 077 puis 078 et refuse toute base où une
Category, Subcategory, traduction, Product ou Publication existe déjà. Le refus intervient avant
la première insertion et la transaction du Runner garantit un rollback intégral en cas d'échec
ultérieur. Elle ne doit donc pas être utilisée pour fusionner une taxonomie existante. Elle est
forward-only : aucun script de migration descendante ne tente de reconstruire l'état antérieur.

Les `icon_key` stables sont `grocery` pour ÉPICERIE, `dairy` pour PRODUITS FRAIS, `drinks` pour
BOISSONS SANS ALCOOL et `cleaning` pour HYGIÈNE & MAISON. Les trois autres Categories utilisent
`generic-category`; aucune icône liée à l'alcool n'est introduite.

Les IDs sont générés par PostgreSQL. La migration rattache les Subcategories et les traductions en
résolvant l'audience et les noms FR exacts. Après application, les IDs nécessaires au Product
Import V2 doivent être lus depuis la base ou l'API Admin; ils ne doivent jamais être déduits d'une
base locale ni codés en dur dans un catalogue d'import préparé avant migration.
