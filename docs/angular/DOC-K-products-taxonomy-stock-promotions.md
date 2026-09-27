# DOC-K — Products, Taxonomy, Stock et Promotions Admin

## Objectifs

Ce chapitre explique quatre domaines liés du back-office FoodShop :

- **Taxonomy** classe les publications produit dans un catalogue ;
- **Products** décrit ce qui est vendu et à quel public ;
- **Stock** indique combien de conditionnements sont disponibles ;
- **Promotions** ajoute une règle de prix temporaire ou conditionnelle.

Ces domaines coopèrent, mais ne partagent pas la même responsabilité.

```mermaid
flowchart TD
  C[Category] --> S[Subcategory]
  S --> P[Product publication]
  P --> PR[Promotion]
  P --> ST[Current Stock]
  ST --> SM[StockMovement]
```

Le chapitre décrit le frontend présent dans `HEAD`. Les contrôles Angular améliorent l'expérience utilisateur ; l'API reste l'autorité métier. L'import/export JSON est seulement situé dans l'architecture. Son contrat détaillé appartient au futur DOC-L.

## 1. Routes et ordre de lecture

Les routes sont déclarées dans `admin.routes.ts` sous le layout Admin.

| Route | Page | Rôle |
|---|---|---|
| `/admin/products` | `AdminProductsPage` | Lister, filtrer et gérer les publications produit |
| `/admin/products/new` | `AdminProductCreatePage` | Créer un produit dans un catalogue |
| `/admin/products/:id/edit` | `AdminProductEditPage` | Modifier le produit et son image |
| `/admin/products/import` | `AdminProductImportPage` | Import/export JSON, approfondi dans DOC-L |
| `/admin/catalog/categories` | `AdminTaxonomyPage` | Gérer catégories et sous-catégories |
| `/admin/stock` | `AdminStockPageComponent` | Consulter et ajuster le stock courant |
| `/admin/stock/movements` | `AdminStockMovementsPage` | Lire l'historique des mouvements |
| `/admin/promotions` | `AdminPromotionsPage` | Gérer les promotions des catalogues |

Ordre pédagogique conseillé : Taxonomy, Products, Stock, puis Promotions. La création d'un Product utilise la Taxonomy ; le Stock et les Promotions se rattachent ensuite au Product.

## 2. Inventaire Products

| Fichier | Type | Responsabilité | Utilisé par | Utilise | Tests |
|---|---|---|---|---|---|
| `admin.routes.ts` | Routes | Expose liste, création, édition et import | Router Admin | Pages Products | Routes globales |
| `pages/products/admin-products.ts` | Page | État de liste, filtres, audience, pagination et activation | `/admin/products` | API Products, route, helpers | `admin-products.spec.ts` |
| `pages/products/admin-products.html` | Template | Tableau/cartes, états, dialogues et actions | `AdminProductsPage` | Signals de la page | `admin-products.spec.ts` |
| `pages/product-create/admin-product-create.ts` | Page/formulaire | Reactive Form, validations et création | `/admin/products/new` | Products API, Taxonomy, TVA | `admin-product-create.spec.ts` |
| `pages/product-edit/admin-product-edit.ts` | Page/formulaire | Chargement, édition optimiste et gestion d'image | `/admin/products/:id/edit` | Products API, Taxonomy, TVA | `admin-product-edit.spec.ts` |
| `data-access/admin-products-api.models.ts` | DTO/modèles | Projections liste/détail, requêtes et contrats d'écriture | Pages Products et Promotions | `CatalogAudience` | Service et pages |
| `data-access/admin-products-api.service.ts` | Service | HTTP et mapping Products | Pages Products, Order Detail, Promotions | `HttpClient` | `admin-products-api.service.spec.ts` |
| `shared/catalog-audience.ts` | Helper | Normalise et libelle l'audience | Products, Taxonomy, Promotions | Aucun domaine métier | `catalog-audience.spec.ts` |
| `shared/product-quantity-display.ts` | Helper | Compacte et libelle une quantité | Products, Stock et autres pages Admin | Chaînes décimales exactes | `product-quantity-display.spec.ts` |

Les fichiers de `product-import` et les modèles Import V1/V2 existent dans le même domaine technique, mais leur explication approfondie est réservée à DOC-L.

## 3. Products List

La page liste conserve son état principal avec des signals : `items`, `total`, `page`, `loading`, `error`, `audience` et l'état des dialogues. Les filtres sont des `FormControl` :

- recherche par nom ou référence, avec debounce de 250 ms ;
- état actif/inactif ;
- catégorie ;
- sous-catégorie ;
- audience `INDIVIDUAL` ou `COMPANY`.

