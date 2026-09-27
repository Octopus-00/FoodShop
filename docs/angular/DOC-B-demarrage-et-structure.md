# DOC-B — Démarrage Angular et structure globale

## Objectifs du chapitre

À la fin de ce document, vous saurez expliquer :

- ce qu'Angular ajoute à une page web classique ;
- comment le navigateur arrive jusqu'à l'application FoodShop ;
- le rôle de `index.html`, `main.ts`, `app.config.ts`, `app.ts`, `app.html` et `app.scss` ;
- pourquoi FoodShop ne possède pas de `AppModule` ;
- comment Angular installe le Router, `HttpClient`, les interceptors et l'initialisation de
  session ;
- comment les dossiers de `client/src/app` séparent les responsabilités ;
- comment une route finit par afficher une page dans `<router-outlet />`.

Le document explique seulement ce qui est nécessaire au démarrage. Le routing, la sécurité
de session et les interceptors auront leurs propres chapitres détaillés dans DOC-C et DOC-D.

## 1. Avant Angular : du navigateur à une application

### 1.1 Le navigateur

Le navigateur est le programme qui affiche FoodShop. Il sait notamment interpréter :

- **HTML**, qui décrit la structure visible d'une page ;
- **CSS**, qui définit sa présentation ;
- **JavaScript**, qui exécute la logique interactive.

Le navigateur ne sait pas exécuter directement TypeScript. Les outils Angular transforment
donc le code TypeScript de FoodShop en JavaScript utilisable par le navigateur.

### 1.2 TypeScript

TypeScript complète JavaScript avec un système de types. Par exemple, il permet d'indiquer
qu'une variable doit contenir une chaîne, qu'une fonction renvoie un résultat précis ou
qu'un objet doit respecter une interface.

FoodShop active les options strictes de TypeScript et du compilateur Angular dans
[`client/tsconfig.json`](../../client/tsconfig.json). Ces contrôles détectent de nombreuses
erreurs avant l'exécution de l'application.

### 1.3 Angular

Angular est le framework utilisé pour construire le frontend FoodShop. Il apporte notamment :

- des composants réutilisables ;
- des templates dynamiques ;
- un Router pour choisir la page selon l'URL ;
- une injection de dépendances pour fournir des services ;
- `HttpClient` pour appeler l'API Go ;
- des outils pour les formulaires, l'état réactif et les tests.

Sans Angular, `index.html` pourrait afficher une page statique. Avec Angular, cette page sert
de point d'accueil à une application complète.

### 1.4 Une SPA

FoodShop est une **Single Page Application**, souvent abrégée SPA. Le navigateur charge une
page HTML racine, puis Angular remplace dynamiquement son contenu selon l'URL et les actions
de l'utilisateur.

Cela ne signifie pas que FoodShop ne possède qu'un seul écran. Il possède de nombreuses
pages fonctionnelles, mais Angular les affiche dans la même application racine.

```mermaid
flowchart TD
    U[Utilisateur] --> B[Navigateur]
    B --> I[index.html]
    I --> J[JavaScript Angular compilé]
    J --> F[Application FoodShop]
```

Le navigateur reçoit d'abord `index.html`. Les scripts produits par le build Angular démarrent
ensuite l'application dans cette page.

## 2. Structure du client FoodShop

Voici une vue volontairement simplifiée de l'arborescence réelle :

```text
client/
├── public/
├── src/
│   ├── index.html
│   ├── main.ts
│   ├── styles.scss
│   └── app/
│       ├── app.ts
│       ├── app.html
│       ├── app.scss
│       ├── app.config.ts
│       ├── app.routes.ts
│       ├── core/
│       │   ├── auth/
│       │   ├── guards/
│       │   ├── interceptors/
│       │   ├── pages/
│       │   └── session/
│       ├── layouts/
│       ├── modules/
│       │   ├── admin/
│       │   ├── auth/
│       │   ├── public/
│       │   └── shop/
│       └── shared/
├── angular.json
├── package.json
├── proxy.conf.mjs
├── tsconfig.json
├── tsconfig.app.json
└── tsconfig.spec.json
```

### 2.1 `client/src`

`src` contient le code source compilé de l'application. On y place les fichiers réellement
utilisés par Angular et les styles globaux.

On n'y place pas les dépendances téléchargées : elles se trouvent dans `node_modules`. On
n'y place pas non plus les fichiers produits par le build : ils vont dans le dossier de sortie
généré par Angular.

### 2.2 `client/src/app`

