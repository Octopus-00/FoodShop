# DOC-I — Architecture Admin et data-access

## Objectifs

Ce chapitre explique l'ossature commune de l'administration FoodShop. Il montre comment une URL
Admin atteint une page, comment cette page délègue le transport HTTP à un service, puis comment les
données JSON deviennent des modèles utilisables par le template.

```text
/admin
  → adminGuard
  → chargement paresseux des routes Admin
  → AdminLayout
  → page fonctionnelle
  → Admin…ApiService
  → HttpClient
  → API Go
  → DTO JSON
  → mapper
  → modèle frontend
  → état de page
  → template
```

Les notions générales de routing, de guard, de signal et d'Observable sont détaillées dans
[DOC-C](DOC-C-routing-lazy-loading-layouts.md), [DOC-D](DOC-D-auth-session-csrf-guards.md) et
[DOC-E](DOC-E-signals-rxjs-gestion-etat.md). DOC-I décrit les conventions communes. Orders et Claims
seront approfondis dans DOC-J ; Products, Taxonomy, Stock et Promotions dans DOC-K ; l'import/export
JSON dans DOC-L.

Le code audité correspond au commit :

```text
37a67f5b7906dc39e245c674078bd7c1312ddb44
docs(angular): explain client orders and invoices
```

## 1. Inventaire réel

À cette baseline, `modules/admin` contient 193 fichiers suivis par Git. Le fichier local `.DS_Store`
n'entre pas dans ce total.

| Élément | Nombre |
|---|---:|
| Fichiers Admin suivis | 193 |
| Specs | 57 |
| Services API `*api.service.ts` | 18 |
| Fichiers `*models.ts` | 19 |
| Mappers `*mapper.ts` | 12 |
| Dossiers fonctionnels sous `pages/` | 26 |

La racine est volontairement courte :

```text
admin/
├── admin.routes.ts
├── data-access/
├── layouts/
│   └── admin-layout/
├── pages/
│   ├── admin-home/
│   ├── orders/ et order-detail/
│   ├── claims/, claim-create/ et claim-detail/
│   ├── products/, product-create/, product-edit/ et product-import/
│   ├── taxonomy/
│   ├── stock/ et stock-movements/
│   ├── promotions/
│   ├── users/, user-create/ et user-detail/
│   ├── companies/, company-create/ et company-detail/
│   ├── invoice/
│   └── pages de paramètres
└── shared/
```

| Dossier | Responsabilité | À y placer | À éviter |
|---|---|---|---|
| `data-access` | frontière avec l'API Admin | DTO, modèles de transport/vue, mappers, services HTTP | état visuel et HTML |
| `layouts` | cadre persistant de la zone | navigation, outlet, actions globales Admin | logique d'un domaine métier |
| `pages` | écrans routés et orchestration UI | état, formulaires, appels de services, templates | appels HTTP dispersés |
| `shared` | outils communs à plusieurs écrans Admin | formatters et types de présentation Admin | utilitaire utilisé par toute l'application |

## 2. Pourquoi séparer les fonctionnalités

FoodShop ne possède pas un immense `AdminComponent`. Chaque fonctionnalité a ses pages et sa
frontière de données :

```text
Admin
├── Dashboard
├── Orders et Invoice
├── Claims
├── Products et Taxonomy
├── Stock et mouvements
├── Promotions
├── Users
├── Companies
└── Settings
```

Cette organisation limite la taille de chaque écran, rend les dépendances visibles et permet de
tester une fonctionnalité avec un faux service. Une nouvelle fonctionnalité ne force donc pas à
réécrire le shell ou les domaines existants.

Par exemple, un futur domaine **hypothétique** `Suppliers` pourrait suivre la convention actuelle :

```text
pages/suppliers/
data-access/admin-suppliers-api.models.ts
data-access/admin-suppliers-api.mapper.ts
data-access/admin-suppliers-api.service.ts
route dans admin.routes.ts
entrée de navigation seulement si elle est utile
specs au voisinage du code
```

`Suppliers` n'existe pas dans FoodShop à cette baseline.

## 3. Entrer dans la zone Admin

La route racine se trouve dans [`app.routes.ts`](../../client/src/app/app.routes.ts) :

