# DOC-F — Catalogue et composants Shop

## Objectifs

Ce chapitre suit une fonctionnalité Angular complète : l'utilisateur ouvre `/shop`, FoodShop
charge les catégories et les produits autorisés, puis affiche chaque produit avec son prix, son
conditionnement, son image et une saisie de quantité.

```text
/shop
  → routing et CatalogGatePage
  → CatalogPage
  → CatalogState
  → CatalogApiService
  → HttpClient
  → API Go
  → DTO JSON
  → mapper
  → modèles frontend
  → CatalogState
  → composants du catalogue
  → saisie de quantité
  → CartState
```

Le fonctionnement interne du panier, du contexte Company et du checkout sera étudié dans DOC-G.
Ici, nous nous arrêtons à la frontière où une quantité valide est transmise à `CartState`.

Le code audité correspond au commit :

```text
3e466a0b77bde4a8ed7589b34352232643a0f6f5
docs(angular): explain signals rxjs and state management
```

## 1. Inventaire et ordre de lecture

Le tableau est ordonné pour qu'un débutant puisse suivre le flux, de la route jusqu'aux helpers.

| Fichier | Type | Responsabilité | Appelé par | Appelle ou utilise | Tests associés |
|---|---|---|---|---|---|
| [`app.routes.ts`](../../client/src/app/app.routes.ts) | Routing racine | Protège et charge paresseusement `/shop` | Router Angular | `shopGuard`, `SHOP_ROUTES` | `app.routes.spec.ts` |
| [`shop.routes.ts`](../../client/src/app/modules/shop/shop.routes.ts) | Routing Shop | Associe le chemin vide à la porte Catalogue et fournit `CatalogState` | Route racine `/shop` | `CatalogGatePage`, `CatalogState` | couvert par specs de routing/application |
| [`catalog-gate.ts`](../../client/src/app/modules/shop/pages/catalog-gate/catalog-gate.ts) et [HTML](../../client/src/app/modules/shop/pages/catalog-gate/catalog-gate.html) | Page/porte | Attend contexte Employee ou ouverture Company avant de créer le Catalogue | Router | session, contexte, statut, `CatalogState`, `CatalogPage` | [`catalog-gate.spec.ts`](../../client/src/app/modules/shop/pages/catalog-gate/catalog-gate.spec.ts) |
| [`catalog.ts`](../../client/src/app/modules/shop/pages/catalog/catalog.ts) et [HTML](../../client/src/app/modules/shop/pages/catalog/catalog.html) | Page/container | Orchestre recherche, catégories, produits, drawer et chargement infini | `CatalogGatePage` | `CatalogState`, `CartState`, composants enfants | [`catalog.spec.ts`](../../client/src/app/modules/shop/pages/catalog/catalog.spec.ts) |
| [`catalog-state.ts`](../../client/src/app/modules/shop/state/catalog-state.ts) | State de feature | Conserve filtres, résultats, pagination, loading et erreurs | Gate et page | `CatalogApiService`, `ShopStatusService` | [`catalog-state.spec.ts`](../../client/src/app/modules/shop/state/catalog-state.spec.ts) |
| [`catalog-api.service.ts`](../../client/src/app/modules/shop/data-access/catalog-api.service.ts) | Data access | Construit les GET et leurs paramètres | `CatalogState` | `HttpClient`, mapper | [`catalog-api.service.spec.ts`](../../client/src/app/modules/shop/data-access/catalog-api.service.spec.ts) |
| [`catalog-api.models.ts`](../../client/src/app/modules/shop/data-access/catalog-api.models.ts) | DTO | Décrit le contrat JSON en `snake_case` | Service et mapper | `CatalogProductUnit` | mapper/service specs |
| [`catalog-api.mapper.ts`](../../client/src/app/modules/shop/data-access/catalog-api.mapper.ts) | Mapper | Transforme catégories et produits DTO en modèles UI | `CatalogApiService` | modèles Catalogue | [`catalog-api.mapper.spec.ts`](../../client/src/app/modules/shop/data-access/catalog-api.mapper.spec.ts) |
| [`catalog.models.ts`](../../client/src/app/modules/shop/models/catalog.models.ts) | Modèles | Types consommés par le state et les composants | Toute la feature | aucun service | tests des consommateurs |
| [`category-navigation.ts`](../../client/src/app/modules/shop/pages/catalog/category-navigation/category-navigation.ts) et [HTML](../../client/src/app/modules/shop/pages/catalog/category-navigation/category-navigation.html) | Composant | Affiche catégories/sous-catégories et émet les choix | `CatalogPage` | inputs, outputs, icônes publiques | [`category-navigation.spec.ts`](../../client/src/app/modules/shop/pages/catalog/category-navigation/category-navigation.spec.ts) |
| [`product-row.ts`](../../client/src/app/modules/shop/pages/catalog/product-row/product-row.ts) et [HTML](../../client/src/app/modules/shop/pages/catalog/product-row/product-row.html) | Composant | Présente un produit, sa quantité, ses prix et son image | `CatalogPage` | helpers, `QuantityInput`, `Dialog` | [`product-row.spec.ts`](../../client/src/app/modules/shop/pages/catalog/product-row/product-row.spec.ts) |
| [`product-image-viewer.ts`](../../client/src/app/modules/shop/pages/catalog/product-image-viewer/product-image-viewer.ts) et [HTML](../../client/src/app/modules/shop/pages/catalog/product-image-viewer/product-image-viewer.html) | Composant dialog | Affiche une grande image et permet la fermeture | `CatalogProductRow` via CDK Dialog | `DIALOG_DATA`, `DialogRef` | [`product-image-viewer.spec.ts`](../../client/src/app/modules/shop/pages/catalog/product-image-viewer/product-image-viewer.spec.ts) |
| [`quantity-input.ts`](../../client/src/app/modules/shop/shared/quantity-input/quantity-input.ts) et [HTML](../../client/src/app/modules/shop/shared/quantity-input/quantity-input.html) | Composant partagé | Gère brouillon, validation et émission d'une quantité | `CatalogProductRow`, page Panier | `parseCartQuantity` | [`quantity-input.spec.ts`](../../client/src/app/modules/shop/shared/quantity-input/quantity-input.spec.ts) |
| [`cart-quantity.ts`](../../client/src/app/modules/shop/models/cart-quantity.ts) | Helper | Parse et canonicalise une quantité entière Package V2 | `QuantityInput`, `CartState`, stockage | `isPackageV2Unit` | [`cart-quantity.spec.ts`](../../client/src/app/modules/shop/models/cart-quantity.spec.ts) |
| [`package-v2.ts`](../../client/src/app/modules/shop/models/package-v2.ts) | Helpers | Détermine unités commandables, poids et libellés | Product Row, Panier, stockage | modèle Catalogue | tests via composants et modèles |
| [`shop-formatters.ts`](../../client/src/app/modules/shop/shared/shop-formatters.ts) | Helpers | Formate CHF et unité | Product Row et Panier | `Intl.NumberFormat` | [`shop-formatters.spec.ts`](../../client/src/app/modules/shop/shared/shop-formatters.spec.ts) |
| [`cart-state.ts`](../../client/src/app/modules/shop/state/cart-state.ts) | Frontière vers DOC-G | Reçoit produit + quantité et crée un snapshot de ligne | `CatalogPage` | quantité, Package V2, stockage | [`cart-state.spec.ts`](../../client/src/app/modules/shop/state/cart-state.spec.ts) |
| [`catalog.scss`](../../client/src/app/modules/shop/pages/catalog/catalog.scss), [`product-row.scss`](../../client/src/app/modules/shop/pages/catalog/product-row/product-row.scss) et styles enfants | Présentation | Responsive, sticky, drawer, grille et états visuels | Composants correspondants | CSS/CDK | assertions DOM et styles des specs |
| [`client/public/icons/categories`](../../client/public/icons/categories) | Assets | Douze SVG décoratifs de navigation | `CatalogCategoryNavigation` | fichiers statiques | validation SVG dans la spec navigation |