`app` contient l'application Angular elle-même : composant racine, configuration, routes,
services et fonctionnalités.

### 2.3 `core`

[`client/src/app/core`](../../client/src/app/core) regroupe les mécanismes transversaux qui
concernent toute l'application :

- authentification et coordination de session ;
- état de session ;
- guards ;
- interceptors HTTP ;
- page 404.

Il ne devrait pas devenir un dossier fourre-tout pour les écrans métier. Une page uniquement
liée au catalogue ou à l'administration appartient plutôt au module correspondant.

### 2.4 `layouts`

[`client/src/app/layouts`](../../client/src/app/layouts) contient les structures communes qui
encadrent des pages. Le layout public peut, par exemple, présenter une structure commune aux
pages publiques et d'authentification.

Un layout organise la page. Il ne devrait pas porter tout le métier d'une fonctionnalité.

### 2.5 `modules`

[`client/src/app/modules`](../../client/src/app/modules) sépare les grandes fonctionnalités :

- `admin` pour l'administration ;
- `auth` pour les écrans de connexion et de mot de passe ;
- `public` pour l'accueil et le contact ;
- `shop` pour le catalogue, le panier, le profil et les commandes client.

Le mot `modules` désigne ici une organisation fonctionnelle du dépôt. Il ne signifie pas que
ces dossiers contiennent des `NgModule` Angular. FoodShop utilise l'architecture standalone.

### 2.6 `shared`

[`client/src/app/shared`](../../client/src/app/shared) contient des éléments réellement partagés
entre plusieurs fonctionnalités, comme le formateur de date civile ou la mascotte FoodShop.

Un élément utilisé par une seule fonctionnalité ne devrait pas être placé dans `shared` par
anticipation.

### 2.7 `public`

Le dossier `client/public` contient les assets copiés tels quels lors du build : favicon,
images ou autres ressources statiques destinées au navigateur.

### 2.8 Fichiers de configuration

- [`angular.json`](../../client/angular.json) configure build, serveur de développement,
  assets, styles et tests.
- [`package.json`](../../client/package.json) déclare les dépendances et commandes npm.
- [`proxy.conf.mjs`](../../client/proxy.conf.mjs) relie le serveur Angular de développement à
  l'API Go.
- Les fichiers `tsconfig...` configurent TypeScript pour l'application et les tests.

## 3. `index.html` : la page hôte

Le fichier réel est [`client/src/index.html`](../../client/src/index.html).

Son début déclare un document HTML :

```html
<!doctype html>
<html lang="fr">
<head>
  <meta charset="utf-8">
  <title>FoodshopClient</title>
  <base href="/">
  <meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
</head>
```

### 3.1 Les éléments importants

- `<!doctype html>` indique au navigateur qu'il s'agit d'un document HTML moderne.
- `<html lang="fr">` précise que la langue principale est le français.
- `<meta charset="utf-8">` permet d'afficher correctement les caractères Unicode.
- `<title>` fournit le titre initial de l'onglet.
- `<base href="/">` donne au Router Angular la base utilisée pour interpréter les URLs.
- La balise `viewport` adapte l'affichage aux écrans mobiles et tient compte des zones sûres.

Le fichier charge aussi le favicon, Roboto et les icônes Material depuis Google :

```html
<link rel="icon" type="image/x-icon" href="favicon.ico">
<link href="https://fonts.googleapis.com/css2?family=Roboto:wght@300;400;500&display=swap" rel="stylesheet">
<link href="https://fonts.googleapis.com/icon?family=Material+Icons" rel="stylesheet">
```

### 3.2 L'élément racine Angular

Le corps est très court :

```html
<body>
  <app-root></app-root>
</body>
```

`<app-root>` n'est pas une balise HTML native. C'est l'emplacement que le composant racine
Angular utilise grâce à son `selector: 'app-root'`.

```mermaid
flowchart TD
    I[index.html] --> R[app-root]
    R --> A[Composant App]
    A --> C[Reste de l'application]
```

Le navigateur reçoit donc bien `index.html`, mais les pages visibles viennent ensuite des
composants Angular insérés à partir de `app-root`.

## 4. `main.ts` : démarrer le moteur

Le point d'entrée défini dans `angular.json` est
[`client/src/main.ts`](../../client/src/main.ts) :

```typescript
import { bootstrapApplication } from '@angular/platform-browser';
import { appConfig } from './app/app.config';
import { App } from './app/app';

bootstrapApplication(App, appConfig)
  .catch((err) => console.error(err));
```

### 4.1 Lire les imports

