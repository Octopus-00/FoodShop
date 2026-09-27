# DOC-D — Authentification, session, CSRF et guards

## Objectifs

Ce chapitre suit le système d'authentification frontend FoodShop de bout en bout :

```text
Utilisateur
→ Login
→ AuthApiService
→ API Go
→ cookie de session géré par le navigateur
→ GET /auth/me
→ Identity
→ SessionState
→ Guards
→ route autorisée ou redirection
```

À la fin, vous saurez distinguer authentification et autorisation, expliquer les trois états de
session, suivre une requête à travers les interceptors, lire chacun des huit guards et comprendre
pourquoi la sécurité réelle reste toujours sous l'autorité de l'API Go.

Le code audité correspond au commit :

```text
2cbdd323e8fa75022376b85e741eba2fa2e787ee
docs(angular): explain routing lazy loading and layouts
```

## 1. Carte des fichiers

### 1.1 Interface Auth

| Fichier | Responsabilité | Utilisé par |
|---|---|---|
| [`login.ts`](../../client/src/app/modules/auth/pages/login/login.ts) | Formulaire, appel Login, état de session, redirection | Route `/login` |
| [`login.html`](../../client/src/app/modules/auth/pages/login/login.html) | Champs, erreurs et soumission | `LoginPage` |
| [`forgot-password.ts`](../../client/src/app/modules/auth/pages/forgot-password/forgot-password.ts) | Demande de lien de réinitialisation | `/forgot-password` |
| [`password.ts`](../../client/src/app/modules/auth/pages/password/password.ts) | Définition initiale et réinitialisation du mot de passe | `/set-password`, `/reset-password` |
| [`auth.routes.ts`](../../client/src/app/modules/auth/auth.routes.ts) | Routes Auth et mode `set`/`reset` | Router racine |

### 1.2 Core Auth et session

| Fichier | Responsabilité | Utilisé par |
|---|---|---|
| [`auth-api.service.ts`](../../client/src/app/core/auth/auth-api.service.ts) | Appels HTTP Auth | pages Auth, coordinateur de session |
| [`auth-api.models.ts`](../../client/src/app/core/auth/auth-api.models.ts) | DTO des requêtes et réponses | service et mapper |
| [`auth-api.mapper.ts`](../../client/src/app/core/auth/auth-api.mapper.ts) | Adaptation DTO vers identité | `AuthApiService` |
| [`auth.models.ts`](../../client/src/app/core/auth/auth.models.ts) | Modèle d'identité commun | session, guards, UI |
| [`session-state.ts`](../../client/src/app/core/session/session-state.ts) | État réactif de session | toute l'application |
| [`auth-session-coordinator.ts`](../../client/src/app/core/auth/auth-session-coordinator.ts) | Restauration et logout générique | initializer, layouts/coordinators |
| [`auth-session.initializer.ts`](../../client/src/app/core/auth/auth-session.initializer.ts) | Restauration pendant le bootstrap | `app.config.ts` |
| [`auth-destination.ts`](../../client/src/app/core/auth/auth-destination.ts) | Destination selon l'identité | Login et guards |
| [`session-expiration-coordinator.ts`](../../client/src/app/core/auth/session-expiration-coordinator.ts) | Réaction unique à l'expiration | interceptor et Login |

### 1.3 Guards

Les six guards généraux se trouvent dans
[`core/guards`](../../client/src/app/core/guards). Deux guards spécialisés se trouvent dans le
Shop :

- [`employee-cart-context.guard.ts`](../../client/src/app/modules/shop/employee-cart-context.guard.ts) ;
- [`client-invoice.guard.ts`](../../client/src/app/modules/shop/orders/client-invoice.guard.ts).

### 1.4 Interceptors et utilitaire

| Fichier | Responsabilité |
|---|---|
| [`csrf.interceptor.ts`](../../client/src/app/core/interceptors/csrf.interceptor.ts) | Ajouter le header CSRF aux mutations internes concernées |
| [`session-expiration.interceptor.ts`](../../client/src/app/core/interceptors/session-expiration.interceptor.ts) | Détecter un `401` de session expirée |
| [`cookie.util.ts`](../../client/src/app/core/interceptors/cookie.util.ts) | Lire exactement un cookie accessible dans `document.cookie` |

### 1.5 Password utilities

| Fichier | Responsabilité |
|---|---|
| [`password-policy.ts`](../../client/src/app/core/auth/password-policy.ts) | Validateur frontend du mot de passe |
| [`password-token-fragment.service.ts`](../../client/src/app/core/auth/password-token-fragment.service.ts) | Consommer puis effacer le token placé dans le fragment URL |

### 1.6 Tests contractuels

Chaque famille possède ses specs : service API, destinations, état de session, coordinateurs,
initializer, guards, interceptors, utilitaire cookie et pages Auth. Les guards spécialisés Shop
ont également leurs propres tests.

## 2. Authentification et autorisation

**Authentification** répond à « Qui es-tu ? ». Dans FoodShop, le formulaire Login envoie les
identifiants à l'API, qui renvoie une identité lorsqu'ils sont valides.

**Autorisation** répond à « As-tu le droit de faire cela ? ». Une identité ADMIN peut entrer
dans `/admin`; une identité USER ne le peut pas.

```mermaid
flowchart LR
    C[Identifiants] --> A[Authentification : qui es-tu ?]
    A --> I[Identity]
    I --> Z[Autorisation : que peux-tu faire ?]
    Z --> R[Route ou opération autorisée]
```

Le frontend participe aux deux parcours, mais l'API Go reste l'autorité. Un contrôle Angular
ne suffit jamais à protéger une donnée serveur.