```text
path: admin
canActivate: adminGuard
loadChildren: ADMIN_ROUTES
```

`adminGuard` décide si la session peut entrer. Le module de routes Admin est chargé paresseusement.
Ensuite, [`admin.routes.ts`](../../client/src/app/modules/admin/admin.routes.ts) installe
[`AdminLayout`](../../client/src/app/modules/admin/layouts/admin-layout/admin-layout.ts), dont les
enfants remplissent le `router-outlet`.

```mermaid
flowchart TD
    U[URL /admin] --> G[adminGuard]
    G -->|autorisé| R[ADMIN_ROUTES lazy]
    R --> L[AdminLayout]
    L --> N[Navigation]
    L --> O[router-outlet]
    O --> P[Page Admin active]
```

Voir [DOC-C](DOC-C-routing-lazy-loading-layouts.md) pour la cartographie détaillée du Router et
[DOC-D](DOC-D-auth-session-csrf-guards.md) pour la sécurité de session.

## 4. `AdminLayout`

Le layout est composé de quatre fichiers : TypeScript, template, styles et spec. Il fournit :

- la marque FoodShop Administration ;
- une navigation groupée ;
- un menu responsive ouvert/fermé par un signal ;
- la fermeture par `Escape` avec restitution du focus ;
- la conservation de l'audience Catalogue `INDIVIDUAL` ou `COMPANY` dans certains liens ;
- la déconnexion via `AuthSessionCoordinator` ;
- le `router-outlet` où Angular rend la page active.

```text
AdminLayout
├── sidebar
│   ├── marque
│   ├── bouton Menu responsive
│   ├── navigation
│   └── déconnexion
└── main
    └── router-outlet
        └── page Admin active
```

Le layout orchestre la navigation et la session. Il ne charge ni commandes, ni produits, ni stock.

## 5. Navigation visible et routes existantes

Le menu réel contient les entrées suivantes :

| Libellé | Route | Domaine | Page d'entrée |
|---|---|---|---|
| Tableau de bord | `/admin` | Dashboard | `AdminHomePage` |
| Commandes | `/admin/orders` | Orders | `AdminOrdersPage` |
| Réclamations | `/admin/claims` | Claims | `AdminClaimsPage` |
| Produits | `/admin/products` | Products | `AdminProductsPage` |
| Catégories | `/admin/catalog/categories` | Taxonomy | `AdminTaxonomyPage` |
| Stock | `/admin/stock` | Stock | `AdminStockPageComponent` |
| Promotions | `/admin/promotions` | Promotions | `AdminPromotionsPage` |
| Utilisateurs | `/admin/users` | Users | `AdminUsersPage` |
| Sociétés | `/admin/companies` | Companies | `AdminCompaniesPage` |
| Paramètres entreprise | `/admin/settings/seller` | Seller Settings | `AdminSellerSettingsPage` |
| Horaires du Shop Company | `/admin/settings/company-shop-schedule` | Schedule | `AdminCompanyShopSchedulePage` |
| Jours de livraison | `/admin/settings/delivery-days` | Delivery | `AdminDeliveryDaysPage` |
| Exceptions de livraison | `/admin/settings/delivery-exceptions` | Delivery | `AdminDeliveryExceptionsPage` |
| Exceptions d'ouverture | `/admin/settings/company-shop-date-exceptions` | Schedule | `AdminCompanyShopDateExceptionsPage` |

Une route peut exister sans lien direct dans le menu. C'est le cas des détails, créations, éditions,
factures, import JSON et historique des mouvements. L'utilisateur les atteint depuis une page
d'entrée.

```text
/admin
├── orders
│   ├── :id
│   └── :id/invoice
├── claims
│   ├── new
│   └── :id
├── products
│   ├── new
│   ├── import
│   └── :id/edit
├── catalog/categories
├── stock
│   └── movements
├── promotions
├── users
│   ├── new
│   └── :id
├── companies
│   ├── new
│   └── :id
└── settings/…
```

## 6. Carte des domaines

