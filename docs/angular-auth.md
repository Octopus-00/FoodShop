# Comprendre Angular et le cycle d’authentification FoodShop

Ce guide explique le frontend réellement présent dans FoodShop. Il s’adresse à une personne qui connaît les bases de la programmation mais découvre Angular, TypeScript ou l’authentification par session.

## 1. Vue d’ensemble

FoodShop est composé de trois couches :

```text
Navigateur
    ↓
application Angular
    ↓ requêtes HTTP
API Go
    ↓ requêtes SQL
PostgreSQL
```

Le navigateur ne se connecte jamais directement à PostgreSQL. Angular affiche l’interface et appelle l’API. Go contrôle l’authentification, les autorisations et les données. PostgreSQL conserve notamment les utilisateurs et les sessions.

Angular est ici une **SPA**, ou *Single Page Application*. Le navigateur charge un document `index.html`, puis JavaScript change le contenu visible selon l’URL sans recharger un nouveau document HTML complet à chaque navigation.

### Vocabulaire Angular avant de commencer

Un **component** est une unité d’interface Angular composée d’une classe TypeScript, d’un **template** HTML contrôlé par cette classe et, éventuellement, de styles. Dans FoodShop, `App` est un component racine ; `LoginPage` est le component de la page de connexion.

Le **bootstrap** est le processus qui démarre l’application dans le navigateur. `bootstrapApplication(App, appConfig)` crée le component racine et applique sa configuration.

Un **service** est une classe injectable qui porte une responsabilité non visuelle. `AuthApiService` gère HTTP, `SessionState` gère l’état et `AuthSessionCoordinator` orchestre les deux.

Un **provider** est une règle indiquant à Angular comment fournir une dépendance. La **dependency injection**, ou injection de dépendances, est le mécanisme qui remet ensuite ces objets aux classes et fonctions qui les demandent. `inject(HttpClient)` demande par exemple l’instance de `HttpClient` connue d’Angular.

```text
provideHttpClient(...)
        ↓ provider : Angular sait fournir HttpClient
AuthApiService appelle inject(HttpClient)
        ↓ injection : Angular remet l’instance au service
AuthApiService peut effectuer ses requêtes
```

De même :

```text
@Injectable({ providedIn: 'root' })
        ↓ Angular sait construire une instance globale du service
LoginPage ou AuthSessionCoordinator appelle inject(...)
        ↓ Angular fournit cette instance
```

On déclare donc comment construire ou fournir une dépendance, puis Angular l’injecte là où elle est demandée.

```text
index.html
    ↓ charge main.ts
bootstrapApplication(App, appConfig)
    ↓
App
    ↓
RouterOutlet
    ↓
composant correspondant à la route active
```

## 2. Démarrage de l’application

`index.html` fournit le document minimal, la langue française, la balise `<base href="/">` utilisée par le Router et le point de montage `<app-root>`. `main.ts` appelle :

```ts
bootstrapApplication(App, appConfig)
```

`App` est le composant racine. Son template contient seulement :

```html
<router-outlet />
```

Ce choix garde la racine neutre : le Router décide d’afficher l’accueil, le login, le shell Shop ou le shell Admin. `appConfig` enregistre le Router, `HttpClient`, l’interceptor CSRF et l’initializer de session.

### Angular standalone

Les composants FoodShop sont **standalone**. Ils déclarent directement leurs dépendances :

```ts
@Component({
  selector: 'app-home',
  imports: [MatButtonModule, RouterLink],
  templateUrl: './home.html',
  styleUrl: './home.scss',
})
export class HomePage {}
```

- `@Component(...)` fournit les métadonnées comprises par Angular.
- `selector` est le nom de balise du composant.
- `imports` liste les fonctions Angular/Material utilisables dans son template.
- `templateUrl` et `styleUrl` relient HTML et SCSS.
- `export class` rend la classe importable ailleurs.

Aucun `NgModule` applicatif n’est nécessaire.

## 3. Lire la syntaxe TypeScript

```ts
export type UserRole = 'USER' | 'EMPLOYEE' | 'ADMIN';
```

- `export` rend la déclaration accessible aux autres fichiers.
- `type` crée un nom de type.
- `|` forme une union : seules ces trois chaînes sont acceptées par TypeScript.

```ts
export interface AuthIdentity {
  readonly userId: ApiId;
  readonly email: string;
  readonly role: UserRole;
  readonly customerType: CustomerType;
}
```

- `interface` décrit la forme d’un objet.
- `readonly` empêche une réaffectation par du code TypeScript consommateur.
- `string` est le type texte.
- `null` représente explicitement l’absence de valeur dans les snapshots anonymes.
- `class` définit un objet pouvant contenir état et méthodes.
- `private` limite un membre à sa classe.
- `inject(Service)` demande une instance au système d’injection Angular.
- `() => valeur` est une fonction fléchée.
- `Observable<void>` est un générique : un flux qui termine sans produire de donnée métier.

### Comment lire une signature TypeScript FoodShop

Voici une **fonction indépendante** réelle :

```ts
export function destinationForIdentity(identity: AuthIdentity): string
```

- `export` autorise un autre fichier à importer la fonction ;
- `function` déclare une fonction indépendante d’une instance de classe ;
- `destinationForIdentity` est son nom ;
- `identity` est le paramètre reçu ;
- le premier `:` annonce le type du paramètre, `AuthIdentity` ;
- le second `:` annonce la sortie, une `string`.

Voici une **méthode**, c’est-à-dire une fonction appartenant à une classe :

```ts
login(request: LoginRequestDto): Observable<AuthIdentity>
```

- `login` est le nom de la méthode de `AuthApiService` ;
- `request` est son paramètre ;
- `: LoginRequestDto` décrit la forme attendue de ce paramètre ;
- `Observable<AuthIdentity>` est son type de retour.

La notation `Type<AutreType>` est un **générique**, ou type paramétré. `Observable<AuthIdentity>` peut émettre une identité ; `Observable<void>` représente ici une opération dont on attend surtout la réussite et la fin, sans valeur métier utile.

Dans une classe, `private readonly authApi = inject(AuthApiService)` se lit ainsi : `private` réserve le membre à cette classe TypeScript ; `readonly` empêche de réassigner sa référence après l’initialisation ; `inject(...)` demande l’objet à Angular. `readonly` ne rend pas automatiquement tout objet profondément immuable.

Un objet TypeScript regroupe des propriétés, par exemple `{ status: 'anonymous', identity: null }`. Une classe regroupe propriétés et méthodes. Une fonction indépendante, telle que `destinationForIdentity`, ne nécessite aucune instance de classe.

Le code utilise aussi des **fonctions fléchées** :

```ts
map(({ user }) => authIdentityFromDto(user))
```

`({ user })` reçoit un paramètre objet et extrait sa propriété `user`, `=>` sépare les paramètres du résultat, puis l’expression retourne l’identité mappée. Avec des accolades après `=>`, on écrirait un bloc d’instructions et un éventuel `return` explicite.

## 4. Router, routes et lazy loading

Les routes racine sont :

| URL | Guard | Ensemble chargé |
|---|---|---|
| `/` | aucun | `PUBLIC_ROUTES` |
| `/login` | `guestGuard` | `AUTH_ROUTES` |
| `/shop` | `shopGuard` | `SHOP_ROUTES` |
| `/admin` | `adminGuard` | `ADMIN_ROUTES` |

`const routes: Routes = [...]` déclare une collection typée de définitions de routes. `Routes` est le type de la collection ; chaque objet du tableau est une `Route`. `path` décrit son segment d’URL et `component` choisit le component à afficher.

Une route peut contenir `children`. La route parent fournit alors un cadre et la route enfant s’affiche dans son `RouterOutlet` :

```text
route parent PublicLayout
└── children
    └── route enfant HomePage
        └── rendue dans le RouterOutlet de PublicLayout
```

`children` déclare les routes enfants d’une configuration déjà chargée. `loadChildren` charge paresseusement une autre configuration de routes seulement lorsqu’elle devient utile : c’est le **lazy loading**.

```text
app.routes
    ↓ loadChildren
auth.routes
    ↓ component
LoginPage
```

Le build confirme des groupes paresseux Public, Auth, Shop et Admin. Le nom physique et le hash d’un fichier de bundle peuvent changer à chaque build ; la frontière fonctionnelle reste l’information importante.

`RouterOutlet` indique où afficher la route enfant. `RouterLink` décrit une navigation dans le template : Home l’utilise pour aller à `/login`. `navigateByUrl(destination)` déclenche une navigation depuis la logique TypeScript : Login l’utilise après son succès.