## 3. Le Login complet

```mermaid
flowchart TD
    H[login.html] --> F[Reactive Form]
    F --> C[LoginPage.submit]
    C --> S[AuthApiService.login]
    S --> P[POST /auth/login]
    P --> API[API Go]
    API --> DTO[LoginResponseDto]
    DTO --> M[authIdentityFromDto]
    M --> I[AuthIdentity]
    I --> SS[SessionState.setAuthenticated]
    SS --> D[destinationForIdentity]
    D --> R[Router.navigateByUrl]
```

### 3.1 Le template

Le formulaire réel relie le template au modèle :

```html
<form [formGroup]="loginForm" (ngSubmit)="submit()" novalidate>
  <input matInput type="email" formControlName="email" autocomplete="email" />
  <input matInput type="password" formControlName="password"
         autocomplete="current-password" />
  <button mat-flat-button type="submit" [disabled]="isSubmitting()">
    {{ isSubmitting() ? 'CONNEXION…' : 'SE CONNECTER' }}
  </button>
</form>
```

- `[formGroup]` branche le formulaire TypeScript ;
- `formControlName` relie chaque input à son contrôle ;
- `(ngSubmit)` appelle `submit()` ;
- l'état `isSubmitting` empêche les soumissions simultanées.

### 3.2 Le Reactive Form

```typescript
readonly loginForm = new FormGroup({
  email: new FormControl('', {
    nonNullable: true,
    validators: [Validators.required, Validators.email],
  }),
  password: new FormControl('', {
    nonNullable: true,
    validators: [Validators.required],
  }),
});
```

L'e-mail est obligatoire et doit avoir une forme d'adresse. Le mot de passe est obligatoire.
Ces validations améliorent l'UX; l'API doit toujours valider elle-même les données reçues.

La page ne modifie pas les valeurs avant envoi : un test vérifie notamment qu'un mot de passe
avec des espaces est transmis exactement.

### 3.3 Soumission et erreurs

`submit()` :

1. refuse une seconde soumission en cours ;
2. efface les anciens messages ;
3. marque les champs invalides comme touchés ;
4. appelle `authApi.login(loginForm.getRawValue())` ;
5. désactive l'état de chargement avec `finalize` ;
6. enregistre l'identité ;
7. navigue vers sa destination.

Un `401 invalid_credentials` donne un message précis mais neutre. Les autres erreurs client et
les erreurs techniques sont regroupées en messages contrôlés, sans exposer un détail SQL ou
interne.

## 4. `AuthApiService`

Le service est fourni à la racine et reçoit `HttpClient` par injection :

```typescript
@Injectable({ providedIn: 'root' })
export class AuthApiService {
  private readonly http = inject(HttpClient);
}
```

| Méthode | HTTP | Endpoint | Session attendue côté frontend | But | Résultat principal |
|---|---|---|---|---|---|
| `login` | POST | `/auth/login` | non, mutation publique exemptée de CSRF | Authentifier | `AuthIdentity` mappée |
| `me` | GET | `/auth/me` | utilise la session navigateur si présente | Restaurer l'identité | `AuthIdentity` mappée |
| `logout` | POST | `/auth/logout` | oui; mutation non exemptée de CSRF | Fermer la session | `void` |
| `forgotPassword` | POST | `/auth/forgot-password` | non, mutation publique exemptée | Demander un lien | message validé |
| `setPassword` | POST | `/auth/set-password` | token de lien, mutation publique exemptée | Définir le premier mot de passe | `void` |
| `resetPassword` | POST | `/auth/reset-password` | token de lien, mutation publique exemptée | Réinitialiser le mot de passe | `void` |

Les consommateurs sont respectivement `LoginPage`, `AuthSessionCoordinator`, les composants de
logout, `ForgotPasswordPage` et `PasswordPage`. La colonne session décrit ce que montre le
frontend et son interceptor; l'API reste autoritaire sur les préconditions exactes.

Toutes les URLs sont relatives. Les cookies same-origin sont administrés par le navigateur;
le service n'ajoute aucun token de session manuel.

## 5. DTO, mapper et identité

Le parcours est :

```text
JSON de l'API
→ DTO snake_case
→ mapper
→ modèle camelCase
→ application
```

Le DTO expose par exemple `customer_type`, tandis que le modèle utilise `customerType` :

```typescript
export function authIdentityFromDto(dto: AuthIdentityDto): AuthIdentity {
  return {
    userId: dto.id,
    email: dto.email,
    role: dto.role,
    customerType: dto.customer_type,
  };
}
```

Le DTO Login contient aussi `first_name` et `last_name`, mais ces propriétés ne sont pas
conservées dans l'identité commune.

### Limite réelle de validation

Le mapper d'identité adapte les noms, mais n'effectue pas de validation runtime de la forme de
l'objet. Les interfaces TypeScript aident pendant la compilation; elles ne valident pas le JSON
reçu. À l'inverse, `forgotPasswordMessageFromDto` vérifie explicitement que la réponse est un
objet possédant exactement une propriété `message` de type chaîne.

Le principe pédagogique « ne pas faire confiance aveuglément au JSON » reste donc pertinent,
mais il ne faut pas prétendre que le mapper Identity actuel apporte une validation runtime qu'il
ne contient pas.

## 6. Structure de `AuthIdentity`

```typescript
export interface AuthIdentity {
  readonly userId: string;
  readonly email: string;
  readonly role: 'USER' | 'EMPLOYEE' | 'ADMIN';
  readonly customerType: 'INDIVIDUAL' | 'COMPANY';
}
```