| Domaine | Objectif | Pages | Data-access principal | Suite |
|---|---|---|---|---|
| Dashboard | synthèse et accès rapides | `admin-home` | Dashboard API | ici |
| Orders | liste, workflow, détail | `orders`, `order-detail` | Orders, Packaging Types | DOC-J |
| Invoice | facture d'une Order | `invoice` | Invoices | DOC-J |
| Claims | liste, création, décision, outcomes | `claims`, `claim-create`, `claim-detail` | Claims | DOC-J |
| Products | catalogue administrable | liste, create, edit, import | Products | DOC-K/DOC-L |
| Taxonomy | catégories et sous-catégories | `taxonomy` | Taxonomy | DOC-K |
| Stock | niveaux et ajustements | `stock` | Stock | DOC-K |
| Stock Movements | historique du stock | `stock-movements` | Stock Movements | DOC-K |
| Promotions | règles promotionnelles | `promotions` | Promotions | DOC-K |
| Users | comptes Individual, Employee, Admin | liste, create, detail/edit | Users | cartographié ici |
| Companies | comptes Company et employés | liste, create, detail/edit | Companies, Packaging | cartographié ici |
| Seller Settings | identité vendeur et logo | `seller-settings` | Seller Settings | cartographié ici |
| Company Shop Schedule | horaires hebdomadaires | page dédiée | Schedule | cartographié ici |
| Delivery Days | jours/cutoff/timezone | page dédiée | Delivery Days | cartographié ici |
| Delivery Exceptions | exceptions datées | page dédiée | Delivery Exceptions | cartographié ici |
| Company Date Exceptions | ouvertures exceptionnelles | page dédiée | Date Exceptions | cartographié ici |

Les pages de Settings appartiennent à la même zone de navigation, mais leurs contrats HTTP restent
séparés. Une identité vendeur n'est pas une exception de livraison.

## 7. Patterns de navigation fonctionnelle

### 7.1 Liste vers détail

Orders, Claims, Users et Companies suivent directement ce parcours :

```text
liste
  → clic sur une ligne/action
  → route :id
  → lecture du paramètre
  → GET détail
  → page détail
```

Products utilise une route `:id/edit`, qui joue le rôle de détail éditable. Ces routes gardent les
listes légères et donnent une URL stable à la ressource sélectionnée.

### 7.2 Liste vers création

Claims, Products, Users et Companies possèdent une page `new` distincte :

```text
liste → page Create → formulaire valide → API → succès → navigation
```

### 7.3 Édition

Products sépare `product-create` et `product-edit`. Users et Companies combinent lecture et édition
dans leur page détail. Les formulaires réemploient surtout les mêmes modèles/services et conventions
de validation ; il n'existe pas de composant de formulaire Create/Edit générique partagé entre eux.

## 8. La couche `data-access`

Une page n'écrit pas `this.http.get(...)` pour chaque besoin. Le service API concentre le transport :

```mermaid
flowchart LR
    P[Page] --> S[ApiService]
    S --> H[HttpClient]
    H --> B[API Go]
    B --> J[JSON snake_case]
    J --> D[DTO]
    D --> M[Mapper]
    M --> F[Model frontend]
    F --> P
```

Cette séparation permet à la page de parler en termes de `AdminDashboard`, `AdminClaimDetail` ou
`AdminUser`, et au service de gérer URL, paramètres, méthode HTTP et adaptation de réponse.

### 8.1 Service API, état, helper et mapper

| Type | Responsabilité | Exemple réel |
|---|---|---|
| API service | transport HTTP et composition d'URL | `AdminDashboardApiService` |
| État de page | loading, données, filtre, action en cours | signaux de `AdminClaimsPage` |
| Helper pur | présentation sans I/O | `formatProductQuantity()` |
| Mapper | validation/adaptation DTO → modèle | `mapAdminDashboard()` |
| Page | orchestration route, service et UI | `AdminHomePage` |

Il n'existe pas de store Admin global. Les pages portent leur état local avec des signals et utilisent
les Observables retournés par HttpClient.

## 9. Les 18 services API

Chaque service possède une spec voisine. Les endpoints ci-dessous sont résumés par famille.

