# DOC-H — Commandes et factures client

## Objectifs

DOC-G s'arrêtait après un checkout réussi : l'API avait créé une Order, le panier avait été vidé et
Angular avait affiché la page de confirmation. Ce chapitre explique comment cette commande devient
un historique consultable et, lorsqu'elle existe, comment sa facture est présentée.

```text
Checkout réussi
  → Order créée
  → /shop/orders
  → liste
  → /shop/orders/:id
  → détail historique et événements
  → /shop/orders/:id/invoice
  → facture éventuelle
```

La création de commande et l'idempotence sont détaillées dans
[DOC-G — Panier, contexte Company et Checkout](DOC-G-panier-contexte-company-checkout.md).
Pour les notions générales, voir aussi [DOC-C pour le Router](DOC-C-routing-lazy-loading-layouts.md),
[DOC-D pour la session et les guards](DOC-D-auth-session-csrf-guards.md) et
[DOC-E pour signals et RxJS](DOC-E-signals-rxjs-gestion-etat.md).

Le code audité correspond au commit :

```text
035a1615f2bf2ef32fe69a01153ec75c155b46ff
docs(angular): explain cart company context and checkout
```

## 1. Trois notions différentes

| Notion | Question | Moment |
|---|---|---|
| Panier | Que souhaite acheter l'utilisateur ? | avant création |
| Order | Qu'a réellement enregistré FoodShop ? | après checkout |
| Invoice | Quel document financier a été émis pour cette Order ? | éventuellement après validation |

```mermaid
flowchart LR
    C[Panier local] --> CO[Checkout]
    CO --> O[Order historique]
    O --> H[Historique client]
    O -. si émise .-> I[Invoice]
```

Une facture n'est pas une autre vue du panier. Elle possède son numéro, sa date, ses parties, ses
lignes, ses groupes TVA, ses totaux et éventuellement un PDF.

## 2. Inventaire des fichiers

### 2.1 Routing et guards

| Fichier | Type | Responsabilité | Utilisé par | Utilise | Tests |
|---|---|---|---|---|---|
| [`app.routes.ts`](../../client/src/app/app.routes.ts) | Routing racine | Lazy load de `shop/orders` et guard parent | Router | `customerOrdersGuard`, routes enfants | `app.routes.spec.ts` |
| [`client-orders.routes.ts`](../../client/src/app/modules/shop/orders/client-orders.routes.ts) | Routing feature | Liste, facture et détail | route racine | trois pages, guard facture | `client-orders.routes.spec.ts` |
| [`customer-orders.guard.ts`](../../client/src/app/core/guards/customer-orders.guard.ts) | Guard parent | Autorise USER/EMPLOYEE aux Orders | route lazy | session, destination | guard spec |
| [`client-invoice.guard.ts`](../../client/src/app/modules/shop/orders/client-invoice.guard.ts) | Guard enfant | Refuse les factures aux Employees | route facture | session, Router | guard spec |

### 2.2 Liste et détail

| Fichier | Type | Responsabilité | Utilisé par | Utilise | Tests |
|---|---|---|---|---|---|
| [`client-order-list.ts`](../../client/src/app/modules/shop/orders/pages/list/client-order-list.ts) et [HTML](../../client/src/app/modules/shop/orders/pages/list/client-order-list.html) | Page | Liste, états et pagination | route vide | API, session, Router | `client-order-list.spec.ts` |
| [`client-order-detail.ts`](../../client/src/app/modules/shop/orders/pages/detail/client-order-detail.ts) et [HTML](../../client/src/app/modules/shop/orders/pages/detail/client-order-detail.html) | Page | Snapshot, totaux, suivi et lien facture | route `:id` | API, session, formatters | `client-order-detail.spec.ts` |
| [`client-orders-api.service.ts`](../../client/src/app/modules/shop/orders/data-access/client-orders-api.service.ts) | Data access | GET liste/détail | pages | HttpClient, mapper | service spec |
| [`client-orders-api.models.ts`](../../client/src/app/modules/shop/orders/data-access/client-orders-api.models.ts) | DTO | Forme JSON liste/détail | mapper | aucun | mapper spec |
| [`client-orders-api.mapper.ts`](../../client/src/app/modules/shop/orders/data-access/client-orders-api.mapper.ts) | Mapper | Validation et adaptation stricte | service | DTO, modèles | mapper spec |
| [`client-orders.models.ts`](../../client/src/app/modules/shop/orders/models/client-orders.models.ts) | Modèles | Summary, Detail, Item et Event | pages/mapper | aucun | via specs |

### 2.3 Facture, formatters et ressources

