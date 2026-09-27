# DOC-O — Exercices guidés et parcours de lecture autonome

## Objectif

Les chapitres [DOC-B](DOC-B-demarrage-et-structure.md) à
[DOC-N](DOC-N-styles-responsive-angular-material.md) expliquent les concepts et les grandes
fonctionnalités. Ce dernier chapitre apprend surtout à **retrouver seul** une information dans
FoodShop.

Un développeur ne mémorise pas plusieurs centaines de fichiers. Il apprend à identifier une
fonctionnalité, suivre ses dépendances, lire les tests et revenir au point de départ. Pensez à
FoodShop comme à une ville :

- une route Angular est une rue ;
- une page est un bâtiment ;
- un composant est une pièce spécialisée ;
- un service est un intermédiaire ;
- l'API est une sortie vers le backend ;
- les tests sont le contrôle qualité.

Dans le code, le trajet le plus fréquent est :

```text
Écran → URL → route → page → composant/state → ApiService
      → DTO → mapper → modèle → template → tests
```

On peut aussi partir de l'autre extrémité :

```text
endpoint → ApiService → mapper → page/state → template → utilisateur
```

Gardez le dépôt ouvert, tentez chaque exercice avant son corrigé et utilisez `rg` plutôt qu'une
recherche au hasard.

## 1. Six méthodes universelles

### 1.1 Partir d'une URL

Pour `/admin/claims/2` :

1. ouvrez [`app.routes.ts`](../../client/src/app/app.routes.ts) ;
2. trouvez le segment `admin`, son `adminGuard` et son `loadChildren` ;
3. ouvrez [`admin.routes.ts`](../../client/src/app/modules/admin/admin.routes.ts) ;
4. trouvez `claims/:id` et `AdminClaimDetailPage` ;
5. ouvrez le TypeScript, puis observez les injections ;
6. suivez `AdminClaimsApiService` ;
7. ouvrez les DTO et le mapper importés par le service ;
8. revenez au template et au SCSS ;
9. terminez par les specs voisins.

Commande utile :

```bash
rg "claims/:id|AdminClaimDetailPage|AdminClaimsApiService" client/src/app
```

Le paramètre `2` ne figure pas dans les fichiers : la route le nomme `:id`, puis
`ActivatedRoute` fournit sa valeur à la page.

### 1.2 Partir d'un écran

Pour « Je suis sur Produits », relevez d'abord l'URL visible. Puis répondez dans cet ordre :

- quelle route reconnaît l'URL ?
- quelle classe est déclarée dans `component` ?
- quel fichier HTML porte les textes visibles ?
- quels services sont injectés ?
- où les réponses HTTP sont-elles converties ?
- quels fichiers `.spec.ts` décrivent le contrat ?

Pour l'écran Admin Produits, le point d'entrée est `products` dans `admin.routes.ts`, la page est
`pages/products/admin-products.ts` et les appels passent par `AdminProductsApiService`. Ce
service contient actuellement aussi les fonctions de conversion propres aux produits : ne
cherchez donc pas un mapper séparé qui n'existe pas.

### 1.3 Partir d'un bouton

Suivez toujours la chaîne suivante :

```text
<button (click)="action()"> → méthode TypeScript → service/state
                              → requête ou mutation → réponse → nouvel état UI
```

Exemples réels à explorer :

- « Accepter » dans Claim Detail mène à `accept()`, puis `acceptClaim()` et
  `POST /admin/claims/{id}/accept` ;
- « Déconnexion » mène au coordinateur de session concerné, puis à `POST /auth/logout` ;
- « Ajouter un produit » dans Order Detail ouvre une sélection, filtre les produits disponibles,
  puis laisse le backend vérifier réellement le stock.

Ne déduisez pas le comportement du seul libellé. Les conditions `[disabled]`, les retours
précoces et les erreurs du `subscribe` font partie du flux.

### 1.4 Partir d'un champ

```text
<input> → FormControl ou signal → validation → handler
        → query parameter, state ou body HTTP
```

Trois pistes :

- `order_number` : formulaire Claims → URL Angular → `AdminClaimsApiService.list()` ;
- recherche Catalogue : input → `searchInput` → `CatalogState.setSearchQuery()` → debounce →
  requête catalogue ;
- quantité : `QuantityInput` ou contrôle de formulaire → validation locale → payload exact →
  validation backend.

### 1.5 Partir d'un endpoint

Pour `POST /orders/checkout` :