| Service | Domaine | Responsabilité | Endpoints principaux | Consommateurs | Tests |
|---|---|---|---|---|---|
| `AdminDashboardApiService` | Dashboard | charger la synthèse | `GET /admin/dashboard` | Home | service spec |
| `AdminOrdersApiService` | Orders | lire et faire avancer le workflow | liste, détail, validate, paid, preparation, delivery, cancel | Orders, Detail, Claim Create | service spec |
| `AdminInvoicesApiService` | Invoice | lire/générer la facture | invoice JSON, génération PDF | Invoice, Order Detail | service spec |
| `AdminClaimsApiService` | Claims | créer, lire et décider | liste/détail/create, accept/refuse, replacement prepare/deliver | trois pages Claims | service spec |
| `AdminProductsApiService` | Products | administrer produits et imports | CRUD, image, publications, export/import | Products, Create, Edit, Import, Promotions, Order Detail | service spec |
| `AdminTaxonomyApiService` | Taxonomy | gérer la hiérarchie | catégories, sous-catégories, ordre | Taxonomy | service spec |
| `AdminStockApiService` | Stock | lire et ajuster les niveaux | liste, ajustement | Stock | service spec |
| `AdminStockMovementsApiService` | Stock | lire l'historique filtré | `/admin/stock/movements` | Stock Movements | service spec |
| `AdminPromotionsApiService` | Promotions | gérer les promotions | liste, create, update, disable | Promotions | service spec |
| `AdminUsersApiService` | Users | gérer comptes et invitations | liste/create/detail/update, activation, liens mot de passe | Users, User Create/Detail, Company Detail | service spec |
| `AdminCompaniesApiService` | Companies | gérer sociétés et employés | liste/create/detail/update, activation, employés | Companies, Company Create/Detail | service spec |
| `AdminCompanyPackagingApiService` | Packaging Company | lire solde et enregistrer mouvements | packaging balance/movements | Company Detail | service spec |
| `AdminPackagingTypesApiService` | Packaging Orders | charger les types d'emballage | `/admin/packaging-types` | Order Detail | service spec |
| `AdminSellerSettingsApiService` | Settings | gérer identité vendeur et logo | `/admin/settings/seller`, logo | Seller Settings | service spec |
| `AdminCompanyShopScheduleApiService` | Settings | lire/modifier les horaires Company | `/admin/settings/company-shop-schedule` | Schedule | service spec |
| `AdminDeliveryDaysApiService` | Settings | lire/modifier jours et cutoff | `/admin/settings/delivery-days` | Delivery Days | service spec |
| `AdminDeliveryExceptionsApiService` | Settings | gérer les exceptions livraison | CRUD `/admin/settings/delivery-exceptions` | Delivery Exceptions | service spec |
| `AdminCompanyShopDateExceptionsApiService` | Settings | gérer les exceptions d'ouverture | CRUD `/admin/settings/company-shop-date-exceptions` | Company Date Exceptions | service spec |

Le préfixe `Admin` indique la zone, le nom central le domaine et `ApiService` la responsabilité de
transport. `providedIn: 'root'` laisse Angular fournir une instance injectable.

## 10. DTO, modèles et mappers

Un type TypeScript placé sur `HttpClient.get<MyDto>()` aide le compilateur, mais ne valide pas le JSON
reçu. Le serveur, un proxy ou un bug peut toujours produire une valeur inattendue à l'exécution.

```text
JSON { pending_orders: "2" }
  → AdminDashboardDto
  → mapAdminDashboard()
  → validation des comptes, IDs, dates, statuts et tableaux
  → AdminDashboard { pendingOrders: "2" }
```

Les mappers FoodShop peuvent :

- refuser un ID non canonique ou une quantité mal formée ;
- transformer `snake_case` en `camelCase` ;
- transformer un timestamp valide en `Date` ;
- préserver les grands entiers sous forme de string ou `bigint` ;
- vérifier des invariants entre statut, outcome et matérialisation ;
- geler certaines projections avec `Object.freeze`.

Trois degrés de complexité :

1. `admin-dashboard-api.mapper.ts` valide compteurs, statuts et dates ;
2. `admin-users-api.mapper.ts` adapte liste, création et détail ;
3. `admin-claims-api.mapper.ts` vérifie aussi les cohérences Claim/Outcome/CreditNote/Replacement.