L'identité ne contient ni nom de Company active, ni `companyId`, ni droits détaillés. Elle
exprime qui est connecté et sa classification générale.

| Profil conceptuel | `role` | `customerType` |
|---|---|---|
| Administrateur | `ADMIN` | valeur fournie par l'API, non utilisée pour la destination Admin |
| Client particulier | `USER` | `INDIVIDUAL` |
| Compte principal société | `USER` | `COMPANY` |
| Employé opérationnel attendu | `EMPLOYEE` | `INDIVIDUAL` |

Le type autorise syntaxiquement d'autres combinaisons, comme `EMPLOYEE + COMPANY`. Les guards
traitent explicitement ou prudemment ces identités inattendues selon leur contexte.

## 7. `SessionState`

`SessionState` conserve un seul snapshot cohérent dans un signal privé :

```typescript
type SessionSnapshot =
  | { status: 'unknown'; identity: null }
  | { status: 'anonymous'; identity: null }
  | { status: 'authenticated'; identity: AuthIdentity };
```

Cette union empêche conceptuellement un état comme `anonymous` accompagné d'une identité.

Le service expose trois valeurs calculées :

- `status` ;
- `identity` ;
- `isAuthenticated`.

`setAuthenticated` copie puis gèle l'identité avec `Object.freeze`. `setAnonymous` efface
l'identité. `reset` revient à `unknown`, ce qui signifie qu'une nouvelle vérification est
nécessaire.

### Tableau des états

| État | Signification | Quand apparaît-il ? | Réaction générale des guards |
|---|---|---|---|
| `unknown` | Session pas encore déterminée | démarrage ou `reset()` | redirection prudente vers `/` |
| `authenticated` | Identité présente | `/auth/me` ou Login réussi | décision selon rôle/type |
| `anonymous` | Absence de session confirmée | `/auth/me` 401, logout réussi, expiration | redirection Login pour routes privées |

## 8. Pourquoi `unknown` est indispensable

Un booléen `isLoggedIn = false` ne permettrait pas de distinguer :

1. « le serveur a confirmé qu'il n'existe aucune session » ;
2. « Angular vient de démarrer et n'a pas encore vérifié le cookie ».

```text
unknown ≠ anonymous
```

Traiter immédiatement `unknown` comme anonyme pourrait afficher brièvement Login ou déclencher
une mauvaise redirection alors qu'une session valide existe déjà dans le navigateur.

## 9. Restauration de session

Au bootstrap, `provideAppInitializer` injecte `AuthSessionCoordinator` et appelle
`initializeAuthSession`.

```mermaid
stateDiagram-v2
    [*] --> unknown
    unknown --> authenticated: GET /auth/me = 200
    unknown --> anonymous: GET /auth/me = 401
    unknown --> unknown: erreur technique
    anonymous --> authenticated: login réussi
    authenticated --> anonymous: logout réussi
    authenticated --> anonymous: 401 de session expirée
    authenticated --> unknown: reset explicite
```

### Réponse 200

`AuthApiService.me()` mappe l'identité, puis `setAuthenticated(identity)` l'enregistre.

### Réponse 401

Le coordinateur reconnaît `HttpErrorResponse` avec le statut 401, passe la session à
`anonymous` et termine normalement l'Observable.

### Erreur technique

Le coordinateur retransmet l'erreur. L'initializer la transforme en `EMPTY` pour laisser le
bootstrap se terminer. La session reste `unknown`; une panne backend n'est donc pas présentée
comme la preuve que l'utilisateur est déconnecté.

## 10. Cookies et session

Le frontend permet d'affirmer les points suivants :

- il ne stocke aucun token de session dans `localStorage` ou `sessionStorage` ;
- `AuthApiService` utilise des URLs same-origin relatives ;
- aucune option `withCredentials` n'est nécessaire pour des requêtes same-origin ;
- le navigateur peut joindre automatiquement les cookies applicables ;
- le code Angular ne lit pas le cookie de session.

Le nom du cookie de session, ainsi que ses attributs `HttpOnly`, `Secure` et `SameSite`, ne sont
pas déclarés dans les fichiers frontend audités. Leur configuration autoritaire appartient au
backend. DOC-D explique le modèle HttpOnly attendu par le contrat, mais ne déduit pas ses
attributs précis depuis Angular.

Les seuls noms de cookies visibles dans ce frontend sont ceux du token CSRF :

```text
__Host-foodshop_csrf
foodshop_csrf
```

## 11. Comprendre `HttpOnly`

Un cookie marqué `HttpOnly` n'apparaît pas dans `document.cookie`. JavaScript ne peut donc pas
le copier ou le stocker manuellement.

```mermaid
flowchart TD
    JS[JavaScript Angular] -. ne peut pas lire .-> C[Cookie de session HttpOnly]
    B[Navigateur] -->|joint automatiquement si les règles le permettent| H[Requête HTTP]
    H --> API[API Go]
```

Cette limitation réduit l'exposition du secret de session au code JavaScript. Elle ne supprime
pas tous les risques web, notamment CSRF, puisque le navigateur peut joindre automatiquement le
cookie à une requête.

## 12. CSRF : le problème

Une page malveillante peut tenter de provoquer une requête vers FoodShop. Si le navigateur
joint automatiquement le cookie de session, l'API doit distinguer une mutation réellement
émise par l'application d'une mutation forgée.

FoodShop utilise côté frontend un token CSRF lisible, séparé du secret de session : Angular lit
ce token puis le copie dans le header `X-CSRF-Token`. L'API peut vérifier que cookie et header
respectent son contrat.