Les filtres sont reflétés dans les query parameters. La page demande 40 éléments, utilise `total` comme `bigint` et détermine l'existence d'une page suivante sans convertir le total en `number`.

```text
URL query parameters
        ↓
FormControl + audience signal
        ↓
AdminProductsApiService.list()
        ↓
items / total / loading / error
        ↓
table desktop ou cartes mobiles
```

Chaque ligne présente le nom, la référence, l'origine éventuelle, la classification, le prix HT, la TVA, l'unité, le stock, le seuil, l'état de promotion et l'état de publication. Les taxonomies inactives et le stock critique sont signalés. Les états chargement, erreur réessayable et liste vide sont distincts.

Les actions réelles sont : modifier, désactiver/réactiver, publier un produit physique existant dans l'autre catalogue, exporter et accéder à l'import. Il n'existe pas d'action de suppression du Product dans cette UI ni de méthode `deleteProduct()` dans le service actuel.

L'activation et la désactivation envoient `expected_updated_at`. Une réponse `stale_product` recharge les données au lieu d'afficher un faux succès.

## 4. API Products hors import détaillé

| Méthode service | HTTP | Endpoint | Requête/query | Résultat | Consommateur |
|---|---|---|---|---|---|
| `list` | GET | `/admin/products` | page, limit, q, active, category, subcategory, customer_type | `AdminProductPage` | Liste, recherche produit |
| `taxonomy` | GET | `/admin/product-taxonomy` | customer_type | `AdminTaxonomy` légère | Create/Edit |
| `taxCategories` | GET | `/admin/tax-categories` | — | `AdminTaxCategory[]` | Create/Edit |
| `createProduct` | POST | `/admin/products` | body + customer_type | produit créé | Create |
| `getProduct` | GET | `/admin/products/{id}` | customer_type | détail mappé | Edit, Promotions |
| `updateProduct` | PATCH | `/admin/products/{id}` | body + customer_type | détail mappé | Edit |
| `activateProduct` | POST | `/admin/products/{id}/activate` | version + audience | état/version | Liste |
| `deactivateProduct` | POST | `/admin/products/{id}/deactivate` | version + audience | état/version | Liste |
| `uploadProductImage` | PUT | `/admin/products/{id}/image` | multipart `file` | détail mappé | Edit |
| `deleteProductImage` | DELETE | `/admin/products/{id}/image` | — | vide | Edit |
| `search` | GET | `/admin/products` | actif, 20 résultats, audience | options enrichies de stock | Order Detail, Promotions |
| `unpublished` | GET | `/admin/products/unpublished` | q + audience | produits non publiés | Liste |
| `publishExisting` | POST | `/admin/products/{id}/publications` | classification, prix, active | détail | Liste |

`exportProducts`, `validateProductsImport` et `importProducts` seront détaillés dans DOC-L.

## 5. DTO, mapper et modèle Product

```mermaid
flowchart LR
  A[API JSON snake_case] --> D[Product DTO]
  D --> M[Mapping dans le service]
  M --> P[Admin Product model camelCase]
  P --> U[Page ou formulaire]
```

La liste mappe notamment `category_id`, `tax_rate`, `stock_quantity`, `promotion_status` et `updated_at`. Le détail ajoute les propriétés de conditionnement, le stock courant, les dates et l'image. Les identifiants restent des chaînes afin de préserver les valeurs SQL `BIGINT`.

Une projection liste peut réunir Product, classification, stock et promotion. Cette commodité de lecture ne fusionne pas les domaines : le Stock et la Promotion gardent leurs services et mutations propres.

## 6. Identité du produit

Trois valeurs ne jouent pas le même rôle :

| Valeur | Rôle |
|---|---|
| `id` | Identifiant technique transmis dans les routes et endpoints |
| `reference` | Référence métier affichée et recherchable |
| `name` | Libellé humain du produit |

Le formulaire Create ne saisit pas la référence : l'API retourne `id`, `reference` et `name` après création. Le formulaire Edit affiche la référence en lecture seule. Le frontend ne traite pas le nom comme identifiant unique ; la référence permet donc de distinguer clairement des produits aux noms proches.

## 7. Create Product

Le formulaire charge en parallèle la Taxonomy du catalogue choisi et les catégories de TVA. Il ne propose que les catégories, sous-catégories et taxes actives.

