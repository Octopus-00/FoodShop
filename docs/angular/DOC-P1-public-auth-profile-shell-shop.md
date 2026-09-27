# DOC-P1 — Public, Auth, Profile et shell Shop

## Pourquoi ce complément

DOC-B à DOC-H expliquent le démarrage, le routing, l'authentification et les grands flux Shop.
Cet inventaire relie les fichiers secondaires qui composent l'entrée publique, les parcours de
mot de passe, le profil et la navigation Shop. Il complète ces chapitres sans les répéter.

## 1. Public et layout

[`public.routes.ts`](../../client/src/app/modules/public/public.routes.ts) place Home et Contact
sous `PublicLayout`. Le layout fournit le cadre commun et son `router-outlet`; les pages restent
responsables de leur contenu.

| Famille | Rôle | Tests |
|---|---|---|
| `layouts/public-layout/*` | cadre commun, navigation et projection de la page enfant | spec du layout |
| `public.routes.*` | association des chemins publics aux pages | contrat de routes |
| `pages/home/*` | Home, univers visuels et compte à rebours jusqu'à minuit Zurich | calcul du compte à rebours et DOM |
| `pages/contact/*` | Reactive Form, limites Unicode, consentement, pending et résultat | formulaire, accessibilité, succès/erreurs |
| `data-access/contact-api.*` | contrat `POST /contact` et types request/response | requête HTTP exacte |

`HomePage` possède une logique propre : `countdownToZurichMidnight()` calcule la durée civile
dans le fuseau attendu, et le composant met le signal à jour avec un timer qu'il nettoie dans
`ngOnDestroy`. Le template et le SCSS portent la présentation responsive de la Home.

`ContactPage` conserve huit contrôles dans un Reactive Form. Le validateur de longueur compte les
points de code Unicode avec `Array.from(value).length`; les attributs HTML ne doivent pas imposer
une autre sémantique. Après validation, `ContactApiService.sendContact()` poste le modèle et la
page expose pending, succès ou erreur. Le backend reste responsable de l'envoi réel.

## 2. Page 404 et racine technique

`core/pages/not-found/*` forme une page technique, chargée par les wildcards racine/Admin/Shop.
Sa destination de retour dépend de la session. Le routing et les règles de destination sont
détaillés dans DOC-C et DOC-D; son template, son style et sa spec appliquent les patterns page,
responsive et Router enseignés dans DOC-M/N.

## 3. Auth visible

[`auth.routes.ts`](../../client/src/app/modules/auth/auth.routes.ts) exporte quatre arbres : Login,
Forgot Password, Set Password et Reset Password. Tous utilisent le layout public; le mode de
`PasswordPage` est fourni par `data` de route.

| Fichier/famille | Responsabilité significative |
|---|---|
| `pages/login/login.ts` | formulaire, erreurs publiques, `SessionState`, destination après succès |
| `pages/forgot-password/forgot-password.ts` | demande neutre de lien et prévention du double submit |
| `pages/password/password.ts` | mode set/reset, extraction du token, policy et mutation correspondante |
| `pages/password-flow.scss` | présentation partagée des deux parcours de mot de passe |
| `core/auth/password-policy.ts` | règles frontend partagées de mot de passe |
| `core/auth/password-token-fragment.service.ts` | lit puis retire le token du fragment URL |
| `core/auth/auth-api.*` | DTO, mapping et endpoints Auth |

Le fragment protège le token d'une transmission automatique au serveur lors du chargement. Le
service d'extraction le consomme, nettoie l'URL et fournit la valeur au composant. Les specs
vérifient token absent, modes, validations, payloads et messages publics.

## 4. Profile Individual

Le parcours complet est :

```text
/shop/profile
→ SHOP_ROUTES
→ individualProfileGuard
→ ProfilePage
→ ProfileApiService GET /profile
→ mapProfile
→ IndividualProfile
→ profile.html
```