## 2. Le besoin métier

Le catalogue est la surface de commande du Shop :

```text
Utilisateur authentifié autorisé
  → ouvre /shop
  → passe la porte de contexte et d'horaires
  → voit les catégories publiées pour son audience
  → consulte ou recherche les produits visibles
  → saisit un nombre de conditionnements
  → la ligne du panier est ajoutée, modifiée ou supprimée
```

Le frontend présente le résultat autoritaire renvoyé par l'API. Il ne choisit pas quels produits
sont publiés pour une audience et ne recalcule pas le prix métier du catalogue.

## 3. Parcours global

```mermaid
flowchart TD
    R[Router /shop] --> G[shopGuard]
    G --> SR[SHOP_ROUTES]
    SR --> CG[CatalogGatePage]
    CG --> CP[CatalogPage]
    CP --> CS[CatalogState]
    CS --> AS[CatalogApiService]
    AS --> HC[HttpClient]
    HC --> GO[API Go]
    GO --> DTO[JSON DTO snake_case]
    DTO --> M[Mapper]
    M --> PM[CatalogProduct / CatalogCategory]
    PM --> CS
    CS --> CP
    CP --> CN[CategoryNavigation]
    CP --> PR[CatalogProductRow]
    PR --> QI[QuantityInput]
    QI --> CA[CartState]
```

Chaque étage a une responsabilité limitée : la route choisit, la gate autorise l'affichage, le
state orchestre, le service parle HTTP, le mapper adapte et les composants présentent.

## 4. La route `/shop` et la porte Catalogue

[`app.routes.ts`](../../client/src/app/app.routes.ts) associe `shopGuard` au préfixe `/shop`, puis
charge `SHOP_ROUTES` avec `loadChildren`. Le chemin vide des routes Shop correspond à l'URL
`/shop` :

```ts
{ path: '', component: CatalogGatePage, providers: [CatalogState] }
```

`CatalogState` est donc fourni au niveau de cette route. Une activation du catalogue obtient son
instance de state, distincte d'un service global `providedIn: 'root'`. Le détail du lazy loading
et des guards est expliqué dans [DOC-C](DOC-C-routing-lazy-loading-layouts.md) et
[DOC-D](DOC-D-auth-session-csrf-guards.md).

### 4.1 Pourquoi `CatalogGatePage` ?

La gate évite de créer `CatalogPage` tant que son contexte n'est pas prêt :

- USER Individual : entrée directe ;
- USER Company : entrée lorsque `ShopStatusService` vaut `open` ;
- EMPLOYEE Individual : entrée après sélection d'une Company ;
- Company fermée : message, accès au panier et bouton Actualiser ;
- contexte requis, chargement ou erreur : écran adapté.