| Fichier | Type | Responsabilité | Utilisé par | Utilise | Tests |
|---|---|---|---|---|---|
| [`client-invoice.ts`](../../client/src/app/modules/shop/orders/pages/invoice/client-invoice.ts) et [HTML](../../client/src/app/modules/shop/orders/pages/invoice/client-invoice.html) | Page | Facture HTML, logo et lien PDF | route invoice | API, formatters | `client-invoice.spec.ts` |
| [`client-invoices-api.service.ts`](../../client/src/app/modules/shop/orders/data-access/client-invoices-api.service.ts) | Data access | JSON, URL logo et URL PDF | Invoice Page | HttpClient, mapper | service spec |
| [`client-invoices-api.models.ts`](../../client/src/app/modules/shop/orders/data-access/client-invoices-api.models.ts) | DTO | Contrat wire facture/totaux | mapper | aucun | mapper spec |
| [`client-invoices-api.mapper.ts`](../../client/src/app/modules/shop/orders/data-access/client-invoices-api.mapper.ts) | Mapper | Invoice historique stricte | service | DTO, modèles, civil date | mapper spec |
| [`client-invoices.models.ts`](../../client/src/app/modules/shop/orders/models/client-invoices.models.ts) | Modèles | Parties, lignes, TVA, totaux | page/mapper | types Orders | via specs |
| [`client-order-formatters.ts`](../../client/src/app/modules/shop/orders/models/client-order-formatters.ts) | Formatters | Statuts, paiements, events, money, lignes | détail et facture | `bigint`, civil date | formatter spec |
| [`civil-date.ts`](../../client/src/app/shared/civil-date.ts) | Helper partagé | Valide/affiche une date civile | formatter et mapper | aucun | `civil-date.spec.ts` |

### 2.4 Ordre pédagogique conseillé

1. routes racine et feature ;
2. les deux guards ;
3. modèles Orders, DTO puis mapper ;
4. service Orders ;
5. page liste ;
6. page détail et formatters ;
7. modèles Invoice, DTO puis mapper ;
8. service et page Invoice ;
9. specs dans le même ordre.

## 3. Frontière DOC-G → DOC-H

Après succès, CartPage navigue vers `/shop/order-success/:orderNumber` avec l'ID interne dans le
state de navigation. Cette page propose « Voir ma commande » vers `/shop/orders/:id` et « Mes
commandes » vers `/shop/orders`.

DOC-H ne revient pas sur la création. Il part de l'Order déjà persistée : les pages suivantes la
relisent depuis l'API. Elles ne relisent ni le panier vidé, ni le Catalogue courant.

## 4. Routes client Orders

La route racine apparaît **avant** `shop` dans `app.routes.ts` :

```text
path: shop/orders
canActivate: customerOrdersGuard
loadChildren: CLIENT_ORDER_ROUTES
```

Les enfants sont ordonnés ainsi :

| URL | Route enfant | Composant | Guard local | Paramètre |
|---|---|---|---|---|
| `/shop/orders` | `''` + `pathMatch: full` | `ClientOrderListPage` | aucun | aucun |
| `/shop/orders/:id/invoice` | `:id/invoice` | `ClientInvoicePage` | `clientInvoiceGuard` | Order ID |
| `/shop/orders/:id` | `:id` | `ClientOrderDetailPage` | aucun | Order ID |

La route facture est placée avant `:id` afin d'éviter qu'une correspondance générique ne capture
mal le chemin. Le lazy loading charge ce groupe seulement lors de l'accès aux Orders. Voir DOC-C
pour les principes de routing et de lazy loading.

Une route Angular n'est pas un endpoint API. `:id` sert d'abord au Router ; la page extrait ensuite
sa valeur et la remet à un service qui construit `/orders/{id}`.

## 5. Permissions et ownership

`customerOrdersGuard` autorise USER Individual, USER Company et EMPLOYEE. Anonymous va vers
`/login`, ADMIN vers `/admin`, et une session non résolue vers `/`.

Le frontend n'applique aucun filtre d'ownership sur les tableaux reçus. Le contrat backend vérifié
sélectionne les lignes ainsi :

| Profil | Liste et détail |
|---|---|
| USER Individual | Orders dont il est `customer_user_id` |
| USER Company principal | toutes les Orders rattachées à sa Company, y compris créées par ses Employees |
| EMPLOYEE | seulement les Orders dont il est `created_by_user_id` |

Le guard permet d'atteindre la feature ; l'API décide quelles ressources sont visibles. Une
modification du JavaScript ou de l'URL ne contourne pas l'ownership serveur.

### 5.1 Pourquoi la facture a un autre guard

`clientInvoiceGuard` redirige tout EMPLOYEE authentifié vers `/shop/orders`. Il autorise les USER
Individual et Company. Anonymous, unknown et ADMIN restent délégués au guard parent.

Le détail Order est donc consultable par un Employee pour sa propre commande, mais le lien facture
n'est pas rendu et la route est bloquée. Le backend applique aussi cette interdiction et répond de
façon neutre. Guard frontend et autorisation serveur ont deux rôles complémentaires : UX/navigation
et sécurité réelle.

## 6. Liste des commandes

```text
ClientOrderListPage
├── ClientOrdersApiService
├── ActivatedRoute.queryParamMap
├── Router
├── SessionState
├── page = signal(1)
├── result = signal(ClientOrderPage|null)
├── loading/error
├── canShop/isEmployee (computed)
└── hasNext (computed exact avec BigInt)
```

Le constructeur s'abonne à `queryParamMap`, parse `page` puis charge. `limit` vaut toujours 40.
La subscription est agrégée et libérée dans `ngOnDestroy`.