Le cookie CSRF doit être lisible par JavaScript pour ce mécanisme. Le cookie de session, lui,
n'a pas besoin de l'être.

## 13. `csrfInterceptor`

L'ordre enregistré dans `app.config.ts` est :

```typescript
withInterceptors([csrfInterceptor, sessionExpirationInterceptor])
```

Sur le trajet sortant, la requête passe donc d'abord par l'interceptor CSRF, puis par celui
d'expiration.

```mermaid
flowchart TD
    R[Requête Angular] --> S{GET, HEAD ou OPTIONS ?}
    S -->|oui| NEXT[next requête]
    S -->|non| O{same-origin ?}
    O -->|non| NEXT
    O -->|oui| E{mutation Auth publique exclue ?}
    E -->|oui| NEXT
    E -->|non| T{exactement un token CSRF non vide ?}
    T -->|non| NEXT
    T -->|oui| CLONE[Cloner et poser X-CSRF-Token]
    CLONE --> NEXT
```

### Méthodes sûres

Le code considère exactement `GET`, `HEAD` et `OPTIONS` comme sûres. Elles traversent
l'interceptor sans ajout de header.

### Mutations publiques exclues

Les chemins suivants sont exemptés :

- `/auth/login` ;
- `/auth/forgot-password` ;
- `/auth/set-password` ;
- `/auth/reset-password`.

`/auth/logout` n'est pas exempté : il reçoit le header CSRF lorsqu'un token valide est lisible.

### Same-origin

Le token n'est jamais ajouté à une origine différente. L'interceptor construit une URL par
rapport à `document.location.origin`, puis compare les origines.

### Un seul token

L'interceptor cherche les deux noms supportés. Il ne pose le header que si exactement un token
non vide est trouvé. S'il n'en trouve pas exactement un, il ne fabrique rien et laisse l'API
appliquer sa propre règle.

## 14. `readCookieValue`

L'utilitaire reçoit la chaîne de cookies accessible :

```typescript
readCookieValue(document.cookie, name)
```

Il :

1. sépare les entrées sur `;` ;
2. repère le premier `=` ;
3. nettoie le nom ;
4. compare le nom exactement ;
5. retourne la valeur sans décodage arbitraire ;
6. retourne `null` si le même nom apparaît deux fois.

Il ne peut lire que `document.cookie`. Un cookie HttpOnly n'y figure pas et reste donc invisible
à cet utilitaire.

## 15. Interceptor d'expiration

`sessionExpirationInterceptor` laisse partir la requête avec `next(request)`, puis observe son
erreur avec `catchError`.

Il déclenche l'expiration uniquement si :

- l'erreur est un `HttpErrorResponse` ;
- le statut est 401 ;
- l'URL est same-origin ;
- il ne s'agit pas d'un POST `/auth/login` ou `/auth/logout` ;
- la session est actuellement `authenticated`.

Il retransmet ensuite l'objet erreur original au consommateur.

Les cas `403`, `500`, les URLs cross-origin, une session déjà anonymous et le `/auth/me`
initial pendant `unknown` ne déclenchent pas ce mécanisme.

## 16. Déduplication des 401

Supposons qu'une page lance cinq requêtes et que la session soit expirée. Les cinq réponses
peuvent être 401.

Sans déduplication :

```text
5 réponses 401
→ 5 traitements
→ 5 messages
→ 5 navigations
```

`SessionExpirationCoordinator.expire()` vérifie d'abord que la session est encore
`authenticated`, puis exécute **synchroniquement** :

```typescript
this.session.setAnonymous();
```

La première réponse change donc l'état avant le traitement des suivantes. Les appels suivants
voient `anonymous` et ne déclenchent plus `expire()`.

Le coordinateur conserve ensuite un message unique et navigue vers `/login` avec
`replaceUrl: true`. `LoginPage` consomme ce message une seule fois avec `consumeMessage()`.

## 17. Fonctionnement général d'un guard

```mermaid
flowchart TD
    N[Navigation demandée] --> G[Guard]
    G --> S[Lire SessionState]
    S --> Q{identité autorisée ?}
    Q -->|oui| T[true : activer la route]
    Q -->|non| U[UrlTree : rediriger]
```

Les guards FoodShop sont des `CanActivateFn`. Ils utilisent `inject(SessionState)` et
`inject(Router)`. `router.parseUrl(...)` construit une redirection sans déclencher manuellement
une navigation au milieu du guard.

## 18. `adminGuard`

Route : toute la branche `/admin/**`.

| Situation | Résultat |
|---|---|
| `anonymous` | `/login` |
| `unknown` ou état incohérent | `/` |
| ADMIN authentifié | `true` |
| USER | destination normale, `/shop` |
| EMPLOYEE | destination normale, `/shop/orders` |

```text
USER → /admin → adminGuard → /shop
ADMIN → /admin → adminGuard → autorisé
```

Le `customerType` d'un ADMIN n'est pas utilisé pour cette autorisation.

## 19. `shopGuard`

Route : branche `/shop/**`, hors branche `/shop/orders` spécialisée déclarée avant elle.

Profils explicitement autorisés :

- USER + INDIVIDUAL ;
- USER + COMPANY ;
- EMPLOYEE + INDIVIDUAL.

`anonymous` va vers `/login`; `unknown` vers `/`. Un ADMIN retrouve `/admin`. Un EMPLOYEE avec
une classification inattendue COMPANY est redirigé par `destinationForIdentity` vers
`/shop/orders`.

## 20. `customerOrdersGuard`

Route : `/shop/orders/**`.