Le premier import vient d'Angular :

```typescript
import { bootstrapApplication } from '@angular/platform-browser';
```

Un chemin qui commence par `@angular/` désigne une API du framework installée comme
dépendance.

Les deux autres chemins commencent par `./`. Ils désignent des fichiers FoodShop proches de
`main.ts` :

- `App` est le composant racine ;
- `appConfig` contient la configuration globale.

### 4.2 Que signifie « bootstrap » ?

Dans ce contexte, **bootstrap** signifie démarrer le moteur de l'application. Angular reçoit :

1. le composant à installer à la racine ;
2. la configuration et les services globaux à mettre à sa disposition.

```mermaid
flowchart TD
    M[main.ts] --> A[App]
    M --> C[appConfig]
    A --> B[bootstrapApplication]
    C --> B
    B --> RUN[Angular démarre]
```

### 4.3 La Promise et `catch`

`bootstrapApplication(...)` renvoie une `Promise`. Une Promise représente une opération qui
se terminera plus tard avec un succès ou une erreur.

Si le démarrage échoue, `.catch((err) => console.error(err))` écrit l'erreur dans la console
du navigateur. Cette ligne ne gère pas toutes les erreurs futures de l'application : elle vise
spécifiquement l'échec de la phase de bootstrap.

## 5. Une application standalone

### 5.1 Pourquoi n'y a-t-il pas de `AppModule` ?

Les anciennes architectures Angular démarraient souvent ainsi :

```text
AppModule
   ↓
Components
```

FoodShop utilise l'API standalone moderne :

```text
bootstrapApplication
   ↓
Standalone App
   ↓
Standalone Components
```

L'absence de `AppModule` est donc normale. `bootstrapApplication` remplace le bootstrap fondé
sur un module racine.

### 5.2 Où est `standalone: true` ?

Le composant `App` ne contient pas explicitement `standalone: true`. Avec la version Angular
utilisée par FoodShop, un composant est standalone par défaut. Le fichier exprime directement
ses dépendances avec :

```typescript
imports: [RouterOutlet]
```

Il ne faut pas ajouter mentalement un `AppModule` absent ni apprendre le projet avec une
ancienne syntaxe. La preuve la plus directe de l'architecture est l'appel réel :

```typescript
bootstrapApplication(App, appConfig)
```

## 6. `app.ts` : le composant racine

Le fichier [`client/src/app/app.ts`](../../client/src/app/app.ts) contient :

```typescript
import { Component } from '@angular/core';
import { RouterOutlet } from '@angular/router';

@Component({
  selector: 'app-root',
  imports: [RouterOutlet],
  templateUrl: './app.html',
  styleUrl: './app.scss'
})
export class App {}
```

### 6.1 `@Component`

`@Component(...)` est un décorateur. Il fournit à Angular les métadonnées nécessaires pour
traiter la classe `App` comme un composant.

### 6.2 `selector`

```typescript
selector: 'app-root'
```

Ce sélecteur relie le composant à `<app-root>` dans `index.html`.

### 6.3 `imports`

```typescript
imports: [RouterOutlet]
```

Le template de `App` utilise `router-outlet`. Comme le composant est standalone, il déclare
directement cette dépendance.

### 6.4 `templateUrl` et `styleUrl`

```typescript
templateUrl: './app.html',
styleUrl: './app.scss'
```

Angular doit utiliser `app.html` comme template et `app.scss` comme feuille de styles du
composant.

### 6.5 La classe

```typescript
export class App {}
```

La classe est exportée afin que `main.ts` puisse l'importer. Elle est vide parce que le
composant racine n'a actuellement aucune logique propre : il délègue l'affichage au Router.

```text
app.ts
 ├── définit le composant et sa logique
 ├── référence → app.html
 └── référence → app.scss
```

## 7. `app.html` : la place réservée aux pages

Le template [`client/src/app/app.html`](../../client/src/app/app.html) contient une seule ligne :

```html
<router-outlet />
```

`router-outlet` n'est pas une page. C'est une zone d'insertion pilotée par le Router.

```text
URL /admin
    ↓
Router
    ↓
<router-outlet>
    ↓
fonctionnalité Admin
```

```text
URL /shop
    ↓
Router
    ↓
<router-outlet>
    ↓
fonctionnalité Shop
```

Quelques caractères contrôlent donc tout l'affichage racine parce que la décision détaillée
se trouve dans [`app.routes.ts`](../../client/src/app/app.routes.ts). DOC-C expliquera en
profondeur la correspondance entre URL, guards, lazy loading, layouts et composants.