Le template affiche successivement : loading, erreur avec retry, liste vide, ou cartes. Une carte
montre numéro métier, date/heure de création, statut, paiement, total TTC et lien « Voir ». Pour un
Employee, le sélecteur de Company reste visible dans le shell, mais il ne filtre pas cette liste :
l'API applique le scope par créateur.

L'état vide propose le Catalogue seulement à un USER ; un Employee n'a pas ce raccourci.

## 7. API liste et pagination

| Méthode | Endpoint | Query params | Response | Mapper | Model |
|---|---|---|---|---|---|
| `listOrders` | `GET /orders` | `page`, `limit` | `ClientOrderPageDto` | `mapClientOrderPage` | `ClientOrderPage` |
| `getOrder` | `GET /orders/{id}` | aucun | `ClientOrderDetailDto` | `mapClientOrderDetail` | `ClientOrderDetail` |

La pagination est page/offset, pas cursor-based. Exemple :

```text
/shop/orders?page=2
  → GET /orders?page=2&limit=40
  → page 2, jusqu'à 40 éléments
```

Une valeur absente, `0`, `01`, négative, non numérique ou au-delà d'un entier JavaScript sûr est
normalisée à la page 1. Le bouton Précédente retire le query param en revenant à 1. `hasNext`
compare `page × limit` à `total` avec `BigInt`, car `total` est une string exacte.

La page n'offre ni recherche ni filtre de statut. La visibilité vient de l'API, pas d'un filtrage
Angular.

## 8. Modèle de liste et numéro métier

`ClientOrderSummary` contient : ID interne string, `orderNumber`, `createdAt` en `Date`, statut,
mode/statut de paiement et total TTC exact en string.

L'ID comme `9007199254740993` identifie techniquement la ligne et construit les routes/API. Il
reste string pour éviter une perte de précision JavaScript. Le numéro `FS-20260911-ZSEIGQ` est une
référence métier lisible, affichée au client, utilisée dans la confirmation et adaptée aux échanges
humains. La liste navigue cependant avec l'ID interne, car l'endpoint détail attend cet ID.

```text
carte affiche orderNumber
  → lien utilise order.id
  → /shop/orders/:id
```

## 9. De la liste au détail

Le lien Router construit `['/shop/orders', order.id]`. La route `:id` crée
`ClientOrderDetailPage`, qui lit une fois `ActivatedRoute.snapshot.paramMap.get('id')`, puis appelle
`getOrder(id)` dès son constructeur.

La page ne convertit pas l'ID en `number`. Le service produit `GET /orders/<id>` et le mapper
transforme la réponse avant qu'elle atteigne le signal `order`.

## 10. Carte du détail

```text
ClientOrderDetailPage
├── route id privé
├── API Orders
├── SessionState
├── order/loading/notFound/error signals
├── requestVersion
├── title computed
├── canViewInvoice computed
└── formatters exposés au template
```

Le détail affiche : numéro/date/statut/paiement, adresse de livraison, lignes historiques, totaux
HT/TVA/TTC, arrondi cash non nul et timeline publique. La date de livraison planifiée n'appartient
pas au DTO client et n'est pas affichée.

Le computed `canViewInvoice` vaut vrai uniquement pour les rôles USER Individual/Company. Le lien
n'affirme pas que la facture existe : la page Invoice peut encore répondre 404.

`refresh` relance la lecture seulement hors chargement. `requestVersion` et l'user ID capturé
empêchent une réponse tardive d'un ancien utilisateur d'apparaître dans la nouvelle session.

## 11. DTO → mapper → modèle

```mermaid
flowchart LR
    J[JSON GET /orders/id] --> D[ClientOrderDetailDto]
    D --> M[mapClientOrderDetail]
    M --> O[ClientOrderDetail]
    O --> P[ClientOrderDetailPage]
```

Le mapper vérifie notamment :

- ID positif canonique, montants et compteurs sous forme de strings ;
- timestamp RFC3339 transformé en `Date` ;
- statut, paiement, événement, unité et pricing model dans des listes fermées ;
- prix unitaire `number` entier sûr côté Order Detail ;
- quantité et décimales syntaxiquement valides ;
- cohérence `LEGACY`/`PACKAGE_V2`, unité et poids KG ;
- cohérence arrondi : une politique `CENT` exige un cash rounding nul.

Une forme incohérente lance `TypeError`; elle n'est pas tolérée silencieusement.

## 12. Snapshots historiques

Une ancienne commande doit rester lisible même si un Product est renommé, repricé, désactivé ou
supprimé. Le backend a figé dans chaque OrderItem : référence, nom, détail, origine, unité,
quantité, prix, TVA, totaux de ligne, pricing model et poids Package V2.

```mermaid
flowchart TD
    P[Product au checkout] --> S[Snapshot OrderItem]
    S --> H[Order historique]
    C[Product courant aujourd'hui] -. ne reconstruit pas .-> H
    H --> UI[Client Order Detail]
```

Le frontend rend directement `current.items`. Il n'appelle jamais le Catalogue avec `productId`
pour enrichir la ligne. Une telle reconstruction ferait mentir l'historique.

