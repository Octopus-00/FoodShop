# DOC-C — Routing, lazy loading et layouts

## Objectifs

Ce chapitre explique comment FoodShop transforme une URL en page Angular. À la fin, vous
saurez suivre ce parcours :

```text
URL
→ Router Angular
→ route
→ guard éventuel
→ chargement différé
→ layout éventuel
→ composant
→ router-outlet
```

Vous saurez également distinguer une page, un composant et un layout, retrouver un paramètre
dynamique, comprendre les query parameters et expliquer pourquoi un guard frontend ne
remplace jamais la sécurité de l'API Go.

Le code audité correspond au commit :

```text
b6495c6cba1863aeb319cd527ec9384fb481e9c9
docs(angular): explain application bootstrap and structure
```

## 1. Le Router comme réceptionniste

Imaginez FoodShop comme un bâtiment :

| Élément web | Analogie |
|---|---|
| URL | Adresse demandée par le visiteur |
| Router | Réceptionniste qui lit l'adresse |
| Route | Règle qui indique la destination |
| Guard | Contrôle d'accès avant l'entrée |
| Layout | Cadre commun d'une zone du bâtiment |
| Component | Élément d'interface dans la pièce |
| Page | Composant principal associé à une URL |

Pour l'URL `/admin/orders/48771`, le Router reconnaît d'abord la zone `/admin`, vérifie son
guard, charge ses routes, entre dans `AdminLayout`, puis sélectionne `orders/:id`. La valeur
`48771` devient le paramètre `id` de `AdminOrderDetailPage`.

```mermaid
flowchart LR
    URL[/admin/orders/48771] --> R[Router]
    R --> A[branche admin]
    A --> G[adminGuard]
    G --> L[AdminLayout]
    L --> P[AdminOrderDetailPage]
```

Le Router ne demande pas les données de la commande. Après son affichage, la page utilise son
service API pour cela. Routing frontend et appel HTTP sont deux mécanismes différents.

## 2. Où se trouve le routing FoodShop ?

Le frontend possède six fichiers `*.routes.ts` :

1. [`app.routes.ts`](../../client/src/app/app.routes.ts), table racine ;
2. [`admin.routes.ts`](../../client/src/app/modules/admin/admin.routes.ts) ;
3. [`auth.routes.ts`](../../client/src/app/modules/auth/auth.routes.ts) ;
4. [`public.routes.ts`](../../client/src/app/modules/public/public.routes.ts) ;
5. [`shop.routes.ts`](../../client/src/app/modules/shop/shop.routes.ts) ;
6. [`client-orders.routes.ts`](../../client/src/app/modules/shop/orders/client-orders.routes.ts).

Tous exportent une valeur de type `Routes`, c'est-à-dire un tableau de configurations de
routes Angular.

```typescript
import { Routes } from '@angular/router';

export const routes: Routes = [
  // objets Route
];
```

L'application compte 56 objets de configuration si l'on inclut les routes enveloppes et leurs
enfants. Une fois les parents et enfants assemblés, ils décrivent 42 chemins finaux, dont trois
wildcards.

## 3. Lire `app.routes.ts`

La table racine est fournie au Router par `provideRouter(routes)` dans `app.config.ts`. Elle
sépare les grandes zones fonctionnelles.

### 3.1 Route Admin

```typescript
{
  path: 'admin',
  canActivate: [adminGuard],
  loadChildren: () =>
    import('./modules/admin/admin.routes').then(({ ADMIN_ROUTES }) => ADMIN_ROUTES),
}
```

- `path: 'admin'` reconnaît le segment `/admin` ;
- `canActivate` demande à `adminGuard` si la branche peut être activée ;
- `loadChildren` charge à la demande le tableau `ADMIN_ROUTES`.

### 3.2 Routes Auth

`/login` est protégée par `guestGuard`. Les trois flux de mot de passe sont publics au niveau
du Router :

- `/forgot-password` ;
- `/set-password` ;
- `/reset-password`.

Chaque entrée charge une constante différente depuis le même fichier `auth.routes.ts`.

### 3.3 Commandes client et Shop

```typescript
{
  path: 'shop/orders',
  canActivate: [customerOrdersGuard],
  loadChildren: () => import(/* ...client-orders.routes... */),
},
{
  path: 'shop',
  canActivate: [shopGuard],
  loadChildren: () => import(/* ...shop.routes... */),
}
```

La branche des commandes client est distincte de la branche principale Shop. Elle possède son
propre guard et ses propres routes enfants.

### 3.4 Public et wildcard

```typescript
{
  path: '',
  loadChildren: () =>
    import('./modules/public/public.routes').then(({ PUBLIC_ROUTES }) => PUBLIC_ROUTES),
},
{ path: '**', component: NotFoundPage }
```

La route vide délègue les URLs publiques. `**`, placée en dernier, récupère toute URL qui n'a
correspondu à aucune règle précédente.

### 3.5 Propriétés présentes et absentes

Dans les six fichiers réels, FoodShop utilise :

- `path` ;
- `component` ;
- `loadChildren` ;
- `canActivate` ;
- `children` ;
- `providers` ;
- `pathMatch` ;
- `data`.

Il n'utilise actuellement ni `canMatch` ni `loadComponent` dans ces fichiers. Ce constat est
important : l'architecture est standalone, mais les pages des fichiers de fonctionnalités sont
importées statiquement puis référencées avec `component`.