## 8. `app.scss` et les niveaux de styles

[`client/src/app/app.scss`](../../client/src/app/app.scss) est actuellement vide. Cela signifie
que le composant racine n'a besoin d'aucun style propre.

Il faut distinguer trois niveaux :

### 8.1 `styles.scss`

[`client/src/styles.scss`](../../client/src/styles.scss) contient les styles globaux : thème
Angular Material, primitive visuellement cachée du CDK, couleurs de surface, police, hauteur
globale et remise à zéro des marges.

### 8.2 `app.scss`

Ce fichier serait réservé aux styles du composant racine. Il ne doit pas recevoir tous les
styles du projet simplement parce qu'il est proche du bootstrap.

### 8.3 Styles des composants

Chaque page ou composant possède généralement son propre fichier SCSS. Angular associe ces
styles au composant concerné. DOC-N détaillera le design system, le responsive et Material.

## 9. `app.config.ts` : les services globaux

Une application a besoin de services disponibles dès son démarrage :

```text
Application
├── Router
├── HTTP
├── Session initiale
├── Interceptors
├── Détection des changements
└── Gestion des erreurs globales
```

FoodShop les configure dans
[`client/src/app/app.config.ts`](../../client/src/app/app.config.ts).

### 9.1 L'objet `ApplicationConfig`

```typescript
export const appConfig: ApplicationConfig = {
  providers: [
    // providers globaux
  ]
};
```

- `const` déclare une référence qui ne sera pas réassignée.
- `appConfig` est le nom exporté vers `main.ts`.
- `: ApplicationConfig` demande à TypeScript de vérifier la forme de l'objet.
- `providers` est la liste des capacités installées dans l'injecteur racine.

### 9.2 Providers réellement enregistrés

Le tableau réel est :

```typescript
providers: [
  provideBrowserGlobalErrorListeners(),
  provideZoneChangeDetection({ eventCoalescing: true }),
  provideRouter(routes),
  provideHttpClient(withInterceptors([csrfInterceptor, sessionExpirationInterceptor])),
  provideAppInitializer(() => initializeAuthSession(inject(AuthSessionCoordinator))),
]
```

| Provider | Rôle dans FoodShop |
|---|---|
| `provideBrowserGlobalErrorListeners()` | Transmet à Angular les erreurs globales du navigateur et les rejets de Promise non gérés |
| `provideZoneChangeDetection(...)` | Configure la détection de changements pilotée par Zone.js |
| `provideRouter(routes)` | Installe le Router avec les routes FoodShop |
| `provideHttpClient(...)` | Installe `HttpClient` et les interceptors fonctionnels |
| `provideAppInitializer(...)` | Lance la restauration de session pendant le bootstrap |

### 9.3 Coalescence des événements

```typescript
provideZoneChangeDetection({ eventCoalescing: true })
```

Zone.js aide Angular à savoir quand vérifier si l'interface doit être rafraîchie. La
coalescence regroupe certains événements proches afin d'éviter des cycles de détection
redondants. Le détail du rendu réactif sera abordé plus tard.

### 9.4 Router

```typescript
provideRouter(routes)
```

`routes` vient de `app.routes.ts`. Cette ligne installe le service Router pour toute
l'application et lui donne la table des routes racines.

### 9.5 HTTP et interceptors

```typescript
provideHttpClient(
  withInterceptors([csrfInterceptor, sessionExpirationInterceptor])
)
```

Cette configuration rend `HttpClient` injectable et place deux traitements autour des appels
HTTP. Leur ordre dans le tableau correspond à leur ordre d'enregistrement.

## 10. Introduction à l'injection de dépendances

Au lieu de construire manuellement un service avec `new`, une classe Angular demande la
dépendance à l'injecteur.

```mermaid
flowchart TD
    C[Composant ou service] -->|demande| I[Injecteur Angular]
    I -->|fournit| S[Instance du service]
```

Dans l'initializer, FoodShop utilise directement `inject` :

```typescript
inject(AuthSessionCoordinator)
```

Cela demande à Angular l'instance de `AuthSessionCoordinator`. Ce coordinateur est déclaré
avec `providedIn: 'root'`, donc Angular sait créer et partager une instance à l'échelle de
l'application.

L'injection facilite :

- le partage d'un service ;
- la centralisation de sa création ;
- son remplacement par un double pendant les tests ;
- la réduction du couplage entre consommateurs et construction technique.

## 11. Restaurer la session avant l'utilisation normale

### 11.1 Pourquoi restaurer la session ?