### 12.1 Pricing `LEGACY` et `PACKAGE_V2`

Les unités historiques restent `KG`, `G`, `L`, `ML`, `PIECE`, `BOUTEILLE`, `COLIS`.

- `LEGACY` conserve les quantités décimales et ajoute le libellé d'unité : `10.000 PIECE` devient
  `10 pièce` ; aucune `packageWeightKg` n'est admise ;
- `PACKAGE_V2` accepte seulement KG/PIECE/COLIS/BOUTEILLE et une quantité entière ;
- pour PACKAGE_V2 KG, la quantité est le nombre de conditionnements, le poids du conditionnement
  et le poids total sont affichés, et le prix est présenté par kg ;
- les unités discrètes Package V2 n'ont pas de poids package.

La présentation enlève les zéros décimaux inutiles, mais la source reste la quantité/unité du
snapshot. Aucun Product courant n'intervient.

### 12.2 Prix historiques

Le détail reçoit `unitPriceCents`, `vatRate`, `lineHtExactCents`, `lineTotalCents` et les totaux de
l'Order. Il affiche le prix et le total de ligne historiques. Il ne réapplique ni prix Catalogue ni
promotion actuelle.

## 13. Statuts, paiements et événements

### 13.1 Statuts Order

| Valeur API | Libellé client |
|---|---|
| `PENDING` | Commande reçue |
| `VALIDATED` | Commande validée |
| `PREPARATION` | En préparation |
| `DELIVERY` | En livraison |
| `DELIVERED` | Livrée |
| `CANCELLED` | Annulée |

`clientPaymentLabel` combine `INVOICE`/`DELIVERY` avec `PENDING`/`PAID`/`OVERDUE`. Pour une Order
annulée, il affiche toujours « Sans paiement — commande annulée ».

### 13.2 Timeline publique

| Event API | Libellé |
|---|---|
| `CREATED` | Commande reçue |
| `VALIDATED` | Commande validée |
| `PREPARATION_STARTED` | Préparation commencée |
| `DELIVERY_STARTED` | Livraison commencée |
| `DELIVERED` | Commande livrée |
| `CANCELLED` | Commande annulée |

Le backend renvoie seulement ces événements publics, ordonnés par `created_at`, puis ID. Le mapper
refuse les événements internes. Le template rend un `<ol>` et chaque timestamp dans un `<time>`.

```text
Commande reçue             08.09.2026 10:00
Commande validée           08.09.2026 10:30
Préparation commencée      09.09.2026 07:00
Livraison commencée        09.09.2026 09:00
Commande livrée            09.09.2026 11:00
```

## 14. Dates civiles et instants

La liste, le détail et la timeline reçoivent des instants RFC3339, transformés en `Date`, puis
affichés par `DatePipe` avec `dd.MM.yyyy HH:mm`. Aucun timezone explicite n'est fourni dans ces
templates : Angular utilise le contexte temporel du navigateur.

`invoiceDate`, au contraire, est une date civile `YYYY-MM-DD`. `formatCivilDate` vérifie réellement
le calendrier (mois, jours, années bissextiles) puis réordonne le texte en `DD.MM.YYYY` sans passer
par `Date`. Cela évite qu'un fuseau décale le jour civil.

`issuedAt` est mappé comme instant, mais la page facture actuelle affiche `invoiceDate`, pas
`issuedAt`. Aucune date de livraison planifiée n'est exposée dans les modèles client Orders.

## 15. Livraison et totaux

Le client voit seulement l'adresse de livraison historique : adresse, NPA, localité, pays. Il ne
voit pas la date de livraison planifiée dans la liste ou le détail.

Le détail affiche Total HT, TVA et Total TTC. L'arrondi cash n'apparaît que si la politique est
`CASH_0_05` et le montant non nul. Les montants sont des strings de centimes et passent par
`BigInt`, sans virgule flottante. `totalHtExactCents` est conservé dans le modèle mais le template
présente `totalHtCents`.

## 16. Formatters Orders

| Formatter | Entrée | Sortie | Utilisé dans | Tests |
|---|---|---|---|---|
| `clientOrderStatusLabel` | statut enum | libellé client | liste/détail | formatter spec |
| `clientPaymentLabel` | mode, paiement, statut | texte paiement | liste/détail | formatter spec |
| `publicOrderEventLabel` | event enum | libellé timeline | détail | formatter spec |
| `clientMoney` | centimes string | CHF exact | liste/détail/facture | formatter spec |
| `clientCashRounding` | `-2` à `2` | signe + CHF | détail/facture | formatter spec |
| `clientQuantity` | décimal string | zéros finaux retirés | détail/facture | formatter spec |
| `clientLineQuantity` | snapshot | quantité sémantique | détail/facture | snapshot formatter spec |
| `clientLinePrice` | snapshot | prix ou prix/unité | détail/facture | snapshot formatter spec |
| `clientPackageWeight` | snapshot KG V2 | poids/conditionnement | détail/facture | snapshot formatter spec |
| `clientTotalWeight` | snapshot KG V2 | quantité × poids exact | détail/facture | snapshot formatter spec |
| `clientCivilDate` | date civile string | `DD.MM.YYYY` | facture/mapper | formatter/civil date specs |

