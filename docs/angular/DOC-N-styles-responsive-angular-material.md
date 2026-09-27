# DOC-N — Styles, responsive et Angular Material

## Objectif

Ce chapitre explique comment l'interface de FoodShop est réellement construite à la baseline
`b9451d536b97c2d20e228ae6da1aed3cda729942`.

```text
HTML
  ↓
classes HTML et composants Angular Material
  ↓
SCSS local + styles globaux
  ↓
media queries et états visuels
  ↓
interface affichée
```

FoodShop ne possède pas un design system autonome complet. Il combine un thème Material 3 global,
des composants Material/CDK, des variables CSS locales à certaines zones et de nombreux styles de
composants. Le code du dépôt reste l'autorité.

## 1. Inventaire réel

Le frontend suit **51 fichiers SCSS** sous `client/src` et **aucun fichier CSS source**. Leur taille
source cumulée est d'environ 147 kB. Les plus volumineux sont :

| Fichier | Taille source | Zone |
|---|---:|---|
| [`home.scss`](../../client/src/app/modules/public/pages/home/home.scss) | 9 043 octets | Home publique |
| [`catalog.scss`](../../client/src/app/modules/shop/pages/catalog/catalog.scss) | 5 543 octets | structure du Catalogue |
| [`cart.scss`](../../client/src/app/modules/shop/pages/cart/cart.scss) | 4 956 octets | panier |
| `admin-company-shop-schedule.scss` | 4 550 octets | horaires Company |
| `admin-company-detail.scss` | 4 506 octets | détail Company |

Les 51 fichiers se répartissent ainsi :

- [`styles.scss`](../../client/src/styles.scss), feuille globale déclarée dans `angular.json` ;
- [`app.scss`](../../client/src/app/app.scss), actuellement vide ;
- styles du layout Public et du layout Admin ;
- styles des pages Public, Auth, Shop et Admin ;
- styles de petits composants comme QuantityInput, ShopHeader, ProductRow ou la mascotte.

L'audit recense **97 règles `@media`**, dont deux règles `prefers-reduced-motion` et une règle liée à
la capacité `hover`. Le projet emploie Flexbox à de nombreux endroits, Grid encore plus souvent, et
adapte chaque écran selon ses besoins plutôt que d'appliquer une grille universelle.

## 2. HTML, CSS et SCSS

- **HTML** décrit la structure et le sens : titre, navigation, formulaire, tableau, bouton.
- **CSS** décrit la présentation produite pour le navigateur : dimensions, couleurs, alignement.
- **SCSS** ajoute une syntaxe de développement que le build Angular compile en CSS.

Dans [`admin-layout.html`](../../client/src/app/modules/admin/layouts/admin-layout/admin-layout.html),
la structure contient :

```html
<div class="admin-shell">
  <aside class="sidebar">...</aside>
  <main><div class="content"><router-outlet /></div></main>
</div>
```

Le fichier [`admin-layout.scss`](../../client/src/app/modules/admin/layouts/admin-layout/admin-layout.scss)
donne ensuite une présentation à `.admin-shell`, `.sidebar` et `.content`. Sous 48 rem, le menu est
repliable. À partir de 48 rem, `.admin-shell` devient une grille avec une colonne de 15 rem et le
contenu principal.

Le SCSS de FoodShop utilise peu les fonctionnalités avancées de Sass. Le nesting apparaît surtout
à l'intérieur des `@media` :

```scss
@media (min-width: 48rem) {
  .admin-shell { display: grid; }
  .menu-toggle { display: none; }
}
```

Le CSS conceptuel garde simplement la condition autour de chaque règle. Aucun `@mixin` ou
`@function` SCSS propre au projet n'est défini. Les seuls mixins constatés sont ceux importés de
Material et du CDK dans `styles.scss`.

## 3. Trois niveaux de styles

| Fichier | Portée | Responsabilité | Exemple |
|---|---|---|---|
| `styles.scss` | application entière | thème Material, body, police, primitive accessible globale | `mat.theme`, `cdk.a11y-visually-hidden` |
| `app.scss` | composant racine `App` | styles éventuels autour du root | vide à cette baseline |
| `component.scss` | template d'un composant | disposition et états de la page/composant | `admin-layout.scss`, `product-row.scss` |

`styles.scss` est déclaré dans `angular.json`; il s'applique globalement. `app.scss` est chargé par
`App`, mais ne contient actuellement aucune règle. Un fichier comme `product-row.scss` est référencé
par `styleUrl` dans le décorateur du composant et Angular utilise l'encapsulation par défaut
(`ViewEncapsulation.Emulated`). Aucun composant FoodShop ne configure `encapsulation` ou
`ViewEncapsulation` explicitement.

En pratique, Angular ajoute des attributs générés aux éléments et sélecteurs locaux pour éviter
qu'un `h2` de ProductRow ne recolore tous les `h2` de l'application. Les propriétés CSS héritables
ou les custom properties définies par un parent peuvent néanmoins traverser cette frontière.