### 3.6 Le rôle de `pathMatch: 'full'`

Un chemin vide peut correspondre au début de nombreuses URLs. `pathMatch: 'full'` demande à
Angular que toute la partie restante de l'URL soit vide. FoodShop l'utilise pour la page Home,
la page Login et la liste `/shop/orders` : ces composants correspondent à la racine exacte de
leur branche, pas à tous ses descendants.

## 4. Pourquoi l'ordre des routes est important

Angular évalue la configuration dans l'ordre pour trouver une branche compatible. Dans
FoodShop, `/shop/orders` est déclaré avant `/shop`.

```text
ordre réel
1. shop/orders
2. shop
```

Si l'ordre conceptuel était inversé :

```text
1. shop
2. shop/orders
```

la branche `shop` pourrait accepter le premier segment. Sa wildcard interne pourrait ensuite
traiter `orders` comme une route Shop inconnue, au lieu de laisser la branche spécialisée des
commandes faire son travail. La route la plus spécifique est donc déclarée avant la route plus
générale.

Les routes `orders/:id/invoice` et `orders/:id` suivent le même principe dans l'Admin : la route
de facture, plus précise, précède le détail général.

Les chemins statiques comme `claims/new`, `products/new` et `products/import` sont également
placés avant les routes dynamiques proches lorsque leur ambiguïté pourrait augmenter.

## 5. Routes statiques et routes dynamiques

Une route statique possède des segments fixes :

```text
/admin/orders
```

Une route dynamique contient un emplacement variable précédé de `:` :

```text
/admin/orders/:id
```

Pour :

```text
/admin/orders/48771
```

Angular produit conceptuellement :

```text
id = "48771"
```

La valeur reste une chaîne tant que l'application ne la transforme pas explicitement.

### 5.1 Lecture avec `ActivatedRoute`

[`AdminOrderDetailPage`](../../client/src/app/modules/admin/pages/order-detail/admin-order-detail.ts)
lit le paramètre ainsi :

```typescript
private readonly id = this.route.snapshot.paramMap.get('id') ?? '';
```

`ActivatedRoute` représente la route actuellement activée. `snapshot` donne une photographie
de ses valeurs au moment de la création du composant. `paramMap.get('id')` lit le segment
dynamique.

### 5.2 Numéro métier après checkout

La route Shop est :

```typescript
{ path: 'order-success/:orderNumber', component: OrderSuccessPage }
```

[`OrderSuccessPage`](../../client/src/app/modules/shop/pages/order-success/order-success.ts)
utilise :

```typescript
readonly orderNumber = this.route.snapshot.paramMap.get('orderNumber') ?? '';
```

Ici le paramètre n'est pas l'identifiant technique de la commande, mais son numéro métier.

### 5.3 Paramètre de route et query parameter

Comparez :

```text
/admin/orders/48771
```

`48771` fait partie du chemin et remplit `:id`.

```text
/shop/orders?page=2
```

`page=2` vient après `?`. C'est un query parameter. Il affine l'état de la page sans choisir
une autre déclaration de route.

## 6. Arbre complet des URLs

### 6.1 Public et Auth

```text
/
├── contact
├── login
├── forgot-password
├── set-password
└── reset-password
```

La représentation en arbre regroupe ici des routes racines pour faciliter la lecture. Elles
restent déclarées par plusieurs branches distinctes dans `app.routes.ts`.

### 6.2 Shop

```text
/shop
├── profile
├── cart
├── order-success/:orderNumber
├── orders
│   ├── :id
│   └── :id/invoice
└── **
```

`/shop/orders` est chargé par la branche racine spécialisée, pas comme enfant de
`SHOP_ROUTES`.