Un `UrlTree` décrit une URL/redirection sans naviguer immédiatement. Un guard le retourne au Router, qui applique la redirection. Cette forme déclarative diffère de `navigateByUrl`, utilisé par une action UI pour demander activement une navigation.

## 5. Layout public et Home

Un **layout** organise une zone commune ; une **page** porte le contenu d’une URL.

```text
PublicLayout
├── <router-outlet> : Home ou Login
└── footer public
```

Home est publique. Le lien « SE CONNECTER » mène à `/login`. « DÉCOUVRIR NOS PRODUITS » reste désactivé parce que le vrai catalogue client n’existe pas encore. FoodShop évite ainsi de simuler une fonctionnalité inexistante.

## 6. Responsive Web Design

Les styles partent du mobile, puis ajoutent des règles pour les écrans plus larges : c’est l’approche **mobile-first**.

- `width: 100%` utilise la largeur disponible.
- `max-width` empêche une ligne ou un formulaire de devenir trop large.
- `padding` crée de l’espace intérieur.
- `box-sizing: border-box` inclut bordures et padding dans la largeur.
- `rem` dépend de la taille de police racine et facilite l’adaptation.
- `clamp(min, fluide, max)` borne une taille responsive.
- `@media (min-width: ...)` applique une évolution tablette/desktop.
- `100dvh` représente la hauteur dynamique de la fenêtre, utile sur mobile.

Une largeur fixe de `400px` pourrait déborder sur un écran de 320 px. Le Login utilise plutôt `width: 100%`, `max-width: 26rem` et un padding latéral.

### Accessibilité du Login FoodShop

Le document hôte déclare `<html lang="fr">`. Cette information aide notamment les lecteurs d’écran et autres technologies d’assistance à choisir la langue principale et sa prononciation.

Les champs utilisent `mat-label`, qui fournit un libellé structurant et durable ; ce n’est pas un simple placeholder destiné à disparaître pendant la saisie. `autocomplete="email"` et `autocomplete="current-password"` aident le navigateur, les claviers mobiles et les gestionnaires de mots de passe à proposer la bonne donnée.

Le code n’ajoute pas de règle CSS de focus personnalisée. Le navigateur et Angular Material conservent le comportement visuel de focus de leurs contrôles : il ne faut pas le masquer lors de futurs changements de styles. Le bouton possède `min-height: 3rem`, soit 48 px avec la taille racine habituelle de 16 px. Cette hauteur rend la cible tactile confortable et dépasse la recommandation courante d’environ 44 px, qui reste une recommandation et non une loi absolue.

Le message d’échec serveur porte `role="alert"` : lorsqu’il apparaît, les technologies d’assistance peuvent l’annoncer rapidement. Enfin, `width: 100%`, `max-width: 26rem`, le padding latéral et le breakpoint `48rem` maintiennent une largeur fluide sur mobile puis augmentent seulement l’espace vertical sur écran large, sans introduire de largeur fixe susceptible de causer un défilement horizontal.

## 7. Modèle d’identité

Le code réel définit :

```ts
export type ApiId = string;
export type UserRole = 'USER' | 'EMPLOYEE' | 'ADMIN';
export type CustomerType = 'INDIVIDUAL' | 'COMPANY';

export interface AuthIdentity {
  readonly userId: ApiId;
  readonly email: string;
  readonly role: UserRole;
  readonly customerType: CustomerType;
}
```

`ApiId` est une chaîne car PostgreSQL utilise des `BIGINT`. JavaScript ne représente exactement avec `number` que les entiers jusqu’à `Number.MAX_SAFE_INTEGER`, soit `9 007 199 254 740 991`. Un identifiant comme `9 007 199 254 740 993` perdrait de la précision ; une chaîne le conserve exactement.

Le rôle détermine les autorisations principales. `customerType` distingue les clients particuliers et entreprises. Il ne transforme jamais un utilisateur en administrateur.

## 8. DTO, mapper et HTTP

Un **DTO** (*Data Transfer Object*) décrit les données telles qu’elles circulent sur le réseau. Le backend envoie par exemple :

```json
{ "customer_type": "COMPANY" }
```

Angular préfère la convention :

```ts
{ customerType: 'COMPANY' }
```

`authIdentityFromDto` est une fonction pure : mêmes entrées, même sortie, aucun effet externe. Elle traduit `id` en `userId` et `customer_type` en `customerType`. `first_name` et `last_name` existent dans la réponse Login, mais pas dans `/auth/me` ; ils ne sont donc pas placés dans l’identité commune restaurable.

`AuthApiService` est fourni à toute l’application grâce à `@Injectable({ providedIn: 'root' })`. Il sépare les détails HTTP du reste de l’interface. Voici les **signatures réelles** du code :

```ts
login(request: LoginRequestDto): Observable<AuthIdentity>
me(): Observable<AuthIdentity>
logout(): Observable<void>
```

La première se lit caractère par caractère : `login` est le nom de la méthode ; les parenthèses délimitent ses paramètres ; `request` est le paramètre ; `:` annonce son type ; `LoginRequestDto` est la forme de l’objet attendu ; le `:` placé après la parenthèse annonce le type retourné ; `Observable<AuthIdentity>` est un flux qui émettra une identité authentifiée. Le corps réel appelle `HttpClient.post<LoginResponseDto>`, puis mappe le DTO reçu vers `AuthIdentity`.

`HttpClient` sérialise l’objet Login en JSON et définit le `Content-Type` adapté. Aucun `withCredentials` n’est nécessaire pour ces URL relatives de même origine.

## 9. Observable, opérateurs RxJS et Signal

Un `Observable<T>` représente une opération ou une suite de valeurs dans le temps. FoodShop utilise :

- `subscribe({ next, error, complete })` pour recevoir succès, erreur ou fin ;
- `pipe(...)` pour composer des opérateurs ;
- `map` pour transformer une réponse ;
- `catchError` pour traiter certaines erreurs ;
- `finalize` pour réactiver le bouton Login après succès ou erreur ;
- `tap` pour mettre à jour la session sans transformer la valeur.

Un appel HTTP Angular émet typiquement une réponse puis se termine ; le mot Observable n’implique donc pas qu’il y aura plusieurs valeurs :

```text
subscribe
    ↓ démarre l'Observable HTTP
next(réponse)
    ↓
complete

ou, en cas d'échec :

subscribe
    ↓
error(erreur)
    ↓ fin du flux
```

`pipe(...)` construit une chaîne d’opérateurs appliqués au flux. Dans le **code réel** de Login, la réponse réseau est transformée ainsi :

```ts
return this.http
  .post<LoginResponseDto>('/auth/login', request)
  .pipe(map(({ user }) => authIdentityFromDto(user)));
```

`post<LoginResponseDto>` décrit le DTO attendu. `map` reçoit chaque réponse, extrait `user` et retourne l’`AuthIdentity` produite par le mapper. La valeur émise après `map` n’est donc plus le DTO complet.

Lors de `restoreSession()`, `catchError` distingue deux situations. Un `401` prouve l’absence de session utilisable : le coordinator passe à `anonymous` et retourne `of(undefined)`, qui termine normalement. Une erreur réseau ou technique est renvoyée avec `throwError`; l’initializer de bootstrap l’absorbe ensuite avec `catchError(() => EMPTY)` afin que l’application puisse démarrer, tout en laissant l’état `unknown` puisqu’aucune conclusion fiable n’a été obtenue.

Dans Login, le **code réel** utilise :

```ts
.pipe(finalize(() => this.isSubmitting.set(false)))
```

Avant la requête, `isSubmitting` passe à `true`. `finalize` s’exécute après une réussite comme après une erreur et le remet à `false`; cela évite de dupliquer cette instruction dans les deux branches de `subscribe`.

Un **Signal** représente un état courant lu de façon réactive. `signal(...)` crée un état modifiable et `computed(...)` expose une valeur dérivée. `asReadonly()` est une autre API Angular permettant d’exposer un Signal sans sa méthode `set`, mais le code actuel expose directement des `computed`, déjà non modifiables par les consommateurs.

Choix FoodShop V1 :

```text
opération HTTP ponctuelle → Observable
état courant de session  → Signal
```

Ce choix convient à l’état actuel ; ce n’est pas une règle universelle pour toutes les applications.

## 10. SessionState et union discriminée

Un booléen `loggedIn` serait insuffisant pendant le démarrage : `false` pourrait vouloir dire « aucun utilisateur » ou « vérification pas encore terminée ».

```ts
type SessionSnapshot =
  | { readonly status: 'unknown'; readonly identity: null }
  | { readonly status: 'anonymous'; readonly identity: null }
  | { readonly status: 'authenticated'; readonly identity: AuthIdentity };
```

`status` est le discriminant. TypeScript interdit structurellement `authenticated` avec une identité `null` dans ce type.