Tous les domaines n'ont pas un fichier mapper séparé. Certains petits contrats placent une fonction
de mapping dans le fichier de modèles ou dans le service. L'architecture réelle reste la même : la
réponse externe est adaptée avant d'alimenter la page.

### 10.1 Carte modèles/DTO/mapper

| Domaine | Fichier modèles/DTO | Mapper dédié |
|---|---|---|
| Dashboard | `admin-dashboard-api.models.ts` | oui |
| Orders liste | `admin-orders-api.models.ts` | oui |
| Order détail | `admin-order-detail-api.models.ts` | oui |
| Invoice | `admin-invoices-api.models.ts` | validation locale/service |
| Claims | `admin-claims-api.models.ts` | oui |
| Products/import | `admin-products-api.models.ts` | mapping local/service |
| Taxonomy | `admin-taxonomy-api.models.ts` | oui |
| Stock | `admin-stock-api.models.ts` | oui |
| Stock movements | `admin-stock-movements-api.models.ts` | oui |
| Promotions | `admin-promotions-api.models.ts` | oui |
| Users | `admin-users-api.models.ts` | oui |
| Companies | `admin-companies-api.models.ts` | oui |
| Company packaging | `admin-company-packaging-api.models.ts` | oui |
| Packaging types | `admin-packaging-types-api.models.ts` | oui |
| Seller settings | `admin-seller-settings-api.models.ts` | mapping local |
| Company schedule | `admin-company-shop-schedule.models.ts` | mapping local |
| Delivery days | `admin-delivery-days.models.ts` | mapping local |
| Delivery exceptions | `admin-delivery-exceptions.models.ts` | mapping local |
| Company date exceptions | `admin-company-shop-date-exceptions.models.ts` | mapping local |

## 11. Modèles Admin et projections client

`AdminOrder` et `ClientOrder` parlent de la même commande métier, mais ne constituent pas le même
contrat. Admin expose des informations et actions de workflow : validation, préparation, livraison,
paiement, annulation et événements internes autorisés. Le client reçoit une projection limitée à son
historique et à ses droits. De même, la facture Admin et la facture client n'ont pas à partager leur
page ou leur service.

Cette séparation évite qu'un champ ou une action administrative devienne disponible dans Shop par
simple réutilisation d'un modèle trop large.

## 12. La page comme container

Une page routée orchestre généralement :

```text
route/query params
  → état local
  → appel API
  → succès ou erreur
  → signaux mis à jour
  → template
```

Elle injecte ses services, possède `loading`, `error`, données et formulaire, puis expose au template
des actions nommées. `AdminHomePage` est l'exemple le plus simple : `ngOnInit()` appelle `load()`, le
service retourne un `AdminDashboard`, puis la page choisit entre chargement, erreur, états vides et
contenu.

### 12.1 Une liste : Claims

`AdminClaimsPage` lit `page`, `status` et `order_number` dans `queryParamMap`. Elle valide le numéro
métier, appelle `AdminClaimsApiService.list()`, conserve items/total dans des signals et renvoie les
changements de filtre vers l'URL. La pagination lance donc une nouvelle requête. Un compteur de
génération empêche une réponse ancienne d'écraser une requête plus récente.

### 12.2 Un détail : User

`AdminUserDetailPage` suit ce flux :

```text
ActivatedRoute.paramMap/snapshot
  → id
  → AdminUsersApiService.getUser(id)
  → AdminUserDetail
  → reset du formulaire
  → template
```

La même page orchestre update, activation/désactivation et invitation/reset de mot de passe, avec un
signal distinct pour chaque action longue.

## 13. Formulaires Admin

FoodShop utilise principalement les Reactive Forms : `FormGroup`, `FormControl`, validators et
liaisons `formControlName`. `AdminUserCreatePage` est un exemple lisible :

1. les contrôles déclarent leurs validateurs ;
2. `submit()` empêche un double envoi ;
3. un formulaire invalide est marqué `touched` et le premier champ invalide reçoit le focus ;
4. la valeur brute est transformée en `AdminCreateUserRequest` snake_case ;
5. le service effectue le POST ;
6. le succès navigue vers la liste ;
7. les codes d'erreur publics deviennent des messages contrôlés.