Le navigateur peut déjà posséder un cookie de session lorsqu'il recharge FoodShop. Avant de
décider si `/admin` ou `/shop` est accessible, l'application doit demander à l'API qui est
l'utilisateur actuel.

L'initializer réel est installé ainsi :

```typescript
provideAppInitializer(() =>
  initializeAuthSession(inject(AuthSessionCoordinator))
)
```

### 11.2 Le flux réel

[`auth-session.initializer.ts`](../../client/src/app/core/auth/auth-session.initializer.ts)
appelle `restoreSession()` sur le coordinateur. Celui-ci utilise `AuthApiService.me()`, qui
effectue :

```typescript
this.http.get<MeResponseDto>('/auth/me')
```

En cas de succès, l'identité est placée dans `SessionState`. En cas de `401`, la session devient
anonyme. Une panne technique est absorbée par l'initializer afin que le bootstrap puisse se
terminer, sans transformer arbitrairement cette panne en session anonyme.

### 11.3 Les trois états

[`SessionState`](../../client/src/app/core/session/session-state.ts) définit :

```typescript
export type SessionStatus = 'unknown' | 'authenticated' | 'anonymous';
```

- `unknown` : FoodShop ne sait pas encore si une session existe ;
- `authenticated` : une identité a été restaurée ou fournie après connexion ;
- `anonymous` : la vérification a confirmé l'absence de session valide.

```mermaid
flowchart TD
    B[Bootstrap] --> INIT[App initializer]
    INIT --> ME[GET /auth/me]
    ME -->|identité valide| AUTH[SessionState: authenticated]
    ME -->|HTTP 401| ANON[SessionState: anonymous]
    ME -->|erreur technique| UNKNOWN[SessionState reste unknown]
    AUTH --> G[Guards et navigation]
    ANON --> G
    UNKNOWN --> START[Bootstrap autorisé à terminer]
```

Cette phase coordonne le démarrage ; DOC-D expliquera complètement cookies, identité, logout,
guards, CSRF et expiration.

## 12. Les interceptors au démarrage

Un interceptor passe autour des requêtes effectuées avec `HttpClient` :

```mermaid
flowchart TD
    C[Composant] --> S[Service API]
    S --> I[Interceptors]
    I --> H[HttpClient]
    H --> API[API Go]
```

### 12.1 `csrfInterceptor`

[`csrf.interceptor.ts`](../../client/src/app/core/interceptors/csrf.interceptor.ts) ajoute le
token CSRF aux mutations internes qui doivent être protégées. Il ne l'envoie pas aux autres
origines et ne l'ajoute pas aux méthodes sûres.

### 12.2 `sessionExpirationInterceptor`

[`session-expiration.interceptor.ts`](../../client/src/app/core/interceptors/session-expiration.interceptor.ts)
observe les réponses `401` pertinentes. Lorsqu'une session authentifiée expire, il délègue la
déconnexion et la redirection au coordinateur prévu à cet effet.

Il laisse notamment le `401` initial de `/auth/me` au mécanisme de restauration, car la session
est encore `unknown` à ce moment-là.

## 13. Gestion globale des erreurs

FoodShop installe :

```typescript
provideBrowserGlobalErrorListeners()
```

Ce provider branche Angular sur les erreurs globales du navigateur, notamment les erreurs non
capturées et rejets de Promise non gérés.

Il faut distinguer :

- une **erreur locale**, gérée là où une opération peut échouer, par exemple un appel HTTP dans
  une page ;
- une **erreur globale**, qui a échappé aux mécanismes locaux et remonte au niveau de
  l'application.

Le provider global ne remplace pas la gestion métier locale. Il constitue un dernier niveau de
visibilité pour Angular. Le `.catch(...)` de `main.ts` reste, lui, attaché à l'échec du bootstrap.

## 14. `app.routes.ts` au démarrage

[`app.routes.ts`](../../client/src/app/app.routes.ts) exporte :

```typescript
export const routes: Routes = [
  // routes FoodShop
];
```

Le type `Routes` vient de `@angular/router`. `provideRouter(routes)` lit ensuite cette valeur.

La table racine distingue les zones Admin, Auth, Shop, commandes client et Public. Les grandes
fonctionnalités sont chargées avec `loadChildren(() => import(...))`. Le navigateur ne doit donc
pas nécessairement charger immédiatement tout le code de chaque zone.

DOC-B retient seulement cette chaîne :

```text
app.routes.ts
    ↓
provideRouter(routes)
    ↓
Router
    ↓
router-outlet
```