```text
unknown       : le frontend ne sait pas encore
anonymous     : absence de session confirmée
authenticated : session confirmée avec identité
```

`setAuthenticated` copie l’objet avec `{ ...identity }`, puis applique `Object.freeze`. `readonly` protège à la compilation ; la copie évite qu’une mutation ultérieure de l’objet source modifie le snapshot ; `Object.freeze` bloque les mutations directes à l’exécution. Ce gel est superficiel, mais tous les champs actuels sont primitifs.

FoodShop n’utilise pas NgRx : l’état global actuel est réduit et un service avec Signals suffit. NgRx pourrait devenir pertinent pour un état applicatif beaucoup plus complexe. Aucune identité ni aucun token n’est conservé dans `localStorage` : la session est portée par le serveur et son cookie.

## 11. Login et Reactive Forms

Le formulaire réel contient deux `FormControl` dans un `FormGroup` :

```ts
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

`nonNullable` garantit ici une chaîne plutôt que `string | null`. `required` refuse une valeur vide et `email` contrôle une forme d’adresse. `(ngSubmit)="submit()"` écoute la soumission du formulaire : clic ou touche Entrée. `MatFormField`, `MatInput` et `MatButton` fournissent les composants Material locaux.

La validation Angular améliore l’expérience utilisateur. Elle n’est pas une barrière de sécurité : Go redécode et valide toujours la requête. FoodShop ne supprime pas les espaces du mot de passe et n’invente pas de normalisation de l’email.

### Scénario Individual

```text
individual@foodshop.local
→ formulaire /login
→ AuthApiService.login()
→ POST /auth/login
→ réponse 200 et cookies
→ mapper DTO vers AuthIdentity
→ SessionState.setAuthenticated()
→ destinationForIdentity()
→ /shop
```

### Scénario Admin

`admin@foodshop.local` possède `role = ADMIN` et, pour satisfaire le schéma actuel, `customerType = INDIVIDUAL`. Le rôle ADMIN est testé en premier : sa destination est `/admin`, jamais `/shop`.

### Scénario Company

`company@foodshop.local` est `USER + COMPANY` et va vers `/shop`. Le futur catalogue pourra utiliser ce contexte, mais aucun comportement de catalogue n’est inventé aujourd’hui.

### Employee

Le modèle reconnaît `EMPLOYEE`, mais sa destination temporaire est `/` et Shop lui est refusé. Le futur choix d’entreprise demandera un CompanyContext ; aucun endpoint futur n’est supposé ici.

Pendant Login, `isSubmitting` désactive le bouton et toute seconde invocation est ignorée. Les erreurs publiques ne révèlent pas les détails techniques. Si l’authentification réussit mais que la navigation échoue, l’identité reste authentifiée et un message contrôlé est affiché.

## 12. Cookies de session et CSRF

Un cookie est une petite valeur associée à un site que le navigateur peut envoyer automatiquement à l’API.

| Cookie | Production | LocalHTTP explicite | Lecture Angular |
|---|---|---|---|
| session | `__Host-foodshop_session` | `foodshop_session` | non, `HttpOnly` |
| CSRF | `__Host-foodshop_csrf` | `foodshop_csrf` | oui |

Les cookies réels utilisent `Path=/`, `SameSite=Lax` et `Secure` hors mode HTTP local. Les noms `__Host-` exigent notamment l’absence de `Domain`. `HttpOnly` réduit l’exposition du secret de session à JavaScript, sans empêcher à lui seul toutes les attaques XSS.

### Pourquoi une preuve CSRF ?

```text
navigateur authentifié
→ envoie automatiquement le cookie de session
→ un site malveillant tente une mutation
```

FoodShop demande alors la combinaison :

```text
cookie CSRF lisible
+ header X-CSRF-Token
→ validation par l’API Go
```

L’interceptor est une fonction `HttpInterceptorFn` :

```text
HttpRequest
→ csrfInterceptor
→ contrôle méthode + origine + route
→ clone éventuel avec X-CSRF-Token
→ next(request)
```

Une `HttpRequest` Angular est immuable ; `clone` crée donc une nouvelle requête. `GET`, `HEAD` et `OPTIONS` ne sont pas enrichies. Pour une mutation `POST`, `PUT`, `PATCH` ou `DELETE` de même origin, l’interceptor cherche une **unique valeur CSRF non vide** parmi les deux noms possibles. Login est exempté car aucun secret CSRF de session nouvelle n’existe encore.

- Si une unique valeur CSRF non vide est sélectionnée, l’interceptor clone la requête et fixe ou remplace `X-CSRF-Token` avec cette valeur courante.
- Si le cookie est absent, vide ou ambigu, aucune preuve n’est sélectionnée et la requête originale est transmise telle quelle. Un éventuel header ajouté auparavant reste donc inchangé.

Angular vérifie ici le nom attendu, l’unicité, la non-vacuité, la méthode et l’origin. Il ne valide pas cryptographiquement le token. L’API Go reste autoritaire : elle valide la preuve selon son format et sa valeur attendus, ainsi que sa correspondance avec la session. L’interceptor relit le cookie à chaque requête et n’envoie jamais le secret vers une autre **origin**, définie par protocole + hôte + port, par exemple `https://example.invalid`.

## 13. Restauration avec `/auth/me`

Après un rafraîchissement, la mémoire JavaScript disparaît, mais le cookie de session peut encore exister :

```text
refresh
→ mémoire SessionState recréée à unknown
→ GET /auth/me avec cookie HttpOnly envoyé par le navigateur
→ 200 : identité restaurée
→ 401 : anonymous
→ 500/réseau : unknown, car la réponse ne prouve pas l’absence de session
```

`AuthApiService` gère HTTP, `SessionState` conserve l’état, et `AuthSessionCoordinator` relie les deux. `provideAppInitializer` attend `restoreSession()` avant le routing normal : les guards n’ont donc pas besoin de relancer `/auth/me`.

## 14. Guards et destinations

> Un guard Angular contrôle la navigation et l’expérience utilisateur. Il ne remplace jamais l’autorisation de l’API Go.

| État/profil | `authGuard` | `guestGuard` | `adminGuard` | `shopGuard` |
|---|---|---|---|---|
| unknown | `/` | `/` | `/` | `/` |
| anonymous | `/login` | accès | `/login` | `/login` |
| ADMIN | accès | `/admin` | accès | `/admin` |
| USER Individual | accès | `/shop` | `/shop` | accès |
| USER Company | accès | `/shop` | `/shop` | accès |
| EMPLOYEE | accès générique | `/` | `/` | `/` |

Les guards spécialisés gèrent aussi anonymous/unknown, ce qui évite deux guards redondants sur une route. Ils retournent `true` ou un `UrlTree`.

La fonction centrale `destinationForIdentity` porte la politique : ADMIN vers `/admin`, les deux USER vers `/shop`, EMPLOYEE vers `/`. Login et les guards la réutilisent au lieu de recopier cette décision.

### Pourquoi les redirections ne bouclent pas

Les destinations ont été choisies pour que le guard de la route d’arrivée autorise le profil concerné :

```text
anonymous /admin → /login → guestGuard autorise
ADMIN /login     → /admin → adminGuard autorise
ADMIN /shop      → /admin → adminGuard autorise
USER /admin      → /shop  → shopGuard autorise
USER /login      → /shop  → shopGuard autorise
EMPLOYEE /login  → /      → route publique
unknown /admin   → /      → route publique
```

La propriété générale est la suivante : chaque redirection mène vers une route que le profil cible peut ouvrir. Le Router reçoit un `UrlTree`, applique cette nouvelle destination puis obtient `true` ou une route publique au contrôle suivant ; il ne rebondit pas indéfiniment entre deux guards.

## 15. Shells Shop et Admin

`/shop` affiche aujourd’hui un shell Catalogue sans produit fictif. `/admin` affiche un shell Administration sans faux tableau de bord. Les deux proposent seulement la déconnexion, en attendant leurs vraies fonctionnalités.

## 16. Logout

```text
clic « SE DÉCONNECTER »
→ AuthSessionCoordinator.logout()
→ AuthApiService.logout()
→ csrfInterceptor ajoute X-CSRF-Token
→ POST /auth/logout
→ Go révoque la session et supprime les cookies
→ 204 No Content
→ SessionState.setAnonymous()
→ Router.navigateByUrl('/login')
```

Le coordinator ne navigue pas : cette décision reste dans la couche UI. Pendant l’appel, `logoutPending` désactive le bouton et bloque un double clic ou un double appel programmatique.

Après `204`, le frontend sait que la session est terminée. Après `400`, `403` ou `500`, il conserve l’état authentifié et affiche une erreur générique : supprimer seulement l’état local prétendrait à tort que la révocation serveur est confirmée.