## 17. Facture : route, API et modèle

Depuis le détail :

```mermaid
flowchart LR
    D[Order Detail] -->|Consulter la facture| R[/shop/orders/:id/invoice]
    R --> G[clientInvoiceGuard]
    G --> P[ClientInvoicePage]
    P --> A[GET /orders/id/invoice]
    A --> M[mapClientInvoice]
    M --> I[ClientInvoice]
```

Le service encode l'Order ID avec `encodeURIComponent` et expose trois URLs :

| Méthode | URL | Usage |
|---|---|---|
| `getInvoice` | `GET /orders/{id}/invoice` | données JSON |
| `invoiceLogoUrl` | `/orders/{id}/invoice/logo` | source `<img>` |
| `invoicePdfUrl` | `/orders/{id}/invoice/pdf` | lien PDF |

Une Invoice peut être absente. Le lien détail est une entrée possible, pas une garantie.

## 18. Contenu du modèle Invoice

`ClientInvoice` contient :

- ID, numéro facture, date civile, instant d'émission et numéro Order ;
- snapshot vendeur : identité légale, adresse, IDE/TVA, email, téléphone, présence logo ;
- snapshot client et adresse de facturation ;
- mode/statut de paiement ;
- lignes historiques ;
- groupes TVA ;
- totaux, avoir appliqué et net à payer ;
- disponibilité du PDF.

Le mapper garde les BIGINT et NUMERIC sous forme de strings exactes. Il vérifie que :

```text
creditAppliedCents + amountDueCents = totalTtcCents
```

Il applique aussi les invariants `LEGACY`/`PACKAGE_V2`, la vraie date civile, les enums de paiement
et la cohérence d'arrondi.

## 19. Facture et snapshots

La facture rend les snapshots fournis : vendeur au moment d'émission, client, adresse de
facturation, produits, quantités, prix, TVA et totaux. `productId` peut être `null`; cela n'empêche
pas l'affichage de la référence et du nom historiques.

```text
profil client actuel   ─┐
Product courant        ─┼─ X : ne reconstruisent pas la facture
prix Catalogue actuel  ─┘

Invoice persistée
  → seller/customer/address snapshots
  → invoice items
  → VAT summaries
  → totals
```

### 19.1 TVA

Chaque `ClientInvoiceVATSummary` fournit taux, base exacte, base arrondie et montant TVA. Le
template montre taux, base HT arrondie et montant TVA. Angular ne refait pas la comptabilité : il
formate les valeurs historiques reçues.

### 19.2 Credit settlement

La page présente le total TTC, un « Avoir appliqué » seulement si non nul, puis le « Net à payer ».
Elle ne recalcule pas ce net : le mapper vérifie seulement l'égalité entre les trois montants.

## 20. PDF et logo

Si `hasPdf` vaut vrai, un lien natif pointe vers `/orders/{id}/invoice/pdf` avec un libellé
accessible de téléchargement. Le template n'utilise pas d'attribut `download` et ne choisit aucun
filename : les headers de la réponse et le navigateur décident du comportement. Si `hasPdf` est
faux, il affiche « PDF non disponible » et ne propose aucune génération.

Si `seller.hasLogo` vaut vrai, le logo est chargé séparément depuis
`/orders/{id}/invoice/logo`. Une balise image est adaptée à une ressource binaire, alors que le
JSON principal reste léger. En cas d'erreur image, `logoFailed` retire le logo sans rendre la
facture illisible.

Ces URLs natives utilisent la session cookie. Le guard améliore la navigation, mais les endpoints
doivent répéter authentication et ownership. L'Employee est interdit pour JSON, logo et PDF.

## 21. Parcours par profil

| Fonction | Individual | Company principal | Employee |
|---|---|---|---|
| Liste | ses Orders client | toutes les Orders de sa Company | Orders créées par cet Employee |
| Détail | ses Orders | Orders de sa Company | Orders créées par lui |
| Commandes d'autres Employees | non applicable | oui, si rattachées à la Company | non |
| Lien facture | oui | oui | non |
| Invoice JSON | autorisée si ownership | autorisée si Order Company | interdite |
| Logo/PDF | même ownership Invoice | même ownership Invoice | interdits |

Le frontend affiche ce que l'API renvoie et ne filtre pas localement par Company ou créateur. Les
règles du tableau sont des règles d'ownership serveur vérifiées, reflétées par les guards et tests.

## 22. États loading, vide et erreurs

| Page | Loading | Empty/404 | Erreur technique | Succès |
|---|---|---|---|---|
| Liste | spinner « Chargement… » | aucune commande ; lien Catalogue pour USER | message + Réessayer | cartes + pagination |
| Détail | spinner commande | 404 → « Commande introuvable » | message + Réessayer | résumé, lignes, totaux, timeline |
| Invoice | spinner facture | 404 → « Facture introuvable / non disponible » | message + Réessayer | facture HTML + logo/PDF éventuels |