```bash
rg "'/orders/checkout'|\"/orders/checkout\"" client/src/app
```

Ouvrez ensuite le service, ses modèles de requête/réponse, le mapper, les consommateurs et les
tests HTTP. Remontez enfin jusqu'à `CartPage` et au template. La méthode HTTP seule ne dit pas
quand l'appel est autorisé ni ce que l'interface fait après son succès.

### 1.6 Partir d'une erreur ou d'un test

Pour « Impossible de charger les réclamations. », recherchez d'abord le texte. Remontez vers le
signal d'erreur, le callback `error`, l'ApiService, le statut Network et le processus backend
réellement démarré. Un message générique décrit l'effet visible, pas nécessairement la cause.

Pour un test tel que `admin-order-detail.spec.ts` :

1. lisez le `describe` et le nom du `it` ;
2. ouvrez le fichier de production voisin ;
3. identifiez les spies et données de setup ;
4. repérez l'action exercée ;
5. traduisez chaque `expect` en règle métier ou UI ;
6. vérifiez si un test de service ou mapper complète ce niveau.

## 2. Lire un fichier inconnu

1. Le **chemin** donne la feature et la couche.
2. Le **suffixe** donne le rôle probable.
3. Les **imports** montrent les dépendances.
4. Les **exports** montrent ce que les autres fichiers peuvent utiliser.
5. `rg "NomExporté" client/src/app` révèle les consommateurs.
6. Le `.spec.ts` voisin donne des exemples exécutables.
7. Les routes permettent de rattacher le fichier à un écran.

| Suffixe ou nom | Rôle probable |
|---|---|
| `*.routes.ts` | arbre d'URLs, guards, pages et providers de route |
| `*.service.ts` | accès HTTP, coordination ou service partagé |
| `*.models.ts` | types DTO et/ou modèles frontend |
| `*.mapper.ts` | validation et conversion DTO → modèle |
| `*-state.ts` | état réactif d'une feature |
| `*.html` | structure et bindings de l'interface |
| `*.scss` | styles encapsulés du composant |
| `*.spec.ts` | contrat automatisé du fichier ou du parcours |

## 3. Parcours guidés

Chaque parcours commence par une mission. Faites la recherche, dessinez le flux, puis comparez
avec le corrigé court.

### Parcours 1 — Démarrage

**Mission.** Retrouvez l'ordre `index.html → main.ts → app.config.ts → app.ts → router-outlet`.

**Corrigé.** `index.html` contient `<app-root>`. `main.ts` appelle `bootstrapApplication(App,
appConfig)`. `app.config.ts` fournit notamment Router et HttpClient. `App` charge son template ;
`app.html` contient le `router-outlet` où la route active est rendue. Révision :
[DOC-B](DOC-B-demarrage-et-structure.md).

### Parcours 2 — Login

**Mission.** Partez de `/login` et allez jusqu'à la navigation après authentification.

**Corrigé.** `app.routes.ts` charge `AUTH_ROUTES`. `LoginPage` porte le formulaire réactif,
appelle `AuthApiService.login()`, lequel poste vers `/auth/login` et mappe l'identité.
`SessionState.setAuthenticated()` mémorise l'identité ; `destinationForIdentity()` choisit la
destination. Specs : page Login, AuthApiService, mapper, destination et SessionState.

### Parcours 3 — Catalogue

**Mission.** Suivez `/shop` jusqu'à une ligne produit.

**Corrigé.** `shopGuard` protège le segment. `SHOP_ROUTES` rend `CatalogGatePage` avec un
`CatalogState` fourni à la route. Le gate compose le contexte ; `CatalogPage` initialise le state.
`CatalogApiService` appelle `/catalog/categories` et `/catalog/products`, le mapper valide les
DTO, puis `CatalogProductRow` reçoit chaque modèle. Révision : [DOC-F](DOC-F-catalogue-et-composants-shop.md).

### Parcours 4 — Produit vers panier

**Mission.** Partez de la quantité saisie dans une ligne Catalogue et retrouvez `CartPage`.

**Corrigé.** `QuantityInput` émet la valeur, `CatalogProductRow` émet l'action produit, le
container appelle `CartState`. Le state associe le panier à l'utilisateur/contexte et persiste
un snapshot via `cart-storage.ts` dans `localStorage`. `/shop/cart` rend ensuite `CartPage`.

### Parcours 5 — Checkout

**Mission.** Suivez le bouton de commande jusqu'à l'écran de succès.