## 17. Outil dev-seed

`api/cmd/dev-seed-users` crée uniquement les comptes locaux nécessaires aux essais :

- `admin@foodshop.local` ;
- `individual@foodshop.local` ;
- `company@foodshop.local`.

Aucun mot de passe ni hash n’est documenté. L’outil exige `FOODSHOP_ALLOW_DEV_SEED=1` et un secret externe `FOODSHOP_DEV_PASSWORD`. Il utilise `auth.HashPassword`, une transaction et un verrou consultatif. Il vérifie les comptes existants, ce qui le rend idempotent, et relie le compte Company principal à sa Company.

Ce n’est pas une migration : une migration transforme le schéma pour tous les environnements, tandis que cette commande crée des données locales facultatives. Le serveur de production ne l’importe pas.

## 18. Tests : ce qu’ils prouvent

- Un **test unitaire** isole une fonction, un service ou un composant.
- Un **test HTTP Angular** utilise `HttpTestingController` pour observer méthode, URL et body sans démarrer Go.
- Un **test Router** utilise le vrai Router pour vérifier, par exemple, anonymous `/admin` → `/login` ou ADMIN `/shop` → `/admin`.
- Un **test adversarial** essaie volontairement les limites : identifiant supérieur à 2^53, double submit, cookie ambigu, fuite cross-origin, status réseau 0, navigation refusée ou mutation de l’identité source.
- Un **test Go** vérifie séparément l’API et l’outil dev-seed.

Ces tests ne prouvent pas tout : un test Angular unitaire ne prouve pas que PostgreSQL fonctionne ; un build réussi n’est pas un test fonctionnel complet ; un guard n’est pas une autorisation backend.

## 19. Ce que 47G-6 ne fait pas

Cette étape ne fournit pas encore de vrai catalogue client, de Cart, de Checkout Angular, de CompanyContext, de sélection de Company pour un Employee, d’Admin CRUD, de factures frontend, de Claims frontend, de frontend Employee final ni de dashboard Admin réel.

Les shells `/shop` et `/admin` sont bien des frontières de navigation et des routes réelles, protégées par leurs guards. Leur contenu reste toutefois un point d’accueil minimal : ils ne doivent pas être confondus avec les fonctionnalités métier finales.

### ACTUEL après 47G-6

- bootstrap Angular standalone, Home et Login ;
- session par cookie HttpOnly et preuve CSRF ;
- `SessionState`, restauration par `/auth/me` et initializer ;
- guards et redirections selon les profils ;
- shells `/shop` et `/admin` ;
- Logout complet ;
- comptes locaux de développement.

### FUTUR

- catalogue réel, Cart et interface Checkout ;
- CompanyContext et choix d’entreprise pour un Employee multi-company ;
- Admin CRUD et interface Orders ;
- factures, Claims et autres domaines métier.

Ces éléments FUTUR décrivent des directions possibles déjà identifiées ; ils ne sont pas implémentés dans le code actuel.

## 20. Architecture complète

```text
index.html
   ↓
main.ts
   ↓
app.config.ts
   ↓
initializeAuthSession
   ↓
GET /auth/me
   ↓
SessionState
   ↓
Router
   ↓
guestGuard / shopGuard / adminGuard
   ↓
Public / Auth / Shop / Admin
```

### Flux Login

```text
LoginPage
→ AuthApiService.login
→ csrfInterceptor (Login exempté)
→ API Go
→ cookies session + CSRF
→ réponse JSON
→ authIdentityFromDto
→ SessionState
→ destinationForIdentity
→ Router
```

### Flux Logout

```text
Shop/Admin
→ AuthSessionCoordinator.logout
→ AuthApiService.logout
→ csrfInterceptor
→ API Go
→ révocation + suppression cookies
→ 204
→ SessionState anonymous
→ /login
```

### Direction des dépendances

```text
modules ─────→ core
layouts ─────→ Angular Router
core    ──X──→ modules/layouts
```

`core` contient les mécanismes partagés et ne connaît aucune page fonctionnelle. Les modules Auth, Shop et Admin peuvent utiliser `core`.

## 21. Inventaire exhaustif : 71 fiches

Tous les fichiers ci-dessous ont le statut **Nouveau** par rapport au baseline Git. Les colonnes constituent les champs explicites de chaque fiche.

### 21.1 Configuration, bootstrap et racine

| Fichier | Statut | Rôle | Pourquoi existe-t-il ? | Types / structures / composants importants | Fonctions / méthodes importantes | Entrées | Sorties | Collaborations | Exemple concret | À retenir |
|---|---|---|---|---|---|---|---|---|---|---|
| `client/.editorconfig` | Nouveau | Règles d’éditeur. | Uniformiser espaces, UTF-8 et fins de ligne. | Sections EditorConfig. | Aucune fonction : l’éditeur interprète directement ces règles. | Chemin/type du fichier édité. | Préférences d’éditeur. | IDE. | TS utilise des apostrophes et 2 espaces. | Réduit les diffs parasites. |
| `client/.gitignore` | Nouveau | Exclusions Git Angular. | Écarter builds, dépendances, caches et fichiers système. | Motifs Git. | Aucune fonction : Git interprète directement les motifs de ce fichier. | Chemins candidats. | Décision suivi/ignoré. | Git. | `node_modules`, `dist`, `.angular`, `.DS_Store`. | Les artefacts locaux ne sont pas versionnés. |
| `client/README.md` | Nouveau | Aide Angular CLI générée. | Donner les commandes de base. | Markdown. | Aucune fonction : ce fichier fournit des instructions destinées au lecteur. | Lecture humaine. | Instructions CLI. | Angular CLI. | `ng serve`, `ng build`, `ng test`. | Documentation générique du client. |
| `client/angular.json` | Nouveau | Configuration build/test/serve. | Dire au CLI comment compiler FoodShop. | Projet, targets, budgets, assets. | Builders Angular. | Sources, SCSS, TS config. | Bundles et tests. | `main.ts`, `styles.scss`, `public/`. | Le build production hash les fichiers. | Fichier central du CLI. |
| `client/package.json` | Nouveau | Manifeste npm. | Déclarer scripts et dépendances. | JSON, dependencies/devDependencies. | Scripts `build`, `test`, `start`. | Commandes npm et contenu du manifeste. | Scripts qui lancent les outils Angular. | npm, Angular CLI. | `npm test` lance `ng test`. | Ne pas éditer les versions sans intention. |
| `client/package-lock.json` | Nouveau | Verrou npm. | Rendre l’arbre de dépendances reproductible. | Graphe résolu, intégrités. | Aucune méthode applicative : npm génère et lit ce verrou. | `package.json` + résolution npm. | Versions exactes. | npm. | Deux installations utilisent les mêmes versions résolues. | Généré automatiquement. |
| `client/public/favicon.ico` | Nouveau | Icône du navigateur. | Identifier l’onglet FoodShop. | Ressource binaire, aucun type TS. | Aucune fonction : le navigateur charge directement cette image. | Chargement navigateur. | Image d’onglet. | `index.html`, assets Angular. | Requête `/favicon.ico`. | Actif statique, pas du code. |
| `client/tsconfig.json` | Nouveau | Règles TypeScript globales. | Activer le typage strict. | `compilerOptions`, `angularCompilerOptions`. | Aucune fonction : TypeScript et Angular lisent ces options. | Sources TS. | Diagnostics/JavaScript. | configs app/spec. | `strict: true`. | Empêche de nombreux états invalides. |
| `client/tsconfig.app.json` | Nouveau | Compilation production. | Exclure les specs du bundle. | Extension de tsconfig. | Aucune fonction : le compilateur lit cette configuration. | `src/**/*.ts` hors specs. | Code application. | `angular.json`. | Sortie `out-tsc/app`. | Sépare production et tests. |
| `client/tsconfig.spec.json` | Nouveau | Compilation tests. | Ajouter les types Jasmine. | Extension de tsconfig. | Aucune fonction : le compilateur lit cette configuration. | Sources et specs. | Code de test compilé. | Karma/Jasmine. | `types: ["jasmine"]`. | Les matchers existent seulement en test. |
| `client/src/index.html` | Nouveau | Document HTML hôte. | Fournir base URL et `<app-root>`. | HTML, viewport, langue `fr`. | Aucune fonction TypeScript : ce document héberge le point de montage Angular. | Chargement navigateur. | Point de montage. | `main.ts`, favicon, polices. | Angular remplit `<app-root>`. | Une seule coque HTML pour la SPA. |
| `client/src/main.ts` | Nouveau | Entrée JavaScript. | Démarrer Angular. | Aucun composant déclaré ici : ce fichier importe le composant racine. | `bootstrapApplication`. | `App`, `appConfig`. | Application démarrée ou erreur console. | App et config. | Le bootstrap est appelé une fois. | Premier code Angular exécuté. |
| `client/src/styles.scss` | Nouveau | Thème et styles globaux. | Configurer Material et le body. | Mixin `mat.theme`. | Aucune fonction TypeScript : SCSS produit les styles globaux. | Palette/densité SCSS. | Variables et CSS globaux. | Angular Material. | Thème clair et marge body nulle. | Réserver ce fichier au global. |
| `client/src/app/app.config.ts` | Nouveau | Fournisseurs globaux. | Assembler Router, HTTP, CSRF et initializer. | `ApplicationConfig`. | `provideRouter`, `provideHttpClient`, `provideAppInitializer`. | routes/services. | Conteneur d’injection configuré. | interceptor, coordinator. | La restauration précède le routing normal. | Composition racine. |
| `client/src/app/app.ts` | Nouveau | Composant racine. | Héberger le Router sans logique métier. | `App`. | Aucune méthode : ce composant racine héberge seulement le Router. | Configuration Angular. | Instance `<app-root>`. | `RouterOutlet`. | Le composant reste presque vide. | La route contrôle l’écran. |
| `client/src/app/app.html` | Nouveau | Template racine. | Placer la route active. | `<router-outlet>`. | Aucune fonction TypeScript : ce template définit le point d’insertion des routes. | Route active. | Composant routé. | Router. | `/login` remplace le contenu de l’outlet. | Point d’insertion. |
| `client/src/app/app.scss` | Nouveau | Styles racine réservés. | Permettre de futurs styles locaux. | Aucun sélecteur actuellement : le fichier est réservé aux futurs styles locaux de `App`. | Aucune fonction : un fichier SCSS décrit la présentation. | Aucune entrée actuelle : le fichier est vide intentionnellement. | Aucun CSS produit actuellement : aucune règle n’est déclarée. | `App`. | Fichier vide intentionnel. | Pas de style inventé. |
| `client/src/app/app.routes.ts` | Nouveau | Routes principales. | Séparer Public/Auth/Shop/Admin et appliquer les guards. | `Routes`. | `loadChildren`. | URL et SessionState via guards. | Route ou redirection. | guards + modules. | `/admin` charge Admin après `adminGuard`. | Frontières lazy centrales. |