## 4. Ce que contient réellement `styles.scss`

[`styles.scss`](../../client/src/styles.scss) accomplit six tâches :

1. `@use '@angular/material' as mat` charge l'API Sass de Material ;
2. `@use '@angular/cdk' as cdk` charge celle du CDK ;
3. `cdk.a11y-visually-hidden()` produit la classe globale `.cdk-visually-hidden` ;
4. `mat.theme(...)` crée un thème Material 3 avec les palettes Azure et Blue, Roboto et une densité
   nulle ;
5. `body` reçoit surface, couleur et police depuis les variables système Material ;
6. des règles globales garantissent la hauteur et retirent la marge navigateur.

Il définit aussi `--shop-mobile-nav-height: 4.5rem` sur `html`. Les pages Shop réutilisent cette
valeur pour réserver l'espace de la navigation mobile, parfois avec `env(safe-area-inset-bottom)`.

Ce fichier ne contient ni reset CSS complet, ni palette FoodShop générale, ni classes utilitaires
de spacing. Il faut distinguer ce qui existe des possibilités offertes par Material.

## 5. Variables CSS et couleurs

FoodShop emploie des **custom properties CSS**, pas des variables Sass `$nom` propres au projet.

- `styles.scss` définit la hauteur de navigation Shop et Material génère ses variables `--mat-sys-*`;
- `AdminLayout` définit `--admin-bg`, `--admin-surface`, `--admin-text`, `--admin-primary`, les
  couleurs d'état, rayons et ombre ;
- Home définit localement `--ink`, `--forest`, `--muted` et `--line` ;
- Catalogue définit `--catalog-sticky-height` et `--catalog-product-columns`.

Les variables Admin sont définies sur `:host`, donc les composants rendus sous le layout peuvent
les hériter. Une règle comme `color: var(--admin-danger)` reste locale au composant, mais sa valeur
vient du shell.

Une variable Sass est remplacée pendant la compilation. Une custom property reste dans le CSS et
obéit à la cascade au runtime. FoodShop utilise aussi directement de nombreux hexadécimaux, surtout
dans les pages Shop et Public. Il n'existe donc pas une palette centralisée unique à présenter comme
contrat officiel.

## 6. Typographie, polices et icônes

[`index.html`](../../client/src/index.html) charge deux ressources Google :

```html
<link href="https://fonts.googleapis.com/css2?family=Roboto:wght@300;400;500&display=swap"
      rel="stylesheet">
<link href="https://fonts.googleapis.com/icon?family=Material+Icons" rel="stylesheet">
```

`styles.scss` applique `Roboto, "Helvetica Neue", sans-serif` au body et configure aussi la
typographie Material avec Roboto. Plusieurs titres éditoriaux emploient directement `Georgia,
serif`, notamment dans Home et Admin.

La police **Material Icons est chargée**, mais aucun `MatIconModule`, `<mat-icon>` ou élément
`.material-icons` n'est utilisé dans les sources de cette baseline. Les icônes visibles de catégories
et la mascotte proviennent d'assets SVG, pas de `mat-icon`.

Le navigateur dépend du service Google Fonts pour récupérer les feuilles distantes. Une exécution
hors ligne ou une Content Security Policy restrictive peut empêcher ce chargement et activer les
fallbacks. Le build production tente aussi d'inliner les fonts : sans réseau, il échoue avant même
la vérification des budgets.

## 7. Angular Material dans FoodShop

Angular fournit le framework applicatif. Angular Material fournit des composants UI Angular déjà
comportementaux et thémables. À cette baseline :

- Angular Core : `^20.3.0` ;
- Angular Material : `^20.2.14` ;
- Angular CDK : `^20.2.14`.

Cette différence mineure est une information d'inventaire; l'audit n'établit pas qu'elle cause un
bug.

### Inventaire Material de production

| Module/API | Usage | Rôle | Exemple |
|---|---:|---|---|
| `MatButtonModule` | 42 fichiers TS | boutons flat/stroked et liens boutons | presque toutes les pages |
| `MatInputModule` | 10 | directive `matInput` | formulaires Auth/Admin/Catalogue |
| `MatProgressSpinnerModule` | 8 | `mat-spinner` | chargements Shop et Auth |
| `MatSelectModule` | 5 | `mat-select`, `mat-option` | filtres et formulaires |
| `MatFormFieldModule` | 4 | conteneur champ, label, hint, error | Login, Password, Catalogue, Promotions |
| `MatSidenavModule` | 1 | container/drawer/contenu | catégories mobiles du Catalogue |
| `MatDrawer` | 1 | accès programmatique au drawer | page Catalogue |
| `MatMenuModule` | 1 | menu utilisateur | `ShopUserMenu` |
| `MatMenuTrigger` | 1 | ouverture/fermeture du menu | `ShopUserMenu` |
| `MatDividerModule` | 1 | séparateurs du menu | `ShopUserMenu` |

