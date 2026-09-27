# DOC-G — Panier, contexte Company et Checkout

## Objectifs

Ce chapitre reprend le parcours exactement là où DOC-F s'arrête : une ligne produit émet une
quantité valide et `CatalogPage` appelle `CartState.setQuantity(product, quantity)`.

Le lecteur va suivre cette quantité jusqu'à la création d'une commande :

```text
Produit
  → quantité
  → panier local
  → revalidation serveur
  → checkout
  → commande
  → confirmation
```

Le chapitre explique aussi pourquoi le panier d'un Employee dépend d'une Company sélectionnée,
alors que celui d'un USER Individual ou Company principal n'en dépend pas côté frontend.

Le Catalogue lui-même est décrit dans
[DOC-F — Catalogue et composants Shop](DOC-F-catalogue-et-composants-shop.md). Les mécanismes
généraux de signals sont décrits dans
[DOC-E — Signals, RxJS et gestion de l'état](DOC-E-signals-rxjs-gestion-etat.md), et la session,
les guards et CSRF dans [DOC-D](DOC-D-auth-session-csrf-guards.md).

Le code audité correspond au commit :

```text
436f5e023944ef7756895ececf563b2c163df7c7
docs(angular): explain shop catalog architecture
```

## 1. Introduction métier

Le Catalogue permet de choisir des quantités. Le panier mémorise ces choix afin que l'utilisateur
puisse changer de page ou revenir plus tard. Ce panier est cependant une copie locale : entre
l'ajout et la commande, un prix, une promotion, un poids de conditionnement, une visibilité ou le
stock peut changer.

FoodShop sépare donc deux opérations :

```text
validation du panier : « ces lignes sont-elles encore actuelles et disponibles ? »
checkout             : « crée maintenant la commande »
```

Le frontend aide l'utilisateur et évite les doubles envois. L'API reste l'autorité sur l'identité,
le catalogue autorisé, les prix, le stock et la commande définitive.

## 2. Inventaire des fichiers

### 2.1 Cart state et helpers

| Fichier | Type | Responsabilité | Utilise | Utilisé par | Tests |
|---|---|---|---|---|---|
| [`cart-state.ts`](../../client/src/app/modules/shop/state/cart-state.ts) | State root | Lignes, totaux, mutations, binding et persistance | storage, quantité, money, Package V2 | Catalogue, CartPage, navigation | `cart-state.spec.ts` |
| [`cart.models.ts`](../../client/src/app/modules/shop/models/cart.models.ts) | Modèles | `CartLine`, cible quantité, résultat mutation | unité Catalogue | state et composants | via specs consommateurs |
| [`cart-quantity.ts`](../../client/src/app/modules/shop/models/cart-quantity.ts) | Helper | Parse/canonicalise les quantités Package V2 | `bigint` | input, state, storage, money | `cart-quantity.spec.ts` |
| [`cart-money.ts`](../../client/src/app/modules/shop/models/cart-money.ts) | Helper | Calcul exact HT et arrondis | quantité, poids Package V2 | `CartState` | `cart-money.spec.ts` |
| [`package-v2.ts`](../../client/src/app/modules/shop/models/package-v2.ts) | Helper | Unités actuelles, poids et libellés | modèle Catalogue | Catalogue et panier | specs consommateurs |
| [`cart-storage.ts`](../../client/src/app/modules/shop/data-access/cart-storage.ts) | Persistence | Clés versionnées, lecture/écriture défensive | `localStorage`, modèles | `CartState` | `cart-storage.spec.ts` |
| [`quantity-input.ts`](../../client/src/app/modules/shop/shared/quantity-input/quantity-input.ts) | Contrôle | Brouillon, parsing et output | helper quantité | Catalogue et panier | `quantity-input.spec.ts` |

### 2.2 Company context, coordination et guard

| Fichier | Type | Responsabilité | Utilise | Utilisé par | Tests |
|---|---|---|---|---|---|
| [`shop-context.ts`](../../client/src/app/modules/shop/shell/shop-context.ts) | State root | Companies autorisées et sélection Employee | session, API Companies | gate, coordinator, statut | `shop-context.spec.ts` |
| [`employee-companies-api.service.ts`](../../client/src/app/modules/shop/data-access/employee-companies-api.service.ts) | Data access | `GET /shop/employee-companies` | HttpClient, mapper | contexte | service spec |
| [`employee-companies-api.mapper.ts`](../../client/src/app/modules/shop/data-access/employee-companies-api.mapper.ts) | Mapper | Valide IDs/noms et déduplique | DTO inconnu | service | mapper spec |
| [`employee-company-context.ts`](../../client/src/app/modules/shop/shell/employee-company-context/employee-company-context.ts) et [HTML](../../client/src/app/modules/shop/shell/employee-company-context/employee-company-context.html) | Composant | Charge, affiche et sélectionne une Company | contexte | `CatalogGatePage` | component spec |
| [`shop-session-coordinator.ts`](../../client/src/app/modules/shop/shell/shop-session-coordinator.ts) | Coordination root | Transforme session + Company en binding panier | session, contexte, panier | shell, CartPage | coordinator spec |
| [`employee-cart-context.guard.ts`](../../client/src/app/modules/shop/employee-cart-context.guard.ts) | Guard | Empêche l'accès Employee au panier sans Company | session, contexte, Router | route `cart` | guard spec |
| [`shop-status.ts`](../../client/src/app/modules/shop/shell/shop-status.ts) | State root | État d'ouverture du Shop | session, contexte, API statut | gate Catalogue | `shop-status.spec.ts` |

### 2.3 CartPage, validation et checkout

| Fichier | Type | Responsabilité | Utilise | Utilisé par | Tests |
|---|---|---|---|---|---|
| [`cart.ts`](../../client/src/app/modules/shop/pages/cart/cart.ts) et [HTML](../../client/src/app/modules/shop/pages/cart/cart.html) | Page | Revalidation, édition, checkout et erreurs | state, APIs, coordinator, Router | route `/shop/cart` | `cart.spec.ts` |
| [`cart-validation-api.models.ts`](../../client/src/app/modules/shop/data-access/cart-validation-api.models.ts) | DTO | Corps et réponse de validation | DTO Catalogue | mapper/service | mapper/service specs |
| [`cart-validation-api.mapper.ts`](../../client/src/app/modules/shop/data-access/cart-validation-api.mapper.ts) | Mapper | Requête minimale et réponse autoritaire | mapper Catalogue | service | mapper spec |
| [`cart-validation-api.service.ts`](../../client/src/app/modules/shop/data-access/cart-validation-api.service.ts) | Data access | `POST /catalog/cart/validate` | HttpClient | CartPage | service spec |
| [`checkout-api.models.ts`](../../client/src/app/modules/shop/data-access/checkout-api.models.ts) | DTO/modèle | Requête, réponse complète et résultat réduit | aucun | mapper/service | mapper/service specs |
| [`checkout-api.mapper.ts`](../../client/src/app/modules/shop/data-access/checkout-api.mapper.ts) | Mapper | Requête minimale et résultat de confirmation | `CartLine` | CartPage/service | mapper spec |
| [`checkout-api.service.ts`](../../client/src/app/modules/shop/data-access/checkout-api.service.ts) | Data access | `POST /orders/checkout` et idempotence | HttpClient | CartPage | service spec |
| [`order-success.ts`](../../client/src/app/modules/shop/pages/order-success/order-success.ts) et [HTML](../../client/src/app/modules/shop/pages/order-success/order-success.html) | Page | Confirme la navigation issue d'un checkout | route, history state | route succès | `order-success.spec.ts` |
| [`shop.routes.ts`](../../client/src/app/modules/shop/shop.routes.ts) | Routing | Routes panier et succès | guard, pages | Router | routing/app specs |

### 2.4 Ordre conseillé de lecture

1. `cart.models.ts`, puis `cart-quantity.ts` et `package-v2.ts` ;
2. `cart-money.ts` ;
3. `cart-storage.ts` ;
4. `cart-state.ts` et sa spec ;
5. `shop-context.ts`, l'API Companies et le sélecteur ;
6. `shop-session-coordinator.ts`, puis le guard ;
7. `cart-validation-api.*` ;
8. `checkout-api.*` ;
9. `cart.ts`, puis `cart.html` ;
10. `order-success.ts` et son template.

## 3. Frontière DOC-F → DOC-G

La fin de DOC-F établit ce flux :

```mermaid
flowchart LR
    I[QuantityInput] -->|quantityChange| R[CatalogProductRow]
    R -->|quantityChanged| P[CatalogPage]
    P -->|setQuantity produit + quantité| C[CartState]
```

DOC-G commence à l'appel de `setQuantity`. Le Product Row ne possède pas le panier : il émet une
intention. `CatalogPage` injecte le `CartState` root et lui remet le produit Catalogue complet avec
la quantité canonique.

## 4. `CartState` : le service d'état du panier

`CartState` est `providedIn: 'root'`. Une même instance sert donc le shell Shop tant que
l'injector root vit. Elle dépend directement de `CartStorage` et compose les helpers de quantité,
de calcul monétaire et de Package V2.

### 4.1 État privé et API publique

| Élément | Nature | Sens |
|---|---|---|
| `linesState` | writable signal privé | snapshots des lignes courantes |
| `activeUserId` | champ privé | utilisateur auquel la clé de stockage appartient |
| `activeCompanyIdState` | writable signal privé | Company Employee du panier, ou `null` |
| `lines` | signal readonly | lignes exposées aux composants |
| `lineCount` | computed | nombre de références, pas somme des quantités |
| `isEmpty` | computed | aucune ligne |
| `activeCompanyId` | signal readonly | contexte de validation/checkout |
| `totalNetCents` | computed | total HT exact puis arrondi cash |

L'API métier publique comprend :

- `attachUser`, `detachUser` pour le binding ;
- `setQuantity`, `setExistingQuantity`, `remove`, `clear` pour les mutations ;
- `lineFor` pour retrouver une ligne ;
- `validationFingerprint` et `applyValidation` pour la revalidation ;
- `lineNetCents` exposé comme fonction pour les vues.

### 4.2 Modèle réel d'une ligne

Une `CartLine` conserve :

| Champ | Rôle |
|---|---|
| `productId` | référence stable vers le produit |
| `reference`, `name` | identité affichable |
| `unit`, `weightKg` | sémantique Package V2 et poids d'un conditionnement KG |
| `quantity` | entier canonique sous forme de string |
| `imageUrl` | miniature du panier |
| `effectiveNetCents`, `effectiveGrossCents` | prix effectifs reçus du Catalogue |
| `isPromotional` | indication visuelle |

Ce n'est ni le produit Catalogue complet, ni le snapshot historique définitif d'une commande.
`snapshotLine` copie seulement ce qui sert au panier. La copie est gelée et reste indépendante
d'une mutation ultérieure de l'objet source.

## 5. Quantité : ajout, mise à jour et retrait

`QuantityInput` parse d'abord pour l'expérience utilisateur. `CartState` reparcourt toujours la
validation à sa frontière métier.

```mermaid
flowchart TD
    A[Texte quantité] --> B{parseCartQuantity}
    B -->|invalide| C[échec invalid_quantity, aucune mutation]
    B -->|zéro| D[remove productId]
    B -->|entier positif| E{produit disponible et package commandable ?}
    E -->|non| F[échec unavailable_product]
    E -->|oui| G[snapshotLine]
    G --> H{ligne déjà présente ?}
    H -->|non| I[append]
    H -->|oui| J[remplacement à la même position]
    I --> K[persist]
    J --> K
```

Dans `setExistingQuantity`, une ligne absente est un no-op réussi. Une quantité positive met à
jour seulement `quantity`; les informations produit restent celles du dernier snapshot validé.
La quantité zéro appelle `remove` et n'est jamais persistée.

Dans le contrôle :

- champ vide : aucun output ; le brouillon reste vide jusqu'au blur ;
- entier valide : émission immédiate de sa forme canonique ;
- zéro : accepté quand `allowZero=true`, donc retrait dans Catalogue et panier ;
- fraction, signe, espace, exposant ou dépassement : message local, aucun output ;
- blur : retour à la quantité engagée par le parent.

## 6. Unités et précision

Le type Catalogue contient encore `KG`, `G`, `L`, `ML`, `PIECE`, `BOUTEILLE`, `COLIS`, mais le
panier actuel n'accepte que les quatre unités Package V2 :

| Unité | Quantité panier | Condition supplémentaire |
|---|---|---|
| `PIECE` | entier de pièces | aucune |
| `COLIS` | entier de colis | aucune |
| `BOUTEILLE` | entier de bouteilles | aucune |
| `KG` | entier de conditionnements | `weightKg` positif et parsable |
| `G`, `L`, `ML` | rejetées | unités historiques non commandables |

La regex `[0-9]+` interdit décimales et signes. Les zéros initiaux sont supprimés. La forme
canonique est bornée à neuf chiffres. Le helper fournit aussi `milliUnits = entier × 1000n` afin
de composer les calculs exacts existants sans nombre flottant.

Pour KG, `quantity = 2` ne signifie pas 2 kg. Si `weightKg = "1.500"`, cela signifie deux
conditionnements de 1,5 kg, soit un poids total de 3 kg.

## 7. Arithmétique monétaire

En JavaScript, `0.1 + 0.2` ne produit pas exactement `0.3` en virgule flottante binaire. FoodShop
évite d'accumuler des francs décimaux : les prix Catalogue sont des centimes entiers sûrs et les
calculs du panier utilisent `bigint`.

Pour une unité comptable :

```text
exact milli-centimes = prix net en centimes × quantité en milli-unités
```

Pour KG :

```text
exact milli-centimes = prix/kg × quantité conditionnements × poids milli-kg / 1000
```

`lineNetCents` arrondit une ligne au centime. `cartNetCents` additionne d'abord les montants exacts
de toutes les lignes, puis applique une fois l'arrondi cash au CHF 0.05. Un panier vide vaut `0n`.
`formatBigIntCHF` transforme ensuite le `bigint` en texte CHF sans conversion en `number`.

Le panier affiche un **Total HT**. Il ne calcule pas le total TVA/TTC définitif : la réponse du
checkout fournit le total TTC autoritaire.

```text
lines
  └── totalNetCents (computed)
lineCount (computed depuis lines.length)
isEmpty   (computed depuis lines.length)
```

## 8. Persistance dans `localStorage`

`CartStorage` utilise le préfixe versionné `foodshop_cart:v1:`.

| Binding | Clé |
|---|---|
| utilisateur sans contexte Company | `foodshop_cart:v1:<userId>` |
| Employee agissant pour une Company | `foodshop_cart:v1:<userId>:company:<companyId>` |

`attachUser` charge immédiatement la clé correspondante. Chaque mutation réussie appelle
`persist`. Une liste vide supprime la clé. `detachUser` vide seulement la mémoire : il ne supprime
pas le panier enregistré. `clear`, lui, vide la mémoire et persiste, donc supprime la clé active.

À la lecture, le JSON doit être un objet `{ lines: [...] }`. Chaque ligne, ID, quantité, prix,
unité, poids et type est contrôlé. Les produits dupliqués, JSON illisible, anciennes quantités KG
fractionnaires ou unités legacy rendent le panier entier invalide. L'entrée est alors supprimée et
une liste vide est retournée. Si le navigateur refuse le storage ou s'il est plein, le panier
mémoire continue de fonctionner.

### 8.1 Pourquoi le panier est local mais pas l'authentification

| Sujet | Stockage | Pourquoi |
|---|---|---|
| Authentification | cookie de session backend | secret/identité contrôlés par le serveur |
| Panier | `localStorage` namespacé | confort UX local, données revalidées avant commande |

Un panier local n'accorde aucun droit. Modifier manuellement son JSON ne permet pas de choisir un
user, un prix ou un stock autoritaire ; l'API revalide tout. Voir DOC-D pour la session et CSRF.

## 9. Binding du panier

Le `CartBinding` réel est privé au coordinator :

```ts
type CartBinding = { userId: string; companyId: string | null } | null;
```

| Identité | Binding calculé |
|---|---|
| USER Individual | `{ userId, companyId: null }` |
| USER Company principal | `{ userId, companyId: null }` |
| ADMIN ou autre rôle authentifié non Employee | `{ userId, companyId: null }` |
| EMPLOYEE Individual avec Company | `{ userId, companyId }` |
| EMPLOYEE sans Company ou classification inattendue | `null` |
| anonymous/unknown | `null` |

Le compte Company principal n'envoie pas une sélection Company dans le panier : le backend déduit
sa Company depuis la session. Pour un Employee, la Company choisie est une dimension obligatoire
du panier.

Exemple :

```text
Employee 42 + Company A → clé 42/company/A → panier A
Employee 42 + Company B → clé 42/company/B → panier B
retour Company A        → restauration du panier A
```

Les paniers ne sont ni fusionnés ni supprimés lors du changement.

## 10. `ShopContextService` et les Companies Employee

Le service expose quatre signaux : `companies`, `selectedCompanyId`, `status` et le computed
`selectedCompany`. Les états sont `idle`, `loading`, `ready`, `error`.

`initialize` et `refresh` n'appellent l'API que pour une session authentifiée `EMPLOYEE` classée
`INDIVIDUAL`. L'endpoint réel est :

```text
GET /shop/employee-companies
  → { items: [{ company_id, name }, ...] }
  → mapper
  → readonly EmployeeCompany[]
  → ShopContextService
```

Le mapper conserve les BIGINT canoniques comme strings, refuse les doublons et les noms vides.
Le service sélectionne automatiquement l'unique Company ; avec plusieurs Companies, il exige un
choix explicite. Une sélection n'est acceptée que si elle appartient à la liste chargée.

Le contexte n'est pas persisté dans `localStorage`. Un refresh API conserve la sélection si elle
existe encore. Sinon il sélectionne l'unique Company restante ou revient à `null`. Une erreur
vide Companies et sélection. Des numéros de génération ignorent les anciennes réponses après
refresh, logout ou changement d'utilisateur.

`EmployeeCompanyContext` est l'UI réelle : elle appelle `initialize` dans `ngOnInit`, montre
spinner/erreur/vide, affiche directement l'unique Company ou propose un `<select>` quand plusieurs
sont disponibles. Ce composant est projeté par `CatalogGatePage`.

## 11. `ShopSessionCoordinator`

Le coordinator relie deux états à un troisième :

```mermaid
flowchart TD
    S[SessionState] --> B[currentCartBinding]
    C[ShopContext selectedCompanyId] --> B
    B --> E[effect]
    E -->|untracked| A[applyCartBinding]
    A -->|binding| AT[CartState.attachUser]
    A -->|null| DT[CartState.detachUser]
```

`effect` observe la session et la Company. L'application au panier se fait dans `untracked` afin
que les lectures internes de `CartState` ou du storage ne deviennent pas des dépendances de
l'effet. Une sentinelle initiale distingue « jamais appliqué » de `null` déjà appliqué.

`sameCartBinding` compare structurellement `userId` et `companyId`. Une session restaurée ou un
refresh qui conserve exactement la même liaison ne recharge donc pas le panier mémoire.

Le coordinator couvre : changement de user, sélection A → B, Company disparue, session → anonymous,
restauration et logout. Après succès du logout, il appelle d'abord `context.reset()`, puis applique
le détachement synchrone. En cas d'échec du logout, il ne détruit pas le contexte ni le panier.

### 11.1 Pourquoi `synchronizeCart()` subsiste

L'effet est réactif, mais sa première exécution est planifiée par Angular. `CartPage.ngOnInit`
doit garantir que le bon panier est restauré **avant** la première revalidation HTTP :

```text
construction CartPage
  → injection ShopSessionCoordinator (création si nécessaire)
  → ngOnInit
  → synchronizeCart()
  → attach/load synchrone si liaison nouvelle
  → revalidateCart()
  → lecture des lignes restaurées
  → POST validation si non vide
```

`synchronizeCart()` utilise le même moteur idempotent que l'effet. Il ne constitue donc pas une
deuxième logique de binding.

## 12. Guard du panier Employee

La route `cart` seule possède `employeeCartContextGuard`. Pour un Employee Individual :

```mermaid
flowchart TD
    E[EMPLOYEE ouvre /shop/cart] --> Q{selectedCompanyId existe ?}
    Q -->|oui| C[true : CartPage]
    Q -->|non| R[UrlTree /shop]
```

USER, anonymous, unknown et classifications Employee inattendues sont laissés au guard parent du
Shop. Ce guard ne charge rien, ne rafraîchit rien et ne sélectionne aucune Company. Son rôle ici
est d'éviter un panier Employee ambigu. Voir DOC-D pour sa place dans la sécurité de navigation.

## 13. `ShopStatusService` dans ce parcours

Le statut Shop intervient dans la porte Catalogue et dans certains retours checkout, mais pas dans
la revalidation du panier.

- USER Individual : état `open` local, aucun appel statut ;
- USER Company principal : `GET /shop/company-status`, état loading/open/closed/error ;
- EMPLOYEE avec Company : `open` local ; sans Company : `context-required` ;
- un checkout `409 company_shop_closed` produit un message spécifique ;
- le panier reste accessible pour un compte Company lorsque le Catalogue est fermé.

Le paramètre optionnel `company_id` du service existe, mais le flux actuel du state appelle le
statut Company principal sans paramètre. Il ne sert pas à décider l'autorisation finale du checkout.

## 14. Carte de `CartPage`

```text
CartPage
├── CartState                    lignes, totaux, mutations
├── ShopSessionCoordinator       restauration initiale
├── CartValidationApiService     prix/disponibilité actuels
├── CheckoutApiService           création de commande
├── Router                       navigation confirmation
├── DestroyRef                   arrêt des validations à la destruction
├── signals UI                   pending, erreurs, statut, indisponibles
└── computed                     total formaté, pricesReady, canCheckout, lineViews
```

`lineViews` compose pour chaque snapshot les données d'affichage : cible du contrôle, unité,
résumé quantité, unité de prix, poids du conditionnement et total, prix net et sous-total.

### 14.1 Template

Le template utilise `@if` pour l'état vide, la validation, les prix et les erreurs, puis `@for`
avec `track view.line.productId` pour les lignes. Chaque `QuantityInput` reçoit la quantité engagée,
`allowZero=true` et un `target.enabled` calculé. Son output appelle `updateQuantity`.

Le bouton Supprimer appelle `removeLine`; Vider appelle `cart.clear`; Commander appelle
`checkout`. Les mutations sont désactivées pendant le checkout. Avant une revalidation réussie,
les prix sont remplacés par `—` et Commander reste désactivé.

La suppression d'une ligne ou une quantité valide déclenche une nouvelle validation. Une saisie
invalide ne modifie pas le state et ne déclenche donc pas l'API.

## 15. Pourquoi et comment le panier est revalidé

Scénario : un produit est ajouté à 10:00 ; prix, promotion ou stock change à 10:30 ; l'utilisateur
commande à 10:45. Le snapshot local de 10:00 ne peut pas être la preuve du prix ou du stock.

L'API réelle est :

```text
POST /catalog/cart/validate
query Employee éventuelle : company_id=<selectedCompanyId>
body : { items: [{ product_id, quantity }] }
```

| Élément | Type | Transformation | Consommateur |
|---|---|---|---|
| lignes panier | `CartLine[]` | ID + quantité uniquement | request mapper |
| requête | `CartValidationRequestDto` | JSON snake_case | API |
| réponse | items Catalogue + `unavailable_product_ids` | validation runtime + mapper Catalogue | CartPage |
| résultat | produits courants + IDs indisponibles | `CartValidationResult` | `applyValidation` et UI |

La page capture les lignes, le contexte Company et un fingerprint `{ companyId, lines }`. Une
génération et ce fingerprint empêchent une réponse ancienne d'écraser une quantité ou une Company
plus récente.

La réponse doit classifier exactement chaque ligne une fois : produit retourné ou ID indisponible.
Une réponse incomplète, supplémentaire ou ambiguë met la validation en erreur. Les produits
valides remplacent les snapshots (prix, promotion, poids et présentation courants) sans changer
l'ordre ni la quantité. Les indisponibles restent dans le panier, sont signalés et bloquent le
checkout. Un produit retourné avec `available=false` est aussi indisponible. Un package devenu non
commandable est retiré par `applyValidation`.

En erreur réseau ou contrat, le panier est conservé, les montants sont masqués et un bouton
Réessayer est proposé.

## 16. Validation et checkout sont deux opérations

| Opération | Question | Effet réussi |
|---|---|---|
| Validation | le panier local est-il encore présentable/commandable ? | rafraîchit snapshots et disponibilité |
| Checkout | peut-on créer maintenant la commande ? | crée une Order et ses snapshots backend |

Le bouton Commander n'est activé que si la validation est `ready`, aucun ID n'est indisponible et
le panier n'est pas vide. Cette condition améliore l'UX ; elle ne remplace pas les contrôles API.

## 17. Requête de checkout

`checkoutRequestFromCart` construit exactement :

```ts
{
  company_id: string | null,
  items: [{ product_id: string, quantity: string }]
}
```

Les IDs et quantités restent des strings exactes. Aucun nom, image, poids, prix, TVA, total,
promotion, user ID, statut ou mode de paiement n'est envoyé par le mapper.

- Individual : `company_id: null` ;
- Company principal : `company_id: null`, car la session backend porte la Company ;
- Employee : ID de la Company active du `CartState`.

Le frontend transmet donc un contexte Employee, mais ne peut pas revendiquer un propriétaire
arbitraire : le backend doit le confronter aux associations de l'identité authentifiée.

## 18. Idempotence et double submit

`CheckoutApiService.newIdempotencyKey()` appelle par défaut `crypto.randomUUID()`. Le service place
la clé dans le header `Idempotency-Key` du `POST /orders/checkout`.

`CartPage` calcule aussi un fingerprint JSON de la requête :

- première tentative : nouvelle clé ;
- échec puis retry de la même requête : même clé ;
- contenu ou Company modifié : nouvelle clé ;
- succès : tentative oubliée ; la future commande aura une nouvelle clé.

Sans cette clé, deux requêtes reçues à la suite pourraient produire deux commandes. La page ajoute
deux protections locales : garde `checkoutPending()` au début de `checkout` et bouton/mutations
désactivés. Ces protections traitent le double clic dans une page ; l'idempotence traite aussi les
retries et incertitudes réseau côté serveur.

## 19. Réponse du checkout

Le DTO complet contient `order`, `items` et `events`. L'Order inclut notamment IDs, numéro,
identités, statuts, mode/statut de paiement, client, adresse, totaux et timestamps. Le mapper de
CartPage réduit volontairement cette réponse à :

| Champ | Usage |
|---|---|
| `orderId` | lien vers le détail |
| `orderNumber` | route et confirmation |
| `status` | contrat mappé, non affiché ici |
| `paymentStatus` | contrat mappé, non affiché ici |
| `totalTtcCents` | total définitif de confirmation |

Le mapper vérifie IDs positifs, strings non vides, centimes canoniques et cohérence de la politique
d'arrondi TTC. Il ne reconstruit pas la commande depuis le panier.

## 20. Succès, vidage et Order Success

La chronologie réelle est :

```text
POST checkout
  → réponse mappée avec succès
  → retryAttempt = null
  → cart.clear()
  → clé localStorage active supprimée
  → navigate /shop/order-success/:orderNumber
       state: orderNumber + orderId + totalTtcCents
```

Le panier n'est donc vidé qu'après la réponse serveur réussie, avant la navigation. Il n'est pas
vidé au clic.

`OrderSuccessPage` lit `orderNumber` dans la route et compare le `history.state` de navigation.
Seulement si le numéro confirmé correspond, elle affiche « Commande enregistrée », le numéro, le
total TTC définitif et éventuellement le lien de détail. Une URL arbitraire ou un refresh sans
state affiche « Confirmation indisponible ». Le numéro reste néanmoins dans l'URL.

## 21. Checkout en erreur

`finalize` remet toujours `checkoutPending` à `false`. Sur erreur, le panier et la tentative sont
conservés. L'utilisateur peut donc corriger le panier ou réessayer.

| HTTP | Message frontend |
|---|---|
| 400 | donnée panier invalide, vérifier les quantités |
| 401 | session expirée, se reconnecter |
| 403 `csrf_invalid` | vérification sécurité échouée |
| autre 403 | commande non autorisée |
| 404 | produit plus disponible |
| 409 `company_shop_closed` | Shop Company fermé |
| autre 409 | incompatibilité catalogue/stock |
| 422 | profil ou montant minimum |
| autre/réseau | message neutre de nouvelle tentative |

La page ne révèle pas les détails techniques du backend. Un retry inchangé réutilise la clé ; une
mutation crée une nouvelle tentative.

## 22. Snapshots et autorités

Il existe deux snapshots de nature différente :

```text
CartLine frontend
  = copie UX mutable et revalidable

OrderItem backend
  = historique autoritaire créé lors du checkout
```

Un prix de `localStorage` n'est jamais une preuve métier définitive. Le backend reçoit ID et
quantité, revalide prix, TVA, promotion, droits, stock et règles de commande, puis crée les lignes
historiques. De même, l'affichage frontend de disponibilité ne garantit pas que le stock sera
encore suffisant au moment transactionnel du checkout.

## 23. Parcours par profil

### 23.1 USER Individual

```text
session USER/INDIVIDUAL
  → binding { userId, null }
  → Catalogue sans company_id
  → panier user
  → validation sans company_id
  → checkout company_id null
  → Order Success
```

Le ShopStatus est localement ouvert. Les éventuelles règles de minimum ne sont pas calculées dans
CartPage ; un rejet backend 422 est seulement traduit en message.

### 23.2 USER Company principal

```text
session USER/COMPANY
  → binding { userId, null }
  → statut Company depuis l'API
  → Catalogue identifié par la session
  → panier user
  → validation sans company_id sélectionné
  → checkout company_id null
```

Le `null` ne signifie pas « commande Individual » : il signifie que le frontend ne choisit pas une
Company. L'identité backend détermine le compte Company principal.

### 23.3 EMPLOYEE

```text
session EMPLOYEE/INDIVIDUAL
  → GET Companies autorisées
  → sélection Company
  → binding { employeeUserId, companyId }
  → Catalogue/validation avec company_id
  → checkout avec company_id
  → backend vérifie l'association
  → Order Success
```

Sans Company, la gate demande un choix et le guard refuse `/shop/cart`. La Company relie le
catalogue, la clé du panier, la validation et le checkout.

### 23.4 Comparaison

| Aspect | Individual | Company principal | Employee |
|---|---|---|---|
| Contexte Company sélectionné | non | non | obligatoire parmi les Companies autorisées |
| Clé panier | user | user | user + Company |
| `company_id` validation | absent | absent | Company active |
| `company_id` checkout | `null` | `null` | Company active |
| Ouverture Shop frontend | ouverte | statut API temporel | ouverte après contexte |
| Minimum visible | pas de calcul ; erreur 422 possible | idem | idem |
| Mode paiement envoyé | non | non | non |
| Navigation après login | `/shop` pour USER | `/shop` pour USER | `/shop/orders` selon `auth-destination` |
| Accès factures | guard facture autorise USER | guard facture autorise USER | guard facture redirige vers commandes |

## 24. Frontière de confiance

Le frontend ne décide jamais seul :

- du propriétaire `userId` ;
- de l'autorisation d'un Employee sur une Company ;
- du prix, de la TVA ou du total TTC ;
- du statut ou du mode de paiement de l'Order ;
- du stock transactionnel ;
- du snapshot historique.

La session backend déduit l'utilisateur. Pour Company principal, elle déduit également la Company.
Pour Employee, le frontend transmet la sélection, mais le serveur doit vérifier qu'elle est
autorisée. Les champs financiers reviennent dans la réponse autoritaire.

## 25. Flux global

```mermaid
flowchart TD
    ID[Session utilisateur] --> CO{Employee ?}
    CO -->|oui| EC[Employee Companies]
    EC --> SC[selectedCompanyId]
    CO -->|non| SB[Binding user]
    SC --> SSC[ShopSessionCoordinator]
    SB --> SSC
    SSC --> CB[CartBinding]
    CB --> CS[CartState]
    CP[Catalog Product] --> Q[QuantityInput]
    Q --> CS
    CS <--> LS[(localStorage namespacé)]
    CS --> PAGE[CartPage]
    PAGE --> VAL[POST /catalog/cart/validate]
    VAL -->|snapshots actuels| CS
    PAGE --> CHECK[POST /orders/checkout + Idempotency-Key]
    CHECK --> ORDER[Order + OrderItems backend]
    ORDER --> CLEAR[CartState.clear]
    CLEAR --> SUCCESS[Order Success]
```

## 26. Flux Employee

```mermaid
flowchart TD
    S[Session EMPLOYEE] --> API[GET /shop/employee-companies]
    API --> CTX[ShopContextService]
    CTX --> SEL[selectedCompanyId]
    SEL --> GATE[CatalogGate / cart guard]
    SEL --> COORD[ShopSessionCoordinator]
    COORD --> B[CartBinding employee + Company]
    B --> CART[CartState]
    CART --> V[Validation avec company_id]
    V --> C[Checkout avec company_id]
```

## 27. Tableau des services

| Service | Responsabilité | Endpoint | State modifié | Consommateur | Tests |
|---|---|---|---|---|---|
| `CartState` | état/persistance panier | aucun | lignes, Company active | Catalogue, CartPage, shell | `cart-state.spec.ts` |
| `CartStorage` | persistence défensive | aucun | `localStorage` | CartState | `cart-storage.spec.ts` |
| `ShopContextService` | contexte Employee | indirect | Companies, sélection, statut | gate/coordinator/statut | `shop-context.spec.ts` |
| `EmployeeCompaniesApiService` | lire Companies autorisées | GET `/shop/employee-companies` | aucun | contexte | service spec |
| `ShopSessionCoordinator` | appliquer binding et logout | logout via auth coordinator | CartState + contexte | shell, CartPage | coordinator spec |
| `ShopStatusService` | statut d'accès Company | GET `/shop/company-status` | état/timezone | gate | status spec |
| `CartValidationApiService` | revalider lignes | POST `/catalog/cart/validate` | aucun | CartPage | service spec |
| `CheckoutApiService` | créer commande idempotente | POST `/orders/checkout` | aucun | CartPage | service spec |

## 28. Tableau des modèles et DTO

| Type | Fichier | Rôle | Créé depuis | Utilisé par |
|---|---|---|---|---|
| `CartLine` | `cart.models.ts` | snapshot local minimal | `CatalogProduct` | state, validation, checkout, page |
| `QuantityTarget` | `cart.models.ts` | contrat du contrôle quantité | ligne/produit | `QuantityInput` |
| `ExactCartQuantity` | `cart-quantity.ts` | quantité canonique exacte | texte utilisateur/storage | state et money |
| `EmployeeCompany` | employee Companies models | Company sélectionnable | DTO API | contexte/UI |
| `CartValidationRequestDto` | validation models | IDs + quantités | lignes panier | API validation |
| `CartValidationResponseDto` | validation models | produits actuels + indisponibles | JSON API | mapper |
| `CartValidationResult` | validation mapper | résultat frontend immuable | response DTO | CartPage |
| `CheckoutRequestDto` | checkout models | Company éventuelle + items | lignes/context | service |
| `CheckoutResponseDto` | checkout models | Order complète | JSON API | mapper |
| `CheckoutResult` | checkout models | résultat réduit pour succès | response DTO | CartPage |

## 29. Tableau des helpers

| Helper | Rôle | Pourquoi nécessaire | Tests |
|---|---|---|---|
| `parseCartQuantity` | entier canonique et milli-unités | rejeter syntaxe/legacy sans float | quantity/state/input specs |
| `isOrderablePackage` | unité Package V2 + poids KG | empêcher snapshot incohérent | state/row specs |
| `packageWeightMilliKg` | poids exact en milli-kg | calcul KG exact | money/cart specs |
| `lineNetExactMilliCents` | montant exact d'une ligne | reporter l'arrondi | money spec |
| `roundExactToCents` | arrondi ligne | présentation ligne | money spec |
| `cartNetCents` | somme exacte + CHF 0.05 | total affiché cohérent | money/state specs |
| `formatBigIntCHF` | texte CHF depuis bigint | éviter perte de précision | formatter/consumer specs |
| `storageKey` interne | namespace user/Company | isoler les paniers | storage spec |
| `checkoutRequestFromCart` | payload minimal | ne pas envoyer snapshot/prix | mapper spec |
| `checkoutResultFromDto` | résultat sûr | valider le succès autoritaire | mapper/service specs |

## 30. Comment lire `CartState`

1. Repérer sa seule dépendance directe, `CartStorage`.
2. Lire `CartLine` pour connaître le snapshot.
3. Distinguer writable signals privés et vues readonly/computed.
4. Lire `attachUser`/`detachUser` avant les mutations : sans binding, rien n'est persisté.
5. Suivre `setQuantity`, puis `setExistingQuantity`, `remove` et `clear`.
6. Ouvrir `persist` et `CartStorage` pour relier mémoire et clé.
7. Lire fingerprint/applyValidation comme une protection de concurrence.
8. Lire les tests d'isolation user/Company et de restauration.

Appliquée au vrai fichier, cette méthode montre que le state ne fait aucun HTTP et ne connaît pas
la session. Le coordinator lui fournit une liaison ; les pages lui fournissent produits et
résultats de validation.

## 31. Comment lire `CartPage`

1. Lire les injections : state, coordination, deux APIs, Router, DestroyRef.
2. Commencer par `ngOnInit` pour comprendre l'ordre restauration → validation.
3. Séparer signals UI, computed de disponibilité et vues de lignes.
4. Suivre les handlers quantité/suppression vers le state puis la revalidation.
5. Lire `revalidateCart` avec génération et fingerprint.
6. Lire `checkout` avec pending, fingerprint et clé d'idempotence.
7. Suivre le succès vers clear et navigation.
8. Lire enfin la table de mapping d'erreurs.

## 32. Comment lire le service Checkout

1. Mapper : quels champs entrent dans la requête ?
2. Service : quel endpoint et quelle méthode ?
3. Header : où l'idempotency key est-elle posée ?
4. Factory : comment la clé est-elle créée et testée ?
5. DTO : quelle richesse renvoie l'API ?
6. Mapper de réponse : quelle partie est réellement consommée ?
7. Page : quand une même clé est-elle réutilisée ou remplacée ?

## 33. Tests qui verrouillent le parcours

| Spec | Couverture principale |
|---|---|
| `cart-state.spec.ts` | snapshots, mutations, exactitude, persistence, users/Companies |
| `cart-storage.spec.ts` | clés, schéma, corruption, legacy, storage indisponible |
| `cart-quantity.spec.ts` | quatre unités, entiers, syntaxe et bornes |
| `cart-money.spec.ts` | centime, cash rounding, KG et grandes valeurs |
| `shop-context.spec.ts` | 0/1/N Companies, refresh, erreurs, réponses tardives, reset |
| `shop-session-coordinator.spec.ts` | profils, anti-réattachement, switch Company/user, logout |
| `employee-cart-context.guard.spec.ts` | Employee avec/sans Company et délégation parent |
| `cart.spec.ts` | restauration avant validation, UI, races, checkout et erreurs |
| validation mapper/service specs | payload minimal, contexte Company, réponse stricte |
| checkout mapper/service specs | payload minimal, IDs exacts, idempotency header, totals |
| `order-success.spec.ts` | succès issu de navigation et refus d'une URL arbitraire |

Quelques tests importants reproduisent explicitement : rechargement des prix promotionnels,
changement q2 → q3 → q2, réponse tardive après changement Company, suppression par zéro,
indisponibilité stock, retry avec même clé et nouvelle clé après mutation.

## 34. Pièges fréquents

1. Confondre `lineCount` avec la somme des quantités.
2. Lire une quantité KG comme un poids au lieu d'un nombre de conditionnements.
3. Considérer `G`, `L`, `ML` comme commandables parce qu'elles existent dans le type historique.
4. Utiliser des francs `number` pour les totaux au lieu des centimes/milli-centimes `bigint`.
5. Croire qu'un snapshot local garantit le prix ou le stock.
6. Vider le panier avant la réponse réussie du checkout.
7. Donner à un Employee une clé panier sans Company.
8. Utiliser seulement `companyId` comme clé et mélanger deux Employees.
9. Recharger la même liaison à chaque effect et écraser un panier mémoire.
10. Oublier `synchronizeCart` avant la première revalidation de CartPage.
11. Accepter une réponse de validation arrivée après une mutation.
12. Envoyer prix, TVA, total ou userId dans le payload checkout.
13. Créer une nouvelle clé d'idempotence pour un retry strictement identique.
14. Présenter une URL Order Success directe comme une confirmation réelle.
15. Confondre le guard Angular avec l'autorisation backend.

## 35. Exercices

### Exercice 1 — Tracer une quantité

Partez de `3` dans le Catalogue et listez les deux parsings, le snapshot et l'écriture storage.

### Exercice 2 — Changer de Company

Expliquez pourquoi un Employee peut retrouver le panier A après avoir utilisé le panier B.

### Exercice 3 — Réponse tardive

Une validation A répond après un changement de quantité. Identifiez les deux contrôles qui
empêchent son application.

### Exercice 4 — Retry checkout

Comparez un retry inchangé et un retry après modification d'une ligne. Quelle clé est utilisée ?

### Exercice 5 — Autorités

Classez ces données entre aide frontend et autorité backend : image, prix local, userId,
`company_id` Employee, TVA, stock, OrderItem historique.

## 36. Corrigé synthétique

1. `QuantityInput → ProductRow → CatalogPage → CartState.parse → snapshotLine → persist`.
2. La clé contient Employee et Company ; changer le binding charge une autre clé sans supprimer A.
3. `validationGeneration` doit être courante et `validationFingerprint()` doit rester identique.
4. Requête identique : même clé ; fingerprint différent : nouvelle clé.
5. Image/prix local aident l'UI ; identité, droits Company, TVA, stock et OrderItem définitif sont
   validés ou créés côté backend.

## 37. À retenir

- `CartState` est root, mais son contenu actif est lié à une identité et parfois une Company.
- `CartStorage` isole les clés user et Employee/Company et rejette les anciens schémas ambigus.
- Les quatre unités Package V2 utilisent des quantités entières ; KG compte les conditionnements.
- Les montants du panier sont calculés exactement avec centimes, milli-centimes et `bigint`.
- Le total local est HT et indicatif ; le total TTC définitif vient du checkout.
- `ShopContextService` charge les Companies Employee et ne persiste pas leur sélection.
- `ShopSessionCoordinator` centralise le binding, évite les réattachements et détache au logout.
- Le guard empêche un Employee sans Company d'ouvrir un panier ambigu.
- CartPage restaure le panier avant sa première revalidation.
- La validation rafraîchit les snapshots et marque les lignes indisponibles sans créer d'Order.
- Le checkout envoie seulement Company éventuelle, IDs et quantités, avec une clé d'idempotence.
- Le panier est vidé uniquement après le succès serveur.
- Order Success exige un state de navigation cohérent avec le numéro de route.
- L'API reste l'autorité sur identité, prix, TVA, stock et historique de commande.