**Corrigé.** `CartPage` synchronise et revalide le panier. La validation et le checkout sont deux
requêtes différentes. `CheckoutApiService` envoie le payload avec une clé d'idempotence à
`POST /orders/checkout`. Le mapper valide la réponse ; après succès, la page vide le panier et
navigue vers `/shop/order-success/:orderNumber`. Révision : [DOC-G](DOC-G-panier-contexte-company-checkout.md).

### Parcours 6 — Employee et Company

**Mission.** Expliquez comment un Employee obtient un panier Company.

**Corrigé.** L'identité Employee déclenche le chargement de ses Companies dans
`EmployeeCompanyContext`. `ShopContextService.selectedCompanyId` contient la sélection.
`ShopSessionCoordinator` observe session et contexte : son `effect` calcule un `CartBinding`,
puis `untracked` attache ou détache `CartState`. Le panier est ainsi lié au couple user/Company.

### Parcours 7 — Commandes client

**Mission.** Suivez `/shop/orders`, puis une commande et sa facture.

**Corrigé.** `customerOrdersGuard` protège le segment avant le lazy loading de
`CLIENT_ORDER_ROUTES`. `ClientOrderListPage` utilise `ClientOrdersApiService`; le détail conserve
les snapshots de commande. `:id/invoice` ajoute `clientInvoiceGuard` et rend
`ClientInvoicePage`, alimentée par `ClientInvoicesApiService`.

### Parcours 8 — Dashboard Admin

**Mission.** Reliez `/admin` à ses cartes de synthèse.

**Corrigé.** `adminGuard` vérifie `SessionState`, `app.routes.ts` charge `ADMIN_ROUTES`, puis
`AdminLayout` héberge son `router-outlet`. La route enfant vide rend `AdminHomePage`, qui appelle
`AdminDashboardApiService` et son mapper.

### Parcours 9 — Admin Order Detail

**Mission.** Suivez `/admin/orders/:id`, puis « Ajouter un produit ».

**Corrigé.** La page `AdminOrderDetailPage` charge la commande avec le service Orders et le
mapper de détail. L'ajout utilise aussi `AdminProductsApiService.searchOptions()`. La page filtre
les résultats via `isAvailableAdminProduct`: produit actif et stock numérique strictement
positif. Le backend reste autoritaire si le stock change ou devient insuffisant.

### Parcours 10 — Admin Claims

**Mission.** Suivez liste, filtre `order_number`, détail et outcome.

**Corrigé.** `AdminClaimsPage` lit les query parameters et appelle `list()` avec `orderNumber`.
Le service le convertit en `order_number`. Le mapper valide page et snapshots. Le lien
`/admin/claims/:id` mène au détail ; `AdminClaimDetail` associe Claim, Order, OrderItem, events,
outcome et éventuellement Credit Note ou Replacement.

### Parcours 11 — Product Admin

**Mission.** Partez du lien Edit d'un produit.

**Corrigé.** `products/:id/edit` rend `AdminProductEditPage`. La page charge produit, taxonomie
et catégories, alimente un Reactive Form, applique les règles Package V2, puis transmet une
requête structurée à `AdminProductsApiService`. Le service produit actuellement ses modèles via
des fonctions de mapping internes.

### Parcours 12 — Stock

**Mission.** Reliez quantité courante, ajustement et historique.

**Corrigé.** `AdminStockPageComponent` charge une page par `AdminStockApiService`. Le dialogue
d'ajustement envoie quantité cible, quantité attendue et type de mouvement. La route
`stock/movements` rend `AdminStockMovementsPage`, dont le service mappe l'historique, y compris
les mouvements `REPLACEMENT`.

### Parcours 13 — Promotion

**Mission.** Suivez une promotion Admin jusqu'au Catalogue Shop.

**Corrigé.** `AdminPromotionsPage` recherche le produit, collecte prix, seuil et période, puis
appelle `AdminPromotionsApiService`. Côté Shop, les endpoints Catalogue renvoient la promotion
applicable ; le mapper construit le modèle affiché et le pricing tient compte de la quantité.

### Parcours 14 — Import JSON

**Mission.** Suivez fichier → validation → aperçu → confirmation → import.

**Corrigé.** `AdminProductImportPage.selectFile()` lit `await file.text()`. Angular ne fait pas
de `JSON.parse` : `selectedContent` conserve le **texte exact**. `validateProductsImport()` poste
ce texte à `/admin/products/import/validate`. Après un dry-run valide, la confirmation appelle
`importProducts()` avec le même contenu validé et, pour V2, une clé d'idempotence.