Son effet transmet au state une clé de session et, pour un Employee, l'ID Company. Un changement
d'audience vide le catalogue précédent et invalide ses réponses en vol.

## 5. `CatalogPage`, le container

[`CatalogPage`](../../client/src/app/modules/shop/pages/catalog/catalog.ts) injecte :

- `CatalogState`, source du catalogue ;
- `CartState`, frontière d'ajout au panier ;
- `Overlay`, pour bloquer le scroll du document quand le drawer mobile est ouvert.

Elle conserve deux états UI locaux : `searchInput` et `expandedCategoryId`. `displayedProducts`
référence directement le signal readonly `state.products`.

```text
CatalogPage
├── ShopHeader
├── CatalogState
├── CartState
├── CatalogCategoryNavigation × 2
│   ├── mobile dans MatDrawer
│   └── desktop dans aside
├── CatalogProductRow × nombre de produits
└── IntersectionObserver
```

### 5.1 Cycle de vie

1. `ngOnInit` reprend les filtres du state et appelle `state.initialize()`.
2. `initialize` recharge catégories et première page de produits en parallèle.
3. `ngAfterViewInit` observe la sentinelle placée après la liste.
4. Une intersection à moins de 300 px de la zone visible appelle `loadNextPage` si nécessaire.
5. `ngOnDestroy` déconnecte l'observer et libère le blocage de scroll.

La page ne parle jamais directement à `HttpClient`.

## 6. Lire le template du Catalogue

Le template utilise la syntaxe de contrôle Angular moderne :

```html
@if (state.initialLoading()) { ... }

@for (product of displayedProducts(); track product.id) { ... }
```

`@if` rend une branche selon une valeur. `@for` crée une instance par produit ;
`track product.id` permet à Angular d'identifier les lignes stables lors d'un append ou d'un
remplacement.

Les crochets passent une valeur à une propriété ou à un input :

```html
[product]="product"
[quantity]="cart.lineFor(product.id)?.quantity ?? '0'"
```

Les parenthèses écoutent un événement ou un output :

```html
(quantityChanged)="cart.setQuantity(product, $event)"
```

`$event` est ici la quantité canonique émise par la ligne produit.

### 6.1 Les grandes zones du HTML

- zone sticky : `ShopHeader`, recherche et compteur « Affiché X sur Y » ;
- bouton mobile Catégories et `mat-drawer` accessible ;
- navigation desktop dans un `aside` ;
- région produits marquée avec `aria-busy` pendant le chargement initial ;
- états chargement, erreur, vide, liste et fin ;
- sentinelle invisible pour le chargement infini.

Le même composant de navigation est instancié en mobile et desktop. Le parent partage
`expandedCategoryId`, donc les deux vues représentent la même expansion.

## 7. `CatalogState` sous l'angle métier

[DOC-E](DOC-E-signals-rxjs-gestion-etat.md) explique signals, computed et générations. Ici, les
signaux représentent :

| Groupe | Données |
|---|---|
| Taxonomie | catégories, chargement, déjà chargé, erreur |
| Filtres | catégorie, sous-catégorie, texte recherché |
| Résultats | produits, page courante, total |
| Activité | chargement initial, page suivante |
| Erreurs | erreur produits |
| Contexte interne | clé de session et Company éventuelle |

`hasMore` compare le nombre de produits chargés avec le `total` décimal exact reçu comme string.
Le state valide ce total comme entier canonique avant de l'utiliser avec `BigInt`.

### 7.1 Déclencheurs réels

| Action | Conséquence |
|---|---|
| Entrée dans `CatalogPage` | recharge catégories et page 1 |
| Nouvelle catégorie | efface la sous-catégorie et recharge page 1 |
| Nouvelle sous-catégorie | recharge page 1 |
| Recherche différente après 250 ms | recharge page 1 |
| Effacer les filtres | remet catégorie, sous-catégorie et recherche à vide, puis recharge |
| Sentinelle visible | charge la page suivante sans effacer les produits actuels |
| Changement session/Company | remet complètement le state à zéro |
| Retry | recharge la première page si la liste est vide, sinon la page suivante |

Cliquer à nouveau sur « Tous les produits » quand aucun filtre n'est actif recharge volontairement
la liste. Une catégorie déjà sélectionnée sans sous-catégorie ne déclenche pas un doublon.

## 8. API Catalogue

| Méthode frontend | Endpoint | Query params possibles | DTO | Mapper | Consommateur |
|---|---|---|---|---|---|
| `getCategories(companyId?)` | `GET /catalog/categories` | `company_id` | `CatalogCategoriesResponseDto` | `catalogCategoriesFromDto` | `CatalogState.loadCategories` |
| `getProducts(query)` | `GET /catalog/products` | `company_id`, `category_id`, `subcategory_id`, `q`, `page`, `limit` | `CatalogProductsResponseDto` | `catalogProductPageFromDto` | chargements produits du state |
| chargement d'une image par le navigateur | `GET /catalog/products/{id}/image` via `image_url` | l'URL vient de l'API | bytes d'image/placeholder | aucun mapper Angular | balise `<img>` |