Dans un composant standalone, le module apparaît dans `imports`, puis ses directives sont
disponibles dans le template. `AdminLayout` importe par exemple `MatButtonModule`, puis utilise :

```html
<button mat-stroked-button type="button" [disabled]="logoutPending()">
  SE DÉCONNECTER
</button>
```

Un champ Material courant combine :

```html
<mat-form-field>
  <mat-label>Rechercher</mat-label>
  <input matInput ...>
  <mat-error>Valeur invalide</mat-error>
</mat-form-field>
```

`mat-form-field` gère le conteneur et les états visuels, `mat-label` donne le libellé, et `matInput`
adapte l'input natif au composant. Le Reactive Form et les règles métier restent dans TypeScript.

Les boutons utilisent surtout `mat-flat-button` pour une action principale et
`mat-stroked-button` pour une action secondaire. `type="submit"` soumet un formulaire;
`type="button"` évite un submit accidentel. `[disabled]` lie l'état d'attente ou d'invalidité.
Les boutons dont le texte ne suffit pas à décrire la cible utilisent un `aria-label` contextualisé.

FoodShop ne fait pas appel à `MatDialog`. Le grand viewer produit utilise **CDK Dialog** et de
nombreuses confirmations Admin sont construites dans le template avec overlay CSS + primitives
d'accessibilité CDK.

## 8. Angular CDK : primitives de comportement

Le Component Dev Kit fournit des comportements de bas niveau sans imposer toute l'apparence
Material.

| API CDK | Zone | Responsabilité | Exemple |
|---|---|---|---|
| `A11yModule` / `CdkTrapFocus` | dialogs Admin | conserver le focus dans la modale | Stock, Taxonomy, Company |
| `cdkFocusInitial` | dialogs Admin | choisir le premier focus | boutons Annuler, premier champ |
| `cdk.a11y-visually-hidden()` | global | rendre du texte lisible aux technologies d'assistance | actions de tableaux, prix |
| `Dialog`, `DialogRef`, `DIALOG_DATA` | viewer produit | overlay, données et fermeture | ProductImageViewer |
| `Overlay` | Catalogue | stratégie de blocage du scroll du drawer | CatalogPage |

Le viewer suit ce flux :

```text
ProductRow
  → Dialog.open(ProductImageViewer)
  → overlay CDK + backdrop + focus trap
  → image et bouton Fermer
  → DialogRef.close()
```

Son SCSS dimensionne la surface, garde l'image en `object-fit: contain` et laisse le CDK gérer
l'overlay, le focus et le blocage du scroll.

## 9. Responsive : une stratégie mixte

Responsive signifie que la même information reste utilisable quand l'espace change. FoodShop ne
peut pas être qualifié globalement de mobile-first ou desktop-first :

- `AdminLayout` et Cart posent une base mobile, puis enrichissent à `min-width: 48rem` ;
- Home part d'une composition large et la simplifie avec plusieurs `max-width` ;
- Products masque la table au-dessous de `63.99rem` et affiche des cards ;
- Companies affiche les cards par défaut, puis la table à `min-width: 68rem`.

La méthode dépend du composant. Les seuils ne représentent pas une liste officielle de tailles
d'appareils; ils marquent les points où une disposition particulière ne fonctionne plus.

### Breakpoints exacts recensés

| Valeur | Fichiers représentatifs | Usage général |
|---|---|---|
| 22, 23, 24 rem | Profile, Home, Claims, Products, détails Admin | très petits écrans, padding/actions |
| 30, 32 rem | Stock History et dix pages Shop | navigation mobile, colonnes compactes |
| 35, 36, 37, 38 rem | User/Claim/Companies/Seller Admin | formulaires et en-têtes étroits |
| 39.99 et 40 rem | Home, PublicLayout, Contact, Product Import | passage mobile/public |
| 42, 43, 44 rem | créations Admin, Promotions, Users, Profile | grids et contrôles |
| 47.99 rem | douze fichiers surtout Admin | tables en cards et formulaires compacts |
| 48 rem | quinze fichiers | layouts larges, panier en grille, ProductRow |
| 60 et 62 rem | créations Products/User | formulaires larges |
| 63.99 et 64 rem | Home, Products, Users, Catalogue | grille/table large |
| 68 rem | Companies | cards vers table |
| 69.99 et 70 rem | Claims, Stock, Promotions, History, Users | tables/cards Admin |
| 75 rem | Dashboard | grille dashboard large |
| 360, 390 px | écrans Admin très étroits, Orders Shop | actions et plages horaires |
| 560, 600 px | Taxonomy et exceptions/calendriers | dialogs et grilles |
| 900 px | calendriers Admin, Taxonomy, Orders Shop | réorganisation intermédiaire |
| `prefers-reduced-motion: reduce` | Home, mascotte | neutraliser mouvement ou animation |
| `hover: hover` | viewer produit | effet réservé aux dispositifs avec hover |