### 6.3 Admin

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
├── catalog
│   └── categories
├── stock
│   └── movements
├── promotions
├── users
│   ├── new
│   └── :id
├── companies
│   ├── new
│   └── :id
├── settings
│   ├── seller
│   ├── company-shop-schedule
│   ├── delivery-days
│   ├── delivery-exceptions
│   └── company-shop-date-exceptions
└── **
```

## 7. Le routing Admin en profondeur

`app.routes.ts` reconnaît `/admin`, exécute `adminGuard`, puis charge `ADMIN_ROUTES`.

Le tableau Admin possède une route enveloppe :

```typescript
{
  path: '',
  component: AdminLayout,
  children: [
    { path: '', component: AdminHomePage },
    // autres pages
  ],
}
```

Le segment vide n'ajoute rien à l'URL. Il installe `AdminLayout` comme parent de toutes les
pages enfants.

### `/admin`

```text
/admin
→ app.routes.ts
→ adminGuard
→ chargement de ADMIN_ROUTES
→ AdminLayout
→ enfant path ""
→ AdminHomePage
```

### `/admin/orders`

```text
/admin/orders
→ branche /admin
→ AdminLayout
→ enfant orders
→ AdminOrdersPage
```

### `/admin/orders/48771`

```text
/admin/orders/48771
→ branche /admin
→ AdminLayout
→ enfant orders/:id
→ id = "48771"
→ AdminOrderDetailPage
```

### `/admin/claims/2`

```text
/admin/claims/2
→ branche /admin
→ AdminLayout
→ enfant claims/:id
→ id = "2"
→ AdminClaimDetailPage
```

Les pages Products, Users, Companies et Settings suivent le même mécanisme. `adminGuard` est
placé sur la branche parent : il protège donc l'entrée dans toute la zone Admin.

## 8. Le routing Shop

### 8.1 Catalogue

La route finale `/shop` correspond à la route enfant vide de `SHOP_ROUTES` :

```typescript
{
  path: '',
  component: CatalogGatePage,
  providers: [CatalogState],
}
```

`CatalogGatePage` compose l'expérience catalogue et décide de l'affichage selon le contexte
Shop. `CatalogState` est attaché à cette route précise.

### 8.2 Profil

```typescript
{
  path: 'profile',
  canActivate: [individualProfileGuard],
  component: ProfilePage,
}
```

Le `shopGuard` parent intervient d'abord, puis `individualProfileGuard` contrôle la page plus
spécifique.

### 8.3 Panier

```typescript
{
  path: 'cart',
  canActivate: [employeeCartContextGuard],
  component: CartPage,
}
```

`employeeCartContextGuard` vérifie le contexte nécessaire aux Employees. DOC-D détaillera sa
logique.

### 8.4 Commandes client

Le fichier `client-orders.routes.ts` contient :

```typescript
{ path: '', pathMatch: 'full', component: ClientOrderListPage },
{ path: ':id/invoice', canActivate: [clientInvoiceGuard], component: ClientInvoicePage },
{ path: ':id', component: ClientOrderDetailPage },
```

La branche entière est déjà protégée par `customerOrdersGuard` dans `app.routes.ts`. La facture
possède un contrôle supplémentaire avec `clientInvoiceGuard`.

### 8.5 Pas de layout Shop routé

Il n'existe pas de route parent `ShopLayout` avec `router-outlet`. Les pages Shop incluent les
éléments communs dont elles ont besoin, notamment `ShopHeader`. Il ne faut donc pas présenter
`ShopHeader` comme un layout de route.

## 9. Auth et Public

### 9.1 `PublicLayout`

Les routes publiques et Auth placent leurs pages dans `PublicLayout`.

```typescript
{
  path: '',
  component: PublicLayout,
  children: [
    { path: '', pathMatch: 'full', component: HomePage },
    { path: 'contact', component: ContactPage },
  ],
}
```

Les quatre tableaux Auth utilisent également `PublicLayout`, chacun avec un enfant vide :

- `LoginPage` sous `/login` ;
- `ForgotPasswordPage` sous `/forgot-password` ;
- `PasswordPage` avec `data.mode = 'set'` sous `/set-password` ;
- `PasswordPage` avec `data.mode = 'reset'` sous `/reset-password`.

`PasswordPage` lit cette donnée avec `ActivatedRoute.snapshot.data`. Il s'agit de données de
configuration de route, ni d'un paramètre dynamique ni d'un query parameter.

### 9.2 `guestGuard`

Seule la route `/login` utilise `guestGuard`. Le but conceptuel est de laisser entrer un visiteur
anonyme et de rediriger une personne déjà connectée vers sa destination normale.

### 9.3 Page 404

La page réelle est
[`NotFoundPage`](../../client/src/app/core/pages/not-found/not-found.ts). Son lien de retour est
calculé selon la session : accueil public, Admin ou Shop.

## 10. Lazy loading

Sans chargement différé :

```text
démarrage
→ charger immédiatement toutes les fonctionnalités
```

Avec lazy loading :

```text
démarrage
→ charger le socle nécessaire
→ visite de /admin
→ importer admin.routes.ts
→ utiliser les routes Admin
```

FoodShop emploie `loadChildren` sur les frontières racines. Malgré son nom historique,
`loadChildren` ne charge pas ici un `NgModule`. Il charge un tableau standalone de routes.

### Décomposer la syntaxe

```typescript
loadChildren: () =>
  import('./modules/admin/admin.routes')
    .then(({ ADMIN_ROUTES }) => ADMIN_ROUTES)
```

1. `() =>` crée une fonction fléchée appelée par le Router au besoin.
2. `import(...)` effectue un import JavaScript dynamique et renvoie une Promise.
3. Le module JavaScript chargé contient plusieurs exports possibles.
4. `.then(...)` récupère `ADMIN_ROUTES`.
5. Le Router ajoute ce tableau sous le chemin `/admin`.

### `loadChildren` et `loadComponent`

- `loadChildren` retourne un ensemble de routes enfants.
- `loadComponent` retournerait directement un composant standalone.

FoodShop est compatible avec le chargement direct de composants standalone, mais les six
fichiers audités n'utilisent actuellement aucun `loadComponent`. Dans les tableaux fonctionnels,
les pages sont importées en haut du fichier et référencées avec `component`.

Le lazy loading réel se situe donc au niveau des grandes branches, pas nécessairement de
chaque page individuelle.

## 11. Page, composant et layout

### Page

Une page est un composant associé directement à une route. Exemple :
`AdminOrderDetailPage` pour `/admin/orders/:id`.

### Composant

Un composant est une unité d'interface. Il peut être une page, mais aussi un élément inclus
dans une page, comme `ShopHeader` ou `ShopUserMenu`.

### Layout

Un layout fournit une structure commune à plusieurs pages et contient généralement un
`router-outlet` pour son enfant.

## 12. Les deux layouts routés

### 12.1 `PublicLayout`

Fichiers :

- [`public-layout.ts`](../../client/src/app/layouts/public-layout/public-layout.ts) ;
- [`public-layout.html`](../../client/src/app/layouts/public-layout/public-layout.html) ;
- [`public-layout.scss`](../../client/src/app/layouts/public-layout/public-layout.scss).

Son template contient une zone principale avec `router-outlet`, puis un footer commun avec un
lien vers `/contact`.

```mermaid
flowchart TD
    P[PublicLayout] --> O[router-outlet]
    P --> F[Footer FoodShop]
    O --> H[Home, Contact ou page Auth]