```mermaid
flowchart TD
  R[Route + customer_type] --> L[forkJoin taxonomy + taxCategories]
  L --> F[Reactive Form]
  F --> V[Validations Angular]
  V --> Q[AdminCreateProductRequest]
  Q --> A[POST /admin/products]
  A --> N[Retour /admin/products + message]
```

Les contrôles portent sur le nom, le détail, l'origine, la classification, le prix, la TVA, l'unité, le conditionnement, le poids, le seuil et l'état actif. Le premier champ invalide reçoit le focus. Le prix est parsé exactement en centimes sans calcul flottant.

## 8. Edit Product

La route fournit `:id` et l'audience. Un `forkJoin` charge le produit, sa Taxonomy et les taxes, puis `setProduct()` alimente le formulaire avec des quantités compactées.

```text
route :id
  → GET Product + Taxonomy + taxes
  → patchValue sans émission parasite
  → modification utilisateur
  → PATCH avec expected_updated_at
  → retour à la liste
```

Les catégories, sous-catégories ou taxes historiques inactives restent visibles si elles sont déjà attachées au produit. L'Edit distingue l'erreur 404, le conflit de version `stale_product` et le conflit de prix promotionnel.

| Aspect | Create | Edit |
|---|---|---|
| Données initiales | Valeurs vides, seuil `0`, actif | Détail serveur |
| Référence | Générée par le serveur | Lecture seule |
| Endpoint | POST collection | PATCH ressource |
| Concurrence | Pas de version préalable | `expected_updated_at` |
| État actif | Dans la création | Action dédiée sur la liste |
| Image | Pas de gestion dans Create | Import, remplacement, suppression |
| Navigation succès | Liste + `productCreated` | Liste + `productUpdated` |

## 9. Audience et publication

`CatalogAudience` accepte exactement `INDIVIDUAL` et `COMPANY`. Toute autre valeur d'URL retombe de façon déterministe sur `INDIVIDUAL`. Le helper fournit aussi les libellés « Particuliers » et « Entreprises ».

Le template Edit expose une nuance importante : nom, caractéristiques, TVA, image et stock sont communs ; classification, prix, promotion et état appartiennent à la publication du catalogue sélectionné.

```text
Admin choisit une audience
        ↓
customer_type envoyé à l'API
        ↓
publication du catalogue concerné
        ↓
catalogue Shop approprié
```

Angular transmet le contexte ; le backend décide de la validité et de la visibilité finales. La visibilité Shop est approfondie dans [DOC-F](DOC-F-catalogue-et-composants-shop.md).

## 10. Unités et Package V2

Les unités **vendables** proposées à la création et pour toute nouvelle modification sont :

- `PIECE` ;
- `COLIS` ;
- `BOUTEILLE` ;
- `KG`.

`G`, `L` et `ML` ne sont pas vendables dans le formulaire actuel. Elles restent autorisées comme unités descriptives du contenu, avec les quatre unités précédentes. Edit sait aussi afficher une ancienne unité vendue, mais rend le formulaire invalide tant qu'elle n'est pas migrée vers une unité actuelle.

| Aspect | Ancienne donnée lisible | Product Package V2 actuel |
|---|---|---|
| Unité vendue | Peut encore contenir `G`, `L` ou `ML` | `PIECE`, `COLIS`, `BOUTEILLE`, `KG` |
| Lecture Edit | Valeur historique conservée et signalée | Valeur proposée dans le select |
| Nouvelle sauvegarde | Migration vers une unité actuelle requise | Autorisée si tout le formulaire est valide |
| Historique Order | Conservé dans ses snapshots | Ne sert pas à recalculer une ancienne ligne |

| Champ | Sens UI actuel |
|---|---|
| `unit` | Unité vendue |
| `unit_quantity` | Quantité d'unités dans le conditionnement |
| `unit_content_value` | Valeur du contenu |
| `unit_content_unit` | Unité associée au contenu ; les deux champs forment une paire |
| `weight_kg` | Poids d'un conditionnement, obligatoire pour `KG` |

Pour `KG`, le prix est libellé « Prix HT par kg » et `weight_kg` sert à décrire le poids d'un conditionnement. Pour les unités discrètes, le prix est libellé par pièce, colis ou bouteille. Les quantités acceptent au maximum trois décimales dans le contrat de formulaire actuel ; l'autorité métier finale reste le backend.

Les snapshots Orders historiques et leur version de pricing sont une autre préoccupation, étudiée dans DOC-J. Un formulaire Product actuel ne doit pas être utilisé pour réinterpréter une ancienne ligne de commande.

## 11. Prix, TVA, origine et caractéristiques