`individualProfileGuard` autorise seulement l'identité Individual appropriée et redirige les
autres selon leur destination normale. `ProfileApiService` reçoit volontairement `unknown`, puis
`mapProfile()` valide objet, chaînes, valeurs nullables et contrat avant de produire le modèle.
`ProfilePage` gère `loading`, `error`, retry et rendu des champs absents. Elle ne permet pas une
édition implicite : le code HEAD présente une lecture du profil.

Les specs se répartissent ainsi : route/guard pour l'accès, mapper pour la frontière de confiance,
service pour HTTP, page pour états et rendu. Les fichiers models sont mécaniques une fois cette
chaîne comprise.

## 5. Shell Shop

Le « shell » n'est pas un unique layout routé. Plusieurs pages composent les mêmes composants :

- `ShopHeader` assemble marque, accès panier et `ShopUserMenu` ;
- `ShopPrimaryNavigation` calcule la destination active depuis les événements Router, affiche le
  badge panier et adapte les destinations au profil ;
- `ShopUserMenu` calcule les entrées visibles, le contexte et exécute le logout coordonné ;
- `EmployeeCompanyContext` affiche/rafraîchit/sélectionne la Company d'un Employee ;
- `ShopContextService` détient liste, sélection et état de chargement ;
- `ShopStatusService` charge l'ouverture du Shop selon session et contexte ;
- `ShopSessionCoordinator` relie session, Company et panier.

### Header et navigation

`ShopHeader` est volontairement petit : ses templates/composants enfants portent le comportement.
`ShopPrimaryNavigation` transforme l'URL courante en destination active, expose la quantité du
panier et empêche une route Cart sans contexte valable. Ses tests utilisent un Router réel de test
pour vérifier état actif et destinations.

### User menu et logout

`ShopUserMenu` lit `SessionState` et `ShopContextService`. Ses `computed` déterminent profil,
commandes accessibles, libellé utilisateur et contexte Company. `logout()` empêche les doubles
actions, appelle `ShopSessionCoordinator.logout()`, puis navigue. Le coordinateur remet également
le contexte et le binding panier à zéro.

### Company et statut

`EmployeeCompanyContext.ngOnInit()` est l'unique déclencheur UI d'initialisation du contexte.
`ShopContextService` charge les Companies, maintient une sélection valide et remet son état à zéro
avec la session. `ShopStatusService` observe session/contexte, interroge son ApiService, et expose
`idle`, `loading`, `open`, `closed`, `error` ou `context-required`.

### Tests et styles

Les specs du shell couvrent inputs/outputs, Router, menus, logout, contexte, effets et changement
de session. Les SCSS gèrent desktop/mobile, sticky, drawer et navigation basse; DOC-N donne la
méthode de lecture des breakpoints, overlays, focus et reduced motion. Une spec mécanique ou un
SCSS voisin est donc compréhensible par sa famille, tandis que les TypeScript ci-dessus exigent
le flux détaillé de ce complément.

## 6. FoodShopMascot

`shared/foodshop-mascot/*` est un composant de présentation réutilisable dans l'état panier vide.
Le template contient la structure SVG, le SCSS anime ses parties et neutralise les animations
sous `prefers-reduced-motion`. La spec vérifie le rendu/accessibilité. Il ne porte ni state métier
ni appel HTTP.

## 7. Autorités

| Sujet | Frontend | Autorité finale |
|---|---|---|
| navigation visible | Router, guards, shell | backend pour les permissions |
| identité courante | `SessionState` | session backend |
| Company sélectionnée | `ShopContextService` | appartenance vérifiée par API/backend |
| panier lié | `ShopSessionCoordinator` + `CartState` | validation/checkout backend |
| Shop ouvert | `ShopStatusService` | réponse backend |
| envoi Contact | état de page | API/SMTP backend |

## 8. Ordre de lecture conseillé

Public : routes → layout → page → service → modèles → spec. Profile : route → guard → page →
service → mapper → modèle → specs. Shell : Header → Navigation → UserMenu → Context component →
Context service → Status → SessionCoordinator → tests.