Les paramètres sont construits avec `HttpParams`. Une valeur optionnelle absente ou une recherche
vide est omise. `page` et `limit` doivent être des entiers finis avant même l'émission HTTP.

### 8.1 Exemple de requête

Pour un Employee dans la Company `9007199254740993`, une catégorie `10`, une sous-catégorie `11`
et la recherche `tomate`, la page 1 construite par le code peut être :

```text
/catalog/products?company_id=9007199254740993&category_id=10&subcategory_id=11&q=tomate&page=1&limit=40
```

Ces paramètres appartiennent à l'API HTTP. Le Catalogue ne recopie pas ses filtres dans les query
params du Router Angular.

Il n'existe aucun paramètre de tri dans `CatalogProductQuery` et aucune commande de tri dans l'UI.
Le frontend conserve l'ordre de l'API.

## 9. Du DTO au modèle frontend

Le DTO reproduit les noms JSON du backend :

```ts
interface CatalogProductDto {
  id: string;
  category_id: string;
  price: {
    normal_net_cents: number;
    effective_net_cents: number;
    vat_rate: string;
    is_promotional: boolean;
  };
  promotion_offer: CatalogPromotionOfferDto | null;
  unit: CatalogProductUnit;
  weight_kg: string | null;
  available: boolean;
  image_url: string;
  has_image: boolean;
}
```

Le modèle utilisé par les composants adopte les conventions TypeScript :

| DTO backend | Modèle frontend |
|---|---|
| `category_id` | `categoryId` |
| `normal_net_cents` | `price.normalNetCents` |
| `promotion_offer.minimum_quantity` | `promotionOffer.minimumQuantity` |
| `weight_kg` | `weightKg` |
| `image_url` | `imageUrl` |
| `has_image` | `hasImage` |

Les IDs et le total restent des strings afin de ne pas perdre les entiers PostgreSQL supérieurs à
`Number.MAX_SAFE_INTEGER`. Les centimes produit sont des `number` sûrs selon le contrat API ; le
taux de TVA et les valeurs décimales restent des strings exactes.

### 9.1 Ce que le mapper valide réellement

Le type donné à `HttpClient.get<T>()` aide TypeScript à la compilation ; il ne valide pas à lui
seul le JSON reçu. Le mapper actuel effectue une validation runtime ciblée :

- `has_image` doit être un booléen ;
- une offre de seuil doit avoir une quantité minimale entière positive ;
- ses prix finaux doivent être des entiers sûrs positifs ;
- son prix final net doit être inférieur au prix normal net.

Une incohérence lève `TypeError`, qui remonte comme erreur de l'Observable. Les catégories et les
autres champs sont principalement copiés et renommés ; le mapper n'est donc pas une validation
runtime exhaustive de chaque propriété.

## 10. Catégories et sous-catégories

Le modèle est hiérarchique :

```text
CatalogCategory[]
  └── CatalogCategory
      ├── id
      ├── name
      └── CatalogSubcategory[]
          ├── id
          └── name
```

`CatalogCategoryNavigation` reçoit tout son état du parent et émet seulement des intentions.

| Inputs | Outputs |
|---|---|
| catégories, loading, erreur | `retryRequested` |
| IDs catégorie/sous-catégorie sélectionnés | `allSelected` |
| ID de catégorie développée | `categorySelected` |
| identifiant de l'instance mobile/desktop | `subcategorySelected` |

Le composant ne connaît ni `CatalogState` ni l'API. Il conserve l'ordre reçu. Une table associe
certains noms métier à douze SVG publics ; un nom inconnu reçoit `generic-category.svg`. Les icônes
sont décoratives (`alt=""`, `aria-hidden`) et les libellés restent la source accessible.

### 10.1 `input()` et `output()`

FoodShop utilise l'API signal Angular :

```ts
readonly categories = input.required<readonly CatalogCategory[]>();
readonly categorySelected = output<CatalogCategory>();
```

Le parent fournit `[categories]="state.categories()"`. L'enfant lit `categories()` et appelle
`categorySelected.emit(category)`. Le parent écoute `(categorySelected)` et décide de modifier le
state. Les composants Catalogue étudiés ici n'utilisent pas les décorateurs historiques
`@Input()`/`@Output()`.

## 11. `CatalogProductRow`

Chaque produit est rendu par une directive-composant sur un véritable `<article>` :

```html
<article
  appCatalogProductRow
  [product]="product"
  [quantity]="cart.lineFor(product.id)?.quantity ?? '0'"
  (quantityChanged)="cart.setQuantity(product, $event)"
></article>
```

| Élément | Contrat |
|---|---|
| Input `product` | Modèle `CatalogProduct` complet |
| Input `quantity` | Quantité actuelle de cette ligne, ou `"0"` |
| Output `quantityChanged` | Quantité canonique validée |
| Computed | prix formatés, unité, commandabilité, poids, offre, cible quantité |
| État local | résultat de chargement de la miniature, référence du viewer ouvert |

Le composant affiche identité, référence, détail, prix, TVA, unité, poids et origine. Les données
optionnelles absentes deviennent `—`. Il ne connaît ni `CartState` ni `CatalogApiService` : il
réémet la quantité vers son parent.

### 11.1 Container et composants de présentation