Le prix du formulaire est saisi en CHF, par exemple `12.50`, puis `parseExactCHFCents()` produit `1250`. Les listes réaffichent ce nombre de centimes avec le formatter CHF Admin.

La TVA est choisie via `tax_category_id`. Les taux ne sont pas codés en dur dans le formulaire : `taxCategories()` charge les catégories et leur taux depuis l'API. Product référence ainsi une Tax Category ; le calcul de facture reste hors de ce chapitre.

`origin` est une chaîne facultative de 100 caractères. Elle est affichée dans la liste lorsqu'elle existe. Le seul autre texte descriptif libre du Product est `detail`, facultatif et limité à 255 caractères. Le frontend actuel n'ajoute ni allergènes, ni nutrition, ni description longue.

## 12. Image produit

La gestion d'image se trouve uniquement dans Edit.

```mermaid
flowchart LR
  F[Fichier utilisateur] --> V[Validation JPEG/PNG ≤ 5 Mio]
  V --> U[PUT multipart /admin/products/id/image]
  U --> D[Détail Product actualisé]
  D --> P[Preview imageUrl?v=updatedAt]
```

Le navigateur accepte JPEG et PNG et rejette localement un fichier supérieur à 5 Mio. `productImageUrl()` ajoute `updatedAt` comme paramètre de version afin d'éviter une image obsolète en cache.

Une image personnalisée peut être remplacée. Sa suppression appelle DELETE, recharge le Product, puis affiche l'image par défaut. Le dialogue de confirmation piège le focus et le restaure. Le frontend mappe les erreurs de format et de taille vers des messages contrôlés.

La suppression de l'image ne supprime pas le Product. Le frontend actuel ne propose aucune suppression de Product.

## 13. Tests Products représentatifs

- la liste teste audience dans l'URL, filtres, pagination, stock nul/zéro, Taxonomy inactive et activation optimiste ;
- Create teste le parsing exact CHF, les lookups actifs, les chaînes de quantité, les unités Package V2 et le poids KG ;
- Edit teste le préremplissage, le conflit de version, l'ancienne unité, l'upload, la suppression d'image, le focus et les erreurs ;
- le service teste les filtres, identifiants exacts, création, détail, activation, recherche enrichie de stock, multipart et URL versionnée ;
- les helpers testent les deux audiences et le formatage des quantités.

## 14. Inventaire Taxonomy

| Fichier | Type | Responsabilité | Utilisé par | Utilise | Tests |
|---|---|---|---|---|---|
| `pages/taxonomy/admin-taxonomy.ts` | Page | Hiérarchie, dialogues, mutations et ordre | Route Taxonomy | API, audience, CDK focus | `admin-taxonomy.spec.ts` |
| `pages/taxonomy/admin-taxonomy.html` | Template | Cartes catégories/sous-catégories et actions | Page | Signals/computed | Même spec |
| `data-access/admin-taxonomy-api.models.ts` | Modèles | Category, Subcategory et inputs | Service/page | IDs/timestamps chaînes | Service spec |
| `data-access/admin-taxonomy-api.mapper.ts` | Mapper strict | Valide enveloppes, clés et IDs canoniques | Service | DTO inconnus | Service spec |
| `data-access/admin-taxonomy-api.service.ts` | Service | CRUD et réordonnancement | Page Taxonomy | `HttpClient` | `admin-taxonomy-api.service.spec.ts` |

## 15. Category, Subcategory et page Taxonomy

Une `AdminCategory` contient `id`, `name`, `active`, `createdAt`, `updatedAt`. Une `AdminSubcategory` ajoute `categoryId`. L'ordre n'est pas exposé comme champ dans ces modèles : l'ordre des tableaux retournés par l'API est l'ordre autoritaire adopté par la page.

La page charge en parallèle toutes les catégories et sous-catégories de l'audience, puis construit une hiérarchie. Une sous-catégorie orpheline fait échouer la vue au lieu d'afficher une arborescence partielle trompeuse.

Fonctions réelles :

- créer, renommer, activer/désactiver et supprimer une catégorie ;
- créer, modifier, déplacer vers un parent actif, activer/désactiver et supprimer une sous-catégorie ;
- monter ou descendre chaque élément avec des boutons ;
- commuter entre les catalogues Individual et Company.

La création d'une sous-catégorie est désactivée sous une catégorie inactive. Les formulaires utilisent un nom, l'état actif et, pour une sous-catégorie, son parent. `expected_updated_at` protège update, toggle et delete contre les modifications concurrentes.

## 16. API Taxonomy