### 21.2 Core Auth, session, CSRF et guards

| Fichier | Statut | Rôle | Pourquoi existe-t-il ? | Types / structures / composants importants | Fonctions / méthodes importantes | Entrées | Sorties | Collaborations | Exemple concret | À retenir |
|---|---|---|---|---|---|---|---|---|---|---|
| `client/src/app/core/auth/auth.models.ts` | Nouveau | Modèle d’identité commun. | Représenter précisément rôles et profils. | `ApiId`, `UserRole`, `CustomerType`, `AuthIdentity`. | Aucune fonction : ce fichier déclare uniquement les types partagés. | Données mappées. | Types partagés. | mapper, session, guards. | BIGINT devient string. | Le rôle prime sur customerType. |
| `client/src/app/core/auth/auth-api.models.ts` | Nouveau | DTO réseau Auth. | Décrire exactement le JSON Go. | Request/response DTO. | Aucune fonction : ces interfaces décrivent seulement le contrat réseau. | JSON HTTP. | Objets typés. | service + mapper. | `customer_type` reste snake_case. | Le wire model diffère du modèle UI. |
| `client/src/app/core/auth/auth-api.mapper.ts` | Nouveau | Conversion DTO → identité. | Isoler le changement de convention. | Aucun état interne : le mapper est une fonction pure. | `authIdentityFromDto`. | `AuthIdentityDto`. | `AuthIdentity`. | AuthApiService. | `id` devient `userId`. | Fonction pure et testable. |
| `client/src/app/core/auth/auth-api.service.ts` | Nouveau | Client HTTP Auth. | Centraliser login, me, logout. | `AuthApiService`. | `login`, `me`, `logout`. | DTO Login/cookies navigateur. | Observables identité/void. | HttpClient, mapper. | `logout()` POSTe `null`. | HTTP seulement, sans navigation. |
| `client/src/app/core/auth/auth-destination.ts` | Nouveau | Politique de destination. | Éviter la duplication des redirections. | Aucun état interne : la destination dépend uniquement de l’identité reçue. | `destinationForIdentity`. | `AuthIdentity`. | Chemin string. | Login et guards. | ADMIN → `/admin`. | Une seule politique de profil. |
| `client/src/app/core/auth/auth-session-coordinator.ts` | Nouveau | Orchestrateur session/API. | Relier HTTP et état sans navigation. | `AuthSessionCoordinator`. | `restoreSession`, `logout`. | réponses `me/logout`. | Observable void + mutation SessionState. | AuthApiService, SessionState. | 401 restore → anonymous. | Coordinator = orchestration. |
| `client/src/app/core/auth/auth-session.initializer.ts` | Nouveau | Adaptateur bootstrap. | Faire attendre Angular et absorber une panne technique. | Fonction, pas de classe. | `initializeAuthSession`. | Coordinator. | Observable terminable. | appConfig. | `catchError(() => EMPTY)`. | L’état reste unknown si non confirmé. |
| `client/src/app/core/session/session-state.ts` | Nouveau | État Auth en mémoire. | Distinguer unknown/anonymous/authenticated. | union `SessionSnapshot`, Signals. | `setAuthenticated`, `setAnonymous`, `reset`. | AuthIdentity/actions. | computed status/identity. | coordinator, guards, Login. | Freeze d’une copie d’identité. | Invariants structurels. |
| `client/src/app/core/interceptors/cookie.util.ts` | Nouveau | Parseur ciblé de cookie. | Lire une valeur exacte et refuser les doublons. | Fonction pure. | `readCookieValue`. | chaîne `document.cookie`, nom. | string ou null. | csrfInterceptor. | Nom similaire ignoré. | Aucun décodage inventé. |
| `client/src/app/core/interceptors/csrf.interceptor.ts` | Nouveau | Ajout sûr du header CSRF. | Protéger les mutations de même origine. | `HttpInterceptorFn`, ensembles constants. | `csrfInterceptor`. | HttpRequest + cookies. | requête originale ou clone. | DOCUMENT, cookie util. | Login et cross-origin exemptés. | Le backend valide la preuve. |
| `client/src/app/core/guards/auth.guard.ts` | Nouveau | Guard authentifié générique. | Préparer les routes privées sans profil. | `CanActivateFn`. | `authGuard`. | SessionState. | true ou UrlTree. | Router. | anonymous → `/login`. | Aucun HTTP. |
| `client/src/app/core/guards/guest.guard.ts` | Nouveau | Guard de Login. | Écarter un utilisateur déjà connecté. | `CanActivateFn`. | `guestGuard`. | SessionState. | true/destination. | destination policy. | USER → `/shop`. | Login reste accessible aux anonymes. |
| `client/src/app/core/guards/admin.guard.ts` | Nouveau | Guard Admin. | Limiter l’UI Admin au rôle ADMIN. | `CanActivateFn`. | `adminGuard`. | identité/session. | true ou UrlTree. | destination policy. | USER → `/shop`. | customerType ne donne aucun droit Admin. |
| `client/src/app/core/guards/shop.guard.ts` | Nouveau | Guard Shop V1. | Autoriser uniquement USER Individual/Company. | `CanActivateFn`. | `shopGuard`. | identité/session. | true ou UrlTree. | destination policy. | EMPLOYEE → `/`. | CompanyContext reste futur. |

### 21.3 Layout, pages et routes fonctionnelles