Ce guard diffère de `shopGuard` :

- tout EMPLOYEE authentifié est autorisé, quel que soit son `customerType` ;
- USER + INDIVIDUAL et USER + COMPANY sont autorisés ;
- ADMIN est redirigé vers `/admin` ;
- anonymous va vers `/login` ;
- unknown va vers `/`.

Cette branche permet donc l'accès opérationnel d'un Employee à la lecture des commandes, même
si l'accès général au catalogue applique une classification plus stricte.

## 21. `individualProfileGuard`

Route : `/shop/profile`.

Seul USER + INDIVIDUAL est explicitement autorisé. USER + COMPANY retourne vers `/shop`,
EMPLOYEE vers `/shop/orders`, ADMIN vers `/admin`, anonymous vers `/login` et unknown vers `/`.

Le profil Individual possède ainsi une règle plus fine que l'accès global au Shop.

## 22. `guestGuard`

Route : `/login`.

| Session | Résultat |
|---|---|
| anonymous | autorise Login |
| authenticated | redirige vers la destination de l'identité |
| unknown | redirige vers `/` |

Une personne déjà connectée n'a pas besoin de revenir à Login.

## 23. `employeeCartContextGuard`

Route : `/shop/cart`, après le `shopGuard` parent.

Le contrôle spécialisé s'applique uniquement à EMPLOYEE + INDIVIDUAL authentifié :

```mermaid
flowchart TD
    E[EMPLOYEE + INDIVIDUAL] --> C{selectedCompanyId existe ?}
    C -->|oui| CART[Autoriser CartPage]
    C -->|non| SHOP[Rediriger vers /shop]
```

Pour toute autre session ou identité, ce guard retourne `true` et laisse conceptuellement le
guard parent porter le contrôle général. Un Employee pouvant agir pour plusieurs sociétés doit
avoir un contexte actif afin que le panier appartienne à la bonne Company.

## 24. `clientInvoiceGuard`

Route : `/shop/orders/:id/invoice`, après `customerOrdersGuard`.

Si la session est authenticated et que le rôle est EMPLOYEE, le guard redirige vers
`/shop/orders`. Dans tous les autres cas, il retourne `true` et laisse le guard parent garantir
l'accès général.

Le code frontend établit uniquement cette règle : l'Employee ne consulte pas la surface de
facture client. Il ne faut pas extrapoler d'autres droits depuis ce guard.

## 25. `authGuard`

`authGuard` existe et possède des tests, mais aucune route actuelle ne l'utilise.

S'il était appelé :

- authenticated avec identité non nulle → `true` ;
- anonymous → `/login` ;
- unknown ou identité absente → `/`.

DOC-D constate cet état sans proposer sa suppression ni son rattachement.

## 26. Tableau complet des guards

| Guard | Routes | Profils autorisés | Données lues | Refus/redirection | Tests |
|---|---|---|---|---|---|
| adminGuard | `/admin/**` | ADMIN | status, identity, role | Login, accueil ou destination identité | `admin.guard.spec.ts` |
| shopGuard | `/shop/**` général | USER I/C, EMPLOYEE I | status, role, customerType | Login, accueil ou destination identité | `shop.guard.spec.ts` |
| customerOrdersGuard | `/shop/orders/**` | USER I/C, EMPLOYEE | status, role, customerType | Login, accueil ou destination identité | `customer-orders.guard.spec.ts` |
| individualProfileGuard | `/shop/profile` | USER Individual | status, role, customerType | Login, accueil ou destination identité | `individual-profile.guard.spec.ts` |
| guestGuard | `/login` | anonymous | status, identity | accueil ou destination identité | `guest.guard.spec.ts` |
| employeeCartContextGuard | `/shop/cart` | autres profils délégués; Employee I avec Company | identity, selectedCompanyId | `/shop` pour Employee sans Company | `employee-cart-context.guard.spec.ts` |
| clientInvoiceGuard | facture client | non-Employee, sous contrôle parent | status, role | `/shop/orders` pour Employee | `client-invoice.guard.spec.ts` |
| authGuard | aucune actuellement | toute identité authenticated | status, identity | `/login` ou `/` | `auth.guard.spec.ts` |

I/C signifie ici Individual ou Company selon le contexte de la ligne.

## 27. Destination après Login

`destinationForIdentity()` centralise la décision :

| Identité | Destination |
|---|---|
| ADMIN | `/admin` |
| USER + INDIVIDUAL | `/shop` |
| USER + COMPANY | `/shop` |
| EMPLOYEE | `/shop/orders` |
| autre combinaison non reconnue | `/` |

Les guards et `LoginPage` réutilisent cette fonction. Sans centralisation, chaque consommateur
pourrait introduire des redirections différentes pour une même identité.

## 28. Logout

### Logout générique/Admin

```text
clic
→ AuthSessionCoordinator.logout
→ POST /auth/logout
→ succès
→ SessionState anonymous
→ navigation /login par le composant
```

`AdminLayout` affiche une erreur et réactive son bouton si l'appel échoue. Le `tap` du
coordinateur ne passe alors pas la session à anonymous.

### Logout Shop

`ShopUserMenu` utilise `ShopSessionCoordinator.logout()` :

```text
POST /auth/logout
→ SessionState anonymous
→ ShopContextService.reset()
→ détachement du panier
→ navigation /login
```

Le contexte et le panier sont nettoyés seulement après le succès du logout API. En cas d'erreur,
le menu affiche un message et conserve l'état courant.

Lors d'une expiration, `SessionState` passe à anonymous. Les effects réactifs existants du Shop
réinitialisent le contexte Employee et détachent le panier.