| Méthode | HTTP et endpoint | Request | Response | Tests |
|---|---|---|---|---|
| `listCategories` | GET `/admin/categories` | customer_type | catégories ordonnées | mapping strict |
| `createCategory` | POST `/admin/categories` | name, active | catégorie | contrat exact |
| `updateCategory` | PUT `/admin/categories/{id}` | name, active, version | catégorie | version opaque |
| `deleteCategory` | DELETE `/admin/categories/{id}` | version dans body | vide | conflit in-use |
| `reorderCategories` | PUT `/admin/categories/order` | tous les IDs | ordre serveur | séquence complète |
| `listSubcategories` | GET `/admin/subcategories` | customer_type | sous-catégories | mapping parent |
| `createSubcategory` | POST `/admin/subcategories` | parent, name, active | sous-catégorie | contrat exact |
| `updateSubcategory` | PUT `/admin/subcategories/{id}` | parent, name, active, version | sous-catégorie | erreurs métier |
| `deleteSubcategory` | DELETE `/admin/subcategories/{id}` | version dans body | vide | conflit in-use |
| `reorderSubcategories` | PUT `/admin/subcategories/order` | parent + IDs frères | ordre serveur | frères uniquement |

Le frontend demande la suppression ; le backend décide si la ressource encore utilisée peut être supprimée. La page traduit notamment les doublons, parents inactifs, ressources utilisées et versions périmées en messages compréhensibles.

Après réordonnancement, la page adopte la réponse autoritaire. En cas de conflit, elle recharge les deux ressources. Les tests couvrent aussi les limites premier/dernier élément, l'isolation des audiences et la restauration du focus des dialogues.

## 17. Inventaire Stock

| Fichier | Type | Responsabilité | Utilisé par | Utilise | Tests |
|---|---|---|---|---|---|
| `pages/stock/admin-stock.ts` | Page | Liste, filtres et ajustement | `/admin/stock` | Stock API, quantity helper | `admin-stock.spec.ts` |
| `pages/stock-movements/admin-stock-movements.ts` | Page | Historique filtrable | `/admin/stock/movements` | Movements API, route | page spec |
| `data-access/admin-stock-api.models.ts` | Modèles | Stock courant et adjustment | Stock API/page | Chaînes exactes | service spec |
| `data-access/admin-stock-api.mapper.ts` | Mapper | Valide page et quantités | Stock service | DTO | service spec |
| `data-access/admin-stock-api.service.ts` | Service | Liste et adjustment | Stock page | HTTP | service spec |
| `data-access/admin-stock-movements-api.*` | DTO/mapper/service | Historique et filtres | Movements page | HTTP | service + mapper specs |
| `shared/product-quantity-display.ts` | Helper | Présentation compacte | Stock et autres pages | Chaînes | helper spec |

## 18. Stock courant et seuil

Product décrit ce qui est vendu. Stock décrit la quantité disponible maintenant. StockMovement conserve la cause et l'historique d'une variation.

```text
Product
  ↓
Current Stock : état actuel
  ↓
StockMovement : événement historique
```

La page Stock propose recherche par nom/référence, filtre « Tous/Critiques », pagination de 40 éléments et paramètres d'URL `q`, `critical`, `page`. Chaque ligne affiche référence, nom, unité, quantité actuelle, seuil, état et action Ajuster.

`quantity: null` signifie « Stock non renseigné » ; `0.000` est un vrai zéro. La distinction est conservée jusqu'au body d'ajustement via `expected_quantity`.

Les quantités sont des chaînes décimales exactes avec au maximum trois décimales. `compactProductQuantity()` retire seulement les zéros décimaux inutiles : `10.000` devient `10`, `1.500` devient `1.5`. Le stock métier n'est pas transformé. La page Stock utilise le compacteur et affiche l'unité séparément ; d'autres vues Admin utilisent `formatProductQuantity()` quand elles ont besoin du libellé et du pluriel complets.

Ainsi, le formatter partagé peut présenter `0.000 PIECE` comme `0 PIECE`, `10.000 PIECE` comme `10 PIECES` et `1.500 KG` comme `1.5 KG`, sans modifier la chaîne reçue ni la valeur persistée.

`critical` arrive de l'API. Angular ne recalcule pas ce statut en comparant lui-même stock et seuil. Le Dashboard affiche un compteur et une courte liste de stocks critiques avec un lien vers `/admin/stock?critical=true`.

## 19. API et ajustement Stock