DOC-C détaillera l'ordre des routes, les guards, les layouts et le lazy loading.

## 15. Le proxy de développement

Les services Angular utilisent des URLs relatives, par exemple :

```typescript
this.http.get<MeResponseDto>('/auth/me')
```

Lorsque le serveur Angular de développement fonctionne sur `localhost:4200`, le fichier
[`proxy.conf.mjs`](../../client/proxy.conf.mjs) redirige les routes API vers :

```text
http://localhost:8080
```

Exemple :

```mermaid
flowchart LR
    A[Angular appelle /auth/me] --> D[Serveur de développement]
    D -->|proxy /auth| G[http://localhost:8080/auth/me]
    G --> API[API Go]
```

Le proxy couvre notamment `/auth`, `/catalog`, `/orders`, `/profile`, certaines routes `/shop`,
`/admin`, `/contact` et `/health`. Il sait aussi laisser Angular servir certaines navigations
HTML, comme la page publique `/contact`, au lieu de les envoyer à l'API.

Cette approche évite d'écrire `localhost:8080` dans chaque service. Elle conserve des URLs
same-origin du point de vue de l'application et centralise le détail propre au développement.

## 16. Pourquoi il n'y a pas de `environment.ts`

Le dépôt ne contient ni `environment.ts` ni `environment.prod.ts`. Ce n'est pas présenté ici
comme une erreur : c'est l'état et le choix architectural actuels.

FoodShop utilise :

```text
URLs API relatives
       +
proxy Angular en développement
       +
reverse proxy en production
```

En production, le navigateur continue donc d'appeler des chemins comme `/auth/me`. Le reverse
proxy de déploiement décide si la requête doit atteindre l'API ou l'application frontend.

## 17. Le trajet complet du navigateur à une page

```mermaid
flowchart TD
    U[Utilisateur] --> B[Navigateur]
    B --> I[index.html]
    I --> M[main.ts]
    M --> BOOT[bootstrapApplication]
    BOOT --> ROOT[App]
    BOOT --> CONFIG[appConfig]
    CONFIG --> ROUTER[Router]
    CONFIG --> HTTP[HttpClient]
    CONFIG --> SESSION[Initialisation session]
    CONFIG --> INTER[Interceptors]
    CONFIG --> ERROR[Gestion globale des erreurs]
    ROOT --> TEMPLATE[app.html]
    TEMPLATE --> OUTLET[router-outlet]
    ROUTER --> LAZY[Feature chargée à la demande]
    LAZY --> PAGE[Page FoodShop]
    PAGE --> OUTLET
```

En mots : le navigateur charge le document hôte, `main.ts` démarre Angular, `appConfig`
installe les capacités globales, `App` occupe `<app-root>`, puis le Router choisit la
fonctionnalité à insérer dans `router-outlet`.

## 18. Comprendre les imports

La syntaxe générale est :

```typescript
import { Nom } from 'origine';
```

### Import Angular

```typescript
import { Component } from '@angular/core';
```

Le nom de module commence par `@angular/`. Il vient du framework installé dans `node_modules`.

### Import d'une autre bibliothèque

```typescript
import { catchError, EMPTY, Observable } from 'rxjs';
```

`rxjs` est une bibliothèque externe déclarée dans `package.json`.

### Import FoodShop

```typescript
import { appConfig } from './app/app.config';
```

Le chemin relatif `./` ou `../` pointe vers un fichier du projet.

Les accolades indiquent un export nommé. Par exemple, `app.config.ts` exporte explicitement
la constante `appConfig`.

## 19. TypeScript minimal pour lire DOC-B

### `const`

```typescript
export const appConfig = ...;
```

`const` empêche de réassigner la variable. Le contenu d'un objet peut toutefois rester mutable
si rien d'autre ne l'interdit.

### `class`

```typescript
export class App {}
```

Une classe décrit une structure et des comportements. La classe `App` est vide parce que ses
métadonnées Angular suffisent ici.

### Objet

```typescript
{ eventCoalescing: true }
```

C'est un objet avec une propriété `eventCoalescing` valant `true`.

### Fonction fléchée

```typescript
() => initializeAuthSession(...)
```

C'est une fonction sans argument. Angular l'appellera au moment prévu par l'initializer.

### Type générique

```typescript
this.http.get<MeResponseDto>('/auth/me')
```

`<MeResponseDto>` indique à TypeScript la forme attendue de la réponse. Cela ne valide pas à
lui seul les données reçues pendant l'exécution.