Les valeurs `47.99/48` et `63.99/64` forment des frontières complémentaires sans chevauchement.
Les valeurs en pixels appartiennent surtout à quelques pages Admin historiques; l'inventaire les
montre sans prétendre les uniformiser.

## 10. Responsive par zone

### Admin

- **AdminLayout** : menu repliable au format étroit; grille sidebar + contenu à partir de 48 rem.
- **Dashboard** : cards et table transformée en lignes compactes sous 47.99 rem; grande grille à
  partir de 75 rem.
- **Orders** : table avec `overflow-x:auto` en large; sous 47.99 rem, `thead` est visuellement masqué
  et chaque `tr` devient une card Grid dont les `td::before` lisent `data-label`.
- **Products** : table desktop au-dessus de 63.99 rem, cards mobiles au-dessous; filtres empilés
  sous 47.99 rem.
- **Claims** : table transformée en cards sous 69.99 rem; le numéro et le statut occupent la
  première ligne.

Toutes les tables ne suivent pas le même mécanisme. Certaines conservent un wrapper à défilement
horizontal; d'autres changent vraiment `table`, `tbody`, `tr` et `td` en blocs/cards; quelques pages
possèdent deux présentations `.desktop` et `.mobile`.

### Shop

- **Catalogue** : en-tête de recherche sticky, catégories latérales en large, drawer plein écran en
  mobile, nombre de colonnes produit piloté par custom property.
- **ProductRow** : image compacte en `object-fit: cover`, colonnes enrichies à 48 puis 64 rem.
- **Cart** : lignes empilées par défaut; à 48 rem, grille alignée avec un en-tête de colonnes et
  résumé plus structuré.
- **ShopHeader/navigation** : header compact sous 32 rem et navigation primaire fixée en bas sur
  mobile, avec hauteur globale et safe area.

### Public et Auth

- **Home** : hero et sections multi-colonnes en large; une colonne sous 47.99 rem; bandeau et
  navigation réorganisés sous 39.99 rem; actions empilées sous 23 rem.
- **Contact** : largeur du formulaire et grille de champs évoluent à 40 rem.
- **Login/Password** : composition large à partir de 48 rem.
- **PublicLayout** : footer réorganisé à partir de 40 rem.

## 11. Grid, Flexbox, alignement et positionnement

`display:flex` convient à une rangée souple : actions, header, badges. `display:grid` convient aux
colonnes régulières : dashboard, formulaires, lignes de panier. `gap` crée l'espace entre enfants
sans ajouter des marges particulières à chacun.

- `align-items` règle l'alignement sur l'axe transversal ;
- `justify-content` distribue l'espace sur l'axe principal ;
- `minmax(0, 1fr)` autorise une colonne à rétrécir sans provoquer un overflow par son contenu ;
- `flex-wrap: wrap` fait passer les actions à la ligne quand l'espace manque.

Les positionnements observés ont des rôles précis :

- `sticky` garde le gate ou l'en-tête Catalogue visible pendant le scroll ;
- `fixed` couvre le viewport pour les backdrops Admin ou fixe la navigation Shop mobile ;
- `absolute` place des éléments décoratifs de Home et certains éléments d'overlay ;
- `relative` crée leur repère de positionnement.

## 12. Images produits et assets

ProductRow place l'image dans un cadre de taille contrôlée avec `width`/`height: 100%` et
`object-fit: cover` : l'image remplit la vignette, quitte à rogner légèrement. Le panier suit le même
principe. CategoryNavigation et le viewer utilisent `contain` pour montrer l'asset entier.

Le viewer limite l'image à la surface disponible du viewport, préserve son ratio et affiche une
erreur neutre si elle ne charge pas. Les templates donnent aux images produits un `alt` dérivé du
nom. Le logo de facture utilise `alt="Logo du vendeur"`. Les éléments décoratifs doivent rester
identifiables comme tels par leur markup; la présence d'une image ne remplace pas un texte utile.

## 13. États visuels

| État | Présentation réelle | Exemple |
|---|---|---|
| loading | `mat-spinner`, texte `role=status`, contrôles disabled | Catalogue, Profile, pages Invoice |
| empty | bloc centré, texte explicite, parfois mascotte | panier vide, listes Admin |
| error | couleur danger, bordure, `role=alert`, bouton Réessayer | Claims, Stock, Contact |
| success | texte/panneau vert et `role=status` selon la page | formulaires Admin |
| active/selected | classe `.active`/`.selected` ou `aria-pressed=true` | sidebar, catégories, audience |
| disabled | attribut natif/Material, apparence atténuée | submit en cours ou formulaire invalide |
| warning/critical | orange/rouge local + texte métier | stock critique, confirmations |

Les statuts métier deviennent des classes dans le template, puis des badges colorés. Orders utilise
par exemple `.status.pending`, `.status.delivered` et `.status.cancelled`; Claims emploie
`.status-open`, `.status-accepted`, `.status-refused`. La couleur accompagne toujours un texte : elle
ne constitue pas une signification universelle ou suffisante seule.