| Composant | Type | Responsabilité | Connaît l'API ? | Connaît le State ? |
|---|---|---|---|---|
| `CatalogGatePage` | Container de contexte | Décider si le catalogue peut exister | Indirectement via services | Oui |
| `CatalogPage` | Container | Relier state, UI, observer et panier | Non | Oui |
| `CatalogCategoryNavigation` | Présentation | Afficher et émettre un choix | Non | Non |
| `CatalogProductRow` | Présentation enrichie | Afficher, valider quantité, ouvrir image | Non | Non |
| `QuantityInput` | Contrôle partagé | Gérer le brouillon et émettre | Non | Non |
| `ProductImageViewer` | Dialog de présentation | Afficher image/erreur et fermer | Non | Non |

Il n'existe pas de route Shop de fiche produit. La route `/catalog/products/{id}` n'existe pas
côté API de lecture non plus. La commande se fait directement depuis la ligne Catalogue :

```text
Catalogue → Product Row → QuantityInput → CartState
```

## 12. Saisie de quantité

Le Catalogue passe `[allowZero]="true"` à `QuantityInput`. Le contrôle utilise un champ texte avec
clavier numérique (`inputmode="numeric"`) afin de garder la maîtrise de la syntaxe.

| Saisie | Résultat réel |
|---|---|
| `1`, `2`, `10` | émission immédiate de la quantité canonique |
| `0003` | brouillon conservé pendant l'édition, émission `3`, affichage `3` au blur |
| `0`, `00`, `000` | émission `0`, donc suppression de la ligne par `CartState` |
| chaîne vide | aucun output ; le brouillon reste vide puis revient à la quantité engagée au blur |
| décimale comme `1.5` | aucune émission, message « Quantité entière requise. » |
| signe, espace, exposant, texte | aucune émission, message « Quantité invalide. » |
| plus de 9 chiffres | rejet |
| produit non commandable | champ désactivé et texte accessible « Produit indisponible » |

Le composant sépare `draftValue` de la quantité engagée. Une mise à jour externe ne détruit pas la
saisie en cours ; au blur, la valeur parent redevient l'autorité.

### 12.1 Unités historiques et Package V2

Le type `CatalogProductUnit` contient encore sept valeurs : `KG`, `G`, `L`, `ML`, `PIECE`,
`BOUTEILLE`, `COLIS`. Le contrat commandable actuel est plus étroit :

| Unité | Présente dans le type historique | Commandable Package V2 | Quantité |
|---|---:|---:|---|
| `PIECE` | oui | oui | nombre entier de pièces |
| `COLIS` | oui | oui | nombre entier de colis |
| `BOUTEILLE` | oui | oui | nombre entier de bouteilles |
| `KG` | oui | oui si `weightKg` est positif et valide | nombre entier de conditionnements |
| `G` | oui | non | input désactivé |
| `L` | oui | non | input désactivé |
| `ML` | oui | non | input désactivé |

Pour `KG`, `quantity = 2` signifie deux conditionnements. `weightKg` décrit le poids d'un
conditionnement ; le prix affiché reste par kg. Une quantité KG fractionnaire n'est plus acceptée.

## 13. Helpers de quantité, package et affichage

| Helper | Responsabilité | Entrée | Sortie | Tests |
|---|---|---|---|---|
| `parseCartQuantity` | Valider/canonicaliser un entier Package V2 | texte + unité | `{ canonical, milliUnits }` ou `null` | `cart-quantity.spec.ts`, `quantity-input.spec.ts` |
| `isPackageV2Unit` | Reconnaître les quatre unités actuelles | unité | booléen | specs modèles/composants |
| `packageWeightMilliKg` | Parser un poids kg positif à 3 décimales | string/null | milli-kg `bigint` ou `null` | specs Package V2 via usages |
| `isOrderablePackage` | Combiner unité et poids requis pour KG | unité + poids | booléen | Product Row, Catalogue, CartState |
| `formatMilliValue` | Afficher sans zéros décimaux inutiles | `bigint` milli | string | specs des consommateurs |
| `priceUnitLabel` | Libellé de base du prix | unité | `kg`, `pièce`, `colis`, `bouteille`… | Product Row specs |
| `packageQuantityLabel` | Résumer une quantité de panier | unité + quantité | libellé pluralisé | surtout DOC-G/Panier |
| `formatCHF` | Convertir des centimes sûrs en CHF fr-CH | `number` | string localisée | `shop-formatters.spec.ts` |
| `unitLabel` | Libellé court de l'unité | unité | string | formatter et component specs |

`milliUnits` est une représentation exacte interne partagée avec les calculs du panier. Le
Catalogue ne l'affiche pas directement.

## 14. Prix et promotions

L'API fournit quatre montants en centimes : net normal, net effectif, brut normal et brut effectif,
ainsi que le taux de TVA et `is_promotional`. Le Catalogue affiche les montants **HT** avec
`formatCHF`; il ne recalcule pas la TVA ni la règle de promotion.

### 14.1 Promotion standard

Quand `price.isPromotional` vaut `true` et qu'il n'y a pas d'offre à seuil :

- le prix normal net est présenté comme référence ;
- le prix effectif net est mis en avant ;
- un libellé « Promo » et des textes accessibles précisent la situation.

### 14.2 Rabais dès quantité

`promotionOffer` est séparé du prix actuellement applicable. Il contient :

- `minimumQuantity` ;
- `finalNetCents` ;
- `finalGrossCents`.

