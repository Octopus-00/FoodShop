# DOC-E — Signals, RxJS et gestion d'état

## Objectifs

Ce chapitre explique comment FoodShop conserve une information, en dérive d'autres valeurs et
réagit aux opérations asynchrones. La progression part d'une variable ordinaire, puis introduit
`signal`, `computed`, `effect`, `untracked` et enfin RxJS.

Le fil directeur est le suivant :

```text
requête HTTP
  → Observable
  → subscribe
  → réponse transformée
  → signal mis à jour
  → computed recalculé
  → template actualisé
```

Le chapitre s'appuie sur six systèmes d'état réels : `SessionState`, `CatalogState`, `CartState`,
`ShopContextService`, `ShopStatusService` et `ShopSessionCoordinator`. Il explique leurs
mécanismes réactifs. [DOC-F](README.md#parcours-prévu) détaillera le catalogue et DOC-G le panier,
le contexte Company et le checkout.

Le code audité correspond au commit :

```text
9337179a16b9a8c0e9ca554e7d90a42916521bdd
docs(angular): explain authentication session and guards
```

### Repères de l'audit

Les recherches ont été faites dans les fichiers TypeScript de production, en excluant les specs.
Les nombres ci-dessous comptent les **fichiers contenant la primitive**, pas le nombre total
d'appels :

| Recherche | Fichiers trouvés |
|---|---:|
| `signal(` | 43 |
| `computed(` | 15 |
| `effect(` | 5 |
| `untracked(` | 1 |
| déclaration `Observable` | 31 |
| appel `.subscribe(` | 41 |

L'inventaire RxJS détaillé se trouve en section 8. Les recherches ont aussi confirmé l'absence de
`BehaviorSubject` dans le code de production audité.

## 1. Qu'est-ce que l'état ?

Une valeur ordinaire peut être écrite ainsi :

```ts
const quantity = 5;
```

Dans une interface, cette quantité n'est pas isolée. Si elle change, le sous-total de la ligne,
le total du panier, le badge du panier et le HTML peuvent devoir changer aussi.

**L'état** est l'ensemble des informations dont l'interface dépend à un instant donné. Il peut
décrire une donnée métier, comme les lignes du panier, ou la situation de l'interface, comme
« chargement en cours » ou « erreur ».

### 1.1 État local et état partagé

| Type d'état | Exemple FoodShop | Durée de vie | Consommateurs |
|---|---|---|---|
| Local à un composant | `searchInput` et `expandedCategoryId` de [`catalog.ts`](../../client/src/app/modules/shop/pages/catalog/catalog.ts) | Instance de la page Catalogue | Le composant et son template |
| Local à une opération | `checkoutPending` et `checkoutError` de [`cart.ts`](../../client/src/app/modules/shop/pages/cart/cart.ts) | Instance de la page Panier | La page Panier |
| Partagé globalement | `SessionState` | Application | Guards, layouts, pages et services |
| Partagé et persistant | `CartState` avec `CartStorage` | Application et sessions navigateur | Navigation Shop, Catalogue, Panier |
| Partagé dans une route | `CatalogState` | Activation de la route `/shop` | `CatalogGatePage` et `CatalogPage` |

Un service d'état partagé évite que plusieurs composants maintiennent chacun une copie qui
pourrait diverger.

## 2. D'une variable classique à un signal

Avec une variable classique :

```ts
let quantity = 1;
quantity = 2;
```

Angular propose un conteneur réactif :

```ts
const quantity = signal(1);

quantity();                 // lecture : 1
quantity.set(2);            // remplacement
quantity.update(value => value + 1); // calcul à partir de la valeur courante
```

FoodShop utilise réellement les trois formes. Par exemple, [`catalog.ts`](../../client/src/app/modules/shop/pages/catalog/catalog.ts)
déclare `searchInput = signal('')`, appelle `searchInput.set(...)` et utilise
`expandedCategoryId.update(...)` pour ouvrir ou fermer une catégorie.

### 2.1 Pourquoi les parenthèses ?

Un signal Angular n'est pas directement la valeur qu'il contient. C'est un getter appelable.
Écrire `this.loading` désigne le signal lui-même ; écrire `this.loading()` lit sa valeur actuelle.

La même règle s'applique dans un template :

```html
@if (state.initialLoading()) {
  <p>Chargement…</p>
}
```

Angular mémorise que ce fragment a lu `initialLoading()`. Quand le signal change, Angular peut
actualiser l'affichage qui en dépend.

```text
initialLoading = signal(false)
  ↓ initialLoading()
template affiche le catalogue
  ↓ initialLoading.set(true)
Angular actualise la branche dépendante
  ↓
template affiche le chargement
```

## 3. Signaux privés et lecture seule

Un service doit souvent être le seul à pouvoir modifier son état. `CatalogState` suit ce modèle :

```ts
private readonly productsValue = signal<readonly CatalogProduct[]>([]);
readonly products = this.productsValue.asReadonly();
```

Le service appelle `productsValue.set(...)` ou `productsValue.update(...)`. Un composant peut
lire `products()`, mais ne reçoit pas de méthode `set` publique.

```text
CatalogState
  ├── productsValue : WritableSignal privé
  │       └── set/update autorisés dans le service
  └── products : Signal public en lecture seule
          └── lecture par les composants
```

Ce modèle est aussi utilisé par `CartState`, `ShopContextService` et `ShopStatusService`. Il rend
les chemins de mutation visibles : pour modifier le panier, le composant appelle une méthode
métier telle que `setQuantity`, pas `lines.set(...)`.

`SessionState` utilise une variante : son signal `snapshot` reste privé et ses valeurs publiques
sont des `computed`.

## 4. `computed()` : une valeur dérivée

Une valeur dérivée peut être recalculée à partir de ses sources :

```text
prix × quantité = total
```

La stocker séparément obligerait à la resynchroniser après chaque changement. Un `computed`
décrit plutôt la formule :

```ts
readonly lineCount = computed(() => this.linesState().length);
readonly isEmpty = computed(() => this.linesState().length === 0);
readonly totalNetCents = computed(() => cartNetCents(this.linesState()));
```

Ces exemples viennent de [`cart-state.ts`](../../client/src/app/modules/shop/state/cart-state.ts).
`linesState` reste la source de vérité. Après une mutation des lignes, Angular invalide les trois
calculs ; leur prochaine lecture renvoie une valeur à jour.

### 4.1 Dépendances automatiques

Angular observe les signaux lus pendant le calcul. Dans :

```ts
readonly hasMore = computed(() => {
  const total = canonicalTotal(this.totalValue());
  return total !== null && BigInt(this.productsValue().length) < total;
});
```

`hasMore` dépend automatiquement de `totalValue` et `productsValue`. Le code ne maintient pas une
liste manuelle des dépendances.

Autres exemples réels :

- `SessionState.status`, `identity` et `isAuthenticated` dérivent d'un snapshot cohérent ;
- `ShopContextService.selectedCompany` recherche l'entreprise sélectionnée dans la liste ;
- `CartPage.canCheckout` combine validation, disponibilité et panier vide/non vide ;
- `CatalogState.hasMore` compare le nombre chargé au total annoncé par l'API.

### 4.2 État stocké ou état dérivé ?

| Information | Choix FoodShop | Raison |
|---|---|---|
| Lignes du panier | Signal stocké | Ce sont les données sources |
| Nombre de lignes | `computed` | Il se déduit des lignes |
| Total net | `computed` | Il se recalcule à partir des snapshots |
| Produits du catalogue | Signal stocké | Ils proviennent d'une réponse HTTP |
| `hasMore` | `computed` | Il se déduit des produits et du total |
| Entreprise sélectionnée | `computed` | Elle se déduit de l'ID et de la liste autorisée |

La règle pratique est : stocker les sources nécessaires et calculer ce qui peut l'être sans
introduire une seconde source de vérité.

## 5. `effect()` : produire un effet secondaire

Un `computed` répond à « quelle valeur ? ». Un `effect` répond à « que faut-il faire lorsque ces
valeurs changent ? ».

```text
computed
  signaux lus → valeur dérivée

effect
  signaux lus → action : reset, appel, coordination, synchronisation…
```

FoodShop contient cinq fichiers de production avec `effect` :

| Fichier | Dépendances observées | Effet produit | Pourquoi | `untracked` |
|---|---|---|---|---|
| [`catalog-gate.ts`](../../client/src/app/modules/shop/pages/catalog-gate/catalog-gate.ts) | Identité de session, Company Employee sélectionnée | Transmet le contexte au `CatalogState` | Réinitialiser le catalogue quand son audience change | Non |
| [`quantity-input.ts`](../../client/src/app/modules/shop/shared/quantity-input/quantity-input.ts) | État d'édition, input `quantity` | Resynchronise le brouillon et efface l'erreur hors édition | Suivre une valeur fournie par le parent sans écraser la saisie en cours | Non |
| [`shop-context.ts`](../../client/src/app/modules/shop/shell/shop-context.ts) | Statut et identité de session | Réinitialise le contexte Employee devenu invalide | Ne pas conserver une Company d'un ancien utilisateur | Non |
| [`shop-session-coordinator.ts`](../../client/src/app/modules/shop/shell/shop-session-coordinator.ts) | Session et Company sélectionnée | Attache ou détache le panier | Coordonner plusieurs états globaux | Oui |
| [`shop-status.ts`](../../client/src/app/modules/shop/shell/shop-status.ts) | Session et Company sélectionnée | Charge ou fixe l'état d'ouverture | Adapter le statut au type de client | Non |

### 5.1 Pourquoi ne pas tout faire avec `effect` ?

Un effet peut écrire dans d'autres signaux, appeler un service ou déclencher une requête. En
abuser rend l'ordre des actions difficile à suivre et peut créer des boucles.

FoodShop utilise donc :

- `computed` pour `lineCount`, `hasMore` ou `selectedCompany` ;
- des méthodes explicites pour `setQuantity`, `initialize`, `refresh` ou `selectCompany` ;
- `effect` seulement lorsqu'une synchronisation doit suivre automatiquement d'autres signaux.

Un total de panier ne doit pas être copié par un effet dans un second signal. Sa formule est un
`computed`.

## 6. `untracked()` et la coordination du panier

Dans un effet, une lecture de signal devient normalement une dépendance. `untracked` permet
d'exécuter une partie du code sans ajouter les signaux lus dans cette partie à la liste des
dépendances.

```text
lecture suivie (tracked)
  → une modification relance l'effect

lecture dans untracked
  → la valeur peut être utilisée
  → sa modification ne relance pas l'effect pour cette seule raison
```

[`shop-session-coordinator.ts`](../../client/src/app/modules/shop/shell/shop-session-coordinator.ts)
calcule d'abord un `CartBinding` depuis `SessionState` et `selectedCompanyId` :

```ts
effect(() => {
  const binding = this.currentCartBinding();
  untracked(() => this.applyCartBinding(binding));
}, { injector: this.environmentInjector });
```

Les lectures de session et de Company effectuées par `currentCartBinding()` sont suivies. Les
lectures internes provoquées par `attachUser`, `detachUser` et le chargement du stockage ne
doivent pas agrandir accidentellement les dépendances de l'effet.

### 6.1 Le `CartBinding`

Le binding représente l'identité économique du panier :

```ts
type CartBinding =
  | { readonly userId: string; readonly companyId: string | null }
  | null;
```

- un USER ou ADMIN authentifié reçoit `{ userId, companyId: null }` ;
- un EMPLOYEE Individual avec une Company sélectionnée reçoit `{ userId, companyId }` ;
- une session absente, inconnue ou un contexte Employee incomplet donne `null`.

Le coordinateur compare `userId` **et** `companyId`. Une sentinelle distingue « jamais appliqué »
du premier binding `null`.

```text
SessionState + selectedCompanyId
            ↓
       nouveau binding
            ↓
 identique au binding appliqué ?
       /                 \
     oui                 non
      ↓                   ↓
    rien        attachUser ou detachUser
```

Cette idempotence évite qu'une même session recharge le panier depuis `localStorage` à chaque
réévaluation. `synchronizeCart()` réutilise le même moteur idempotent pour le besoin impératif
restant de la page Panier.

## 7. RxJS et les opérations dans le temps

Un appel HTTP ne rend pas immédiatement sa réponse :

```text
Component/State
  → Service API
  → HttpClient
  → attente réseau
  → réponse ou erreur
```

Un `Observable<T>` représente des valeurs ou événements pouvant arriver dans le temps. Dans
FoodShop, les services API renvoient principalement des Observables HTTP. Le code s'abonne pour
déclencher la requête et recevoir sa réponse.

### 7.1 Signal et Observable

| Dans FoodShop, principalement | Signal | Observable |
|---|---|---|
| Représente | Une valeur actuelle | Un flux ou une opération asynchrone |
| Lecture habituelle | Synchrone avec `state()` | Réception via `subscribe` ou un opérateur |
| Producteur fréquent | Service d'état ou composant | `HttpClient`, formulaire, Router, `Subject` |
| Usage | État présenté au template | HTTP, événements, composition temporelle |
| Exemple | `CatalogState.products()` | `CatalogApiService.getProducts()` |

Ce tableau décrit les choix du projet, pas une limite universelle d'Angular ou de RxJS.

### 7.2 `subscribe()`

`CatalogState` suit cette forme :

```ts
this.api.getProducts(this.productQuery(1)).subscribe({
  next: (response) => {
    this.productsValue.set(response.items);
    this.initialLoadingValue.set(false);
  },
  error: (error) => {
    this.productsErrorValue.set(error);
    this.initialLoadingValue.set(false);
  },
});
```

L'extrait est simplifié : le code réel ajoute ses gardes de génération et valide `total`.

- `next` reçoit la réponse ;
- `error` reçoit l'échec et termine l'Observable ;
- `complete` peut signaler une fin normale, mais ces abonnements HTTP n'ont pas besoin d'un
  callback `complete`.

Pour un Observable HTTP froid utilisé ici, appeler la méthode construit le flux ; l'abonnement
déclenche la requête.

## 8. `pipe()` et les opérateurs réellement utilisés

`pipe` compose des opérateurs et renvoie un nouvel Observable :

```text
Observable source
  → pipe(opérateur 1, opérateur 2)
  → Observable transformé
```

L'inventaire de production à la baseline ne contient pas de `BehaviorSubject`. Les primitives
RxJS significatives sont :

| Primitive/opérateur | Rôle dans FoodShop | Exemple |
|---|---|---|
| `Observable` | Contrat des services HTTP et coordinateurs | [`catalog-api.service.ts`](../../client/src/app/modules/shop/data-access/catalog-api.service.ts) |
| `map` | Transformer un DTO en modèle | `catalogProductPageFromDto` via `CatalogApiService` |
| `tap` | Produire un effet sans remplacer la valeur | [`auth-session-coordinator.ts`](../../client/src/app/core/auth/auth-session-coordinator.ts) |
| `catchError` | Transformer ou relancer une erreur | coordinateur Auth, interceptor d'expiration, Admin Orders |
| `finalize` | Terminer un état pending en succès comme en erreur | Login, Password, Contact, checkout du Panier |
| `Subject` | Source d'événements explicitement poussés | recherche de `CatalogState`, retry d'Admin Orders |
| `debounceTime` / `debounce` | Attendre une pause de saisie | `CatalogState`, listes Admin |
| `distinctUntilChanged` | Ignorer deux saisies successives identiques | recherche Catalogue et listes Admin |
| `switchMap` | Remplacer une opération devenue obsolète par la plus récente | Admin Orders, régénération de facture/logo/image |
| `combineLatest` | Réagir au dernier état de plusieurs flux | route + retry dans Admin Orders |
| `startWith` | Donner une première émission à un flux | retry initial d'Admin Orders |
| `filter` | Ne conserver que certains événements | `NavigationEnd` dans la navigation Shop |
| `forkJoin` | Attendre plusieurs appels ponctuels | formulaires Products et Taxonomy Admin |
| `of`, `EMPTY`, `throwError`, `timer` | Créer des flux de contrôle | Auth et Admin Orders |
| `takeUntilDestroyed` | Désabonner avec le contexte Angular | `CatalogState` et plusieurs pages |
| `Subscription` | Conserver explicitement un abonnement à remplacer | liste des commandes client |

### 8.1 `map` : DTO vers modèle

[`catalog-api.service.ts`](../../client/src/app/modules/shop/data-access/catalog-api.service.ts)
compose `HttpClient` et un mapper :

```ts
return this.http
  .get<CatalogProductsResponseDto>('/catalog/products', { params })
  .pipe(map(catalogProductPageFromDto));
```

Le flux complet devient :

```text
GET /catalog/products
  → Observable<CatalogProductsResponseDto>
  → map(catalogProductPageFromDto)
  → Observable<CatalogProductPage>
  → CatalogState.subscribe
  → productsValue.set(...)
  → CatalogPage et son template
```

### 8.2 `finalize` : toujours fermer l'état pending

Dans [`cart.ts`](../../client/src/app/modules/shop/pages/cart/cart.ts) :

```ts
this.checkoutPending.set(true);
this.checkoutApi.checkout(request, attempt.key)
  .pipe(finalize(() => this.checkoutPending.set(false)))
  .subscribe({ next: ..., error: ... });
```

`finalize` s'exécute après un succès, une erreur ou une désinscription. Le flag ne doit donc pas
rester à `true` après une fin de requête.

### 8.3 `catchError` et le callback `error`

Le callback `error` de `subscribe` met souvent l'interface dans un état d'erreur final, comme
`productsErrorValue.set(error)` dans `CatalogState`.

`catchError` agit plus tôt dans le pipeline. Dans
[`auth-session-coordinator.ts`](../../client/src/app/core/auth/auth-session-coordinator.ts), un
`401` de `/auth/me` devient un résultat normal après passage de la session à `anonymous`, tandis
qu'une autre erreur est renvoyée avec `throwError`.

### 8.4 `switchMap`

Dans [`admin-orders.ts`](../../client/src/app/modules/admin/pages/orders/admin-orders.ts), les
paramètres de route et les demandes de retry alimentent un `switchMap`. Si une nouvelle émission
arrive, l'abonnement précédent est remplacé. La liste doit refléter les paramètres les plus
récents.

`CatalogState` n'utilise pas `switchMap` pour ses chargements : il emploie des compteurs de
génération. Les deux solutions répondent à des contextes différents du code réel.

## 9. Les six systèmes d'état centraux

### 9.1 `SessionState` : le premier store à lire

[`session-state.ts`](../../client/src/app/core/session/session-state.ts) contient un seul writable
signal privé :

```ts
private readonly snapshot = signal<SessionSnapshot>(UNKNOWN_SESSION);

readonly status = computed(() => this.snapshot().status);
readonly identity = computed(() => this.snapshot().identity);
readonly isAuthenticated = computed(
  () => this.snapshot().status === 'authenticated',
);
```

Le snapshot empêche une combinaison incohérente telle que `authenticated` avec une identité
nulle. Les mutations passent par `setAuthenticated`, `setAnonymous` et `reset`. L'identité est
copiée puis gelée.

DOC-E s'intéresse à sa structure réactive. Pour la restauration de session, les cookies et les
guards, voir [DOC-D](DOC-D-auth-session-csrf-guards.md).

### 9.2 `CatalogState` : un state de feature

[`catalog-state.ts`](../../client/src/app/modules/shop/state/catalog-state.ts) conserve :

- catégories, produits et total ;
- catégorie, sous-catégorie et recherche sélectionnées ;
- pages chargées ;
- chargements initial, catégories et page suivante ;
- erreurs catégories et produits ;
- contexte de session et Company ;
- compteurs de génération internes.

Ses writable signals sont privés et exposés avec `asReadonly`. `hasMore` est calculé. Un
`Subject<SearchChange>` reçoit les recherches, puis `debounceTime(250)` et
`distinctUntilChanged()` limitent les rechargements.

Il est déclaré dans `providers: [CatalogState]` sur la route vide du Shop, dans
[`shop.routes.ts`](../../client/src/app/modules/shop/shop.routes.ts). Ce n'est donc pas un singleton
global `providedIn: 'root'`.

### 9.3 Les générations de requêtes

Une réponse réseau peut arriver dans un ordre différent de celui des départs :

```text
t0  Request A démarre
t1  Request B démarre après A
t2  B répond → résultat récent accepté
t3  A répond → résultat ancien à ignorer
```

À chaque rechargement, `CatalogState` incrémente `productGeneration` ou `categoryGeneration`.
Le callback capture la génération du départ et vérifie qu'elle est toujours courante avant
d'écrire les signaux.

`contextGeneration` protège aussi une recherche encore dans sa période de debounce lorsqu'une
session ou une Company change. `ShopContextService` et `ShopStatusService` utilisent le même
principe pour leurs propres requêtes.

### 9.4 `CartState` : snapshots, valeurs dérivées et persistance

[`cart-state.ts`](../../client/src/app/modules/shop/state/cart-state.ts) stocke des snapshots de
lignes dans `linesState`, pas des références mutables vers les produits complets. Il expose :

- `lines` et `activeCompanyId` en lecture seule ;
- `lineCount`, `isEmpty` et `totalNetCents` en `computed` ;
- des méthodes de mutation, validation, attachement et détachement.

Les collections sont remplacées avec `set`, `update`, `map`, `filter`, spread et
`Object.freeze`. Une nouvelle référence rend le changement clair et les snapshots ne dépendent
pas d'une mutation ultérieure de l'objet produit source.

La persistance est déléguée à
[`cart-storage.ts`](../../client/src/app/modules/shop/data-access/cart-storage.ts). Les clés ont la
forme `foodshop_cart:v1:<userId>` ou `foodshop_cart:v1:<userId>:company:<companyId>`. Une donnée
corrompue est rejetée ; si le stockage est indisponible, le panier en mémoire reste utilisable.

La session Auth n'est pas stockée ainsi. Elle repose sur un cookie sécurisé géré par le navigateur
et le backend, puis `/auth/me`. Le panier est un état frontend local persistant ; les deux
mécanismes ne doivent pas être confondus.

### 9.5 `ShopContextService`

[`shop-context.ts`](../../client/src/app/modules/shop/shell/shop-context.ts) conserve, pour un
EMPLOYEE Individual :

- les Companies autorisées ;
- l'ID sélectionné ;
- le statut `idle | loading | ready | error`.

`selectedCompany` est dérivé de la liste et de l'ID. `initialize` et `refresh` appellent
`EmployeeCompaniesApiService`. Une seule Company est sélectionnée automatiquement ; plusieurs
Companies exigent un choix. Un `effect` réinitialise le contexte lorsque la session ne correspond
plus à l'Employee qui l'a chargé. Il n'y a pas de persistance `localStorage` de cette sélection.

### 9.6 `ShopStatusService`

[`shop-status.ts`](../../client/src/app/modules/shop/shell/shop-status.ts) expose l'état
`idle | loading | open | closed | error | context-required` et une timezone éventuelle.

Son effet observe la session et la Company sélectionnée :

- Individual : ouvert sans API Company ;
- compte principal Company : charge `ShopStatusApiService` ;
- Employee sans contexte : `context-required` ;
- Employee avec contexte : ouvert selon le contrat actuel ;
- absence de session : retour à `idle`.

Une génération empêche une réponse de statut ancienne d'écraser un refresh ou un logout récent.

### 9.7 `ShopSessionCoordinator`

Le coordinateur ne constitue pas un store supplémentaire. Il observe deux stores et applique une
liaison au troisième :

```mermaid
flowchart TD
    S[SessionState] --> B[CartBinding]
    C[ShopContextService.selectedCompanyId] --> B
    B --> Q{Même binding ?}
    Q -->|oui| N[Aucune action]
    Q -->|non| A[CartState attachUser / detachUser]
```

Il est `providedIn: 'root'`, comme les trois services qu'il coordonne.

## 10. Scope et durée de vie

| Service | Scope réel | Responsabilité | Signals publics | Computed | Effects | Persistance | API utilisée |
|---|---|---|---|---|---|---|---|
| `SessionState` | Root | Snapshot de session | Via computed | `status`, `identity`, `isAuthenticated` | 0 | Aucune persistance frontend | Aucune directement |
| `CatalogState` | Provider de route `/shop` | Catalogue, filtres, pages et chargements | 13 readonly | `hasMore` | 0 | Aucune | `CatalogApiService` |
| `CartState` | Root | Panier lié à un user/Company | `lines`, `activeCompanyId` | `lineCount`, `isEmpty`, `totalNetCents` | 0 | `CartStorage` / localStorage | Aucune directement |
| `ShopContextService` | Root | Companies Employee et sélection | 3 readonly | `selectedCompany` | 1 | Aucune | `EmployeeCompaniesApiService` |
| `ShopStatusService` | Root | Ouverture du Shop | 2 readonly | 0 | 1 | Aucune | `ShopStatusApiService` |
| `ShopSessionCoordinator` | Root | Liaison session/contexte/panier | 0 | 0 | 1 | Indirecte via `CartState` | `AuthSessionCoordinator` au logout |

```text
Application
├── SessionState (root)
├── CartState (root)
├── ShopContextService (root)
├── ShopStatusService (root)
├── ShopSessionCoordinator (root)
└── route /shop
    └── CatalogState (nouvelle instance liée à cette route)
```

## 11. Loading et erreurs font partie de l'état

FoodShop n'utilise pas une structure unique pour toutes les features. Les états reflètent le
besoin local :

| Cas | Loading | Erreur | Particularité |
|---|---|---|---|
| Catalogue | `categoriesLoading`, `initialLoading`, `nextPageLoading` | Deux signaux `unknown | null` | Préserve les produits après l'échec d'une page suivante |
| Contexte Employee | Statut `loading` | Statut `error` | Efface la sélection sur échec autoritaire |
| Statut Shop | État `loading` | État `error` | Conserve aussi la timezone |
| Checkout | `checkoutPending` | Message `checkoutError` | `finalize` ferme le pending |
| Validation panier | Statut `idle/loading/ready/error` | Message séparé | Génération et fingerprint contre les réponses obsolètes |

Une erreur HTTP devient donc une nouvelle situation de l'interface : bouton de retry, message,
contenu conservé ou effacé selon le contrat de la feature.

## 12. Services API et services d'état

| Couche | Question | Exemple |
|---|---|---|
| Service API | Comment parler au backend et transformer son DTO ? | `CatalogApiService` |
| Mapper | Comment valider/adopter le contrat HTTP ? | `catalogProductPageFromDto` |
| Service d'état | Quelles données conserver et quelles transitions autoriser ? | `CatalogState` |
| Page/container | Comment relier actions UI, état et composants enfants ? | `CatalogPage` |
| Composant de présentation | Comment afficher et émettre une intention ? | `CatalogProductRow`, `QuantityInput` |

La séparation n'est pas absolue dans chaque page, mais elle est nette sur le Catalogue :

```text
CatalogPage / CatalogGatePage
  → CatalogState
  → CatalogApiService
  → HttpClient

CatalogState
  → signals readonly
  → CatalogPage
  → CategoryNavigation / ProductRow
```

## 13. Flux unidirectionnel

Une recherche Catalogue suit ce trajet :

```text
Utilisateur saisit
  → CatalogPage.updateSearch(event)
  → searchInput.set(value)
  → CatalogState.setSearchQuery(value)
  → Subject
  → debounce + distinctUntilChanged
  → reloadProducts()
  → CatalogApiService.getProducts()
  → réponse acceptée par la garde de génération
  → productsValue.set(...)
  → hasMore recalculé
  → template actualisé
```

On suit une intention vers une mutation, puis une nouvelle valeur revient vers le template. Ce
sens unique réduit les écritures dispersées.

## 14. Carte globale de l'état Shop

```mermaid
flowchart TD
    SS[SessionState] --> SC[ShopContextService]
    SS --> ST[ShopStatusService]
    SS --> CO[ShopSessionCoordinator]
    SC --> ST
    SC --> CO
    CO --> CA[CartState]
    SS --> CG[CatalogGatePage]
    SC --> CG
    CG --> CS[CatalogState route-scoped]
    ST --> CS
    CS --> UI[Catalog UI]
    CA --> UI
```

`CatalogGatePage` construit une clé de contexte avec l'identité et, pour un Employee, la Company
sélectionnée. Son effet transmet cette clé à `CatalogState`, qui invalide alors les requêtes et
l'état appartenant au contexte précédent.

## 15. Cycle de vie des abonnements

Un abonnement vivant plus longtemps que son consommateur peut continuer à réagir inutilement.
FoodShop utilise plusieurs stratégies :

- `takeUntilDestroyed(this.destroyRef)` dans `CatalogState` et plusieurs pages ;
- remplacement puis `unsubscribe()` explicite via `Subscription` dans la liste des commandes
  client ;
- Observables HTTP courts, qui se terminent après réponse ;
- effects Angular, détruits avec leur contexte d'injection.

`takeUntilDestroyed` relie la fin de l'abonnement à la destruction du service ou composant. Pour
`CatalogState`, le `DestroyRef` correspond à son instance fournie par la route.

## 16. Tester l'état réactif

### 16.1 Tester un signal

[`session-state.spec.ts`](../../client/src/app/core/session/session-state.spec.ts) suit une forme
directe :

```ts
state.setAuthenticated(identity);

expect(state.status()).toBe('authenticated');
expect(state.identity()).toEqual(identity);
expect(state.isAuthenticated()).toBeTrue();
```

Le test observe l'état initial, exécute une action publique, puis lit les signaux.

### 16.2 Tester un `computed`

[`cart-state.spec.ts`](../../client/src/app/modules/shop/state/cart-state.spec.ts) modifie la
source et lit le calcul :

```ts
cart.setQuantity(product, '3');
expect(cart.lineCount()).toBe(1);
expect(cart.isEmpty()).toBeFalse();
expect(cart.totalNetCents()).toBe(1245n);
```

Aucune méthode `recalculateTotal()` n'est appelée : la lecture du computed reflète la nouvelle
source.

### 16.3 Tester un `effect`

Les specs de `ShopContextService`, `ShopStatusService` et `ShopSessionCoordinator` utilisent
`TestBed.flushEffects()` :

```ts
session.setAuthenticated(identity);
TestBed.flushEffects();

expect(attachUser).toHaveBeenCalledOnceWith(identity.userId);
```

Le changement de signal planifie l'effet. Le flush demande au TestBed d'exécuter les effets en
attente avant les assertions. Sans lui, le test pourrait vérifier trop tôt.

### 16.4 Tester HTTP, mapper et état

[`catalog-api.service.spec.ts`](../../client/src/app/modules/shop/data-access/catalog-api.service.spec.ts)
utilise `HttpTestingController` :

```text
service.getProducts().subscribe(...)
  → http.expectOne('/catalog/products')
  → vérification méthode/paramètres
  → pending.flush(DTO)
  → mappeur exécuté
  → assertion sur le modèle reçu
```

`CatalogState` est testé à un autre niveau avec des `Subject` contrôlés. Le test peut faire
répondre B avant A et prouver que la génération ancienne est ignorée.

## 17. Pièges fréquents

1. **Oublier `()`** : `loading` est le signal ; `loading()` est sa valeur.
2. **Confondre writable et readonly** : un composant ne doit pas contourner les méthodes du state.
3. **Stocker une valeur dérivable** : préférer `computed` à une seconde source de vérité.
4. **Employer `effect` comme calcul** : un effet sert aux actions secondaires, pas à retourner un total.
5. **Créer une dépendance accidentelle** : toute lecture dans un effet est suivie, sauf zone `untracked`.
6. **Croire que `untracked` fige une valeur** : il empêche seulement l'enregistrement d'une dépendance.
7. **Muter silencieusement un tableau** : le projet remplace ses collections avec `map`, `filter`, spread et `update`.
8. **Appeler `subscribe` partout** : préserver la séparation entre service API, state et page.
9. **Confondre Observable et Promise** : un Observable peut composer plusieurs émissions et opérateurs ; le code doit s'abonner selon son contrat.
10. **Croire qu'un appel HTTP Observable s'exécute tout seul** : dans les usages présentés, l'abonnement déclenche la requête.
11. **Oublier loading et error** : une opération réseau modifie aussi l'état de l'interface.
12. **Confondre state et API service** : l'API transporte ; le state conserve et orchestre.
13. **Confondre panier et session** : `localStorage` persiste le panier ; le cookie backend porte la session.
14. **Laisser une ancienne réponse gagner** : utiliser la stratégie prévue par la feature, telle qu'une génération ou `switchMap`.
15. **Supposer `BehaviorSubject`** : il n'est pas utilisé dans le code de production audité.

## 18. Méthode pour lire un service d'état

1. Repérer `@Injectable` et déterminer son scope : root ou provider local.
2. Identifier les dépendances créées avec `inject`.
3. Lister les writable signals privés : ce sont souvent les sources.
4. Repérer les signaux publics en lecture seule.
5. Repérer les `computed` et noter exactement leurs sources.
6. Lire les `effect` et séparer dépendances observées et actions produites.
7. Lister les méthodes publiques qui constituent l'API de mutation.
8. Suivre les appels API et leurs `subscribe`, `next` et `error`.
9. Chercher loading, erreurs, retry et protection contre les réponses obsolètes.
10. Vérifier la persistance et le nettoyage à la destruction ou au changement de contexte.
11. Lire les specs pour confirmer les invariants, l'idempotence et la concurrence logique.

## 19. Exercices

### Exercice 1 — Sources et valeurs dérivées

Dans `CartState`, classez `lines`, `lineCount`, `isEmpty`, `activeCompanyId` et `totalNetCents` en
« source », « valeur dérivée » ou « vue readonly d'une source ».

### Exercice 2 — Tracer un chargement

Partez de `CatalogPage.ngOnInit()`. Suivez l'appel jusqu'à `HttpClient`, puis revenez jusqu'au
template. Notez à quel endroit le DTO devient un modèle.

### Exercice 3 — Réponse obsolète

Dessinez deux requêtes produits A et B. Faites répondre B avant A. Trouvez dans `CatalogState` les
deux lignes conceptuelles qui empêchent A d'écraser B.

### Exercice 4 — Computed ou effect ?

Pour chaque besoin, choisissez `computed` ou `effect` :

- calculer le nombre de lignes ;
- attacher le panier quand l'utilisateur change ;
- obtenir la Company sélectionnée depuis son ID ;
- effacer un contexte Employee après logout.

### Exercice 5 — Test réactif

Lisez le test « does not reattach the same Employee Company binding » dans
[`shop-session-coordinator.spec.ts`](../../client/src/app/modules/shop/shell/shop-session-coordinator.spec.ts).
Expliquez le rôle de chaque `flushEffects()` et pourquoi l'assertion attend un seul appel.

## 20. Corrigé synthétique

1. `lines` et `activeCompanyId` sont des vues readonly de sources ; les trois autres sont dérivés.
2. `ngOnInit → initialize → reloadProducts → CatalogApiService → HttpClient → mappeur → subscribe → productsValue → template`.
3. `const generation = ++this.productGeneration`, puis `if (generation !== this.productGeneration) return`.
4. `computed`, `effect`, `computed`, `effect`.
5. Le flush exécute les synchronisations planifiées ; la comparaison structurelle du binding rend
   la seconde synchronisation sans effet.

## 21. À retenir

- Un signal porte une valeur actuelle et se lit avec `()`.
- `asReadonly` sépare lecture publique et écriture interne.
- `computed` exprime une donnée dérivée et suit automatiquement les signaux lus.
- `effect` réalise une action secondaire lorsque ses dépendances changent.
- `untracked` empêche des lectures internes de devenir des dépendances accidentelles.
- Dans FoodShop, RxJS porte surtout HTTP et événements ; les signals portent surtout l'état lu
  par l'interface.
- Le flux fréquent est `HTTP → DTO → mapper → model → subscribe → signal → template`.
- Les générations et `switchMap` empêchent des opérations anciennes de reprendre l'autorité.
- Le scope d'un service détermine la durée de vie de son état.
- Les tests lisent les signaux directement et utilisent `flushEffects()` lorsque nécessaire.