| Fichier | Statut | Rôle | Pourquoi existe-t-il ? | Types / structures / composants importants | Fonctions / méthodes importantes | Entrées | Sorties | Collaborations | Exemple concret | À retenir |
|---|---|---|---|---|---|---|---|---|---|---|
| `client/src/app/layouts/public-layout/public-layout.ts` | Nouveau | Layout public standalone. | Partager outlet et footer entre Home/Login. | `PublicLayout`. | Aucune méthode : le composant fournit seulement une structure commune. | route enfant. | structure publique. | RouterOutlet. | Login apparaît dans l’outlet. | Layout ≠ page. |
| `client/src/app/layouts/public-layout/public-layout.html` | Nouveau | Structure du layout. | Fournir main et footer sémantiques. | HTML landmarks. | Aucune fonction TypeScript : le template décrit la structure DOM du layout. | contenu routé. | DOM public. | PublicLayout. | Trois sections de footer. | Structure commune accessible. |
| `client/src/app/layouts/public-layout/public-layout.scss` | Nouveau | Responsive du layout. | Coller le footer en bas et adapter ses colonnes. | CSS Grid/Flex. | Aucune fonction TypeScript : SCSS produit les règles de présentation. | viewport. | styles. | template public. | `min-height: 100dvh`. | Mobile puis 3 colonnes. |
| `client/src/app/modules/public/public.routes.ts` | Nouveau | Routes publiques. | Relier `/` à layout + Home. | `PUBLIC_ROUTES`. | Aucune fonction métier : le tableau déclare les routes publiques. | chemin vide. | Home dans layout. | PublicLayout, HomePage. | `pathMatch: full`. | Home reste publique. |
| `client/src/app/modules/public/pages/home/home.ts` | Nouveau | Composant Home. | Déclarer Material et RouterLink locaux. | `HomePage`. | Aucune méthode : la page statique expose seulement ses imports de template. | navigation utilisateur. | page. | MatButton, RouterLink. | Lien `/login`. | Composant sans logique inutile. |
| `client/src/app/modules/public/pages/home/home.html` | Nouveau | Contenu Home. | Présenter FoodShop honnêtement. | HTML sémantique. | Aucune fonction TypeScript : ce template décrit le contenu de Home. | clic Login. | Hero + actions. | HomePage. | Catalogue désactivé. | Aucun produit fictif. |
| `client/src/app/modules/public/pages/home/home.scss` | Nouveau | Design responsive Home. | Adapter hero/actions aux écrans. | Grid, clamp, media queries. | Aucune fonction TypeScript : SCSS adapte la présentation au viewport. | viewport. | CSS. | Home HTML. | Actions en colonnes dès 40rem. | Mobile-first. |
| `client/src/app/modules/auth/auth.routes.ts` | Nouveau | Routes Auth. | Relier `/login` au layout public. | `AUTH_ROUTES`. | Aucune fonction métier : le tableau relie le chemin vide à Login. | chemin Auth vide. | LoginPage. | PublicLayout. | Login partage le footer. | Lazy Auth. |
| `client/src/app/modules/auth/pages/login/login.ts` | Nouveau | Logique du formulaire. | Valider, appeler Login, stocker identité, naviguer. | `LoginPage`, `PublicApiError`, Signals/FormGroup. | `submit`, message d’erreur. | email/password. | état + navigation/message. | API, SessionState, destination. | setAuthenticated avant navigation. | Aucun détail technique affiché. |
| `client/src/app/modules/auth/pages/login/login.html` | Nouveau | UI Login. | Fournir champs et erreurs accessibles. | Reactive form, Material. | `(ngSubmit)`. | saisie/clic/Enter. | validation visible. | LoginPage. | autocomplete email/current-password. | Formulaire sémantique. |
| `client/src/app/modules/auth/pages/login/login.scss` | Nouveau | Responsive Login. | Garantir lisibilité mobile/tablette. | max-width, grid, media query. | Aucune fonction TypeScript : SCSS règle la présentation responsive. | viewport/états. | CSS. | template Login. | largeur fluide max 26rem. | Pas de débordement fixe. |
| `client/src/app/modules/shop/shop.routes.ts` | Nouveau | Route Shop. | Relier `/shop` au shell Catalogue. | `SHOP_ROUTES`. | Aucune fonction métier : le tableau relie `/shop` au shell. | route autorisée. | CatalogPage. | app.routes. | Route enfant vide. | Shell lazy protégé en racine. |
| `client/src/app/modules/shop/pages/catalog/catalog.ts` | Nouveau | Shell Shop + logout. | Offrir destination USER sans faux catalogue. | `CatalogPage`, Signals. | `logout`. | clic et résultat HTTP. | navigation/message. | coordinator, Router. | double clic ignoré. | UI orchestre seulement la navigation. |
| `client/src/app/modules/shop/pages/catalog/catalog.html` | Nouveau | UI shell Shop. | Afficher titre, attente et déconnexion. | main, button, alert. | `(click)`. | clic logout. | DOM. | CatalogPage. | bouton disabled pendant requête. | Vrai bouton accessible. |
| `client/src/app/modules/shop/pages/catalog/catalog.scss` | Nouveau | Styles shell Shop. | Rendre shell et erreur lisibles. | CSS responsive. | Aucune fonction TypeScript : SCSS produit les styles du shell. | viewport/état erreur. | CSS. | Catalog HTML. | largeur bornée 64rem. | Shell minimal. |
| `client/src/app/modules/admin/admin.routes.ts` | Nouveau | Route Admin. | Relier `/admin` au shell. | `ADMIN_ROUTES`. | Aucune fonction métier : le tableau relie `/admin` au shell. | route autorisée. | AdminHomePage. | app.routes. | Route enfant vide. | Lazy Admin. |
| `client/src/app/modules/admin/pages/admin-home/admin-home.ts` | Nouveau | Shell Admin + logout. | Offrir destination ADMIN sans faux dashboard. | `AdminHomePage`, Signals. | `logout`. | clic et résultat HTTP. | navigation/message. | coordinator, Router. | erreur garde état connecté. | Pas de métier Admin inventé. |
| `client/src/app/modules/admin/pages/admin-home/admin-home.html` | Nouveau | UI shell Admin. | Afficher titre et déconnexion. | main, button, alert. | `(click)`. | clic. | DOM. | AdminHomePage. | `DÉCONNEXION…` pendant attente. | Interface minimale. |
| `client/src/app/modules/admin/pages/admin-home/admin-home.scss` | Nouveau | Styles shell Admin. | Rendre contenu et erreur responsives. | CSS. | Aucune fonction TypeScript : SCSS produit les styles du composant. | viewport. | styles. | Admin HTML. | bouton avec marge adaptée. | Même langage visuel que Shop. |

### 21.4 Outil Go de développement

| Fichier | Statut | Rôle | Pourquoi existe-t-il ? | Types / structures / composants importants | Fonctions / méthodes importantes | Entrées | Sorties | Collaborations | Exemple concret | À retenir |
|---|---|---|---|---|---|---|---|---|---|---|
| `api/cmd/dev-seed-users/main.go` | Nouveau | Commande locale de comptes dev. | Permettre les parcours Admin/Individual/Company sans données manuelles fragiles. | `accountSpec`, `seedStatus`. | `run`, `executionSecret`, `seed`, `ensureAccount`, `ensureCompany`. | opt-in, secret env, PostgreSQL. | comptes/Company ou erreur contrôlée. | config, database, auth HashPassword. | Transactionnel et idempotent. | Jamais appelé par le serveur. |

## 22. Fiches des tests

Chaque fichier suivant a aussi le statut **Nouveau**.