### Parcours 15 — Facture

**Mission.** Partez d'une commande client et retrouvez l'affichage puis le PDF.

**Corrigé.** Le lien vise `/shop/orders/:id/invoice`; `clientInvoiceGuard` exclut les identités
non autorisées. `ClientInvoicesApiService` lit l'API, son mapper construit le modèle, et
`ClientInvoicePage` l'affiche. Le téléchargement PDF est une ressource backend distincte : le
frontend ne recalcule pas la facture.

### Parcours 16 — Signal réel

**Mission.** Étudiez `CatalogState.products`.

**Corrigé.** `productsValue` est le signal privé mutable ; `products` est sa vue en lecture seule.
Les callbacks HTTP font `set` ou `update`. `hasMore` est un `computed` dépendant de la longueur et
du total. `CatalogPage` et son template consomment ces valeurs. `catalog-state.spec.ts` teste les
chargements, erreurs et réponses obsolètes.

### Parcours 17 — Effect réel

**Mission.** Analysez l'effet de `ShopSessionCoordinator`.

**Corrigé.** Il dépend des signaux lus par `currentCartBinding()`. Lors d'un changement, il passe
dans `untracked()` pour appeler `applyCartBinding()` sans créer de dépendance accidentelle.
`shop-session-coordinator.spec.ts` et les tests de contexte utilisent les outils Angular adaptés,
dont `TestBed.flushEffects()` lorsqu'un effet doit être vidé.

### Parcours 18 — Interceptor

**Mission.** Suivez un 401 reçu par cinq requêtes simultanées.

**Corrigé.** `app.config.ts` enregistre `sessionExpirationInterceptor`. Il intercepte un 401
same-origin hors Login/Logout et demande l'expiration si la session était authentifiée.
`SessionExpirationCoordinator` centralise et déduplique la transition/navigation. Les specs de
l'interceptor et du coordinateur vérifient le comportement.

### Parcours 19 — Guard

**Mission.** Lisez `adminGuard` sans supposer son résultat.

**Corrigé.** La route `/admin` le référence. Le guard lit `SessionState`: anonyme va vers
`/login`, état incohérent/inconnu vers `/`, Admin retourne `true`, autre identité reçoit sa
destination normale. `admin.guard.spec.ts` teste les branches. Le backend doit encore contrôler
les permissions réelles.

### Parcours 20 — Style responsive

**Mission.** Choisissez `.catalog-layout` ou une classe Admin et suivez son rendu.

**Corrigé.** Partez de la classe dans le HTML, recherchez-la dans le SCSS du composant, relevez
les propriétés de base puis chaque `@media`. Comparez le breakpoint à la structure rendue et aux
tests DOM ; faites ensuite une validation navigateur. Révision : [DOC-N](DOC-N-styles-responsive-angular-material.md).

### Parcours 21 — Test HTTP

**Mission.** Lisez `admin-claims-api.service.spec.ts`.

**Corrigé.** Le test appelle `list()`, puis `HttpTestingController.expectOne()` fixe URL et query
string. Il vérifie la méthode, fait `flush()` d'un DTO et contrôle le modèle reçu. `http.verify()`
garantit qu'aucune requête inattendue ne reste.

### Parcours 22 — Mapper

**Mission.** Lisez `mapAdminClaimDetail()`.

**Corrigé.** La fonction valide formes, IDs, quantités, dates et relations. Elle mappe Claim,
Order, item, events et outcome, puis refuse les combinaisons impossibles : OPEN avec outcome,
REPLACEMENT avec Credit Note, etc. Les tests couvrent les DTO valides et les incohérences.

### Parcours 23 — Snapshot historique

**Mission.** Dans Claim Detail, trouvez l'origine de `productUnit`.

**Corrigé.** L'unité vient du DTO de détail Claim, issu du snapshot OrderItem, passe par
`AdminClaimDetailItem`, puis au template. Aucun Product courant n'est relu. C'est essentiel : une
commande historique ne change pas lorsque le catalogue évolue.

### Parcours 24 — Formatter partagé

**Mission.** Recherchez `formatProductQuantity`.

**Corrigé.** Le helper est défini et testé dans `modules/admin/shared/product-quantity-display.*`.
Il est importé par les vues Admin qui doivent rendre l'unité lisiblement, notamment Claims et le
Dashboard. `rg "formatProductQuantity" client/src/app` donne la liste autoritaire des
consommateurs au HEAD.

