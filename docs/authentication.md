# Cycle d'authentification FoodShop

FoodShop utilise des sessions serveur stockées dans PostgreSQL, sans JWT. Ce
document décrit la connexion, la lecture de l'identité, la protection CSRF des
opérations mutantes et la déconnexion.

## Vue d'ensemble

### Login

```text
Browser
  │ POST /auth/login
  ▼
Auth Handler
  │ Authenticate
  ▼
Auth Service
  │ vérification Argon2id et compte actif
  ▼
Session Service
  ├─ génère un secret de session
  ├─ génère un secret CSRF indépendant
  └─ SHA-256 des octets bruts ───────► PostgreSQL
                                        ├─ sessions.token_hash
                                        └─ sessions.csrf_token_hash
  │
  ▼
Response 200
  ├─ cookie session HttpOnly
  └─ cookie CSRF non-HttpOnly
```

### Mutation authentifiée

```text
Angular
  ├─ cookie session envoyé automatiquement
  └─ X-CSRF-Token lu depuis le cookie CSRF
          │
          ▼
RequireMutationAuthentication
          │
          ▼
ValidateWithCSRF
  session valide → CSRF valide → Touch
          │
          ▼
Identity dans le contexte → Handler
```

### Logout

```text
POST /auth/logout
  ├─ cookie session
  └─ X-CSRF-Token
          │
          ▼
RevokeWithCSRF
  session connue → CSRF valide → revoke
          │
          ▼
revoked_at renseigné
          │
          ▼
204 + suppression des deux cookies
          │
          ▼
ancien cookie sur GET /auth/me → 401 Unauthorized
```

## POST /auth/login : ouvrir une session

Le handler valide le JSON `email` et `password`. Le repository recherche
l'utilisateur, puis `auth.Service.Authenticate` vérifie avec Argon2id le mot de
passe et exige un compte actif. Utilisateur absent, mot de passe incorrect et
compte inactif partagent `401 invalid_credentials`.

Après authentification, `sessions.Service.Create` génère avec `crypto/rand` deux
secrets indépendants de 32 octets : session et CSRF. Il stocke leurs empreintes
SHA-256 dans PostgreSQL. Seulement après la persistance réussie, le handler émet
les deux cookies et écrit 200.

La session commence avec `created_at = last_seen_at`, `revoked_at = NULL` et
`expires_at = created_at + 8 heures`. Son inactivité maximale est de 30 minutes.
Les secrets utilisent Base64URL Raw, sans padding, pour leur transport.

Le JSON contient uniquement `user`, avec `id`, `email`, `first_name`,
`last_name`, `role` et `customer_type`. Il ne contient aucun token, mot de passe,
hash ou expiration. La réponse porte `Cache-Control: no-store`.

## Cookies

| Attribut | Session, production | CSRF, production |
|---|---|---|
| Nom | `__Host-foodshop_session` | `__Host-foodshop_csrf` |
| `HttpOnly` | `true` | `false` |
| `Secure` | `true` | `true` |
| `SameSite` | `Lax` | `Lax` |
| `Path` | `/` | `/` |
| `Domain` | absent | absent |
| `Expires` | expiration de la session | même expiration |

Le cookie session est HttpOnly afin que JavaScript ne lise pas le secret
d'authentification. Le cookie CSRF ne l'est pas : Angular doit lire sa valeur et
la recopier dans `X-CSRF-Token`.

Le préfixe `__Host-` exige `Secure`, `Path=/` et aucun `Domain`. En mode
`CookieConfig{LocalHTTP: true}`, les noms deviennent `foodshop_session` et
`foodshop_csrf`, avec `Secure=false`. Les autres attributs restent identiques.
`SameSite=Lax` est une défense complémentaire et ne remplace pas le contrôle CSRF.

## Navigateur, API et PostgreSQL