Les quatre états de données doivent rester distincts :

```text
loading : la réponse n'est pas encore connue
empty   : la réponse est valide mais sans élément
error   : le chargement ou l'action a échoué
success : l'action ou le chargement a abouti
```

Aucun composant de type skeleton n'est recensé : les chargements utilisent un spinner, un texte ou
un état désactivé selon la page.

## 14. Accessibilité dans l'interface

Une interface accessible doit rester compréhensible au clavier, au lecteur d'écran et sans se fier
uniquement à la couleur.

Les pratiques visibles dans FoodShop incluent :

- `label` natif ou `mat-label` pour les champs ;
- `aria-label` pour navigation, pagination, boutons contextualisés et liens PDF ;
- `aria-labelledby` et `aria-describedby` pour dialogs et sections ;
- `role="alert"` pour une erreur et `role="status"` pour une information non bloquante ;
- `.cdk-visually-hidden` pour un texte utile sans encombrement visuel ;
- `cdkTrapFocus`, `cdkFocusInitial`, focus restauré et fermeture par `Escape` ;
- styles `:focus-visible` avec outline contrasté ;
- interactions Enter/Space laissées aux vrais boutons et liens natifs.

Un bouton uniquement visuel a besoin d'un nom accessible. Le bouton de panier du ShopHeader possède
par exemple un `aria-label` qui inclut son état. Le viewer donne « Fermer l'image » à son bouton.

Les tests de `product-image-viewer.spec.ts`, `shop-header.spec.ts`, `quantity-input.spec.ts` et de
plusieurs dialogs Admin vérifient ces attributs, le focus initial, le trap et le retour du focus.

### Reduced motion

La mascotte possède une animation `@keyframes mascot-head-shake`. Une media query
`prefers-reduced-motion: reduce` la désactive. Home neutralise aussi les transformations décoratives
de ses labels. Il ne s'agit pas d'un mode général pour chaque transition, mais de deux adaptations
réellement présentes. L'audit ne relève par ailleurs aucune déclaration CSS `transition` dans les
SCSS suivis.

## 15. Angular conditionnel et CSS

Un `@if` Angular retire ou ajoute réellement une branche du DOM :

```html
@if (error()) { <p role="alert">...</p> }
```

Une règle `display:none` garde normalement l'élément dans le DOM mais ne l'affiche pas. FoodShop
utilise les deux selon le besoin : `@if` pour les données et permissions; CSS pour basculer des
présentations responsive ou ouvrir le menu Admin.

CSS ne protège aucune permission. Masquer un bouton avec `display:none` ne bloque ni une requête
HTTP construite à la main ni un utilisateur qui modifie la feuille de style. Les guards, le rendu
conditionnel et surtout l'autorisation backend restent responsables de la sécurité.

## 16. Thème Material et overrides

FoodShop utilise un **thème Material 3 personnalisé via `mat.theme`**, pas un thème précompilé ajouté
dans `angular.json`. Les composants locaux ajoutent ensuite leur propre CSS autour des composants
Material : largeur de `mat-form-field`, couleur d'une action dangereuse, disposition des boutons.

Il n'existe aucun `::ng-deep` dans les SCSS. Les overrides restent donc dans la portée normale du
composant ou passent par les variables du thème global. Quelques `!important` sont présents pour des
cas ciblés : bordure invalide, action dangereuse, valeurs de table mobile ou bouton Taxonomy. Ils
répondent à la cascade existante; leur présence ne signifie pas automatiquement qu'ils sont bons ou
mauvais.

Les variables Admin réduisent déjà une partie de la duplication. D'autres motifs se répètent : cards
blanches, backdrops fixes, focus outline, panels d'état. Une abstraction future devrait partir d'un
besoin stable partagé, pas du seul fait que deux déclarations se ressemblent aujourd'hui.

## 17. Budgets CSS

[`angular.json`](../../client/angular.json) fixe en production :

| Budget | Warning | Erreur |
|---|---:|---:|
| bundle initial | 500 kB | 1 MB |
| style d'un composant (`anyComponentStyle`) | 4 kB | 8 kB |

Le build réel de cette baseline réussit avec un bundle initial de **407,21 kB**, mais émet deux
warnings :

- `catalog.scss` : **4,44 kB compilés**, soit 439 octets au-dessus du warning ;
- `home.scss` : **7,80 kB compilés**, soit 3,80 kB au-dessus du warning.

La taille source du fichier et la taille évaluée par Angular après compilation ne sont pas la même
mesure. `catalog.scss` organise l'en-tête sticky, le drawer mobile, les colonnes, les états et les
breakpoints Catalogue. `home.scss` porte une page éditoriale complète avec header, hero, illustration,
bénéfices, étapes, univers, service, CTA et quatre niveaux responsive.