## 29. Identity et contexte Company

Deux notions doivent rester séparées :

```text
Identity
= qui est connecté

Company Context
= pour quelle Company l'Employee agit maintenant
```

`AuthIdentity` ne contient pas la Company sélectionnée. `ShopContextService` charge les sociétés
accessibles à l'Employee et expose `selectedCompanyId`. Cette distinction évite de transformer
un choix opérationnel temporaire en identité d'authentification.

DOC-G expliquera complètement le contexte Company, sa sélection et le binding du panier.

## 30. Parcours de mot de passe

### Mot de passe oublié

```text
/forgot-password
→ ForgotPasswordPage
→ POST /auth/forgot-password { email }
→ message public opaque
```

La page affiche le même message opaque en cas de succès et de rate limit 429 : « Si un compte
correspond à cette adresse, un lien a été envoyé. »

### Définition initiale

```text
/set-password#token=...
→ PasswordPage mode set
→ consommation et suppression du fragment
→ POST /auth/set-password
```

### Réinitialisation

```text
/reset-password#token=...
→ PasswordPage mode reset
→ consommation et suppression du fragment
→ POST /auth/reset-password
```

Le token est placé dans le fragment après `#`, puis `PasswordTokenFragmentService` appelle
`history.replaceState` pour le retirer rapidement de l'URL visible. Il exige exactement un
paramètre `token` non vide.

## 31. Politique de mot de passe frontend

`passwordPolicyValidator()` impose :

- au moins 8 caractères Unicode, comptés avec `Array.from(password).length` ;
- au maximum 1024 octets UTF-8, comptés avec `TextEncoder`.

`PasswordPage` ajoute une validation de confirmation identique au mot de passe. Ces règles
guident l'utilisateur; le backend doit appliquer sa propre validation autoritaire.

## 32. Same-origin

Une origine est composée de :

```text
protocole + hôte + port
```

Exemples conceptuels :

```text
http://localhost:4200
https://foodshop.example
```

Deux ports différents constituent deux origines différentes. En développement, Angular appelle
des URLs relatives et le serveur de développement utilise son proxy vers l'API. Du point de vue
du code frontend, les requêtes restent same-origin. En production, le frontend suppose un
reverse proxy adapté, sans en définir ici la configuration exacte.

Les interceptors comparent l'origine calculée à `document.location.origin`, ce qui évite
d'envoyer le token CSRF ou de traiter une erreur cross-origin comme une expiration FoodShop.

## 33. Diagramme global d'authentification

```mermaid
flowchart TD
    START[Angular démarre] --> U[SessionState unknown]
    U --> ME[GET /auth/me]
    ME -->|200 + Identity| A[authenticated]
    ME -->|401| N[anonymous]
    ME -->|erreur technique| U2[unknown conservé]
    A --> G[Guards]
    G --> ROUTE[Routes autorisées]
    N --> LOGIN[Login]
    LOGIN --> POST[POST /auth/login]
    POST -->|succès| A
    A -->|logout réussi| N
    A -->|401 éligible| EXP[Expiration dédupliquée]
    EXP --> N
    EXP --> LOGIN
```

## 34. Diagramme d'une requête protégée

```mermaid
flowchart TD
    C[Component] --> S[Service]
    S --> HC[HttpClient]
    HC --> CSRF[csrfInterceptor]
    CSRF --> EXP[sessionExpirationInterceptor]
    EXP --> B[Navigateur et cookies applicables]
    B --> API[API Go]
    API --> RESP[Réponse]
    RESP --> EXP
    EXP --> CSRF
    CSRF --> S
```

Sur le trajet aller, CSRF précède l'interceptor d'expiration selon l'ordre enregistré. Sur le
trajet retour, les traitements se dépilent en sens inverse.

## 35. Comment lire un guard

1. Repérez la fonction `CanActivateFn`.
2. Identifiez les services injectés.
3. Lisez d'abord le traitement de `anonymous` et `unknown`.
4. Cherchez les conditions sur `role` et `customerType`.
5. Repérez les retours `true`.
6. Repérez les `UrlTree` construites avec `parseUrl`.
7. Retrouvez les routes où le guard est attaché.
8. Vérifiez les branches dans le fichier `.spec.ts`.

### Exemple guidé : `adminGuard`

Il lit `SessionState`, envoie anonymous vers Login, refuse prudemment un état non authentifié,
puis compare `identity.role` à `ADMIN`. En cas de rôle différent, il réutilise la destination
centralisée plutôt que d'inventer sa propre redirection.

## 36. Comment lire un interceptor

1. Identifiez la requête entrante et `next`.
2. Lisez les conditions de sortie rapide.
3. Cherchez un éventuel `request.clone()`.
4. Vérifiez ce qui est transmis à `next(...)`.
5. Cherchez `catchError`, `tap` ou un autre traitement de réponse.
6. Identifiez les effets de bord.
7. Vérifiez que l'erreur originale est conservée ou transformée explicitement.

### Exemple CSRF

Le code sort tôt pour une méthode sûre, une autre origine ou une mutation Auth publique. Il lit
ensuite les cookies, clone la requête avec le header si un token unique existe, puis appelle
`next`.

### Exemple expiration

Le code appelle immédiatement `next(request)`, observe uniquement les erreurs, déclenche un
effet de session si toutes les conditions sont réunies, puis retransmet la même erreur.

## 37. Comment les tests vérifient Auth

### `AuthApiService`

`HttpTestingController` intercepte les appels sans serveur réel :