La ligne affiche « Dès N … », l'ancien prix net et le nouveau prix net. Les libellés accessibles
développent `cond.` en « conditionnement(s) ». La règle d'éligibilité et le calcul restent sous
l'autorité du backend.

## 15. Packaging affiché

Trois notions ne doivent pas être confondues :

- `unit` : unité de vente et de prix (`KG`, `PIECE`, `COLIS`, `BOUTEILLE`) ;
- `weightKg` : poids d'un conditionnement, obligatoire pour rendre un produit KG commandable ;
- `unitQuantity`, `unitContentValue`, `unitContentUnit` : métadonnées reçues dans le modèle, mais
  non utilisées par le Product Row actuel pour composer un libellé tel que « 24 × 330 ml ».

Le rendu actuel indique pour KG : « 1 conditionnement : 1.5 kg ». Pour les autres unités, un
`weightKg` éventuel est affiché comme poids ; sinon `—`.

## 16. Images produit et visionneuse

Le backend fournit `imageUrl` et `hasImage`. La balise `<img>` charge l'URL directement ; ce n'est
pas un appel `HttpClient` du service Catalogue.

Le cycle miniature est :

```text
Product Row reçoit imageUrl + hasImage
  → image lazy et décorative pendant le chargement
  → événement load
  → si hasImage=true : bouton « Agrandir… »
  → si hasImage=false : placeholder reste non interactif
  → événement error : image retirée, zone neutre
```

L'état de miniature mémorise aussi `productId` et `imageUrl`, afin qu'une erreur sur un ancien
produit ne contamine pas une nouvelle input réutilisant le composant.

### 16.1 `ProductImageViewer`

Le Product Row ouvre un CDK `Dialog` seulement si l'image réelle est chargée et aucune instance
n'est déjà ouverte. Les données sont injectées par `DIALOG_DATA`, pas fournies avec `input()` :

```ts
{ imageUrl: product.imageUrl, productName: product.name }
```

Le viewer ferme via `DialogRef`. Sa configuration fournit : rôle dialog, modalité ARIA, backdrop,
focus initial, restauration du focus et dimensions bornées. CDK assure fermeture par Escape ou
backdrop, piège de focus et blocage du scroll. Un échec de la grande image affiche un message neutre
et laisse le bouton de fermeture disponible.

## 17. Recherche, tri et chargement infini

### 17.1 Recherche

Chaque événement `input` met immédiatement à jour le signal local afin que le champ reste fluide,
puis appelle `CatalogState.setSearchQuery`. Le state applique un debounce de 250 ms et ignore une
valeur identique. Il n'existe aucune longueur minimale frontend.

Après acceptation :

```text
texte
  → q de l'API
  → produits vidés
  → page = 1
  → chargement initial
```

La page n'ajoute pas un second debounce. Le bouton × envoie une recherche vide. Effacer tous les
filtres remet aussi catégorie et sous-catégorie à `null`.

### 17.2 Tri

Le Catalogue n'offre aucun tri utilisateur et n'envoie aucun champ `sort`. Les catégories,
sous-catégories et produits sont rendus dans l'ordre de l'API ; l'append de pages déduplique les
IDs tout en conservant la première occurrence.

### 17.3 Infinite loading

```text
page 1, limite 40
  → produits affichés
  → sentinelle approche à 300 px
  → IntersectionObserver
  → loadNextPage
  → page courante + 1
  → append des nouveaux IDs
  → répétition tant que products.length < total
```

Une seule page suivante peut être en cours. Quand `hasMore` devient faux, l'UI affiche « Tous les
produits sont chargés. ».

## 18. Concurrence des requêtes Catalogue

Trois générations protègent le state : produits, catégories et contexte. Exemple :

```text
recherche "tom"       → requête A, génération 7
recherche "tomate"    → requête B, génération 8
B répond              → 8 est courante, réponse acceptée
A répond plus tard    → 7 n'est plus courante, réponse ignorée
```

Une recherche encore en debounce transporte aussi la génération de contexte. Après logout ou
changement de Company, elle ne peut pas réactiver un ancien filtre. Le state conserve un mécanisme
impératif de génération plutôt que `switchMap` pour ses appels produits.

## 19. Loading, vide et erreurs

| Situation | Affichage |
|---|---|
| Catégories en chargement | petit spinner « Chargement… » dans la navigation |
| Erreur catégories | message public et bouton Réessayer ; les produits ont leur propre cycle |
| Première page en chargement | grand état « Chargement du catalogue… » |
| Erreur initiale sans produit | message neutre et retry de la première page |
| Aucun produit | « Aucun produit trouvé. » et, si filtres actifs, bouton Effacer |
| Page suivante en chargement | spinner « Chargement de la suite… » sous la liste conservée |
| Erreur page suivante | produits déjà chargés conservés, message et retry |
| Fin | « Tous les produits sont chargés. » |

Les détails techniques de l'erreur ne sont jamais interpolés dans le HTML. Une erreur spécifique
`409 company_shop_closed` est transmise à `ShopStatusService.markClosed()` pour remettre la porte
Company dans son état autoritaire.

## 20. Audience et commandabilité

Le contexte envoyé dépend de l'identité :

- USER Individual : aucun `company_id` ;
- USER Company principal : aucun paramètre de sélection Employee ; l'identité backend détermine
  sa Company ;