Un warning n'arrête pas le build. Dépasser 8 kB pour un style de composant provoquerait en revanche
une erreur selon cette configuration. Augmenter le budget masquerait le signal; il faut d'abord
comprendre ce que contient le fichier. Ce chapitre ne modifie ni les fichiers ni les seuils.

## 18. Tableau des principaux styles

| Fichier | Zone | Responsabilité | Responsive | Material/CDK | Warning |
|---|---|---|---|---|---|
| `styles.scss` | global | thème, body, police, visually hidden | hauteur nav mobile | thème + CDK | non |
| `app.scss` | root | actuellement aucune règle | non | non | non |
| `public-layout.scss` | Public | header/footer public | 40 rem | boutons dans enfants | non |
| `home.scss` | Public | landing page complète | 63.99, 47.99, 39.99, 23 rem | boutons | **oui** |
| `admin-layout.scss` | Admin | variables, navigation, shell | 48 rem | bouton | non |
| `admin-orders.scss` | Admin | filtres, table/cards, badges | 47.99 rem | form fields, boutons | non |
| `admin-products.scss` | Admin | filtres, table/cards, dialogs | 63.99, 47.99, 24 rem | select, boutons, trap | non |
| `admin-claims.scss` | Admin | filtres, table/cards, statuts | 69.99, 47.99, 23 rem | boutons | non |
| `catalog.scss` | Shop | sticky, drawer, grille Catalogue | 32, 48, 64 rem | sidenav, spinner | **oui** |
| `product-row.scss` | Shop | image, prix, quantité, colonnes | 48, 64 rem | boutons/CDK Dialog | non |
| `cart.scss` | Shop | lignes, résumé, empty state | 48, 32 rem | boutons | non |
| `product-image-viewer.scss` | Shop | viewer responsive | hover | CDK Dialog | non |

## 19. Architecture visuelle globale

```text
                         styles.scss
                thème Material + body + CDK a11y
                              │
                              ▼
                         Application
                              │
             ┌────────────────┼────────────────┐
             ▼                ▼                ▼
           Public            Shop             Admin
      PublicLayout SCSS   shell/pages SCSS  AdminLayout SCSS
             │                │                │
             ▼                ▼                ▼
       Home/Auth/Contact   Catalogue/Cart    pages Admin
          SCSS local         SCSS local       SCSS local
                              │                │
                         Material + CDK   Material + CDK a11y
```

Material ne réalise pas toute la mise en page. Il fournit boutons, champs, select, spinner, menu et
drawer. Les grilles, cards, tables responsive, couleurs métier et espaces viennent des SCSS FoodShop.

## 20. Comment lire un fichier SCSS

1. Retrouver le template associé grâce au même nom de dossier.
2. Repérer la classe racine ou `:host`.
3. Lire d'abord les règles de layout : `display`, colonnes, largeur, position.
4. Suivre les classes enfants visibles dans le HTML.
5. Chercher les custom properties et leur parent d'origine.
6. Repérer les états : `.active`, `.error`, `[aria-invalid=true]`.
7. Repérer les sélecteurs Material comme `mat-form-field`.
8. Lire chaque `@media` et comparer ce qu'elle remplace.
9. Vérifier focus, reduced motion et overflow.
10. Comparer enfin les présentations large et étroite dans le navigateur.

### Relier HTML et SCSS

Dans Admin Orders :

```html
<div class="table-wrap">
  <table>...</table>
</div>
```

Le SCSS donne d'abord `overflow-x:auto` au wrapper. Sous 47.99 rem, il retire ce scroll, transforme
les lignes en Grid et utilise les attributs `data-label` des cellules. Pour comprendre le résultat,
il faut donc suivre `.table-wrap`, `table`, `tr`, `td` et le bloc `@media`.

### Analyser une adaptation responsive

1. Lire la disposition sans `@media`.
2. Trouver la condition `min-width` ou `max-width`.
3. Identifier la propriété qui change réellement.
4. Comparer le nombre de colonnes, les displays et l'overflow.
5. Vérifier si l'ordre DOM reste logique pour le clavier et le lecteur d'écran.

## 21. Tests et styles

Les tests Angular vérifient surtout le contrat DOM plutôt que des pixels exacts : classe présente,
élément visible dans le DOM, label accessible, attribut `aria-*`, bouton disabled ou focus restauré.

Exemples :

- `admin-layout.spec.ts` vérifie la classe `.is-open` du menu ;
- `category-navigation.spec.ts` vérifie `.selected` ;
- `product-row.spec.ts` vérifie `.product-unavailable` ;
- `admin-claims.spec.ts` vérifie `.status-open` et les destinations ;
- `product-image-viewer.spec.ts` vérifie focus trap, scroll block et retour du focus.

Il n'existe pas de vraie suite automatisée qui redimensionne le viewport à chaque breakpoint et
compare la mise en page. Les media queries sont surtout validées par build, revue du CSS, tests DOM
structurels et validation navigateur réelle. Un test de classe ne prouve pas à lui seul la couleur
ou la position calculée.