| Fichier | Statut | Rôle | Pourquoi existe-t-il ? | Types / structures / composants importants | Fonctions / méthodes importantes | Entrées | Sorties | Collaborations | Exemple concret | Tests importants (noms réels) | À retenir |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `client/src/app/app.spec.ts` | Nouveau | Test racine. | Vérifier le point de montage. | TestBed, App. | création/détection. | composant. | assertions. | RouterOutlet. | rechercher l’outlet. | `should create the app`; `should render the router outlet`. | Racine volontairement minimale. |
| `client/src/app/app.routes.spec.ts` | Nouveau | Intégration Router. | Prouver guards, lazy pages et logout. | vrai Router/SessionState. | helper `navigate`. | URL + profil. | URL/composant final. | toutes routes. | anonymous `/admin` → `/login`. | `should redirect anonymous protected navigation to login`; `should keep /shop protected after logout`; `should keep /admin protected after logout`. | Teste la navigation réelle. |
| `client/src/app/core/auth/auth-api.service.spec.ts` | Nouveau | Test HTTP Auth. | Vérifier contrat sans Go réel. | HttpTestingController. | expectOne/flush. | appels service. | requêtes capturées. | AuthApiService. | POST exact Login. | `should POST the exact login request and map its common identity`; `should GET and map the current identity`; `should POST logout without a request body`. | Aucun réseau réel. |
| `client/src/app/core/auth/auth-destination.spec.ts` | Nouveau | Test destinations. | Garantir priorité du rôle. | identités fictives. | appels fonction pure. | rôle/type. | chemin. | destination function. | ADMIN Individual → Admin. | `should prioritize the ADMIN role over its required customer type`; `should send a company USER to the shop`; `should keep an EMPLOYEE on the neutral fallback`. | Politique exhaustive. |
| `client/src/app/core/auth/auth-session-coordinator.spec.ts` | Nouveau | Test orchestration. | Vérifier transitions restore/logout. | spies API + vrai state. | firstValueFrom. | succès/erreurs. | snapshot final. | coordinator. | 401 efface ancienne identité. | `should become anonymous and complete normally after a 401`; `should become anonymous after logout succeeds`; `should preserve the authenticated session and propagate a logout error`. | État suit la preuve serveur. |
| `client/src/app/core/auth/auth-session.initializer.spec.ts` | Nouveau | Test initializer. | Prouver attente et fin sur panne. | Subject, spy coordinator. | subscribe. | Observable contrôlé. | complétion bootstrap. | initializer. | Subject pending. | `should call restoreSession and remain pending until it completes`; `should let bootstrap complete after a controlled technical failure`. | Le Router attend la restauration. |
| `client/src/app/core/session/session-state.spec.ts` | Nouveau | Test invariants Signals. | Empêcher les snapshots incohérents et mutations. | SessionState. | setters/reset. | identités/actions. | computed assertions. | state. | mutation source sans effet. | `should start with an undetermined session`; `should expose an immutable copy of the authenticated identity`; `should replace every field from a previous identity`. | Les trois états sont distincts. |
| `client/src/app/core/interceptors/cookie.util.spec.ts` | Nouveau | Test parsing cookie. | Couvrir absent, vide, similaire, dupliqué. | fonction pure. | readCookieValue. | chaînes cookie. | valeur/null. | cookie util. | doublon → null. | `should read an exact cookie among multiple values and spaces`; `should reject duplicate cookies with the same exact name`; `should support the production CSRF cookie name`. | Aucune sélection ambiguë. |
| `client/src/app/core/interceptors/csrf.interceptor.spec.ts` | Nouveau | Test sécurité CSRF. | Prouver méthodes, rotation et origin. | HttpTestingController + cookies locaux. | requêtes HTTP simulées. | méthode/URL/cookie. | header observé. | interceptor. | autre port → aucun header. | `should exempt login even when an old CSRF cookie exists`; `should add the current CSRF token to logout`; `should replace a caller-provided header with the current cookie`. | Le secret reste same-origin. |
| `client/src/app/core/guards/auth.guard.spec.ts` | Nouveau | Test guard générique. | Vérifier les 3 états. | TestBed/UrlTree. | evaluate/destination. | SessionState. | true/URL. | authGuard. | anonymous → Login. | `should allow an authenticated identity`; `should redirect an anonymous visitor to login`; `should redirect an unknown session to home`. | Aucun HTTP. |
| `client/src/app/core/guards/guest.guard.spec.ts` | Nouveau | Test Login guard. | Couvrir chaque profil. | Router/SessionState. | evaluate. | identité. | destination. | guestGuard. | Company → Shop. | `should allow an anonymous visitor`; `should redirect an ADMIN to administration`; `should redirect an unknown session to home`. | Connecté ne revient pas au Login. |
| `client/src/app/core/guards/admin.guard.spec.ts` | Nouveau | Test Admin guard. | Protéger rôle ADMIN. | UrlTree. | evaluate. | profils. | accès/redirection. | adminGuard. | USER → Shop. | `should authorize ADMIN by role despite its individual customer type`; `should redirect an authenticated individual USER`; `should redirect an anonymous visitor to login`. | Rôle Admin prioritaire. |
| `client/src/app/core/guards/shop.guard.spec.ts` | Nouveau | Test Shop guard. | Autoriser les deux USER seulement. | UrlTree. | evaluate. | profils. | accès/redirection. | shopGuard. | EMPLOYEE → Home. | `should allow a INDIVIDUAL USER`; `should allow a COMPANY USER`; `should redirect an ADMIN to administration regardless of customer type`. | Employee exclu en V1. |
| `client/src/app/layouts/public-layout/public-layout.spec.ts` | Nouveau | Test layout. | Vérifier outlet et footer. | stub + RouterOutlet. | TestBed. | composant. | DOM. | PublicLayout. | chercher footer. | `should create`; `should provide a child router outlet and the public footer`. | Layout accueille une page enfant. |
| `client/src/app/modules/public/pages/home/home.spec.ts` | Nouveau | Test Home. | Garantir contenu honnête et navigation. | HomePage. | DOM assertions. | rendu. | texte/liens. | RouterLink. | catalogue disabled. | `should present the FoodShop identity and slogan`; `should keep products unavailable and link login to its route`. | Pas de faux catalogue. |
| `client/src/app/modules/auth/pages/login/login.spec.ts` | Nouveau | Test Login adversarial. | Couvrir formulaire, races, profils et erreurs. | spies API/state/router, Subject. | submit. | valeurs/réponses. | appels/messages/navigation. | LoginPage. | password avec espaces conservé. | `should send exact values and prevent concurrent submissions`; `should prioritize an ADMIN role and navigate to administration`; `should remain authenticated and expose a controlled error when navigation returns false`. | UI ne fuit pas l’erreur serveur. |
| `client/src/app/modules/shop/pages/catalog/catalog.spec.ts` | Nouveau | Test shell Shop/logout. | Couvrir succès, attente et erreur. | spies coordinator/router. | logout/clic. | Observable. | navigation/message. | CatalogPage. | double invocation → une. | `should logout once and navigate to login after success`; `should prevent repeated logout while the request is pending`; `should restore the button and show a public error without navigating`. | Logout confirmé avant navigation. |
| `client/src/app/modules/admin/pages/admin-home/admin-home.spec.ts` | Nouveau | Test shell Admin/logout. | Même garantie pour Admin. | spies coordinator/router. | logout/clic. | Observable. | navigation/message. | AdminHomePage. | 500 → aucune navigation. | `should logout once and navigate to login after success`; `should prevent repeated logout while the request is pending`; `should restore the button and show a public error without navigating`. | État non simulé localement. |
| `api/cmd/dev-seed-users/main_test.go` | Nouveau | Test sécurité opt-in. | Empêcher une exécution implicite. | table de cas Go. | `TestExecutionSecret`. | opt-in/secret fictif. | valeur ou erreur. | `executionSecret`. | `true` est refusé, seul `1` passe. | `TestExecutionSecret`. | Aucun accès DB dans ce test. |


## 23. Checklist exhaustive

La checklist compte **71 fichiers : 69 Angular/client et 2 dev-seed Go**.

- [x] `api/cmd/dev-seed-users/main.go`
- [x] `api/cmd/dev-seed-users/main_test.go`
- [x] `client/.editorconfig`
- [x] `client/.gitignore`
- [x] `client/README.md`
- [x] `client/angular.json`
- [x] `client/package-lock.json`
- [x] `client/package.json`
- [x] `client/public/favicon.ico`
- [x] `client/src/app/app.config.ts`
- [x] `client/src/app/app.html`
- [x] `client/src/app/app.routes.spec.ts`
- [x] `client/src/app/app.routes.ts`
- [x] `client/src/app/app.scss`
- [x] `client/src/app/app.spec.ts`
- [x] `client/src/app/app.ts`
- [x] `client/src/app/core/auth/auth-api.mapper.ts`
- [x] `client/src/app/core/auth/auth-api.models.ts`
- [x] `client/src/app/core/auth/auth-api.service.spec.ts`
- [x] `client/src/app/core/auth/auth-api.service.ts`
- [x] `client/src/app/core/auth/auth-destination.spec.ts`
- [x] `client/src/app/core/auth/auth-destination.ts`
- [x] `client/src/app/core/auth/auth-session-coordinator.spec.ts`
- [x] `client/src/app/core/auth/auth-session-coordinator.ts`
- [x] `client/src/app/core/auth/auth-session.initializer.spec.ts`
- [x] `client/src/app/core/auth/auth-session.initializer.ts`
- [x] `client/src/app/core/auth/auth.models.ts`
- [x] `client/src/app/core/guards/admin.guard.spec.ts`
- [x] `client/src/app/core/guards/admin.guard.ts`
- [x] `client/src/app/core/guards/auth.guard.spec.ts`
- [x] `client/src/app/core/guards/auth.guard.ts`
- [x] `client/src/app/core/guards/guest.guard.spec.ts`
- [x] `client/src/app/core/guards/guest.guard.ts`
- [x] `client/src/app/core/guards/shop.guard.spec.ts`
- [x] `client/src/app/core/guards/shop.guard.ts`
- [x] `client/src/app/core/interceptors/cookie.util.spec.ts`
- [x] `client/src/app/core/interceptors/cookie.util.ts`
- [x] `client/src/app/core/interceptors/csrf.interceptor.spec.ts`
- [x] `client/src/app/core/interceptors/csrf.interceptor.ts`
- [x] `client/src/app/core/session/session-state.spec.ts`
- [x] `client/src/app/core/session/session-state.ts`
- [x] `client/src/app/layouts/public-layout/public-layout.html`
- [x] `client/src/app/layouts/public-layout/public-layout.scss`
- [x] `client/src/app/layouts/public-layout/public-layout.spec.ts`
- [x] `client/src/app/layouts/public-layout/public-layout.ts`
- [x] `client/src/app/modules/admin/admin.routes.ts`
- [x] `client/src/app/modules/admin/pages/admin-home/admin-home.html`
- [x] `client/src/app/modules/admin/pages/admin-home/admin-home.scss`
- [x] `client/src/app/modules/admin/pages/admin-home/admin-home.spec.ts`
- [x] `client/src/app/modules/admin/pages/admin-home/admin-home.ts`
- [x] `client/src/app/modules/auth/auth.routes.ts`
- [x] `client/src/app/modules/auth/pages/login/login.html`
- [x] `client/src/app/modules/auth/pages/login/login.scss`
- [x] `client/src/app/modules/auth/pages/login/login.spec.ts`
- [x] `client/src/app/modules/auth/pages/login/login.ts`
- [x] `client/src/app/modules/public/pages/home/home.html`
- [x] `client/src/app/modules/public/pages/home/home.scss`
- [x] `client/src/app/modules/public/pages/home/home.spec.ts`
- [x] `client/src/app/modules/public/pages/home/home.ts`
- [x] `client/src/app/modules/public/public.routes.ts`
- [x] `client/src/app/modules/shop/pages/catalog/catalog.html`
- [x] `client/src/app/modules/shop/pages/catalog/catalog.scss`
- [x] `client/src/app/modules/shop/pages/catalog/catalog.spec.ts`
- [x] `client/src/app/modules/shop/pages/catalog/catalog.ts`
- [x] `client/src/app/modules/shop/shop.routes.ts`
- [x] `client/src/index.html`
- [x] `client/src/main.ts`
- [x] `client/src/styles.scss`
- [x] `client/tsconfig.app.json`
- [x] `client/tsconfig.json`
- [x] `client/tsconfig.spec.json`