```typescript
const pending = http.expectOne('/auth/login');
expect(pending.request.method).toBe('POST');
pending.flush({ user: /* DTO */ });
```

`expectOne` vérifie l'URL; `flush` simule la réponse. `http.verify()` confirme qu'aucune requête
n'est restée oubliée.

### `SessionState`

Les tests vérifient l'état initial, les transitions, l'identité immuable et le retour à
`unknown` après reset.

### Guards

Les specs exécutent le guard dans un contexte d'injection et examinent soit le booléen `true`,
soit l'URL sérialisée d'une `UrlTree`.

### Interceptors

Les tests installent `provideHttpClient(withInterceptors(...))` avec
`provideHttpClientTesting()`. Ils inspectent les headers, simulent des statuts et vérifient les
effets sur le coordinateur.

Le test d'expiration lance cinq requêtes concurrentes, renvoie cinq 401 et vérifie une seule
navigation.

### Login

Des spies Jasmine remplacent `AuthApiService`, `SessionState`, `Router` et le coordinateur
d'expiration. Les tests vérifient formulaire, messages publics, blocage des doubles soumissions,
destinations et accessibilité.

Un **mock** ou un **spy** remplace une dépendance réelle afin d'observer ses appels. Un `expect`
décrit le résultat attendu.

## 38. Erreurs fréquentes

1. Confondre authentification et autorisation.
2. Chercher le token de session dans `localStorage` alors que FoodShop n'en stocke aucun.
3. Essayer de lire ou recopier manuellement un cookie HttpOnly.
4. Confondre cookie de session et cookie CSRF.
5. Penser que `unknown` signifie anonymous.
6. Traiter tout 401 comme un mauvais mot de passe.
7. Croire qu'un guard assure toute la sécurité.
8. Construire un service avec `new AuthApiService()` au lieu de l'injecter.
9. Confondre Identity et Company Context.
10. Croire qu'un interceptor est un endpoint backend.
11. Envoyer le token CSRF à une autre origine.
12. Oublier que logout n'est pas une mutation Auth publique exemptée de CSRF.
13. Réagir cinq fois à cinq 401 concurrents.
14. Présumer les attributs du cookie de session depuis le code Angular.
15. Croire que les types TypeScript valident automatiquement le JSON runtime.

## 39. Exercices

1. Suivez un Login réussi depuis le template jusqu'à la navigation.
2. Quel est l'état initial de `SessionState` ?
3. Que produit `/auth/me` lorsqu'il répond 401 ?
4. Pourquoi `unknown` ne peut-il pas être remplacé par `anonymous` ?
5. Quel guard protège `/admin` et où redirige-t-il un USER ?
6. Un EMPLOYEE + INDIVIDUAL sans Company sélectionnée demande `/shop/cart`. Que se passe-t-il ?
7. Un EMPLOYEE demande `/shop/orders/42/invoice`. Que se passe-t-il ?
8. Le header CSRF est-il ajouté à `GET /orders` ?
9. Le header CSRF est-il ajouté à `POST /auth/logout` si un token unique existe ?
10. Cinq requêtes répondent 401 pendant une session authenticated. Combien de navigations ?
11. Que devient la session après un logout API réussi ?
12. Donnez la destination de ADMIN, USER Company et EMPLOYEE après Login.
13. Quelle différence existe entre Identity et Company Context ?
14. Pourquoi le mapper Auth actuel n'est-il pas une validation runtime complète ?
15. Quelle est l'autorité finale pour refuser une requête `/admin/...` ?

## 40. Corrigé des exercices

1. Template → Reactive Form → `submit()` → `AuthApiService.login()` → POST → mapper →
   `SessionState.setAuthenticated()` → destination → Router.
2. `unknown` avec identité nulle.
3. Le coordinateur place la session à `anonymous` et termine normalement la restauration.
4. `unknown` signifie que la vérification n'est pas terminée; anonymous est une conclusion.
5. `adminGuard`; un USER est redirigé vers `/shop`.
6. Le guard spécialisé redirige vers `/shop`.
7. `clientInvoiceGuard` redirige vers `/shop/orders`.
8. Non, GET appartient aux méthodes sûres exactes.
9. Oui, logout n'est pas exempté par `csrfInterceptor`.
10. Une seule, car le premier traitement passe synchroniquement la session à anonymous.
11. Elle devient anonymous. Dans le Shop, contexte et panier sont aussi nettoyés.
12. ADMIN → `/admin`; USER Company → `/shop`; EMPLOYEE → `/shop/orders`.
13. Identity dit qui est connecté; Company Context dit pour quelle société l'Employee agit.
14. Il copie et renomme des propriétés sans vérifier leurs types pendant l'exécution.
15. L'API Go.

## 41. Quiz

### Questions

1. **QCM** — Authentifier signifie : A. choisir une route B. déterminer qui est l'utilisateur
   C. appliquer un style.
2. **Vrai/Faux** — FoodShop stocke son token de session dans `localStorage`.
3. **Réponse courte** — Citez les trois états de session.
4. **QCM** — Qui appelle `/auth/me` au démarrage ? A. le guard Admin directement
   B. le coordinateur de session C. le layout public.