## 4. Exercices « Trouve le fichier »

Trouvez le chemin relatif avant de lire le corrigé.

1. Où est défini le segment racine `/admin` ?
2. Où sont définies les routes enfants Admin ?
3. Où est calculée la destination après login ?
4. Où est stocké l'état de session ?
5. Où est configuré HttpClient ?
6. Où est persisté le panier dans le navigateur ?
7. Où est mappé un Product Catalogue ?
8. Où est protégé `/shop/profile` ?
9. Où est protégé `/shop/cart` pour un Employee sans Company ?
10. Où est validé le filtre Claims `order_number` côté page ?
11. Où devient-il un paramètre HTTP ?
12. Où est formatée une quantité Admin ?
13. Où est testé `stock > 0` dans Order Detail ?
14. Où est lue une image Catalogue ?
15. Où est définie la route de facture client ?
16. Où est transmis le JSON Import exact ?
17. Où est traité un 401 global ?
18. Où sont configurés les budgets CSS ?
19. Où est testé le mapper Catalogue ?
20. Où est rendu le `router-outlet` Admin ?

### Corrigé

1. `client/src/app/app.routes.ts`.
2. `client/src/app/modules/admin/admin.routes.ts`.
3. `client/src/app/core/auth/auth-destination.ts`.
4. `client/src/app/core/session/session-state.ts`.
5. `client/src/app/app.config.ts`.
6. `client/src/app/modules/shop/data-access/cart-storage.ts`, utilisé par `CartState`.
7. `client/src/app/modules/shop/data-access/catalog-api.mapper.ts`.
8. `client/src/app/modules/shop/shop.routes.ts` avec `individualProfileGuard`.
9. `client/src/app/modules/shop/employee-cart-context.guard.ts`.
10. `client/src/app/modules/admin/pages/claims/admin-claims.ts`.
11. `client/src/app/modules/admin/data-access/admin-claims-api.service.ts`.
12. `client/src/app/modules/admin/shared/product-quantity-display.ts`.
13. `client/src/app/modules/admin/pages/order-detail/admin-order-detail.spec.ts`.
14. `client/src/app/modules/shop/pages/catalog/product-row/product-row.html`, puis la visionneuse.
15. `client/src/app/modules/shop/orders/client-orders.routes.ts`.
16. `client/src/app/modules/admin/pages/product-import/admin-product-import.ts` et
    `data-access/admin-products-api.service.ts`.
17. `client/src/app/core/interceptors/session-expiration.interceptor.ts`.
18. `client/angular.json`.
19. `client/src/app/modules/shop/data-access/catalog-api.mapper.spec.ts`.
20. `client/src/app/modules/admin/layouts/admin-layout/admin-layout.html`.

## 5. Exercices « Explique ce flux »

Complétez les étapes manquantes, puis comparez avec les parcours précédents.

1. `/login` → … → `POST /auth/login` → … → `/admin`.
2. recherche Catalogue → … → debounce → … → lignes produit.
3. produit Catalogue → … → `CartState` → … → `/shop/cart`.
4. Company sélectionnée → … → `CartBinding` → panier Company.
5. Checkout → … → Idempotency-Key → … → Order Success.
6. `/shop/orders` → … → liste → … → détail.
7. commande → … → `clientInvoiceGuard` → … → facture.
8. filtre Claim → query params → … → `order_number` → résultats.
9. Accept Claim → … → API → … → outcome visible.
10. recherche produit Order Detail → … → filtre stock → … → ajout.
11. ajustement stock → … → POST → … → historique.
12. promotion Admin → … → API → … → prix Catalogue.
13. fichier JSON → … → dry-run → … → import confirmé.
14. 401 simultanés → interceptor → … → une expiration globale.
15. DTO snake_case → … → modèle camelCase → … → template.

## 6. Exercices « Quelle couche ? »

| Besoin | Couche attendue |
|---|---|
| Transformer `snake_case` en camelCase | mapper |
| Envoyer `GET /orders` | ApiService |
| Conserver les produits chargés | state ou page selon la feature |
| Empêcher la navigation vers `/admin` | guard frontend |
| Vérifier réellement la permission Admin | backend |
| Conserver le panier après rechargement | `CartState` + stockage navigateur |
| Décrire la forme brute d'une réponse | DTO dans `*.models.ts` |
| Afficher un état vide | template + état de page |
| Déduire `hasMore` | `computed` dans le state |
| Réagir à une sélection Company | coordinateur/effect |
| Fixer une mise en page mobile | SCSS du composant |
| Vérifier méthode et URL HTTP | spec d'ApiService |
| Refuser une réponse impossible | mapper |
| Protéger une mutation contre CSRF | backend + interceptor frontend |
| Préserver une règle de prix | backend autoritaire, frontend reflet |