### Promise et Observable

- `bootstrapApplication` renvoie une `Promise`, adaptée à un résultat asynchrone unique.
- La restauration de session renvoie un `Observable<void>`, issu de RxJS et composé autour de
  l'appel HTTP.

DOC-E approfondira les flux RxJS et l'état réactif.

## 20. Méthode pour lire les fichiers

### Lire `app.config.ts`

1. Lire les imports pour identifier les capacités utilisées.
2. Repérer l'objet exporté `appConfig`.
3. Trouver le tableau `providers`.
4. Prendre chaque provider séparément.
5. Rechercher son fichier lorsqu'il appartient à FoodShop.
6. Reconstituer son rôle dans le démarrage.

### Lire `app.ts`

1. Repérer le décorateur `@Component`.
2. Lire le `selector`.
3. Observer les `imports` du composant standalone.
4. Ouvrir le `templateUrl`.
5. Ouvrir le `styleUrl`.
6. Lire enfin la classe et ses membres.

### Lire `main.ts`

1. Identifier le composant racine importé.
2. Identifier la configuration importée.
3. Lire l'appel `bootstrapApplication`.
4. Vérifier comment une erreur de bootstrap est capturée.

### Lire un fichier inconnu

Commencez par répondre à quatre questions :

1. Que reçoit-il par ses imports ?
2. Qu'exporte-t-il ?
3. Qui pourrait l'appeler ?
4. Quelle responsabilité unique semble-t-il porter ?

## 21. Erreurs fréquentes du débutant

### Chercher `AppModule`

FoodShop est standalone. Son absence est normale et `bootstrapApplication` constitue le point
de démarrage.

### Penser que `index.html` contient toutes les pages

`index.html` ne contient que la structure hôte et `<app-root>`. Les pages sont des composants
choisis par Angular.

### Confondre `app.config.ts` et `app.routes.ts`

- `app.config.ts` installe les capacités globales ;
- `app.routes.ts` décrit la correspondance entre URLs et fonctionnalités.

### Prendre `router-outlet` pour une page

Il s'agit d'une zone d'insertion. La page affichée dépend de l'URL et du Router.

### Créer les services avec `new`

Les services Angular sont normalement demandés à l'injecteur avec `inject(...)` ou par une
forme d'injection compatible.

### Confondre styles globaux et styles racine

`styles.scss` s'applique globalement. `app.scss` appartient au composant `App`. Les composants
fonctionnels ont leurs propres styles.

### Écrire `localhost:8080` dans tous les services

FoodShop utilise des URLs relatives. Le proxy de développement et le reverse proxy de
production portent cette responsabilité.

### Croire qu'un refresh implique une page backend différente

Dans une SPA, le serveur peut renvoyer le même `index.html`, puis Angular interprète l'URL et
affiche la bonne route.

### Confondre dossier `modules` et `NgModule`

Le dossier organise les fonctionnalités. Il ne prouve pas l'utilisation de modules Angular.

### Supposer que l'utilisateur est anonyme dès le premier instant

La session commence à `unknown`. FoodShop vérifie `/auth/me` avant de conclure à une identité
authentifiée ou anonyme.

## 22. Exercices

Essayez de répondre sans relire immédiatement le corrigé.

### Exercice 1

Quel fichier contient l'appel qui démarre Angular ?

### Exercice 2

Quels sont les deux arguments passés à `bootstrapApplication` ?

### Exercice 3

À quoi sert `<router-outlet />` ?

### Exercice 4

Pourquoi FoodShop ne possède-t-il pas de `AppModule` ?

### Exercice 5

Dans quel fichier `HttpClient` est-il configuré globalement ?

### Exercice 6

Dessinez le chemin entre `index.html` et une page Admin.

### Exercice 7

Pourquoi l'application appelle-t-elle `/auth/me` pendant son démarrage ?

### Exercice 8

Quelle différence faites-vous entre `styles.scss` et `app.scss` ?

### Exercice 9

Comment `/auth/me` atteint-il `localhost:8080` pendant le développement ?

### Exercice 10

Classez ces imports : Angular, bibliothèque externe ou FoodShop.

```typescript
import { Component } from '@angular/core';
import { Observable } from 'rxjs';
import { routes } from './app.routes';
```

## 23. Corrigé des exercices

### Réponse 1

`client/src/main.ts` contient `bootstrapApplication(...)`.

### Réponse 2

Le composant racine `App` et la configuration globale `appConfig`.

### Réponse 3

Il réserve dans le template racine l'emplacement où le Router insère le composant correspondant
à l'URL.