```

Une page publique n'a donc pas à recréer le footer.

### 12.2 `AdminLayout`

Fichiers :

- [`admin-layout.ts`](../../client/src/app/modules/admin/layouts/admin-layout/admin-layout.ts) ;
- [`admin-layout.html`](../../client/src/app/modules/admin/layouts/admin-layout/admin-layout.html) ;
- [`admin-layout.scss`](../../client/src/app/modules/admin/layouts/admin-layout/admin-layout.scss).

Il fournit :

- la marque FoodShop Administration ;
- la navigation Admin ;
- le menu responsive ;
- les liens actifs ;
- l'action de déconnexion ;
- la zone centrale `router-outlet`.

```mermaid
flowchart TD
    A[AdminLayout] --> N[Navigation latérale]
    A --> M[Menu responsive]
    A --> D[Déconnexion]
    A --> O[router-outlet enfant]
    O --> P[Page Admin sélectionnée]
```

`AdminOrderDetailPage` ne recrée donc ni la navigation, ni le menu, ni la déconnexion.

## 13. Les `router-outlet` imbriqués

FoodShop possède toujours le `router-outlet` racine de `App`. Les layouts en ajoutent un second
niveau pour leurs enfants.

### Zone Admin

```mermaid
flowchart TD
    APP[App] --> ROOT[router-outlet racine]
    ROOT --> L[AdminLayout]
    L --> CHILD[router-outlet enfant]
    CHILD --> PAGE[Page Admin]
```

### Zone Public/Auth

```mermaid
flowchart TD
    APP[App] --> ROOT[router-outlet racine]
    ROOT --> L[PublicLayout]
    L --> CHILD[router-outlet enfant]
    CHILD --> PAGE[Home, Contact ou Auth]