## 7. Exercices « Bug probable »

Ces scénarios sont pédagogiques ; ils ne décrivent pas forcément des bugs actuels.

| Symptôme | Premiers endroits à examiner |
|---|---|
| Un ancien résultat remplace une recherche récente | générations et concurrence dans `CatalogState` |
| `5.000 PIECE` apparaît | formatter partagé et binding du template |
| `order_number` est rejeté avant HTTP | validation/formulaire de `AdminClaimsPage` |
| Le bon endpoint renvoie une ancienne réponse | processus backend réellement actif, Network, port 8080 |
| Un Employee voit le mauvais panier | Company sélectionnée, `ShopSessionCoordinator`, clé storage |
| Un bouton déclenche deux mutations | pending guard, double clic, test du handler |
| Une facture historique change | source snapshot vs lecture du Product courant |
| Une erreur HTTP n'est jamais affichée | callback `error`, signal d'erreur, branches du template |
| Le mobile déborde horizontalement | largeur/min-width, grille/table et media query |
| Une suite HTTP laisse une requête ouverte | `expectOne`, `flush` et `http.verify()` |

## 8. Exercices « Quel test ? »

1. **Je modifie un mapper.** Tests unitaires du mapper : cas valide, bornes et DTO invalides ;
   puis tests du service qui compose ce mapper.
2. **Je modifie un ApiService.** Spec HTTP : méthode, URL, params, headers, body, flush et erreur.
3. **Je modifie Product Row.** Spec du composant : inputs, rendu, outputs, quantité, promotion et image.
4. **Je modifie un guard.** Chaque identité/état et l'UrlTree exact ; route contractuelle si utile.
5. **Je modifie un interceptor.** Requête incluse/exclue, erreur, effet global et déduplication.
6. **Je modifie CartState.** Ajout, update, zéro/suppression, computed, storage et changement de binding.
7. **Je modifie une route.** Spec du fichier routes et test d'intégration Router.
8. **Je modifie un formulaire.** Validations, payload exact, pending, succès, erreurs et focus.
9. **Je modifie du SCSS.** Tests DOM utiles, build budgets et matrice navigateur responsive.
10. **Je modifie un snapshot.** Mapper, modèle, template et preuve d'absence de lecture courante.

## 9. Dix lectures de code courtes

Les extraits sont volontairement courts. Retrouvez leur fichier avant le corrigé.

### Extrait A

```ts
bootstrapApplication(App, appConfig)
```

Questions : que démarre-t-il, d'où viennent les providers, où chercher ensuite ?

### Extrait B

```ts
{ path: 'claims/:id', component: AdminClaimDetailPage }
```

Questions : que signifie `:id`, qui lit sa valeur, quel guard a déjà été exécuté ?

### Extrait C

```ts
readonly hasMore = computed(() => /* longueur < total */);
```

Questions : pourquoi `computed`, quelles dépendances, qui le consomme ?

### Extrait D

```ts
return this.http.post<LoginResponseDto>('/auth/login', request);
```

Questions : DTO ou modèle, qui mappe la réponse, quels interceptors voient la requête ?

### Extrait E

```ts
untracked(() => this.applyCartBinding(binding));
```

Questions : quelles lectures doivent déclencher l'effet, pourquoi isoler l'action ?

### Extrait F

```ts
const content = await file.text();
```

Questions : où va `content`, pourquoi ne pas faire `JSON.parse`, quelle limite est vérifiée avant ?

### Extrait G

```ts
params = params.set('order_number', query.orderNumber);
```

Questions : quel nom utilise la page, que reçoit le backend, quel test fixe l'URL ?

### Extrait H

```ts
return identity.role === 'ADMIN' ? true : router.parseUrl(...);
```

Questions : frontend ou sécurité autoritaire, quelles autres branches précèdent celle-ci ?

### Extrait I

```ts
const available = items.filter(isAvailableAdminProduct);
```

Questions : quelles propriétés sont vérifiées, que se passe-t-il si le stock change ensuite ?

### Extrait J

```ts
const request = http.expectOne('/admin/claims?page=1&limit=40');
```

Questions : quelle requête déclenche cette attente, que font `flush` et `verify` ?