```text
Navigateur                         API Go                       PostgreSQL
-----------                       ------                       ----------
secret session brut ─────────────► décodage Base64URL ──┐
                                                        ├─ SHA-256 ──► token_hash
secret CSRF brut ────────────────► décodage Base64URL ──┘            ► csrf_token_hash

cookie session automatique ─────► recherche de session par hash
X-CSRF-Token explicite ──────────► comparaison constante avec csrf_token_hash
```

PostgreSQL ne conserve jamais les secrets bruts. `sessions.token_hash` et
`sessions.csrf_token_hash` contiennent chacun le SHA-256 des octets bruts du
secret correspondant. Le hash ne porte pas sur le texte Base64URL.

Le décodage exige une représentation Base64URL Raw canonique : taille et alphabet
exacts, aucun padding, aucune normalisation ni `TrimSpace`. La comparaison des
empreintes de même taille utilise `subtle.ConstantTimeCompare`. Les erreurs ne
reprennent ni secret ni détail sensible du pilote.

## GET /auth/me : lire l'identité courante

GET et HEAD `/auth/me` passent par `RequireAuthentication`. Le middleware exige
exactement un cookie session non vide, appelle `sessions.Service.Validate`, puis
place une `sessions.Identity` dans le contexte.

`Validate` contrôle la forme canonique, la révocation, la limite absolue de huit
heures, l'inactivité de trente minutes et l'utilisateur actif. `TouchIfValid`
actualise ensuite `last_seen_at` en recontrôlant les états critiques.

GET et HEAD ne nécessitent pas de CSRF. Un header `X-CSRF-Token` absent ou faux
ne change rien à `/auth/me`. Une session invalide donne `401 unauthorized` ; une
panne technique donne `500 internal_error`. Les erreurs utilisent `no-store`.

## Opérations mutantes authentifiées

Les futures routes POST, PUT, PATCH ou DELETE authentifiées pourront utiliser
`RequireMutationAuthentication`. Aucune route métier artificielle n'a été ajoutée.

Le middleware exige exactement un cookie session attendu, unique et non vide,
ainsi qu'une seule valeur `X-CSRF-Token`. Deux valeurs, même identiques, sont
invalides. La valeur n'est ni normalisée ni remplacée par le cookie CSRF : le
header constitue la preuve explicite.

`ValidateWithCSRF` capture un seul `now`, puis suit cet ordre : hash et recherche
de session, règles normales de session et d'utilisateur, vérification CSRF,
`TouchIfValid` avec le même instant, puis identité.

| Situation | Réponse et effet |
|---|---|
| Session et CSRF valides | Touch, identité dans le contexte, puis handler |
| Session invalide, même avec CSRF invalide | `401 unauthorized` |
| Session valide et CSRF invalide | `403 csrf_invalid`, aucun Touch |
| Erreur technique | `500 internal_error`, aucun handler |

Les erreurs portent `Cache-Control: no-store`. L'identité et `next` ne sont
atteints qu'après la validation complète.

### Exemple concret : routes administrateur des catégories

Les routes catégories montrent les deux compositions utilisées par le routeur :

```text
GET /admin/categories
  → RequireAuthentication
  → RequireAdmin
  → Handler List

POST, PUT ou DELETE /admin/categories...
  → RequireMutationAuthentication
  → RequireAdmin
  → Handler Create, Update ou Delete
```

La composition fixe aussi l'ordre des erreurs publiques. Une session absente ou
invalide donne `401 unauthorized`. Pour une mutation avec session valide, un
header CSRF absent ou incorrect donne `403 csrf_invalid` avant l'examen du rôle.
Lorsque la session et le CSRF sont valides mais que le rôle n'est pas `ADMIN`,
`RequireAdmin` retourne `403 forbidden`. GET ne demande pas de CSRF, mais exige
toujours une session valide et le rôle administrateur.

## POST /auth/logout : révoquer et nettoyer