Les validations couvrent notamment présence, email, longueur Unicode, minimum, format et cohérence
conditionnelle. Elles améliorent l'UX ; elles ne remplacent jamais la validation autoritaire de l'API
Go.

## 14. États UI communs

### 14.1 Chargement et actions

| État | Usage typique |
|---|---|
| `loading` | lecture liste/détail initiale |
| `saving` | create/update en cours |
| `deleting` ou `busy` | suppression/action globale |
| signal d'action dédié | activation, email, remplacement, workflow Order |

Les boutons sont désactivés pendant l'action et les méthodes gardent aussi contre le double appel.

### 14.2 Vide, erreur et chargement

Ces états ont des sens différents :

- **loading** : la réponse n'est pas encore connue ;
- **empty** : la réponse a réussi avec zéro résultat ;
- **error** : la réponse n'a pas pu être obtenue ou validée.

Le Dashboard distingue par exemple « Aucune commande » d'une erreur de chargement. Claims, Products,
Stock et les pages Settings possèdent leurs propres états vides ou messages contrôlés.

### 14.3 Erreurs

| Stratégie réelle | Exemple |
|---|---|
| booléen + message générique + retry | Dashboard |
| message selon code public API | User Create/Detail, Company Create |
| erreur de champ/filtre avant requête | Claims order number |
| conflit de version puis reload | User/Company Detail |
| conservation du formulaire après échec | formulaires Create/Edit |
| message d'action local dans un dialog | image, stock, taxonomy |

Les pages n'affichent pas les détails techniques ou SQL du backend.

## 15. Confirmations et dialogs

Les dialogs sont majoritairement des sections conditionnelles locales à leur page, avec
`role="dialog"`, `aria-modal`, `CdkTrapFocus`, focus initial et retour du focus selon le besoin. Ils ne
forment pas aujourd'hui une bibliothèque de composants Dialog Admin séparée.

| Page | But du dialog | Entrée | Sortie/action |
|---|---|---|---|
| Products | activer/désactiver, publier | produit sélectionné | confirmation ou annulation |
| Product Edit | supprimer l'image | état image | delete/cancel |
| Taxonomy | create/edit/delete catégorie/sous-catégorie | mode + ressource | mutation/cancel |
| Stock | ajuster une quantité | produit | adjustment/cancel |
| Promotions | créer/modifier | promotion éventuelle | save/cancel |
| Company Detail | association Employee, packaging, confirmations | Company + sélection | mutation/cancel |
| Order Detail | transitions et saisies de workflow | Order courante | action/cancel |
| Delivery/Date Exceptions | create/edit/delete | exception | mutation/cancel |
| User Detail | désactivation | User | confirm/cancel |

Promotions conserve aussi un `confirm()` natif pour la désactivation. Le dépôt utilise donc deux
patterns réels ; DOC-I les constate sans proposer de refactoring.

## 16. Helpers partagés Admin

[`modules/admin/shared`](../../client/src/app/modules/admin/shared) contient :

| Fichier | Rôle |
|---|---|
| `admin-formatters.ts` | labels de statuts, raisons, événements et montants |
| `catalog-audience.ts` | audience `INDIVIDUAL`/`COMPANY`, parsing et libellés |
| `product-quantity-display.ts` | quantité et pluriel selon l'unité |

`formatProductQuantity()` centralise par exemple l'affichage de `5.000 PIECE` en `5 PIECES` et garde
le format adapté aux unités pondérales. Dashboard, Claims, Orders, Invoice, Products et Stock peuvent
ainsi partager la même règle, couverte par une spec pure.

Orders possède aussi deux helpers locaux dans son dossier de page : `admin-orders-date.ts` construit
les bornes de période et `admin-orders-state.ts` sérialise et parse les filtres et le curseur. Ils
restent près de la page car ils servent ce parcours précis, avec leurs propres specs.

Le dossier global [`src/app/shared`](../../client/src/app/shared) accueille ce qui traverse plusieurs
features, comme `civil-date.ts` ou la mascotte. `modules/admin/shared` reste privé à la zone Admin.