### Corrigé synthétique

- **A** : `main.ts`; `appConfig` apporte les providers ; poursuivez avec `App` et `app.html`.
- **B** : `admin.routes.ts`; `ActivatedRoute` lit `id`; `adminGuard` protège le parent.
- **C** : `CatalogState`; il dérive produits et total ; Catalogue décide du chargement suivant.
- **D** : AuthApiService reçoit un DTO et le mapper produit `AuthIdentity`; les interceptors globaux
  sont enregistrés dans `app.config.ts`.
- **E** : ShopSessionCoordinator dépend de session/contexte et évite de suivre les lectures de
  l'application du binding.
- **F** : Product Import garde le texte exact, après contrôle fichier vide/8 Mio, puis l'envoie au
  dry-run backend.
- **G** : la page parle en `orderNumber`, le contrat HTTP en `order_number`; le service spec fixe
  la sérialisation.
- **H** : `adminGuard` améliore la navigation ; le backend reste autoritaire. Anonymous, unknown
  et rôles non Admin ont leurs branches.
- **I** : la page masque inactifs, stock absent, nul ou négatif ; le backend revérifie à l'ajout.
- **J** : un appel à `list()` crée la requête ; `flush` répond, `verify` exclut les requêtes oubliées.

## 10. Mini-challenges

Résolvez-les sans le corrigé immédiat. Pour chaque challenge, rendez une liste de chemins et un
schéma avec les flèches.

1. **Claim Detail** : `/admin/claims/2` → route, page, service, endpoint, mapper, modèle,
   template et tests.
2. **Panier et checkout** : `/shop/cart` → guard, page, revalidation, checkout, idempotence,
   succès et tests.
3. **Product Edit** : URL → page → formulaire → taxonomie → Package V2 → service → tests.
4. **Session expirée** : cinq 401 simultanés → configuration → interceptor → coordinateur →
   déduplication → Login → tests.
5. **Import Product JSON** : fichier → texte exact → dry-run → aperçu → confirmation → PUT →
   résultat → tests.

### Corrigé des mini-challenges

**1. Claim Detail.** `app.routes.ts` → `admin.routes.ts` → `claim-detail/admin-claim-detail.ts`
→ `admin-claims-api.service.ts` (`GET /admin/claims/{id}`) → mapper/models du même data-access
→ HTML/SCSS et specs page/service/mapper.

**2. Panier.** `shop.routes.ts` + `employee-cart-context.guard.ts` → `pages/cart/cart.ts` →
`cart-validation-api.service.ts` → `checkout-api.service.ts` → `CartState` → navigation Order
Success. Les specs homonymes couvrent chaque frontière.

**3. Product Edit.** `admin.routes.ts` → `pages/product-edit/*` → Reactive Form → appels
taxonomie/produit de `AdminProductsApiService` → DTO et fonctions de mapping → specs page/service.

**4. Expiration.** `app.config.ts` → `session-expiration.interceptor.ts` →
`SessionExpirationCoordinator` → `SessionState` et Router. La coordination empêche cinq
navigations concurrentes de devenir cinq expirations indépendantes.

**5. Import.** `pages/product-import/*` → `file.text()` → `validateProductsImport()` → réponse
mappée/aperçu → dialogue → `importProducts()` avec texte validé et clé V2 → résultat. Consultez
[DOC-L](DOC-L-import-export-json-product-v2.md).

## 11. Travailler sur FoodShop

### Ajouter une petite feature hypothétique

Supposons un écran Admin **Suppliers** qui n'existe pas. La démarche serait : définir le besoin
et l'autorité métier, concevoir le contrat API, ajouter route, DTO/modèle, mapper, ApiService,
page, template, navigation, tests et documentation. Avant de coder, cherchez une feature voisine
qui donne les conventions réelles.

### Corriger un bug

1. reproduire précisément ;
2. identifier la couche où le contrat diverge ;
3. écrire ou comprendre le test qui prouve le problème ;
4. appliquer la correction minimale ;
5. exécuter les tests ciblés ;
6. exécuter les gates globales adaptées ;
7. relire le diff ;
8. créer un commit cohérent.

### Modifier une règle métier

Commencez par demander : **qui est autoritaire ?** Prix, permission, stock et état de commande
sont normalement garantis par backend/API/DB. Angular reflète ensuite le contrat et améliore
l'expérience. Masquer un produit sans stock côté UI ne remplace donc pas la vérification backend.