### Réponse 4

FoodShop utilise l'architecture standalone d'Angular et démarre directement `App` avec
`bootstrapApplication`.

### Réponse 5

Dans `client/src/app/app.config.ts`, avec `provideHttpClient(...)`.

### Réponse 6

Une réponse possible :

```text
index.html
→ app-root
→ App
→ app.html
→ router-outlet
→ Router
→ routes Admin chargées à la demande
→ page Admin
```

### Réponse 7

Pour savoir si le navigateur possède déjà une session valide avant que les guards et les pages
ne prennent leurs décisions normales.

### Réponse 8

`styles.scss` porte les règles globales ; `app.scss` est la feuille de style du composant racine
et est actuellement vide.

### Réponse 9

Le service appelle l'URL relative `/auth/me`. Le serveur Angular applique `proxy.conf.mjs` et
redirige la requête vers l'API Go sur `http://localhost:8080/auth/me`.

### Réponse 10

- `@angular/core` : Angular ;
- `rxjs` : bibliothèque externe ;
- `./app.routes` : fichier FoodShop.

## 24. Mini quiz

### Questions

1. **QCM** — Quel fichier est la page HTML hôte ?
   - A. `app.ts`
   - B. `index.html`
   - C. `app.routes.ts`

2. **Vrai ou faux** — FoodShop démarre avec `bootstrapModule(AppModule)`.

3. **Réponse courte** — Que relie le selector `app-root` ?

4. **QCM** — Où les providers globaux sont-ils déclarés ?
   - A. `app.config.ts`
   - B. `app.scss`
   - C. `index.html`

5. **Vrai ou faux** — `router-outlet` contient lui-même la logique des pages Admin.

6. **Réponse courte** — Citez les trois états de session au démarrage.

7. **QCM** — Quel provider installe les routes ?
   - A. `provideHttpClient`
   - B. `provideRouter`
   - C. `provideZoneChangeDetection`

8. **Vrai ou faux** — En développement, chaque service doit contenir explicitement
   `http://localhost:8080`.

9. **Réponse courte** — Quel est le rôle de `provideAppInitializer` dans FoodShop ?

10. **QCM** — Où se trouve le thème global Material ?
    - A. `styles.scss`
    - B. `app.html`
    - C. `main.ts`

### Corrigé du quiz

1. **B.** `index.html` est le document hôte reçu par le navigateur.
2. **Faux.** Le projet appelle `bootstrapApplication(App, appConfig)`.
3. Il relie `<app-root>` de `index.html` au composant racine `App`.
4. **A.** `app.config.ts` regroupe les providers globaux.
5. **Faux.** Il constitue une zone d'insertion pilotée par le Router.
6. `unknown`, `authenticated` et `anonymous`.
7. **B.** `provideRouter(routes)` installe le Router.
8. **Faux.** Les services utilisent des URLs relatives et le proxy effectue la redirection.
9. Il lance la restauration de session pendant le bootstrap.
10. **A.** Le thème Material global est configuré dans `client/src/styles.scss`.

## 25. Points essentiels à retenir

1. Le navigateur commence par charger `index.html`.
2. `<app-root>` est l'hôte du composant racine Angular.
3. `main.ts` démarre Angular avec `bootstrapApplication`.
4. `App` et `appConfig` sont les deux arguments du bootstrap.
5. FoodShop est standalone et n'a pas besoin de `AppModule`.
6. `app.ts` décrit le composant racine.
7. `app.html` contient la zone `router-outlet`.
8. `app.scss` est réservé aux styles du composant racine et est actuellement vide.
9. `styles.scss` contient les styles globaux et le thème Material.
10. `app.config.ts` installe les services globaux.
11. Le Router choisit la fonctionnalité selon l'URL.
12. `HttpClient` passe par les interceptors CSRF et d'expiration de session.
13. La session démarre à `unknown` et est vérifiée par `/auth/me`.
14. Les services utilisent des URLs relatives.
15. Le proxy de développement et le reverse proxy de production relient ces URLs à l'API.

## 26. Pour continuer

DOC-C approfondira le Router, le lazy loading et les layouts. DOC-D reprendra ensuite la
session, l'authentification, les cookies, CSRF, les interceptors et les guards.

Avant de poursuivre, vous devriez pouvoir raconter oralement le trajet suivant :

```text
index.html
→ main.ts
→ bootstrapApplication
→ App + appConfig
→ restauration de session et providers
→ app.html
→ router-outlet
→ page FoodShop
```