## 24. Ordre de lecture conseillé

Pour relire le code avec assurance, suivre cet ordre :

1. `index.html`, `main.ts`, `app.config.ts`, `app.ts` ;
2. `app.routes.ts` et les quatre fichiers de routes fonctionnelles ;
3. `auth.models.ts`, DTO puis mapper ;
4. `AuthApiService`, `SessionState`, coordinator et initializer ;
5. cookie util puis interceptor CSRF ;
6. destination policy puis les quatre guards ;
7. Login, Home, shells Shop/Admin ;
8. les specs correspondantes ;
9. enfin l’outil Go dev-seed.

À chaque étape, demander : « Quelle est l’entrée ? Quelle est la sortie ? Qui appelle ce code ? Quel état ou effet produit-il ? »

## 25. Fiche de révision 47G-6

### Architecture

- **Angular SPA** : `index.html` est chargé une fois, puis le Router remplace la vue.
- **Standalone** : composants et providers déclarent directement leurs dépendances, sans `NgModule` applicatif.
- **App** : composant racine minimal contenant le `RouterOutlet` principal.
- **RouterOutlet** : emplacement où Angular rend le composant de la route active.
- **Lazy loading** : `loadChildren` charge les routes Public, Auth, Shop ou Admin à la demande.
- **Organisation** : `core` contient les mécanismes partagés, `modules` les zones fonctionnelles et `layouts` les cadres visuels.

### Formulaire et HTTP

- **Reactive Forms** : `FormGroup` regroupe email et mot de passe ; les validators donnent un retour UI immédiat.
- **DTO** : forme exacte du JSON échangé avec Go.
- **Mapper** : transforme le DTO réseau en `AuthIdentity` utilisé dans Angular.
- **HttpClient** : construit les appels `/auth/login`, `/auth/me` et `/auth/logout`.
- **Observable** : représente ces opérations asynchrones ; les opérateurs `map`, `catchError`, `tap` et `finalize` composent leur traitement.

### État

- **Signals** : exposent réactivement le snapshot courant.
- **SessionState** : source unique de l’identité en mémoire.
- **unknown** : vérification non terminée ou résultat technique indéterminé.
- **anonymous** : absence de session confirmée.
- **authenticated** : session confirmée avec une `AuthIdentity`.

### Sécurité

- Le cookie de **session HttpOnly** est envoyé par le navigateur mais inaccessible au JavaScript Angular.
- Le cookie **CSRF**, lisible par Angular, fournit la valeur ajoutée au header `X-CSRF-Token` pour les mutations admissibles de même origin.
- **Same-origin** signifie même protocole, même hôte et même port.
- Les guards améliorent la navigation ; ils ne remplacent jamais les contrôles de session et de permissions de l’API Go.

### Cycle Auth

```text
Login → POST /auth/login → SessionState authenticated → destination
refresh → initializer → GET /auth/me → état restauré → guards
Logout → POST /auth/logout avec preuve CSRF → 204 → anonymous → /login
```

- `destinationForIdentity` envoie ADMIN vers `/admin`, USER vers `/shop` et EMPLOYEE vers `/`.
- Les guards retournent `true` ou un `UrlTree`; chaque redirection rejoint une route autorisée au profil cible.

### Responsive, accessibilité et tests

- **Mobile-first** : largeur fluide, `max-width`, padding et breakpoints progressifs.
- **Accessibilité** : langue française, labels persistants, autocomplete, focus conservé, alerte annoncée et cible tactile confortable.
- **Tests unitaires** : fonctions, services, état et composants isolés.
- **Tests HTTP** : méthode, URL, body et mapping avec `HttpTestingController`.
- **Tests Router** : routes lazy, guards et destinations réelles.
- **Tests adversariaux** : doubles soumissions, cookies ambigus, erreurs réseau, navigation refusée et grands identifiants.
- **Build** : prouve que TypeScript, templates et bundling compilent ensemble, sans remplacer les tests métier ni l’API réelle.

## 26. Quiz de compréhension

1. Pourquoi `ApiId` représente-t-il un identifiant PostgreSQL `BIGINT` par une `string` ?
2. Pourquoi `SessionState` possède-t-il `unknown` en plus de `anonymous` ?
3. Quelle différence existe entre un DTO Auth et `AuthIdentity` ?
4. Quel rôle respectif jouent Observable et Signal dans FoodShop ?
5. Pourquoi le cookie de session porte-t-il l’attribut `HttpOnly` ?
6. Pourquoi une protection CSRF reste-t-elle nécessaire alors que le navigateur possède déjà le cookie de session ?
7. Pourquoi FoodShop appelle-t-il `/auth/me` au démarrage ?
8. Pourquoi un guard Angular ne constitue-t-il pas une sécurité backend ?
9. Pourquoi un profil `ADMIN + INDIVIDUAL` va-t-il vers `/admin` ?
10. Pourquoi une erreur de Logout ne force-t-elle pas `SessionState` à `anonymous` ?

### Réponses expliquées

1. JavaScript ne représente pas exactement tous les entiers 64 bits avec `number`. La chaîne conserve chaque chiffre du `BIGINT`, y compris au-delà de `Number.MAX_SAFE_INTEGER`.
2. `unknown` signifie que la vérification n’a pas encore abouti ou qu’une panne technique empêche de conclure. Passer directement à `anonymous` affirmerait sans preuve qu’aucune session serveur n’existe.
3. Le DTO reproduit le contrat JSON de Go, notamment `customer_type`; `AuthIdentity` fournit le modèle commun Angular, notamment `customerType`. Le mapper isole cette traduction.
4. Un Observable porte une opération asynchrone telle qu’un appel HTTP et sa réussite ou son erreur. Un Signal expose la valeur courante de session aux composants et guards qui doivent la relire réactivement.
5. `HttpOnly` empêche le JavaScript Angular de lire le secret de session. Le navigateur peut toujours l’envoyer automatiquement à l’API, ce qui réduit son exposition en cas de script malveillant.
6. Précisément parce que le navigateur joint automatiquement le cookie de session, un site tiers pourrait tenter une mutation au nom de l’utilisateur. La preuve CSRF exige en plus une valeur lisible sur l’origin FoodShop et reprise dans `X-CSRF-Token`, que Go vérifie.
7. Après un refresh, la mémoire Angular est perdue alors que le cookie peut rester valide. `/auth/me` demande à Go de valider cette session et de restituer l’identité sans exposer le token.
8. Le code exécuté dans le navigateur peut être contourné ou modifié. L’API Go doit donc revérifier la session, le CSRF et les permissions pour chaque opération protégée.
9. La politique teste d’abord le rôle. `ADMIN` détermine les droits et la destination `/admin`; `INDIVIDUAL` est le `customerType` requis par le schéma actuel, pas une limitation du rôle Admin.
10. Une erreur ne confirme ni la révocation PostgreSQL ni la suppression des cookies. Conserver l’état authentifié évite de présenter une déconnexion locale comme une réussite serveur.