### Modifier uniquement l'UX

Pour un formatage de quantité : gardez le contrat backend, modifiez le formatter Angular, ses
consommateurs et ses tests. Vérifiez qu'un snapshot historique conserve son unité d'origine.

### Ajouter un endpoint au frontend

```text
contrat API → DTO → mapper → ApiService → page/state → template → tests
```

Ne commencez pas par le template si la forme de la réponse n'est pas claire.

### Comprendre une erreur HTTP

- ouvrez Network et relevez méthode, URL, statut et body ;
- confirmez que le bon processus backend est réellement lancé ;
- retrouvez l'ApiService et le mapper ;
- inspectez le callback d'erreur ou l'interceptor ;
- reliez enfin cette branche au message UI.

### Lire un diff et préparer un commit

- `git status --short` : inventaire des fichiers ;
- `git diff` : changements non stagés ;
- `git diff --check` : espaces et marqueurs invalides ;
- `git diff --cached` : contenu exact du prochain commit.

Une correction forme un commit cohérent. Une correction Claim Detail et une correction Order
Detail doivent rester séparées si elles répondent à deux problèmes distincts.

## 12. Carte mentale FoodShop

```text
APP
├── Core
│   ├── Auth et destination
│   ├── Session et coordinateurs
│   ├── Guards
│   ├── Interceptors
│   └── pages techniques (404)
├── Layouts
│   └── Public
├── Public
│   ├── Home
│   └── Contact
├── Auth
│   ├── Login
│   └── Password flows
├── Shop
│   ├── shell et contexte Company
│   ├── Catalogue
│   ├── Panier et Checkout
│   ├── Commandes et Factures
│   └── Profil
├── Admin
│   ├── Layout et Dashboard
│   ├── Orders et Invoices
│   ├── Claims
│   ├── Products et Import JSON
│   ├── Taxonomy
│   ├── Stock
│   ├── Promotions
│   ├── Users et Companies
│   └── Settings et calendriers
└── Shared
    ├── dates civiles
    └── composants transverses
```

## 13. Cartes de décision

### Quel fichier chercher ?

| Je cherche… | Fichier probable |
|---|---|
| une URL | `app.routes.ts` ou `*.routes.ts` |
| une requête HTTP | `*api.service.ts` |
| la forme brute API | `*api.models.ts` |
| une conversion | `*.mapper.ts` ou fonction `map*` du service |
| un état partagé | `*-state.ts`, service ou coordinateur |
| un écran | `pages/**/{nom}.ts` et `.html` |
| un composant enfant | dossier sous la page ou `shared/` |
| un style | `.scss` voisin, puis `styles.scss` |
| une validation formulaire | page `.ts` et template |
| un comportement attendu | `.spec.ts` voisin |
| la configuration globale | `app.config.ts`, `angular.json` |

### Qui est autoritaire ?

| Sujet | Frontend | Autorité finale |
|---|---|---|
| session visible | `SessionState` | backend + cookie de session |
| permission | guard pour la navigation | backend |
| prix et promotion | affichage/aperçu | backend |
| stock | indication et filtrage UX | backend/DB |
| panier local | `CartState` + storage | frontend jusqu'à validation |
| commande | projection et actions | backend/DB |
| facture | affichage et téléchargement | backend |
| snapshots historiques | rendu du DTO | données historiques backend |
| responsive | template/SCSS | frontend |
| validité d'une réponse | mapper frontend | contrat API, puis backend source |

## 14. Plan d'autonomie

Pour une nouvelle investigation :

1. écrivez le point de départ observable ;
2. trouvez une chaîne de deux fichiers, pas toute l'application ;
3. notez les noms exportés et recherchez leurs consommateurs ;
4. dessinez le flux avant d'expliquer le code ;
5. lisez les tests pour confirmer les branches ;
6. distinguez l'UX de l'autorité métier ;
7. vérifiez votre explication au HEAD.

Vous êtes autonome lorsque vous pouvez partir d'une URL, d'un bouton, d'un endpoint ou d'un test,
retrouver le chemin complet, indiquer la responsabilité de chaque couche et choisir les tests à
exécuter sans mémoriser l'arborescence entière.

## Pour continuer

Reprenez un écran qui n'a pas servi d'exemple, comme Companies ou Delivery Exceptions, et
produisez votre propre fiche : URL, route, page, service, modèle, template, tests, autorité métier
et un diagramme de cinq à dix flèches. Comparez ensuite votre méthode aux chapitres thématiques.