Le détail transforme uniquement HTTP 404 en `notFound`; 403 et autres erreurs deviennent l'erreur
technique générique. Cela ne révèle pas si une Order étrangère existe. Invoice suit la même règle
404/générique. La liste n'analyse pas le status : toute erreur affiche le même message.

Les boutons retry sont bloqués pendant loading. Le détail protège aussi contre une ancienne
réponse après changement de session. La page Invoice réinitialise `logoFailed` à chaque load.

## 23. Trois flux de référence

### 23.1 Flux global Orders

```mermaid
flowchart TD
    S[Session] --> G[customerOrdersGuard]
    G --> R[/shop/orders]
    R --> API[GET /orders page + limit]
    API --> DTO[DTO + mapper]
    DTO --> L[Order List]
    L -->|clic ID| D[/shop/orders/:id]
    D --> DA[GET /orders/id]
    DA --> H[Order historique]
    H -. facture éventuelle .-> I[/shop/orders/:id/invoice]
```

### 23.2 Flux snapshot

```mermaid
flowchart LR
    C[Catalogue aujourd'hui] -. ne reconstruit pas .-> O[Ancienne Order]
    O --> S[OrderItem snapshot]
    S --> D[Client Order Detail]
```

### 23.3 Flux facture

```mermaid
flowchart TD
    D[Order Detail] --> R[Invoice route]
    R --> G[clientInvoiceGuard]
    G --> API[Invoice API]
    API --> M[ClientInvoice model]
    M --> H[HTML historique]
    H --> J[Données facture]
    H --> L[Logo éventuel]
    H --> P[PDF éventuel]
```

## 24. Tableaux de référence

### 24.1 Data access

| Service | Méthode | Endpoint | DTO | Mapper | Consommateur | Tests |
|---|---|---|---|---|---|---|
| `ClientOrdersApiService` | `listOrders` | GET `/orders?page=&limit=` | `ClientOrderPageDto` | `mapClientOrderPage` | liste | service/mapper/page specs |
| `ClientOrdersApiService` | `getOrder` | GET `/orders/{id}` | `ClientOrderDetailDto` | `mapClientOrderDetail` | détail | service/mapper/page specs |
| `ClientInvoicesApiService` | `getInvoice` | GET `/orders/{id}/invoice` | `ClientInvoiceWireDTO` | `mapClientInvoice` | facture | service/mapper/page specs |
| `ClientInvoicesApiService` | `invoiceLogoUrl` | `/orders/{id}/invoice/logo` | binaire | aucun | `<img>` | service/page specs |
| `ClientInvoicesApiService` | `invoicePdfUrl` | `/orders/{id}/invoice/pdf` | PDF | aucun | `<a href>` | service/page specs |

### 24.2 Modèles

| Modèle | Surface | Responsabilité | Historique ? | Source |
|---|---|---|---:|---|
| `ClientOrderSummary` | liste | identité, état, paiement, total | oui | `/orders` |
| `ClientOrderPage` | liste | items et pagination | oui | `/orders` |
| `ClientOrderDetail` | détail | summary + client/adresse/items/totaux/events | oui | `/orders/{id}` |
| `ClientOrderItem` | détail | snapshot produit/prix/TVA/pricing | oui | OrderItem backend |
| `PublicOrderEvent` | détail | étape publique horodatée | oui | OrderEvent filtré |
| `ClientInvoice` | facture | document financier complet | oui | Invoice backend |
| `ClientInvoiceItem` | facture | ligne financière snapshot | oui | InvoiceItem |
| `ClientInvoiceVATSummary` | facture | groupe de TVA historique | oui | VAT summary |

## 25. Admin et client ne sont pas la même projection

Les modèles Admin Orders/Invoices sont séparés des modèles client. Un Admin voit des identités et
actions opérationnelles différentes ; le client reçoit une projection limitée, sans champs privés
ni mutations Admin. Réutiliser aveuglément un DTO Admin exposerait trop de données et couplerait des
écrans aux permissions opposées. Les surfaces Admin seront étudiées dans DOC-I/J.

## 26. Comment lire les trois pages

### 26.1 Order List

1. Trouver `shop/orders` dans `app.routes.ts`.
2. Lire le guard parent.
3. Ouvrir la route enfant vide.
4. Repérer API, route query, Router et session injectés.
5. Suivre `queryParamMap → parsePage → load`.
6. Ouvrir le service et le mapper.
7. Relier chaque signal aux branches `@if`.
8. Suivre le lien avec `order.id`.
9. Lire pagination et états limites.
10. Confirmer dans la spec.

### 26.2 Order Detail

1. Partir de la route `:id`.
2. Lire l'ID via `ActivatedRoute.snapshot`.
3. Suivre `getOrder` et le mapper.
4. Distinguer summary, snapshots et totals.
5. Lire les formatters de ligne.
6. Associer chaque colonne au snapshot.
7. Suivre la timeline publique.
8. Repérer les quatre états UI.
9. Comprendre `canViewInvoice`.
10. Lire les tests de session tardive et snapshots.

### 26.3 Invoice