| Méthode | HTTP | Endpoint | Request/query | Résultat |
|---|---|---|---|---|
| `AdminStockApiService.list` | GET | `/admin/stock` | page, limit, q, critical | page de stocks |
| `adjustStock` | POST | `/admin/stock/{productId}/adjust` | quantity, expected_quantity, movement_type | stock actualisé |
| `AdminStockMovementsApiService.list` | GET | `/admin/stock/movements` | page, limit, type, product_id, q | page de mouvements |

L'ajustement saisit le **nouveau stock total**, pas un delta. L'utilisateur choisit un motif. Angular vérifie la forme décimale et le sens attendu :

| Motif d'ajustement | Validation UX |
|---|---|
| `RECEIPT` | le total augmente |
| `RETURN` | le total augmente |
| `LOSS` | le total diminue |
| `ADJUSTMENT` | le total est différent |

```mermaid
flowchart TD
  A[Admin saisit total + motif] --> V[Validation Angular]
  V --> H[POST avec expected_quantity]
  H --> B[Backend transactionnel]
  B --> S[Stock courant]
  B --> M[StockMovement]
  S --> R[Reload]
```

Un HTTP 409 indique que le stock a changé entre-temps : la page recharge la valeur autoritaire. Angular ne garantit ni disponibilité ni atomicité ; DOC-J montre la même frontière lors de l'ajout d'une ligne à une commande.

## 20. Historique des mouvements

La page historique filtre par type, produit, recherche et page. Elle affiche les quantités avant/après, calcule un delta d'affichage exact en milli-unités avec `bigint`, montre le motif, l'acteur, la date et éventuellement un lien vers la commande.

| Type réel | Libellé UI | Sens habituel affiché |
|---|---|---|
| `RECEIPT` | Réception | entrée |
| `SALE` | Vente | sortie |
| `ADJUSTMENT` | Ajustement | selon avant/après |
| `LOSS` | Perte | sortie |
| `RETURN` | Retour | entrée |
| `REPLACEMENT` | Remplacement | sortie liée au remplacement |

Le signe affiché vient de `quantity_after - quantity_before`, pas d'une supposition basée uniquement sur le type. Le stock courant n'est pas recalculé côté Angular en rejouant l'historique.

Les tests Stock couvrent zéro contre absence, filtres URL, grands totaux, dialogue accessible, sens des motifs, double soumission, conflit optimiste et focus. Les tests Movements couvrent tous les types, deltas signés, acteur, commande, filtres, erreurs et `REPLACEMENT`.

## 21. Inventaire Promotions

| Fichier | Type | Responsabilité | Utilisé par | Utilise | Tests |
|---|---|---|---|---|---|
| `pages/promotions/admin-promotions.ts` | Page/dialogue | Liste, filtres, create/edit/disable | `/admin/promotions` | Promotions API, Products API | `admin-promotions.spec.ts` |
| `pages/promotions/admin-promotions.html` | Template | Table/cartes et formulaire | Page | DatePipe, Material, CDK | même spec |
| `data-access/admin-promotions-api.models.ts` | DTO/modèles | États, projection liste et écriture | Mapper/page | Audience | specs mapper/service |
| `data-access/admin-promotions-api.mapper.ts` | Mapper strict | Valide promotion présente/absente | Service | Dates et centimes | mapper spec |
| `data-access/admin-promotions-api.service.ts` | Service | list/create/update/disable | Page | HTTP | service spec |

## 22. Promotions List et modèle

Une promotion ne remplace pas le prix normal du Product dans le modèle Angular. La projection liste contient le prix normal, puis une `promotion` nullable.

Les champs importants d'une promotion sont : ID, Product ID/référence/nom, prix normal HT, prix promotionnel HT, quantité minimale éventuelle, actif, début, fin, statut, effective, dates de création et mise à jour.

Les statuts réels sont `EFFECTIVE`, `SCHEDULED`, `EXPIRED`, `INACTIVE`; `NONE` existe seulement dans la projection liste d'un Product sans promotion. Le mapper refuse une ligne `NONE` qui contiendrait malgré tout des données de promotion.

La page propose audience, recherche, état et pagination. Elle affiche les Products publiés même sans promotion, ce qui permet de lancer Create depuis leur ligne. Les états de chargement, erreur, vide et total sont séparés.

## 23. API Promotions

| Méthode service | HTTP | Endpoint | Body/query | Mapping |
|---|---|---|---|---|
| `list` | GET | `/admin/promotions` | page, limit, q, status, customer_type | page + promotions nullables |
| `create` | POST | `/admin/promotions` | product_id, prix, seuil, actif, dates | `mapAdminPromotion` |
| `update` | PATCH | `/admin/promotions/{id}` | prix, seuil, actif, dates | `mapAdminPromotion` |
| `disable` | POST | `/admin/promotions/{id}/disable` | body vide | vide |