## 22. Pièges fréquents pour un débutant

1. Modifier `styles.scss` pour résoudre un problème purement local.
2. Chercher le style dans la page parente alors qu'il appartient à un composant enfant.
3. Confondre le SCSS source et le CSS compilé livré au navigateur.
4. Lire uniquement la règle normale et oublier le `@media` qui la remplace.
5. Croire que Material construit les grids et cards FoodShop.
6. Confondre Material, bibliothèque visuelle, et CDK, primitives de comportement.
7. Utiliser CSS pour masquer une action interdite et croire la permission sécurisée.
8. Oublier un nom accessible sur un bouton sans texte suffisant.
9. Confondre `display:none` avec `@if`, qui retire la branche du DOM.
10. Augmenter un budget pour faire disparaître un warning sans analyser le fichier.
11. Valider seulement le desktop et oublier les seuils étroits.
12. Employer un chemin absolu de machine pour un asset au lieu d'une URL servie par Angular.
13. Ajouter `!important` avant de comprendre la cascade et la portée.
14. Copier une couleur locale en la présentant ensuite comme palette officielle.
15. Oublier que les Google Fonts dépendent du réseau et de la CSP.

## 23. Exercices

### Questions

1. Quel fichier crée le thème Material global ?
2. Pourquoi `app.scss` et `styles.scss` n'ont-ils pas la même portée ?
3. Retrouver le breakpoint qui transforme AdminLayout en deux colonnes.
4. Dans Admin Orders, comment une cellule retrouve-t-elle son libellé en mode card ?
5. Retrouver l'import nécessaire à `mat-stroked-button` dans AdminLayout.
6. Expliquer les trois rôles de `mat-form-field`, `mat-label` et `matInput`.
7. Pourquoi le Catalogue utilise-t-il un drawer Material et un `Overlay` CDK ?
8. Retrouver une image en `object-fit: cover` et une autre en `contain`.
9. Donner un exemple de classe CSS testée par Jasmine.
10. Pourquoi la police Material Icons chargée ne prouve-t-elle pas l'usage de `mat-icon` ?
11. Expliquer le warning de `home.scss` sans le confondre avec un échec.
12. Comparer le responsive de Products et Companies.
13. Retrouver un bouton dont le `aria-label` dépend d'une donnée métier.
14. Pourquoi `.cdk-visually-hidden` est-il global ?
15. Pourquoi cacher un bouton Admin en CSS ne sécurise-t-il pas l'endpoint ?

### Corrigé

1. `client/src/styles.scss`, avec `mat.theme(...)`.
2. Le premier est lié au composant racine; le second est déclaré globalement dans `angular.json`.
3. `@media (min-width: 48rem)` dans `admin-layout.scss`.
4. `td::before { content: attr(data-label) }` sous 47.99 rem.
5. `MatButtonModule` importé depuis `@angular/material/button` et placé dans `imports`.
6. Le conteneur gère l'apparence/état, le label nomme le champ et `matInput` adapte l'input natif.
7. Le drawer fournit le panneau responsive; `Overlay.scrollStrategies.block()` contrôle le scroll.
8. ProductRow/Cart utilisent `cover`; viewer et CategoryNavigation utilisent `contain`.
9. `.is-open`, `.selected`, `.product-unavailable` ou `.status-open`.
10. Aucun `MatIconModule`, `<mat-icon>` ou `.material-icons` n'est présent à cette baseline.
11. Son CSS compilé vaut 7,80 kB, au-dessus du warning 4 kB mais sous l'erreur 8 kB; le build passe.
12. Products part de la table et passe aux cards sous 63.99 rem; Companies part des cards et active
    la table à partir de 68 rem.
13. Le bouton de panier du ShopHeader ou les boutons Modifier/Supprimer d'une exception datée.
14. Le mixin CDK est inclus dans `styles.scss` afin que la classe soit disponible dans tous les
    templates.
15. Le DOM et le CSS sont contrôlables par l'utilisateur; l'API doit refaire l'autorisation.

## 24. Quiz

1. **SCSS est-il envoyé tel quel au navigateur ?** Non. Angular le compile en CSS.
2. **Un style local peut-il lire `--admin-primary` défini par le layout ?** Oui, les custom
   properties sont héritées dans l'arbre rendu.
3. **FoodShop désactive-t-il l'encapsulation Angular ?** Non, aucune configuration spécifique n'est
   présente.
4. **Material et CDK sont-ils synonymes ?** Non. Material fournit des composants visuels; le CDK
   fournit des primitives.
5. **FoodShop utilise-t-il MatDialog ?** Non. Le viewer utilise CDK Dialog et les dialogs Admin sont
   majoritairement dans les templates.
6. **La présence du lien Google Material Icons implique-t-elle des `mat-icon` ?** Non; aucun usage
   n'est recensé.
7. **`max-width: 47.99rem` signifie-t-il “tous les téléphones” ?** Non. Il marque un besoin de layout
   dans ces composants.