```

Le premier outlet reçoit le layout. Le second reçoit la page enfant. Oublier l'outlet enfant
laisserait le layout visible sans emplacement où afficher sa page.

## 14. Les guards dans le routing

Un guard intervient avant l'activation d'une route. Il peut retourner conceptuellement :

- `true`, pour autoriser ;
- une `UrlTree`, pour rediriger.

DOC-C montre leur emplacement. DOC-D expliquera leur logique complète.

| Guard | Fichier | Routes concernées | But conceptuel | Approfondi dans |
|---|---|---|---|---|
| `adminGuard` | `core/guards/admin.guard.ts` | `/admin/**` | Réserver la zone aux Admins | DOC-D |
| `guestGuard` | `core/guards/guest.guard.ts` | `/login` | Éviter la page Login à une personne déjà connectée | DOC-D |
| `shopGuard` | `core/guards/shop.guard.ts` | branche `/shop/**`, hors branche Orders spécialisée | Autoriser les identités Shop compatibles | DOC-D |
| `customerOrdersGuard` | `core/guards/customer-orders.guard.ts` | `/shop/orders/**` | Autoriser les clients et Employees concernés | DOC-D |
| `individualProfileGuard` | `core/guards/individual-profile.guard.ts` | `/shop/profile` | Réserver le profil au USER Individual | DOC-D |
| `employeeCartContextGuard` | `shop/employee-cart-context.guard.ts` | `/shop/cart` | Exiger une Company active pour l'Employee concerné | DOC-D |
| `clientInvoiceGuard` | `shop/orders/client-invoice.guard.ts` | `/shop/orders/:id/invoice` | Refuser la facture client aux Employees | DOC-D |
| `authGuard` | `core/guards/auth.guard.ts` | aucune route actuelle | Guard authentifié générique, actuellement inutilisé | DOC-D |

Aucun `canMatch` n'est présent dans les fichiers de routes actuels.

## 15. Route-scoped providers

Un provider global, déclaré avec `providedIn: 'root'` ou dans `app.config.ts`, peut vivre à
l'échelle de l'application.

Un provider de route est attaché à la route concernée :

```typescript
{ path: '', component: CatalogGatePage, providers: [CatalogState] }
```

```mermaid
flowchart TD
    APP[Application] --> SHOP[/shop catalogue]
    SHOP --> STATE[CatalogState]
    SHOP --> PAGE[CatalogGatePage]
```

Ici `CatalogState` appartient au contexte d'injection de la route catalogue. Son cycle de vie
peut suivre cette route plutôt que toute l'application. Il ne s'agit pas d'une variable globale
manuelle.

## 16. Wildcards et 404

Le chemin `**` signifie « tout ce qui n'a pas correspondu avant ».

FoodShop en possède trois :

1. wildcard interne Admin ;
2. wildcard interne Shop ;
3. wildcard racine globale.

```mermaid
flowchart LR
    U[URL inconnue] --> R[Routes dans l'ordre]
    R -->|aucune correspondance normale| W[**]
    W --> N[NotFoundPage]
```

La wildcard doit rester en dernier dans son tableau. Placée plus tôt, elle absorberait les
routes qui la suivent.

La branche des commandes client ne possède pas sa propre wildcard. Les branches Admin et Shop
en possèdent une, toutes deux dirigées vers la même `NotFoundPage`.

## 17. Navigation déclarative avec `routerLink`

Dans `PublicLayout` :

```html
<a routerLink="/contact">Contact</a>
```

Dans `AdminLayout` :

```html
<a routerLink="/admin/orders"
   routerLinkActive="active"
   ariaCurrentWhenActive="page">
  Commandes
</a>
```

`routerLink` demande au Router de naviguer sans recharger volontairement toute la page.
`routerLinkActive` applique une classe lorsque la route est active.

Un lien externe classique vers un autre site conserve naturellement `href`. Pour une route
interne SPA, `routerLink` permet au Router Angular d'orchestrer guards, état de navigation et
composants.

Les tableaux sont aussi possibles :

```html
<a [routerLink]="['/shop/orders', order.id]">Voir</a>
```

Angular assemble alors le chemin à partir de segments.

## 18. Navigation programmatique

Une navigation ne vient pas toujours d'un clic sur un lien.

### Après connexion

[`LoginPage`](../../client/src/app/modules/auth/pages/login/login.ts) calcule la destination
selon l'identité, puis appelle :

```typescript
this.router.navigateByUrl(destinationForIdentity(identity))
```

### Après checkout

[`CartPage`](../../client/src/app/modules/shop/pages/cart/cart.ts) navigue vers le numéro de
commande retourné :

```typescript
this.router.navigate(['/shop/order-success', result.orderNumber], {
  state: {
    confirmedOrderNumber: result.orderNumber,
    confirmedOrderId: result.orderId,
    totalTtcCents: result.totalTtcCents,
  },
});
```

`navigate` accepte ici un tableau de segments et un état de navigation. Cet état n'apparaît
pas comme query parameter dans l'URL.

### Après expiration de session

Le coordinateur d'expiration utilise :

```typescript
this.router.navigate(['/login'], { replaceUrl: true })
```

`replaceUrl` remplace l'entrée courante dans l'historique au lieu d'en ajouter une nouvelle.

## 19. `ActivatedRoute`

`ActivatedRoute` donne accès aux informations de la route active.

### Paramètre `:id`

Les pages Order Detail, Invoice, Claim Detail, Product Edit, User Detail et Company Detail
lisent toutes le paramètre `id` correspondant à leur route.

### Paramètre `:orderNumber`

`OrderSuccessPage` lit `orderNumber` depuis `paramMap`.

### Donnée statique

`PasswordPage` lit `snapshot.data['mode']`, fourni par `data: { mode: 'set' }` ou
`data: { mode: 'reset' }`.

### Snapshot ou abonnement

Une page de détail lit souvent un `snapshot` parce que son identifiant est fixé lors de sa
création. Une liste qui synchronise ses filtres avec l'URL s'abonne plutôt à `queryParamMap`
afin de réagir aux changements.

## 20. Query parameters Angular

La liste des commandes client lit sa page depuis l'URL :

```typescript
this.route.queryParamMap.subscribe((params) => {
  this.page.set(parsePage(params.get('page')));
  this.load();
});
```

Elle navigue ensuite ainsi :

```typescript
this.router.navigate([], {
  relativeTo: this.route,
  queryParams: page === 1 ? {} : { page },
});
```

Exemple obtenu :

```text
/shop/orders?page=2
```

D'autres pages Admin synchronisent des paramètres comme `customer_type`, `q`, `status`,
`active`, `category_id`, `cursor` ou `critical`.

### Ne pas confondre deux sortes de query parameters

```text
URL Angular : /admin/products?page=2&q=ail
```

Ces paramètres pilotent l'état du Router et de la page.

```text
Requête API : GET /admin/products?page=2&q=ail
```

Ces paramètres sont envoyés au backend par `HttpClient`. Les textes peuvent se ressembler,
mais l'un appartient à la navigation frontend et l'autre au protocole HTTP avec l'API. La page
peut lire les premiers, les valider, puis construire les seconds.

## 21. Six parcours de référence

### A. `/login`

```mermaid
flowchart LR
    U[/login] --> ROOT[app.routes]
    ROOT --> G[guestGuard]
    G --> AUTH[AUTH_ROUTES]
    AUTH --> L[PublicLayout]
    L --> P[LoginPage]
```

### B. `/shop`

```mermaid
flowchart LR
    U[/shop] --> ROOT[app.routes]
    ROOT --> G[shopGuard]
    G --> SR[SHOP_ROUTES]
    SR --> CS[CatalogState fourni par la route]
    CS --> P[CatalogGatePage]
```

### C. `/shop/cart`

```mermaid
flowchart LR
    U[/shop/cart] --> SG[shopGuard]
    SG --> SR[SHOP_ROUTES]
    SR --> EG[employeeCartContextGuard]
    EG --> P[CartPage]
```

### D. `/admin`

```mermaid
flowchart LR
    U[/admin] --> G[adminGuard]
    G --> AR[ADMIN_ROUTES]
    AR --> L[AdminLayout]
    L --> P[AdminHomePage]
```

### E. `/admin/orders/48771`

```mermaid
flowchart LR
    U[/admin/orders/48771] --> G[adminGuard]
    G --> L[AdminLayout]
    L --> R[orders/:id]
    R --> P[AdminOrderDetailPage]
```

### F. `/admin/claims/2`

```mermaid
flowchart LR
    U[/admin/claims/2] --> G[adminGuard]
    G --> L[AdminLayout]
    L --> R[claims/:id]
    R --> P[AdminClaimDetailPage]
```

## 22. Tableau de référence des routes

### Public et Auth

| URL | Protection | Layout | Page | Paramètre | Fichier |
|---|---|---|---|---|---|
| `/` | aucune | PublicLayout | HomePage | — | `public.routes.ts` |
| `/contact` | aucune | PublicLayout | ContactPage | — | `public.routes.ts` |
| `/login` | guestGuard | PublicLayout | LoginPage | — | `auth.routes.ts` |
| `/forgot-password` | aucune | PublicLayout | ForgotPasswordPage | — | `auth.routes.ts` |
| `/set-password` | aucune | PublicLayout | PasswordPage | `data.mode=set` | `auth.routes.ts` |
| `/reset-password` | aucune | PublicLayout | PasswordPage | `data.mode=reset` | `auth.routes.ts` |

### Shop

| URL | Protection | Layout | Page | Paramètre | Fichier |
|---|---|---|---|---|---|
| `/shop` | shopGuard | aucun layout routé | CatalogGatePage | — | `shop.routes.ts` |
| `/shop/profile` | shopGuard + individualProfileGuard | aucun | ProfilePage | — | `shop.routes.ts` |
| `/shop/cart` | shopGuard + employeeCartContextGuard | aucun | CartPage | — | `shop.routes.ts` |
| `/shop/order-success/:orderNumber` | shopGuard | aucun | OrderSuccessPage | `orderNumber` | `shop.routes.ts` |
| `/shop/orders` | customerOrdersGuard | aucun | ClientOrderListPage | — | `client-orders.routes.ts` |
| `/shop/orders/:id` | customerOrdersGuard | aucun | ClientOrderDetailPage | `id` | `client-orders.routes.ts` |
| `/shop/orders/:id/invoice` | customerOrdersGuard + clientInvoiceGuard | aucun | ClientInvoicePage | `id` | `client-orders.routes.ts` |
| `/shop/**` | shopGuard | aucun | NotFoundPage | wildcard | `shop.routes.ts` |

### Admin

Toutes ces routes héritent de `adminGuard` et de `AdminLayout`.

| URL | Protection | Layout | Page | Paramètre | Fichier route |
|---|---|---|---|---|---|
| `/admin` | adminGuard | AdminLayout | AdminHomePage | — | `admin.routes.ts` |
| `/admin/orders` | adminGuard | AdminLayout | AdminOrdersPage | — | `admin.routes.ts` |
| `/admin/orders/:id/invoice` | adminGuard | AdminLayout | AdminInvoicePage | `id` | `admin.routes.ts` |
| `/admin/orders/:id` | adminGuard | AdminLayout | AdminOrderDetailPage | `id` | `admin.routes.ts` |
| `/admin/claims` | adminGuard | AdminLayout | AdminClaimsPage | — | `admin.routes.ts` |
| `/admin/claims/new` | adminGuard | AdminLayout | AdminClaimCreatePage | — | `admin.routes.ts` |
| `/admin/claims/:id` | adminGuard | AdminLayout | AdminClaimDetailPage | `id` | `admin.routes.ts` |
| `/admin/products/new` | adminGuard | AdminLayout | AdminProductCreatePage | — | `admin.routes.ts` |
| `/admin/products/import` | adminGuard | AdminLayout | AdminProductImportPage | — | `admin.routes.ts` |
| `/admin/products/:id/edit` | adminGuard | AdminLayout | AdminProductEditPage | `id` | `admin.routes.ts` |
| `/admin/products` | adminGuard | AdminLayout | AdminProductsPage | — | `admin.routes.ts` |
| `/admin/catalog/categories` | adminGuard | AdminLayout | AdminTaxonomyPage | — | `admin.routes.ts` |
| `/admin/stock` | adminGuard | AdminLayout | AdminStockPageComponent | — | `admin.routes.ts` |
| `/admin/stock/movements` | adminGuard | AdminLayout | AdminStockMovementsPage | — | `admin.routes.ts` |
| `/admin/promotions` | adminGuard | AdminLayout | AdminPromotionsPage | — | `admin.routes.ts` |
| `/admin/users/new` | adminGuard | AdminLayout | AdminUserCreatePage | — | `admin.routes.ts` |
| `/admin/users/:id` | adminGuard | AdminLayout | AdminUserDetailPage | `id` | `admin.routes.ts` |
| `/admin/users` | adminGuard | AdminLayout | AdminUsersPage | — | `admin.routes.ts` |
| `/admin/companies/new` | adminGuard | AdminLayout | AdminCompanyCreatePage | — | `admin.routes.ts` |
| `/admin/companies/:id` | adminGuard | AdminLayout | AdminCompanyDetailPage | `id` | `admin.routes.ts` |
| `/admin/companies` | adminGuard | AdminLayout | AdminCompaniesPage | — | `admin.routes.ts` |
| `/admin/settings/seller` | adminGuard | AdminLayout | AdminSellerSettingsPage | — | `admin.routes.ts` |
| `/admin/settings/company-shop-schedule` | adminGuard | AdminLayout | AdminCompanyShopSchedulePage | — | `admin.routes.ts` |
| `/admin/settings/delivery-days` | adminGuard | AdminLayout | AdminDeliveryDaysPage | — | `admin.routes.ts` |
| `/admin/settings/delivery-exceptions` | adminGuard | AdminLayout | AdminDeliveryExceptionsPage | — | `admin.routes.ts` |
| `/admin/settings/company-shop-date-exceptions` | adminGuard | AdminLayout | AdminCompanyShopDateExceptionsPage | — | `admin.routes.ts` |
| `/admin/**` | adminGuard | AdminLayout | NotFoundPage | wildcard | `admin.routes.ts` |

La wildcard racine `/**` affiche également `NotFoundPage` sans layout fonctionnel imposé.

## 23. Tableau des layouts

| Layout | Routes | Responsabilité | Outlet ? | Éléments communs |
|---|---|---|---|---|
| `PublicLayout` | `/`, `/contact`, Auth | Cadre des pages publiques | oui | contenu principal, footer, lien Contact |
| `AdminLayout` | `/admin/**` | Shell de l'administration | oui | navigation, menu responsive, liens actifs, déconnexion |

Le Shop n'a pas de layout routé. Ses composants partagés, comme `ShopHeader`, sont importés
directement dans les pages qui en ont besoin.

## 24. Comment lire un fichier `routes.ts`

Utilisez cette méthode :

1. repérez la constante de type `Routes` ;
2. lisez chaque `path` dans l'ordre ;
3. cherchez un `canActivate` ou un `canMatch` ;
4. identifiez `component`, `loadComponent` ou `loadChildren` ;
5. cherchez des `children` ;
6. cherchez des `providers` attachés à la route ;
7. notez `pathMatch`, `data` et les paramètres `:nom` ;
8. vérifiez que la wildcard se trouve à la fin.

### Application à la route panier

```typescript
{
  path: 'cart',
  canActivate: [employeeCartContextGuard],
  component: CartPage,
}
```

1. Elle appartient à `SHOP_ROUTES`, lui-même monté sous `/shop`.
2. Son URL complète est donc `/shop/cart`.
3. `shopGuard` protège la branche parent.
4. `employeeCartContextGuard` protège cette page précise.
5. Le composant final est `CartPage`.
6. Aucun layout Shop routé ni provider propre n'est déclaré ici.

## 25. Erreurs fréquentes

### Confondre URL frontend et endpoint API

`/admin/orders/48771` peut être une route Angular visible. Un appel API peut employer un chemin
semblable, mais il passe par `HttpClient` et retourne des données, pas un composant.

### Confondre paramètre de route et query parameter

`:id` appartient à la structure du chemin. `?page=2` affine la navigation existante.

### Croire qu'un layout est une page métier

Le layout fournit le cadre partagé. Son outlet reçoit la page métier.

### Oublier le `router-outlet` enfant

Des routes `children` ont besoin d'un outlet dans le composant parent pour apparaître.

### Penser que lazy loading signifie appel API

Le lazy loading importe du code frontend. Une requête API charge des données métier.

### Confondre `loadChildren` avec un composant enfant

`loadChildren` retourne un tableau de routes. La relation visuelle parent/enfant est ensuite
portée par les routes et les outlets.

### Croire qu'un guard suffit pour la sécurité

Un guard améliore la navigation et l'expérience. Il ne peut pas protéger seul une donnée
backend contre une requête construite hors de l'application.

### Placer une wildcard trop tôt

Elle capterait les URLs destinées aux règles suivantes.

### Utiliser `href` au hasard pour une route interne

Un rechargement complet peut perdre l'état de navigation et contourner l'expérience SPA.
`routerLink` exprime explicitement une navigation Angular.

### Inventer un `loadComponent`

FoodShop est standalone, mais ses fichiers de routes actuels utilisent `loadChildren` puis
`component`. Il faut documenter le code réel.

## 26. Frontend et sécurité backend

La règle essentielle est :

```text
Angular Guard = contrôle UX et navigation
API Go = autorité de sécurité réelle
```

Même si `adminGuard` empêche un USER d'ouvrir `/admin`, cette personne peut fabriquer une
requête HTTP sans passer par Angular. Les endpoints `/admin/...` doivent donc vérifier eux-mêmes
l'authentification et le rôle Admin.

Le guard évite un écran incohérent et redirige correctement l'utilisateur. L'API protège les
données et les mutations.

## 27. Exercices

1. Quelle déclaration affiche Admin Order Detail ?
2. Que vaut `id` pour `/admin/orders/48771` ?
3. Quel guard protège toute la zone `/admin` ?
4. Quelle différence existe entre `loadChildren` et `loadComponent` ?
5. À quoi sert un `router-outlet` ?
6. Pourquoi `AdminLayout` possède-t-il son propre outlet ?
7. Que signifie `**` ?
8. Dessinez le parcours de `/shop/cart`.
9. Quel fichier définit `/shop/orders/:id/invoice` ?
10. Donnez un exemple de navigation programmatique après une action réussie.
11. Pourquoi un guard ne remplace-t-il pas la sécurité backend ?
12. Expliquez le lazy loading de `/admin` avec vos mots.

## 28. Corrigé des exercices

1. `{ path: 'orders/:id', component: AdminOrderDetailPage }` dans `admin.routes.ts`.
2. La chaîne `"48771"`.
3. `adminGuard` sur la route racine `admin`.
4. `loadChildren` charge un tableau de routes ; `loadComponent` chargerait directement un
   composant standalone. FoodShop n'utilise pas actuellement ce dernier dans ses routes.
5. Il fournit l'emplacement où le Router insère le composant activé.
6. Pour conserver navigation et shell tout en remplaçant seulement la page enfant.
7. C'est la wildcard qui correspond aux chemins non reconnus précédemment.
8. `/shop/cart → shopGuard → SHOP_ROUTES → employeeCartContextGuard → CartPage`.
9. `client/src/app/modules/shop/orders/client-orders.routes.ts`.
10. Après checkout, `CartPage` appelle `router.navigate` vers `order-success`.
11. Le code frontend est contrôlé par le navigateur ; seule l'API peut autoriser réellement
    l'accès aux données et mutations serveur.
12. Lors de la visite de `/admin`, le Router importe dynamiquement `admin.routes.ts` et utilise
    `ADMIN_ROUTES`, au lieu d'intégrer cette branche au chargement initial.

## 29. Quiz

### Questions

1. **QCM** — Quel fichier contient les branches racines ? A. `app.routes.ts` B. `app.html`
   C. `styles.scss`
2. **Vrai/Faux** — `/shop/orders` est déclaré après `/shop`.
3. **Réponse courte** — Quel layout encadre les pages Admin ?
4. **QCM** — Quelle syntaxe marque un segment dynamique ? A. `?id` B. `:id` C. `**id`
5. **Vrai/Faux** — `loadChildren` charge forcément un `NgModule`.
6. **Réponse courte** — Combien de wildcards FoodShop possède-t-il dans ses routes ?
7. **QCM** — Quel service donne accès aux paramètres actifs ? A. `HttpClient`
   B. `ActivatedRoute` C. `RouterOutlet`
8. **Vrai/Faux** — Le Shop possède un `ShopLayout` routé.
9. **Réponse courte** — Quel guard supplémentaire protège la facture client ?
10. **QCM** — `page=2` dans `/shop/orders?page=2` est : A. un paramètre de route
    B. une donnée statique C. un query parameter
11. **Vrai/Faux** — `authGuard` protège actuellement toutes les routes authentifiées.
12. **Réponse courte** — Pourquoi la wildcard vient-elle en dernier ?

### Corrigé expliqué

1. **A.** `app.routes.ts` est la table racine.
2. **Faux.** La branche spécialisée précède `/shop`.
3. `AdminLayout`.
4. **B.** Les deux-points introduisent le nom du paramètre.
5. **Faux.** FoodShop charge des tableaux de routes standalone.
6. Trois : Admin, Shop et racine.
7. **B.** `ActivatedRoute` expose notamment `paramMap`, `queryParamMap` et `data`.
8. **Faux.** Les pages Shop importent leurs composants communs directement.
9. `clientInvoiceGuard`.
10. **C.** Il apparaît après `?`.
11. **Faux.** Ce guard existe, mais n'est affecté à aucune route actuelle.
12. Parce qu'elle correspond à tout chemin restant et masquerait les règles suivantes.

## 30. Travaux pratiques de lecture

### TP 1 — `/admin/claims/2`

Méthode : partez de `app.routes.ts`, suivez le `loadChildren`, trouvez le layout, puis la route
dynamique et enfin la lecture du paramètre.

Corrigé :

```text
app.routes.ts
→ path admin + adminGuard
→ admin.routes.ts / ADMIN_ROUTES
→ AdminLayout
→ children: claims/:id
→ AdminClaimDetailPage
→ ActivatedRoute.snapshot.paramMap.get('id')
→ id = "2"
```

### TP 2 — `/shop/orders/42/invoice`

Corrigé :

```text
app.routes.ts
→ path shop/orders + customerOrdersGuard
→ client-orders.routes.ts
→ :id/invoice + clientInvoiceGuard
→ ClientInvoicePage
→ ActivatedRoute lit id = "42"
```

Il n'y a pas de layout Shop routé dans ce parcours.

### TP 3 — URL inconnue

Prenez `/quelque-chose`. Aucune branche fonctionnelle ne correspond ; la wildcard racine
affiche `NotFoundPage`.

Pour `/admin/inconnu`, la branche Admin correspond d'abord. Après `adminGuard` et
`AdminLayout`, la wildcard Admin affiche `NotFoundPage` dans l'outlet du layout.

## 31. Points à retenir

1. Le Router transforme l'URL en arbre de composants.
2. `app.routes.ts` contient les branches racines.
3. FoodShop possède six fichiers de routes.
4. Les grandes zones utilisent `loadChildren`.
5. `loadChildren` charge ici des tableaux de routes standalone.
6. Aucun `loadComponent` n'est utilisé dans les routes actuelles.
7. `component` désigne le composant final d'une route chargée.
8. `children` construit une hiérarchie de routes.
9. Un layout fournit un cadre commun et un outlet enfant.
10. FoodShop possède `PublicLayout` et `AdminLayout` comme layouts routés.
11. Le Shop ne possède pas de layout routé.
12. `:id` et `:orderNumber` sont des paramètres dynamiques.
13. Les query parameters apparaissent après `?`.
14. `ActivatedRoute` permet de lire paramètres, query parameters et données statiques.
15. `routerLink` réalise une navigation déclarative Angular.
16. `Router.navigate` et `navigateByUrl` réalisent une navigation programmatique.
17. Les routes spécifiques doivent précéder les routes générales ambiguës.
18. Les trois wildcards affichent `NotFoundPage`.
19. `CatalogState` est fourni par la route catalogue.
20. Les guards améliorent la navigation ; l'API Go reste l'autorité de sécurité.

## 32. Pour continuer

DOC-D approfondira l'authentification, les trois états de session, les cookies, CSRF, les huit
guards et l'expiration globale de session.