Il n'existe pas de DELETE promotion dans ce service. La désactivation conserve l'enregistrement et son historique d'état.

## 24. Create, Edit, seuil et dates

```mermaid
flowchart TD
  A[Admin ouvre le dialogue] --> P[Choix Product]
  P --> T[Standard ou seuil]
  T --> C[Prix final HT]
  C --> D[Début/fin facultatifs]
  D --> V[Validation]
  V --> H[POST ou PATCH]
  H --> R[Reload de la liste]
```

Create recherche un Product actif via `AdminProductsApiService.search()` et transmet son ID. Edit verrouille visuellement le contexte Product et modifie la promotion existante.

Le prix accepte un montant CHF à deux décimales au maximum, doit être positif et inférieur au prix normal. Le mode `THRESHOLD` ajoute `minimum_quantity`, entier strictement positif ; le mode standard envoie `null`. La preview adapte le libellé à `PIECE`, `COLIS`, `BOUTEILLE` ou `KG`.

Les champs `datetime-local` sont convertis avec `new Date(value).toISOString()`. À la lecture, le mapper crée des `Date` et le `DatePipe` affiche `dd.MM.yyyy HH:mm` dans le fuseau local du navigateur. Les dates sont facultatives ; aucune règle de cutoff n'est introduite ici.

Create et Edit utilisent le même dialogue. Edit préremplit prix, mode, seuil, actif et période. Les erreurs 409, 400 et 422 reçoivent des messages contrôlés. Disable demande une confirmation native, appelle l'endpoint dédié puis recharge.

Un record peut exister sans être effectif : il peut être programmé, expiré ou inactif. `effective` et `status` viennent de l'API. Le frontend ne détermine pas le prix autoritaire de Checkout. [DOC-F](DOC-F-catalogue-et-composants-shop.md) explique l'affichage du prix effectif côté Shop.

Les tests Promotions couvrent audience, layout, périodes, absence de promotion, create/edit, promotions standard et à seuil, payload exact, previews par unité, focus, erreurs, mapping des dates et incohérences de statut.

## 25. Relations entre domaines

### Taxonomy vers Product

```text
Taxonomy API
  → catégories actives
  → sous-catégories actives du parent
  → Product Form
  → category_id + subcategory_id
  → Product API
```

Edit conserve les classifications historiques inactives afin qu'un produit reste lisible. Le backend valide la relation finale.

### Product vers Stock

`AdminProductSummary.stockQuantity` et `AdminProductOption.stockQuantity` sont des projections enrichies. Elles permettent d'afficher ou de filtrer sans lancer un appel Stock par ligne. Les mutations de stock passent néanmoins par `AdminStockApiService`.

Dans Order Detail, `search()` retourne déjà `stockQuantity`. La page peut masquer les produits sans stock avec une seule requête Products enrichie, au lieu d'un appel Stock par résultat : c'est l'évitement d'un N+1 HTTP. Le backend revérifie la quantité au moment de la mutation.

### Product vers Promotion

```text
Product normal price
  → Promotion nullable pour une audience
  → status/effective calculés par le backend
  → projection catalogue
  → affichage Shop
```

La liste Products expose un résumé `promotionStatus`; la page Promotions porte les opérations détaillées.

## 26. Tableau global des services

| Domaine | Service | Endpoints principaux | Pages | Modèles/mapper | Tests |
|---|---|---|---|---|---|
| Products | `AdminProductsApiService` | `/admin/products`, image, publications | List/Create/Edit | models + mapping service | service/pages |
| Taxonomy | `AdminTaxonomyApiService` | categories, subcategories, order | Taxonomy | models + mapper strict | service/page |
| Stock | `AdminStockApiService` | `/admin/stock`, adjust | Stock | stock models/mapper | service/page |
| Movements | `AdminStockMovementsApiService` | `/admin/stock/movements` | History | movement models/mapper | service/page/mapper |
| Promotions | `AdminPromotionsApiService` | `/admin/promotions`, disable | Promotions | promotion models/mapper | service/page/mapper |

## 27. Tableau des formulaires

| Formulaire | Domaine | Action | Validations principales | API |
|---|---|---|---|---|
| Product Create | Products | Create | nom, classification, prix, TVA, unité, poids KG, seuil | POST Product |
| Product Edit | Products | Edit | mêmes données + version ; référence readonly | PATCH Product |
| Image | Products | Upload/delete | PNG/JPEG, 5 Mio | PUT/DELETE image |
| Publication existante | Products | Publish | Product, classification, prix positif | POST publication |
| Category/Subcategory | Taxonomy | Create/Edit | nom Unicode, actif, parent | POST/PUT taxonomy |
| Stock Adjustment | Stock | Action | total exact, motif, direction, version de quantité | POST adjust |
| Promotion | Promotions | Create/Edit | Product, prix inférieur au normal, seuil entier, dates | POST/PATCH promotion |