## 17. Dépendances entre domaines

Admin n'importe aucun fichier de `modules/shop`. Les dépendances externes significatives sont le
coordinator de session dans le layout, la page Not Found Core et le formatter global de date civile.

À l'intérieur d'Admin, les services restent dans `data-access`. Quelques pages composent plusieurs
domaines lorsqu'un cas d'usage le demande :

```mermaid
flowchart TD
    OD[Order Detail] --> O[Orders API]
    OD --> P[Products API]
    OD --> PT[Packaging Types API]
    OD --> I[Invoices API]
    CC[Claim Create] --> O
    CC --> C[Claims API]
    CD[Company Detail] --> CO[Companies API]
    CD --> U[Users API]
    CD --> PK[Company Packaging API]
```

La page compose des services indépendants ; Products n'importe pas Orders et Orders n'importe pas
Products. Cette direction évite le couple problématique `Orders → Products → Orders`.

## 18. Dashboard, Users, Companies et Settings

### 18.1 Dashboard

`AdminHomePage` est la porte d'entrée. Son API dédiée renvoie métriques, commandes récentes,
distribution des statuts et stock critique. Les cartes et liens orientent vers les domaines ; le
Dashboard ne réimplémente pas leurs workflows.

### 18.2 Users

```text
users → user-create → user-detail/edit
  ↕         ↕              ↕
AdminUsersApiService + models + mapper
```

La liste filtre et pagine. Create construit le compte et déclenche le parcours d'invitation. Detail
charge puis édite le snapshot, active/désactive et gère les liens de mot de passe.

### 18.3 Companies

La structure liste/create/detail ressemble à Users, mais Company Detail compose aussi associations
Employee et packaging. Les modèles gardent Company, compte principal et associations explicites.

### 18.4 Settings

Seller Settings, Company Schedule, Delivery Days, Delivery Exceptions et Company Date Exceptions ont
des pages et services distincts. La navigation les regroupe pour l'utilisateur ; la couche data-access
préserve leurs contrats et mutations séparés.

## 19. Frontières des prochains chapitres

- Orders, Invoice et Claims : architecture générale ici, workflow détaillé dans **DOC-J**.
- Products, Taxonomy, Stock et Promotions : architecture générale ici, détails dans **DOC-K**.
- Products Import/Export JSON : placé derrière `AdminProductsApiService` et `product-import`, détaillé
  dans **DOC-L**.

## 20. Tests Admin

Les 57 specs se répartissent ainsi :

| Zone | Specs |
|---|---:|
| Pages | 28 |
| Data-access | 25 |
| Layout | 1 |
| Shared | 2 |
| Routing Admin | 1 |

```text
Page Spec
  → faux ApiService

Api Service Spec
  → HttpTestingController

Mapper Spec
  → DTO pur valide/invalide

Helper Spec
  → fonction pure
```

### 20.1 Test de service

La spec Dashboard appelle `service.get()`, attend exactement `GET /admin/dashboard`, fournit un DTO
avec `flush()`, puis vérifie le modèle mappé. `http.verify()` garantit qu'aucune requête ne reste en
attente. Un autre test injecte un compteur mal formé et attend une erreur de mapping.

### 20.2 Test de mapper

La spec Claims couvre DTO valides, statuts, grandes valeurs, dates, ownership et invariants. Elle
injecte aussi enums, IDs, quantités et combinaisons invalides pour vérifier le rejet à la frontière.

### 20.3 Test de page liste

Une page spec remplace le service par un `jasmine.SpyObj`, configure route et Router, retourne `of()`,
`Subject` ou `throwError()`, lance `detectChanges()`, puis vérifie état, appels et DOM.

### 20.4 Test de formulaire

La spec User Create vérifie formulaire invalide, rôles, validation conditionnelle, focus du premier
champ, body exact, blocage du double submit, navigation et messages d'erreur contrôlés.

## 21. Conventions de nommage

| Convention | Signification |
|---|---|
| `admin-*.ts` | code appartenant à la zone Admin |
| `*api.service.ts` | transport HTTP injectable |
| `*api.models.ts` ou `*.models.ts` | DTO, requêtes et modèles du domaine |
| `*api.mapper.ts` | validation/adaptation de frontière |
| `*.spec.ts` | test voisin du fichier ou de la page |
| `pages/<fonction>/` | page routée avec TS, HTML, SCSS et spec |