- EMPLOYEE Individual : `CatalogGatePage` transmet la Company sélectionnée, puis le state ajoute
  son `company_id` aux lectures Catalogue.

Le backend reste l'autorité de visibilité. Le frontend utilise `available` et Package V2 pour
l'expérience locale : un produit n'est commandable que s'il est disponible, appartient aux quatre
unités actuelles et, pour KG, possède un poids de conditionnement valide.

```text
visible dans la réponse Catalogue
  ≠ garantie définitive qu'une commande sera acceptée
```

La validation du panier et le checkout revérifient les données côté API ; ils relèvent de DOC-G.

## 21. Du produit au panier

Le flux d'écriture est court :

```mermaid
flowchart LR
    U[Utilisateur saisit] --> Q[QuantityInput]
    Q -->|quantityChange| P[CatalogProductRow]
    P -->|quantityChanged| C[CatalogPage]
    C -->|setQuantity product + quantité| S[CartState]
```

`CartState` parse une seconde fois la quantité et vérifie disponibilité/package. Pour une quantité
positive, il construit un snapshot minimal : ID, référence, nom, unité, poids, quantité, URL image,
prix effectifs et statut promotionnel. Pour zéro, il supprime la ligne.

Ce snapshot permet au panier de conserver les informations présentées au moment de l'ajout sans
garder tout l'objet Catalogue. Sa persistance, sa revalidation et son calcul sont traités dans
DOC-G.

## 22. Tableaux de référence

### 22.1 Composants Catalogue

| Composant | Responsabilité | Inputs | Outputs | State utilisé | API directe ? | Spec |
|---|---|---|---|---|---:|---|
| `CatalogGatePage` | Porte contexte/statut | aucun | aucun | session, contexte, statut, Catalogue | Non | `catalog-gate.spec.ts` |
| `CatalogPage` | Container principal | contenu projeté | événements DOM/enfants gérés | Catalogue, panier | Non | `catalog.spec.ts` |
| `CatalogCategoryNavigation` | Navigation taxonomie | 7 inputs requis | 4 outputs | aucun service | Non | `category-navigation.spec.ts` |
| `CatalogProductRow` | Ligne produit | produit, quantité | quantité changée | aucun service | Non ; URL image navigateur | `product-row.spec.ts` |
| `QuantityInput` | Contrôle quantité | cible, quantité, allowZero | quantityChange | aucun service | Non | `quantity-input.spec.ts` |
| `ProductImageViewer` | Dialog grande image | données CDK injectées | fermeture via DialogRef | aucun service | Non | `product-image-viewer.spec.ts` |

### 22.2 Data access

| Service | Méthode | Endpoint | DTO | Mapper | Retour frontend | Consommateur |
|---|---|---|---|---|---|---|
| `CatalogApiService` | `getCategories` | `/catalog/categories` | `CatalogCategoriesResponseDto` | `catalogCategoriesFromDto` | `readonly CatalogCategory[]` | `CatalogState` |
| `CatalogApiService` | `getProducts` | `/catalog/products` | `CatalogProductsResponseDto` | `catalogProductPageFromDto` | `CatalogProductPage` | `CatalogState` |

## 23. Comment lire ces fichiers

### 23.1 Lire `CatalogPage`

1. Lire les imports pour repérer enfants et dépendances UI.
2. Repérer `inject(CatalogState)` et `inject(CartState)`.
3. Séparer state partagé et signals locaux.
4. Lire `ngOnInit`, puis `ngAfterViewInit` et `ngOnDestroy`.
5. Lire les méthodes comme des handlers d'événements.
6. Ouvrir le template et associer chaque `[input]` et `(output)`.
7. Repérer les deux navigations et la boucle des Product Rows.
8. Confirmer le comportement dans `catalog.spec.ts`.

Appliqué au code réel : la page initialise le state, relaie les filtres, gère le drawer et
l'IntersectionObserver, puis transmet une quantité au panier. Elle ne construit aucune requête.

### 23.2 Lire un composant enfant

Pour `CatalogProductRow` :

1. `product` et `quantity` entrent ;
2. `quantityChanged` sort ;
3. les `computed` préparent l'affichage ;
4. le HTML rend les cellules ;
5. `QuantityInput` traduit la saisie en output ;
6. la ligne réémet, sans muter le panier.

### 23.3 Lire le mapper

1. Partir du DTO en `snake_case`.
2. Suivre le renommage vers le modèle en camelCase.
3. Repérer les propriétés imbriquées comme `price` et `promotionOffer`.
4. Identifier les validations runtime explicites.
5. Ne pas attribuer au mapper des validations qu'il n'effectue pas.
6. Lire les specs de grandes valeurs, valeurs nulles et offres incohérentes.

## 24. Tests du Catalogue

| Famille | Ce qu'elle verrouille notamment |
|---|---|
| `CatalogGatePage` | Company fermée/ouverte, Employee context, Individual, composition |
| `CatalogPage` | structure, responsive/drawer, recherche, CartState, états, sentinelle |
| `CatalogCategoryNavigation` | ordre, sélection, outputs, icônes SVG sûres, loading/erreur |
| `CatalogProductRow` | Package V2, prix, promotions, disponibilité, image et viewer |
| `ProductImageViewer` | contenu, erreur image, focus, Escape, backdrop et restauration |
| `QuantityInput` | entiers, zéro, brouillon, limites, erreurs et accessibilité |
| `CatalogState` | reload, filtres, pages, générations, 1000 produits, erreurs |
| `CatalogApiService` | URL, paramètres, GET, mapping et propagation d'erreur |
| Mapper | BIGINT string, contrat complet, null, image et offre à seuil |
| Helpers | parsing exact et formatage |