8. **FoodShop est-il entièrement mobile-first ?** Non. Les stratégies sont mixtes.
9. **Grid et Flexbox s'excluent-ils ?** Non. Une page utilise souvent Grid pour la structure et Flex
   pour les actions.
10. **`display:none` garantit-il une permission ?** Non, ce n'est qu'une présentation.
11. **Un warning de budget fait-il toujours échouer `ng build` ?** Non. Le seuil error est distinct.
12. **Pourquoi `minmax(0,1fr)` est-il utile ?** Il permet à une colonne de rétrécir malgré un contenu
    long et limite les overflows.
13. **Une couleur de badge suffit-elle à transmettre un statut ?** Non. FoodShop affiche aussi un
    libellé.
14. **`prefers-reduced-motion` est-il présent ?** Oui, pour Home et la mascotte.
15. **Les tests unitaires prouvent-ils les pixels à 390 px ?** Non. Ils vérifient surtout DOM,
    classes et accessibilité; la validation viewport reste complémentaire.

## 25. Travaux pratiques guidés

### TP 1 — Suivre Catalogue de l'HTML au breakpoint

1. Ouvrir [`catalog.html`](../../client/src/app/modules/shop/pages/catalog/catalog.html).
2. Repérer le header de recherche, le drawer et la zone produit.
3. Ouvrir [`catalog.scss`](../../client/src/app/modules/shop/pages/catalog/catalog.scss).
4. Retrouver `--catalog-sticky-height`, les règles `position: sticky` et la règle mobile à 32 rem.
5. Comparer les colonnes à 48 et 64 rem.
6. Ouvrir `catalog.ts` et retrouver `MatSidenavModule`, `MatDrawer` et `Overlay`.
7. Expliquer sur une feuille ce que CSS gère et ce que Material/CDK gère.

**Résultat attendu :** l'étudiant relie structure, drawer, blocage du scroll, sticky header et
colonnes sans attribuer tout le comportement à Material.

### TP 2 — Analyser Admin Orders large et étroit

1. Ouvrir `admin-orders.html` et repérer `.table-wrap`, les `data-label` et les badges.
2. Lire les règles normales de `admin-orders.scss` jusqu'à la première media query.
3. Dessiner la table large avec sa largeur minimale de 61 rem.
4. Lire `@media (max-width:47.99rem)`.
5. Dessiner la card mobile et expliquer `td::before`.
6. Vérifier les tests qui inspectent `.status.pending` et les liens.
7. Noter ce qui nécessite encore une revue navigateur à 320/390 px.

**Résultat attendu :** l'étudiant sait expliquer le passage table → cards et la conservation des
libellés.

### TP 3 — Suivre un composant Material/CDK accessible

1. Ouvrir `product-row.ts` et retrouver `Dialog`/`DialogRef`.
2. Ouvrir le template et repérer le déclencheur d'image et son nom accessible.
3. Ouvrir `product-image-viewer.ts/html/scss`.
4. Identifier `DIALOG_DATA`, le bouton Fermer, l'`alt` et `object-fit: contain`.
5. Lire `product-image-viewer.spec.ts` : focus initial, trap, `Escape`, backdrop, scroll et retour.
6. Classer chaque responsabilité : Angular, CDK, HTML accessible ou SCSS.

**Résultat attendu :** l'étudiant distingue l'overlay comportemental de son apparence locale.

## 26. Fiche finale — vingt points à retenir

1. `styles.scss` est global; les `*.scss` de composants sont encapsulés par défaut.
2. `app.scss` est vide et n'est pas une seconde feuille globale.
3. FoodShop suit 51 fichiers SCSS et aucun CSS source.
4. Le thème global est Material 3 via `mat.theme`.
5. Les pages ajoutent leur propre mise en page autour de Material.
6. Le CDK fournit focus, overlay, dialog et texte visuellement masqué.
7. FoodShop n'utilise pas `MatDialog` à cette baseline.
8. Roboto et Material Icons sont chargés depuis Google Fonts.
9. La police Material Icons est chargée sans usage `mat-icon` constaté.
10. Les variables Admin vivent sur `AdminLayout :host` et sont héritées.
11. Les couleurs ne forment pas toutes une palette centralisée unique.
12. La stratégie responsive est mixte, composant par composant.
13. Les 97 media queries incluent reduced motion et hover.
14. Les tables Admin utilisent scroll horizontal, cards ou doubles présentations selon la page.
15. `object-fit: cover` sert les vignettes; `contain` sert les images à montrer entièrement.
16. Les statuts gardent un texte et ne reposent pas seulement sur la couleur.
17. `@if` agit sur le DOM; CSS agit sur la présentation.
18. CSS ne garantit jamais une permission métier.
19. Les budgets actuels avertissent à 4 kB et échouent à 8 kB par style de composant.
20. Catalogue et Home dépassent le warning, mais le build production de la baseline réussit.