1. Lire le guard facture.
2. Extraire l'Order ID.
3. Suivre `getInvoice`.
4. Lire seller/customer/billing snapshots.
5. Lire items et pricing model.
6. Lire VAT summaries.
7. Vérifier l'invariant credit/due.
8. Suivre les URLs logo et PDF.
9. Lire 404, retry et image error.
10. Confirmer dans mapper/page specs.

## 27. Suites de tests

| Classe | Suites |
|---|---|
| Routing | `app.routes.spec.ts`, `client-orders.routes.spec.ts` |
| Guards | `customer-orders.guard.spec.ts`, `client-invoice.guard.spec.ts` |
| API | `client-orders-api.service.spec.ts`, `client-invoices-api.service.spec.ts` |
| Mappers | deux specs `*-api.mapper.spec.ts` |
| Liste | `client-order-list.spec.ts` |
| Détail | `client-order-detail.spec.ts` |
| Invoice | `client-invoice.spec.ts` |
| Formatters | `client-order-formatters.spec.ts`, `civil-date.spec.ts` |

### 27.1 Test représentatif de liste

La spec remplace le service par un spy retournant un `Subject`. Elle crée la page et vérifie d'abord
le loading. Elle émet ensuite une page contenant une Order annulée et détecte les changements. Les
assertions portent sur l'appel `(1, 40)`, numéro, statut, CHF exact, absence de date planifiée,
pagination nommée et href construit avec le grand ID string.

### 27.2 Test représentatif de détail

Le test « historical snapshots » garde la requête ouverte, observe le loading, puis émet un détail
dont le Product snapshot a été supprimé. Il vérifie que le nom historique, la quantité, le total et
les événements reçu/livré apparaissent, sans date planifiée, puis contrôle le lien Invoice.

Un autre test fournit Package V2 KG, unités discrètes et LEGACY afin de prouver que les trois
sémantiques restent distinctes sans Catalogue.

### 27.3 Test représentatif de facture

La page reçoit une Invoice avec seller/client/items/TVA/totaux, `hasLogo=true` et `hasPdf=true`.
La spec vérifie les snapshots et valeurs exactes, l'URL logo et le lien PDF. D'autres cas couvrent
l'absence des deux ressources, le 404, le retry, l'arrondi et les avoirs partiels/complets.

### 27.4 Test de mapper invalide

Les specs modifient un seul champ d'un DTO valide : ID numérique ou `01`, enum inconnue, date
impossible, booléen string, pricing incohérent, event interne ou settlement dont la somme est
fausse. Chaque cas attend `TypeError`. Cette stratégie localise précisément le contrat brisé.

## 28. Erreurs fréquentes

1. Confondre Cart et Order : l'une est locale, l'autre persistée.
2. Confondre Order et Invoice : la seconde peut ne pas exister.
3. Relire le Product courant pour une ancienne ligne.
4. Afficher l'ID PostgreSQL comme référence métier principale.
5. Recalculer un ancien prix depuis le Catalogue.
6. Supposer qu'un lien Invoice garantit son existence.
7. Confondre route Angular et endpoint HTTP.
8. Croire qu'un guard protège seul les données.
9. Donner au Company principal le même scope qu'un Employee.
10. Croire que le sélecteur Company filtre l'historique Employee.
11. Convertir les grands IDs ou centimes en `number`.
12. Confondre timestamp et date civile.
13. Afficher une date planifiée absente du contrat client.
14. Accepter un événement interne dans la timeline.
15. Oublier loading, empty, 404 et erreur technique.

## 29. Exercices

1. Tracez `/shop/orders` depuis le Router jusqu'au composant.
2. Retrouvez l'endpoint et les query params de la page 3.
3. Expliquez pourquoi `total` est une string et `hasNext` utilise `BigInt`.
4. Tracez un clic « Voir » jusqu'à l'appel HTTP détail.
5. Différenciez `id` et `orderNumber` avec leurs usages.
6. Listez les champs d'un snapshot OrderItem.
7. Expliquez pourquoi le Catalogue courant n'est pas appelé.
8. Comparez l'affichage LEGACY KG et PACKAGE_V2 KG.
9. Retrouvez le formatter de `DELIVERY_STARTED`.
10. Expliquez pourquoi la date Invoice n'utilise pas `Date`.
11. Comparez ownership Individual, Company principal et Employee.
12. Suivez le lien Invoice jusqu'au modèle.
13. Suivez le PDF sans passer par `HttpClient`.
14. Expliquez l'affichage d'un 404 détail et d'un 500.
15. Donnez trois DTO invalides refusés par un mapper.

### Corrigé des exercices