### 24.1 Exemple de test de composant produit

La spec crée `CatalogProductRow`, fournit ses inputs avec `componentRef.setInput`, appelle
`detectChanges`, saisit `3` dans le vrai `QuantityInput`, puis observe `quantityChanged` :

```text
fixture
  → setInput(product, quantity)
  → detectChanges
  → événement input DOM
  → QuantityInput.quantityChange
  → ProductRow.quantityChanged
  → expect(['3'])
```

Le test vérifie aussi que le composant n'a pas modifié son input `quantity` : le parent reste
propriétaire de la valeur engagée.

### 24.2 Exemple de test du state

`CatalogState` reçoit un double API basé sur des `Subject`. Le test lance deux chargements, fait
répondre le récent, puis l'ancien. Il vérifie que seuls les produits récents restent. Cette méthode
rend l'ordre réseau entièrement contrôlable sans serveur.

### 24.3 Exemple de test du mapper

Les tests fournissent un DTO avec IDs au-delà de `Number.MAX_SAFE_INTEGER`, prix, promotion,
packaging et image. Ils vérifient les strings exactes et les noms camelCase. Des tests séparés
attendent un `TypeError` pour `has_image` non booléen ou une offre à seuil incohérente.

## 25. Pièges fréquents

1. Confondre `CatalogGatePage` et `CatalogPage` : la première décide si la seconde peut exister.
2. Croire que `CatalogPage` appelle HTTP : c'est `CatalogState` via `CatalogApiService`.
3. Confondre query params Angular et paramètres de l'API Catalogue.
4. Ajouter un second debounce dans la page alors que le state en possède déjà un.
5. Supposer un tri frontend : il n'existe pas.
6. Oublier `track product.id` dans la lecture de la boucle.
7. Modifier un input enfant : le Product Row doit émettre une intention.
8. Considérer les sept unités du type comme toutes commandables : seules quatre le sont.
9. Interpréter la quantité KG comme un poids : elle compte les conditionnements.
10. Afficher le brut ou recalculer une promotion : le Product Row affiche le contrat net reçu.
11. Croire que le mapper valide tout le JSON : ses validations runtime sont ciblées.
12. Ouvrir le viewer avant le chargement réel ou quand `hasImage` est faux.
13. Laisser une réponse ancienne remplacer les résultats actuels.
14. Remplacer la liste lors d'une page suivante : le state append et déduplique.
15. Confondre visibilité Catalogue et autorisation définitive du backend.

## 26. Exercices

### Exercice 1 — Tracer une recherche

Partez de l'événement DOM `(input)` et listez chaque méthode jusqu'à la mise à jour du tableau de
produits.

### Exercice 2 — Lire une ligne produit

Pour un produit KG de poids `1.500`, prix net `3500` centimes et seuil 3 à `3150`, notez les
computed et branches HTML utilisés.

### Exercice 3 — Contexte Employee

Expliquez où `company_id` naît, où il est conservé et à quelles requêtes il est ajouté.

### Exercice 4 — États d'erreur

Comparez une erreur de première page et une erreur de page suivante. Pourquoi l'une montre un
panneau complet et l'autre conserve-t-elle la liste ?

### Exercice 5 — Ajouter au panier

Tracez `3` depuis le champ quantité jusqu'au snapshot `CartLine`. Identifiez les deux validations
de quantité.

## 27. Corrigé synthétique

1. `updateSearch → setSearchQuery → Subject → debounce/distinct → reloadProducts → API → mapper → productsValue`.
2. `orderable`, `packageWeight`, `priceUnit`, `promotionOffer`, puis branche `threshold-offer`.
3. `ShopContextService` sélectionne ; la gate transmet ; `CatalogState` conserve ; le service
   ajoute `company_id` aux catégories et produits.
4. L'erreur initiale n'a rien à afficher ; l'erreur suivante ne doit pas effacer une page valide.
5. `QuantityInput` parse et émet ; `CartState.setQuantity` reparcourt la validation avant snapshot.

## 28. À retenir

- `/shop` charge une gate avant de créer la page Catalogue.
- `CatalogState` est fourni par la route et centralise filtres, chargements et concurrence.
- `CatalogApiService` construit deux lectures HTTP et mappe leurs DTO.
- Le mapper adapte `snake_case` vers camelCase avec des validations runtime ciblées.
- Le parent possède l'état ; les enfants reçoivent des inputs et émettent des outputs.
- Il n'existe ni fiche produit Shop ni tri utilisateur.
- Les résultats utilisent des pages de 40 et une sentinelle `IntersectionObserver`.
- La recherche est debouncée 250 ms dans le state.
- Seules quatre unités Package V2 sont commandables et toutes les quantités sont entières.
- Les prix présentés viennent du backend ; Angular les formate sans reconstruire la règle métier.
- Le viewer d'image repose sur CDK Dialog et conserve les garanties de focus et de fermeture.
- La quantité valide traverse Product Row puis CatalogPage avant d'atteindre `CartState`.