5. **Vrai/Faux** — Une erreur technique de `/auth/me` devient automatiquement anonymous.
6. **Réponse courte** — Quel header porte le token CSRF ?
7. **QCM** — Quelle méthode est considérée sûre par le code ? A. PATCH B. DELETE C. HEAD.
8. **Vrai/Faux** — Le token CSRF local est envoyé cross-origin.
9. **Réponse courte** — Quel guard protège `/shop/profile` ?
10. **QCM** — Où va un EMPLOYEE après Login ? A. `/admin` B. `/shop/orders` C. `/`.
11. **Vrai/Faux** — Tout EMPLOYEE est autorisé par `shopGuard`.
12. **Réponse courte** — Pourquoi l'expiration est-elle dédupliquée ?
13. **QCM** — Quel cookie peut être lu avec `document.cookie` ? A. un HttpOnly
    B. un cookie non-HttpOnly applicable C. tous les cookies du navigateur.
14. **Vrai/Faux** — `authGuard` est actuellement attaché à une route.
15. **Réponse courte** — Un guard Angular suffit-il à protéger l'API ?

### Corrigé expliqué

1. **B.** L'authentification établit l'identité.
2. **Faux.** Aucun token de session n'y est stocké.
3. `unknown`, `authenticated`, `anonymous`.
4. **B.** L'initializer délègue à `AuthSessionCoordinator`.
5. **Faux.** L'initializer permet au bootstrap de terminer et l'état reste unknown.
6. `X-CSRF-Token`.
7. **C.** Le code traite GET, HEAD et OPTIONS comme sûres.
8. **Faux.** L'origine doit correspondre à `document.location.origin`.
9. `individualProfileGuard`, après le guard parent Shop.
10. **B.** `destinationForIdentity` retourne `/shop/orders`.
11. **Faux.** `shopGuard` exige EMPLOYEE + INDIVIDUAL.
12. Pour qu'un groupe de réponses 401 simultanées ne déclenche qu'un message et une navigation.
13. **B.** `document.cookie` ne donne pas accès aux cookies HttpOnly.
14. **Faux.** Il existe et est testé, mais reste inutilisé dans les routes.
15. Non. L'API doit refaire l'authentification et l'autorisation.

## 42. Travaux pratiques de lecture

### TP 1 — Du HTML à `SessionState`

Méthode : ouvrez `login.html`, suivez `formGroup` et `ngSubmit`, puis ouvrez `login.ts`, le
service API, les DTO, le mapper et enfin `SessionState`.

Corrigé :

```text
login.html
→ loginForm / submit()
→ AuthApiService.login()
→ POST /auth/login
→ LoginResponseDto.user
→ authIdentityFromDto()
→ AuthIdentity
→ SessionState.setAuthenticated()
→ destinationForIdentity()
→ Router.navigateByUrl()
```

### TP 2 — Ouvrir `/admin`

Méthode : partez de `app.routes.ts`, trouvez le guard, puis exécutez mentalement chacune de ses
branches.

Corrigé :

```text
/admin
→ adminGuard
→ anonymous : /login
→ unknown : /
→ authenticated ADMIN : true
→ authenticated autre : destinationForIdentity
```

### TP 3 — Mutation protégée

Prenez `POST /orders/checkout` avec un token CSRF unique.

```text
CartPage
→ CheckoutApiService
→ HttpClient
→ csrfInterceptor
   méthode non sûre + same-origin + non exemptée
   → lit cookie CSRF
   → clone avec X-CSRF-Token
→ sessionExpirationInterceptor
→ navigateur joint les cookies applicables
→ API Go
```

Si la réponse est 401 pendant une session authenticated, le second interceptor déclenche
l'expiration, retransmet l'erreur, puis la réactivité Shop nettoie contexte et panier.

## 43. Frontend et backend : frontière de sécurité

| Angular | API Go |
|---|---|
| améliore l'UX | authentifie réellement la requête |
| contrôle la navigation | autorise réellement l'opération |
| masque ou désactive une action | valide toutes les données |
| ajoute le header CSRF | vérifie le contrat CSRF |
| conserve l'état d'affichage | conserve la session autoritaire |

Modifier localement `adminGuard` dans DevTools ou dans une copie du frontend ne donne aucun
droit Admin. Une requête vers `/admin/...` doit toujours être refusée par l'API lorsque
l'identité serveur n'est pas Admin.

## 44. Points à retenir

1. Authentification et autorisation sont deux questions différentes.
2. `LoginPage` utilise un Reactive Form et bloque les doubles soumissions.
3. `AuthApiService` centralise six opérations Auth.
4. Le mapper Identity adapte snake_case vers camelCase sans validation runtime complète.
5. `AuthIdentity` contient quatre propriétés et aucune Company active.
6. `SessionState` possède `unknown`, `authenticated` et `anonymous`.
7. `unknown` signifie que la session n'est pas encore déterminée.
8. `/auth/me` restaure l'identité au bootstrap.
9. Un 401 de `/auth/me` signifie anonymous; une panne technique conserve unknown.
10. Aucun token de session n'est stocké par Angular dans le stockage web.
11. Le frontend ne révèle pas les attributs précis du cookie de session.
12. Un cookie HttpOnly n'est pas lisible par JavaScript.
13. Le token CSRF lisible est séparé du secret de session.
14. `csrfInterceptor` protège les mutations same-origin concernées.
15. `sessionExpirationInterceptor` traite certains 401 d'une session authenticated.
16. La transition synchrone vers anonymous déduplique les 401 concurrents.
17. Les huit guards lisent `SessionState` et certains lisent le contexte Shop.
18. `authGuard` existe et est testé mais n'est attaché à aucune route.
19. Identity et Company Context ont des responsabilités différentes.
20. Les guards Angular servent l'UX; l'API Go reste l'autorité de sécurité.

## 45. Pour continuer

DOC-E expliquera les signals, `computed`, `effect`, RxJS et la gestion d'état réactive utilisée
par `SessionState`, le Shop, le catalogue et le panier.