Logout est spécial : il n'utilise ni `RequireAuthentication` ni
`RequireMutationAuthentication`. Une session connue doit pouvoir être révoquée
même expirée, inactive, liée à un utilisateur désactivé ou déjà révoquée.

Pour un cookie session unique et non vide, le handler appelle directement
`RevokeWithCSRF`. Cette méthode suit : validation et hash du token session,
`FindByTokenHash`, vérification CSRF, lecture de l'horloge, puis
`RevokeByTokenHash`. Elle n'appelle jamais `Validate` ou `TouchIfValid`.

| Situation | Réponse |
|---|---|
| Session absente ou cookie vide | `204`, suppression défensive des deux cookies |
| Token session malformé | `204`, suppression des deux cookies |
| Cookies session dupliqués | `400 invalid_request`, aucune suppression |
| Session canonique inconnue | `204`, même si CSRF absent, faux ou dupliqué |
| Session connue et CSRF invalide | `403 csrf_invalid`, cookies conservés |
| Session connue et CSRF valide | révocation puis `204`, suppression des deux cookies |
| Erreur technique | `500 internal_error`, cookies conservés |

La révocation est idempotente : `revoked_at` est renseigné seulement s'il est
encore NULL. Un second Logout conserve la première date. `created_at`,
`expires_at` et `last_seen_at` ne changent pas.

Sur succès, les deux cookies sont supprimés avec une valeur vide, `Path=/`, leurs
attributs respectifs, `MaxAge=-1` et une expiration passée. La réponse est 204,
sans corps ni Content-Type, avec `Cache-Control: no-store`.

Supprimer les cookies ne suffit pas : cela nettoie le navigateur, mais une copie
du token pourrait subsister. `revoked_at` rend cette copie inutilisable et un
ancien cookie est ensuite refusé par `/auth/me` avec 401.

## Intégration Angular

1. Le navigateur conserve les deux cookies après le Login.
2. Angular ne peut pas lire le cookie session HttpOnly ; le navigateur l'envoie
   automatiquement.
3. Angular lit `foodshop_csrf` en local ou `__Host-foodshop_csrf` en production.
4. Pour une opération mutante authentifiée, Angular envoie exactement
   `X-CSRF-Token: <valeur du cookie CSRF>`.

L'architecture Angular définitive, notamment un éventuel interceptor, reste à
décider.

## Limites V1 et évolutions futures

- Le token CSRF reste fixe pendant la session et est partagé entre les onglets.
- Il n'existe ni `/auth/csrf`, ni rotation, ni récupération automatique.
- Si le cookie CSRF est perdu alors que la session subsiste, les mutations
  échouent. Une nouvelle authentification recrée le couple session/CSRF.
- Aucun contrôle `Origin` ou `Referer` n'est appliqué en V1 ; il pourra compléter
  la protection plus tard.
- `SameSite=Lax` complète le contrôle CSRF sans le remplacer.
- XSS est distinct de CSRF : un script exécuté dans l'origine peut lire le cookie
  CSRF. Les protections XSS restent nécessaires.

Ces limites sont des choix du périmètre V1.

## Repères dans le code

| Fichier | Responsabilité |
|---|---|
| `api/internal/sessions/csrf.go` | Vérification canonique et comparaison CSRF |
| `api/internal/sessions/service.go` | Création, `ValidateWithCSRF`, `RevokeWithCSRF` |
| `api/internal/sessions/repository.go` | Recherche, Touch et révocation PostgreSQL |
| `api/internal/auth/handler.go` | Login et configuration des deux cookies |
| `api/internal/auth/middleware.go` | Session seule ou validation session avec CSRF |
| `api/internal/auth/logout.go` | Logout CSRF et suppression des deux cookies |
| `api/internal/http/router.go` | Routes Health, Login, Logout et Me |
| `api/migrations/034_create_sessions.sql` | Table sessions et deux empreintes |
| `api/internal/auth/password.go` | Hachage et vérification Argon2id |
| `api/internal/users/repository.go` | Recherche utilisateur par email |