Les noms permettent de partir d'une URL ou d'un écran et de retrouver rapidement sa chaîne de
dépendances.

## 22. Retrouver et lire une fonctionnalité

Pour `/admin/claims` :

1. ouvrir `admin.routes.ts` et trouver `path: 'claims'` ;
2. ouvrir `pages/claims/admin-claims.ts` ;
3. relever `AdminClaimsApiService` dans les injections ;
4. ouvrir le service, puis ses modèles et son mapper ;
5. lire `admin-claims.html` pour le rendu ;
6. lire les specs de page, service et mapper.

Pour lire un service API : injections, endpoint, paramètres, request DTO, appel HttpClient, mapper,
Observable retourné, puis spec. Pour lire un mapper : entrée, validations, conversions, invariants,
modèle final, puis cas invalides. Pour lire une page : route, injections, état, formulaire, chargement,
actions, erreurs, template, puis spec.

## 23. Ajouter un domaine futur

Checklist issue de l'architecture actuelle :

1. définir une responsabilité et ses limites ;
2. définir DTO, requêtes et modèles ;
3. ajouter un mapper lorsque la frontière le justifie ;
4. créer un service API ciblé ;
5. créer la ou les pages ;
6. déclarer les routes dans l'ordre correct ;
7. ajouter une entrée de navigation seulement si elle constitue une entrée utilisateur ;
8. tester mapper, service et pages au bon niveau ;
9. déplacer vers `admin/shared` uniquement ce qui est réellement utilisé par plusieurs domaines ;
10. déplacer vers `src/app/shared` uniquement ce qui traverse plusieurs features.

## 24. Flux central à retenir

```mermaid
flowchart TD
    A[Utilisateur Admin] --> URL[URL /admin/...]
    URL --> G[adminGuard]
    G --> L[AdminLayout]
    L --> R[Route enfant]
    R --> P[Page container]
    P --> S[Admin ApiService]
    S --> H[HttpClient]
    H --> GO[API Go]
    GO --> JSON[JSON snake_case]
    JSON --> DTO[DTO frontend]
    DTO --> M[Mapper/validation]
    M --> MODEL[Model camelCase]
    MODEL --> STATE[Signals/formulaire]
    STATE --> T[Template]
    T --> A
```

## 25. Exercices

1. Partez de `/admin/users/:id` et retrouvez route, page, service, modèles, mapper et specs.
2. Comparez `AdminDashboardDto` et `AdminDashboard`. Relevez cinq transformations ou validations.
3. Trouvez trois routes Admin absentes du menu et expliquez comment l'utilisateur les atteint.
4. Suivez l'affichage d'une quantité depuis un modèle jusqu'à `formatProductQuantity()`.
5. Dessinez les dépendances de Company Detail sans ouvrir son template.

### Corrigé indicatif

1. `admin.routes.ts` → `user-detail` → Users service/models/mapper → specs correspondantes.
2. Snake case/camel case, compteurs canoniques, dates, IDs et statuts font partie des contrôles.
3. Par exemple `claims/new`, `products/:id/edit` et `stock/movements`, atteints depuis leur page mère.
4. La page importe le helper Admin partagé et le template appelle la fonction avec valeur et unité.
5. Companies API, Users API et Company Packaging API sont les dépendances transversales principales.

## 26. Points à retenir

- `/admin` est protégé avant le lazy loading et rendu dans un layout commun.
- Les routes séparent les domaines et les pages d'entrée des routes de travail.
- Les pages orchestrent l'UI ; les services API transportent les données.
- Les types TypeScript seuls ne valident pas le JSON : les mappers constituent une vraie frontière.
- Les projections Admin restent distinctes des projections client.
- Les états loading, empty, error et action pending sont explicites.
- Les helpers Admin assurent une présentation cohérente entre domaines.
- La suite de tests vérifie séparément page, HTTP, mapping et fonctions pures.
- Cette structure permet d'ajouter un domaine sans restructurer toute l'administration.