1. `app.routes → customerOrdersGuard → lazy CLIENT_ORDER_ROUTES → route '' → ListPage`.
2. `GET /orders?page=3&limit=40`.
3. Le compteur peut dépasser la précision sûre ; `BigInt` garde la comparaison exacte.
4. `routerLink order.id → route :id → snapshot paramMap → getOrder → GET /orders/id`.
5. ID : transport/lookup ; numéro FS : référence lisible affichée.
6. Identité produit, unité, quantité, pricing, poids, prix, TVA et totaux de ligne.
7. L'Order doit refléter le checkout historique malgré les changements Catalogue.
8. LEGACY affiche quantité + unité ; V2 KG affiche nombre de packages, poids et prix/kg.
9. `publicOrderEventLabel` retourne « Livraison commencée ».
10. C'est un jour civil ; une conversion timezone pourrait changer le jour.
11. Propre customer ; toute la Company ; propre créateur.
12. Detail link → guard → InvoicePage → service → mapper → `ClientInvoice`.
13. Le lien natif utilise `invoicePdfUrl`; le navigateur charge la ressource avec le cookie.
14. 404 = introuvable neutre ; autre erreur = message technique générique + retry.
15. Par exemple ID `01`, statut `UNKNOWN`, date `2026-02-29`.

## 30. Quiz

1. **Une Order est-elle reconstruite depuis le panier ?** Non, elle est relue depuis l'API.
2. **La liste est-elle lazy-loaded ?** Oui, sous la route racine `shop/orders`.
3. **Quelle page size ?** 40, fixée dans la page.
4. **Pagination cursor ?** Non, page/offset avec `page` et `limit`.
5. **Pourquoi l'ID reste string ?** Un BIGINT peut dépasser `Number.MAX_SAFE_INTEGER`.
6. **Le numéro FS sert-il à appeler le détail ?** Non, la route utilise l'ID interne.
7. **Employee voit-il toutes les Orders Company ?** Non, uniquement celles qu'il a créées.
8. **Company principal voit-il les Orders Employee de sa Company ?** Oui.
9. **Employee peut-il ouvrir une facture ?** Non, lien masqué et guard/backend refusent.
10. **Le Product courant complète-t-il un OrderItem ?** Non.
11. **Combien de statuts Order client ?** Six.
12. **Les événements paiement apparaissent-ils dans la timeline ?** Non, seuls six events publics.
13. **La planned delivery date est-elle affichée ?** Non, elle est absente du DTO client.
14. **Le PDF est-il généré par Angular ?** Non, Angular lie une ressource backend existante.
15. **Pourquoi un guard ne suffit-il pas ?** Le client est modifiable ; l'API doit autoriser chaque ressource.

## 31. TP guidés

### TP 1 — Cartographier `/shop/orders`

1. Ouvrez `app.routes.ts` et notez guard/import dynamique.
2. Ouvrez les routes enfants et trouvez la route vide.
3. Dans ListPage, suivez `queryParamMap` et `load`.
4. Dans le service, notez URL et params.
5. Dans le mapper, notez les conversions.
6. Dans le template, associez les branches aux signals.
7. Vérifiez votre carte dans la spec.

Livrable : un schéma route → page → service → mapper → model → DOM.

### TP 2 — Prouver l'indépendance d'un snapshot

1. Choisissez une ligne `ClientOrderItem`.
2. Listez tous ses champs historiques.
3. Recherchez tout appel Catalogue dans DetailPage : il n'y en a aucun.
4. Suivez `clientLineQuantity`, `clientLinePrice` et les poids.
5. Comparez un item LEGACY et V2 KG dans les tests.
6. Expliquez ce qui resterait affichable si le Product était supprimé.

Livrable : une justification courte de l'absence de lecture Product courant.

### TP 3 — Suivre une facture et son PDF

1. Partez du lien « Consulter la facture ».
2. Passez par `clientInvoiceGuard`.
3. Relevez l'Order ID de route.
4. Suivez `getInvoice`, le DTO et `mapClientInvoice`.
5. Repérez seller, customer, items, TVA et totals.
6. Suivez `hasLogo` vers `invoiceLogoUrl`.
7. Suivez `hasPdf` vers `invoicePdfUrl`.
8. Comparez 404 et succès dans la spec.

Livrable : un tableau JSON/logo/PDF indiquant transport et contrôle d'accès.

## 32. Points à retenir

- Checkout crée ; Orders consulte ; Invoice documente financièrement.
- La feature Orders est lazy-loaded et protégée par un guard parent.
- Liste, facture et détail ont trois routes ordonnées explicitement.
- USER Individual, Company principal et Employee ont des scopes différents.
- Company principal voit les Orders de toute sa Company.
- Employee voit ses propres créations et aucune facture.
- L'API, pas Angular, impose l'ownership.
- La liste utilise des pages de 40 et un total string exact.
- ID interne et numéro métier ont des usages distincts.
- Le détail affiche des OrderItem snapshots sans Catalogue courant.
- LEGACY et PACKAGE_V2 restent lisibles avec leur sémantique historique.
- Six statuts et six événements publics sont acceptés.
- La date planifiée n'est pas exposée au client.
- Les instants utilisent `DatePipe`; les dates civiles évitent toute conversion timezone.
- Les montants historiques restent en strings/`BigInt`.
- Une Invoice peut être absente même si le lien est disponible.
- Vendeur, client, adresse, lignes, TVA et totaux Invoice sont des snapshots.
- Logo et PDF sont des ressources backend séparées.
- Les erreurs 404 restent neutres et les erreurs techniques offrent un retry.
- Les projections client et Admin doivent rester séparées.