## 28. Tableau des helpers

| Helper | Domaine | Responsabilité | Tests |
|---|---|---|---|
| `catalogAudience()` | Products/Taxonomy/Promotions | Normalise le query parameter | valeurs/fallback |
| `catalogAudienceLabel()` | mêmes domaines | Libellé Particuliers/Entreprises | deux audiences |
| `compactProductQuantity()` | Products/Stock | Retire les zéros inutiles sans changer la valeur | décimales/invalides |
| `formatProductQuantity()` | Quantités Admin | Ajoute unité et pluriel | unités discrètes/mesurées |
| `parseExactCHFCents()` | Product Create/Edit | CHF texte vers centimes exacts | syntaxe/limites |
| mapper Taxonomy | Taxonomy | Vérifie enveloppes, clés et IDs | réponses invalides |
| mappers Stock/Promotion | Stock/Promotions | Valident les projections HTTP | null, dates, statuts |

## 29. Flux de données

### Product

```mermaid
flowchart TD
  A[Admin] --> P[Product Page/Form]
  P --> S[AdminProductsApiService]
  S --> H[HTTP API]
  H --> D[DTO]
  D --> M[Mapper]
  M --> U[Admin Product model]
  U --> P
```

### Stock

```mermaid
flowchart TD
  A[Admin] --> P[Stock Page]
  P --> S[Stock API]
  S --> C[Current Stock]
  C --> D[Adjustment dialog]
  D --> S
  S --> M[Movement persisted by backend]
  S --> R[Reload current stock]
```

### Promotion

```mermaid
flowchart TD
  A[Admin] --> F[Promotion Form]
  F --> S[Promotion API]
  S --> P[Promotion record]
  P --> C[Catalogue projection]
  C --> H[Shop display]
```

Il n'existe pas d'appel direct de la page Admin vers le Shop : les deux lisent des projections backend adaptées.

## 30. Comment lire un Product Form

1. Partir de la route et de `customer_type`.
2. Identifier les dépendances API chargées avant le formulaire.
3. Lire les `FormControl` et leurs validators.
4. Vérifier comment catégorie et sous-catégorie sont liées.
5. Séparer unité vendue et description du conditionnement.
6. Suivre le prix texte jusqu'aux centimes.
7. Repérer les propriétés communes et celles de la publication.
8. Lire la construction du request body.
9. Terminer par les chemins succès, conflit et erreur.

Cette méthode évite de déduire le contrat d'après le template seul.

## 31. Exercices

1. Pourquoi `stock_quantity` dans `AdminProductSummary` ne fait-il pas du Stock une propriété métier de Product ?
2. Pourquoi Edit conserve-t-il une catégorie inactive déjà sélectionnée ?
3. Quelle différence existe entre une promotion `SCHEDULED` et une promotion `EFFECTIVE` ?
4. Pourquoi l'ajustement de stock transmet-il `expected_quantity` ?
5. Où ajouteriez-vous une nouvelle unité vendable, et quelles validations devriez-vous relire ?

### Corrigé indicatif

1. C'est une projection de lecture enrichie ; les mutations Stock ont leur service propre.
2. Pour rendre l'historique éditable sans masquer sa classification actuelle.
3. Les deux records existent, mais seule la seconde est applicable maintenant selon l'API.
4. Pour détecter une modification concurrente avant d'écraser le stock.
5. Dans le contrat backend d'abord, puis les constantes, validators, libellés, previews, mappers et tests frontend.

## 32. Points à retenir

- Taxonomy, Product, Stock et Promotion sont liés mais restent des domaines distincts.
- L'audience sélectionne une publication `INDIVIDUAL` ou `COMPANY`.
- Les unités vendables actuelles sont `PIECE`, `COLIS`, `BOUTEILLE`, `KG`.
- Les quantités et IDs exacts restent des chaînes aux frontières HTTP.
- Le stock courant ne se déduit pas dans Angular de l'historique des mouvements.
- Une promotion existante n'est pas nécessairement effective.
- Les projections enrichies évitent les appels N+1 sans déplacer l'autorité métier.
- Angular guide l'utilisateur ; les transactions et invariants définitifs appartiennent au backend.
