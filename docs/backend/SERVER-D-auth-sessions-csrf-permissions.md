# SERVER-D — Authentification, sessions, CSRF, mots de passe et permissions

## Objectifs du chapitre

À la fin de ce document, vous saurez :

- suivre un login depuis le JSON reçu jusqu'aux deux cookies créés ;
- expliquer pourquoi FoodShop utilise Argon2id pour les mots de passe et SHA-256 pour les secrets aléatoires ;
- distinguer authentification, autorisation et protection CSRF ;
- suivre la validation d'une session PostgreSQL et son actualisation limitée ;
- comprendre les rôles, types client et permissions Company ;
- suivre une invitation ou une réinitialisation de mot de passe sans exposer son token ;
- reconnaître les mécanismes anti-énumération et les limites de chaque frontière.

Ce chapitre décrit le comportement de HEAD. Il ne remplace ni un audit de sécurité complet, ni la
documentation d'exploitation SMTP, TLS ou observabilité.

## 1. Trois questions différentes

Ces mécanismes se complètent, mais ne répondent pas à la même question.

| Mécanisme | Question | Exemple FoodShop |
|---|---|---|
| Authentification | Qui êtes-vous ? | une session valide produit une `Identity` |
| Autorisation | Pouvez-vous effectuer cette action ? | `RequireAdmin` exige le rôle `ADMIN` |
| CSRF | Cette mutation apporte-t-elle la preuve liée à cette session navigateur ? | cookie CSRF + header `X-CSRF-Token` |

Une personne peut donc être authentifiée et néanmoins recevoir 403. Un `USER` connecté possède une
identité valide, mais ne peut pas appeler une route Admin. De même, un Admin connecté peut recevoir
403 sur une mutation si la preuve CSRF manque.

Les guards Angular améliorent la navigation, mais ne constituent jamais l'autorité. Le serveur
réexécute les contrôles sur chaque requête protégée.

## 2. Carte générale

```mermaid
flowchart TD
    A[Email + password] --> B[POST /auth/login]
    B --> C[Validation HTTP et rate limits]
    C --> D[Users Repository]
    D --> E[Argon2id ou fake hash]
    E -->|succès| F[Session Service]
    F --> G[Secret session aléatoire]
    F --> H[Secret CSRF aléatoire]
    G --> I[SHA-256]
    H --> J[SHA-256]
    I --> K[(PostgreSQL sessions)]
    J --> K
    G --> L[Cookie session HttpOnly]
    H --> M[Cookie CSRF lisible par le frontend]
    L --> N[Requête suivante]
    M --> N
    N --> O[Middleware d'authentification]
    O --> P[Identity dans context.Context]
    P --> Q[Autorisation]
    Q --> R[Handler]
```

Les secrets bruts ne sont pas stockés dans PostgreSQL. Le navigateur conserve les valeurs brutes
encodées en Base64URL ; la base conserve leurs empreintes SHA-256.

## 3. Le flux complet de Login

La route est déclarée directement dans
[`api/internal/http/router.go`](../../api/internal/http/router.go) :

```go
mux.HandleFunc("POST /auth/login", authHandler.Login)
```

Elle est publique au sens où aucune session préalable n'est requise. Elle possède néanmoins ses
propres validations et deux rate limits.

```mermaid
sequenceDiagram
    participant B as Browser
    participant H as Login Handler
    participant R as Rate limiters
    participant U as Users Repository
    participant A as Auth Service / Argon2id
    participant S as Session Service
    participant DB as PostgreSQL

    B->>H: POST /auth/login JSON
    H->>H: Content-Type, 16 KiB, JSON, email
    H->>R: IP puis identifiant canonique
    R-->>H: autorisé
    H->>A: Authenticate(email, password)
    A->>U: FindByEmail
    U->>DB: SELECT users
    DB-->>U: User ou absence
    A->>A: VerifyPassword réel ou fake hash
    A-->>H: AuthenticatedUser
    H->>S: Create(userID)
    S->>S: 2 secrets indépendants + SHA-256
    S->>DB: INSERT sessions avec hashes
    DB-->>S: succès
    S-->>H: secrets bruts + expiration
    H-->>B: 200 + 2 Set-Cookie + User DTO
```

L'ordre réel du handler est :

1. poser `Content-Type: application/json` et `Cache-Control: no-store` ;
2. exiger `application/json` ;
3. lire au plus 16 KiB plus un octet ;
4. vérifier l'UTF-8 ;
5. décoder un objet et refuser les champs inconnus ;
6. refuser un second document JSON ;
7. canonicaliser l'email et exiger un password de 1 à 1024 octets pour cette frontière ;
8. consommer la limite IP ;
9. consommer la limite identifiant ;
10. authentifier ;
11. créer la session ;
12. écrire les cookies puis la réponse 200.

Le décodeur Login ne possède pas le parcours explicite des clés dupliquées utilisé par certains
autres handlers. Il ne faut donc pas lui attribuer cette garantie. SERVER-C détaille cette nuance.

Une requête limitée s'arrête avant le repository Users et avant Argon2id. Une connexion réussie
consomme elle aussi une tentative et ne remet pas la fenêtre à zéro.

## 4. Canonicalisation de l'email

[`users.CanonicalizeEmail`](../../api/internal/users/email.go) applique exactement ces règles :

- valeur non vide et UTF-8 valide ;
- au plus 255 caractères Unicode ;
- aucun espace périphérique ;
- syntaxe acceptée par `net/mail.ParseAddress` ;
- l'adresse parsée doit être exactement la chaîne fournie ;
- conversion finale avec `strings.ToLower`.

Elle ne supprime pas silencieusement les espaces, n'applique pas de normalisation Unicode et ne
convertit pas les domaines via IDNA. Le repository répète cette primitive avant son `SELECT`.

La base impose aussi une forme lowercase et un index unique sur `LOWER(email)`. Ainsi, la recherche
ne dépend pas d'une capitalisation accidentelle et deux variantes de casse ne peuvent pas devenir
deux identités distinctes.

## 5. Rate limiting du Login

HEAD fixe deux dimensions :

| Clé logique | Quota | Fenêtre | But principal |
|---|---:|---:|---|
| IP cliente | 30 tentatives | 15 minutes | limiter une source qui essaie plusieurs comptes |
| email canonique | 10 tentatives | 15 minutes | limiter les essais distribués contre un compte |

Les deux limites doivent autoriser la requête. Le limiter générique calcule lui-même SHA-256 de la
clé lowercase ; l'adresse email brute n'est donc pas utilisée comme clé de map persistante en
mémoire.

Le refus public est 429 `rate_limit_exceeded`, sans existence du compte, quota restant ni état du
compte. Aucun `Retry-After` artificiel n'est ajouté.

## 6. D'où vient l'adresse cliente ?

[`clientip.Resolver`](../../api/internal/clientip/resolver.go) commence toujours par le pair TCP de
`RemoteAddr`.

```text
pair TCP non fiable
  → RemoteAddr uniquement

pair TCP dans TRUSTED_PROXY_CIDRS
  → accepter un unique X-Real-IP valide
  → sinon revenir au pair TCP
```

FoodShop ne fait jamais confiance à `X-Forwarded-For`. En production, Caddy supprime les headers de
forwarding reçus du client et écrit un unique `X-Real-IP`; Go ne le lit que si le pair Caddy appartient
à `TRUSTED_PROXY_CIDRS`. Un header absent, multiple, contenant une virgule ou une adresse invalide est
ignoré.

Sans configuration de proxy fiable, une valeur `X-Real-IP` fournie par Internet ne remplace donc pas
`RemoteAddr`. Une adresse impossible à parser reçoit la clé bornée `unknown` pour le rate limiter.

## 7. Le limiteur mémoire partagé

[`ratelimit.Memory`](../../api/internal/ratelimit/memory.go) est un limiteur local au processus :

- la clé est réduite par SHA-256 ;
- chaque hash possède les instants de ses tentatives encore actives ;
- une fenêtre glissante retire les instants expirés ;
- un mutex rend compteur et nettoyage sûrs sous concurrence ;
- un balayage périodique supprime les entrées expirées ;
- la capacité est bornée à 10 000 clés par instance ;
- à saturation, une nouvelle clé est refusée de façon sûre.

Il garantit un quota exact entre goroutines d'une même instance. Il n'est ni partagé entre plusieurs
processus, ni persisté, ni un remplacement d'un rate limiter distribué placé en frontal.

Contact réutilise ce package avec une politique distincte de **3 requêtes par IP sur 15 minutes**.
Cette mention situe le composant partagé ; le flux Contact et sa livraison SMTP seront approfondis
dans SERVER-O.

## 8. Argon2id et les mots de passe

[`auth.HashPassword`](../../api/internal/auth/password.go) utilise ce profil fixe :

| Paramètre | Valeur HEAD |
|---|---:|
| algorithme | Argon2id |
| mémoire | 19 456 KiB, soit 19 MiB |
| passes | 2 |
| parallélisme | 1 |
| sel | 16 octets aléatoires |
| clé dérivée | 32 octets |

```text
password + sel aléatoire
        ↓ Argon2id
clé dérivée
        ↓ encodage auto-descriptif
$argon2id$version$paramètres$sel$clé
```

PostgreSQL conserve cette empreinte, jamais le mot de passe original. Vérifier un password consiste
à relire le sel et le profil autorisé, recalculer la clé, puis utiliser une comparaison constante des
octets.

Le sel n'est pas un secret global. Il empêche notamment deux mots de passe identiques de produire la
même empreinte et rend les tables précalculées moins utiles. Il peut être stocké avec l'empreinte.

Le parser refuse les formats, algorithmes, versions, paramètres, tailles et Base64 non conformes. Il
n'accepte pas silencieusement un profil plus faible ou une allocation dictée par une chaîne corrompue.

## 9. Politique de mot de passe

La politique autoritaire commune se trouve dans
[`auth/passwordpolicy`](../../api/internal/auth/passwordpolicy/password.go) :

- UTF-8 valide ;
- au moins 8 caractères Unicode, comptés en runes ;
- au plus 1024 octets ;
- aucune normalisation ou suppression d'espaces.

HEAD n'exige pas séparément majuscule, minuscule, chiffre ou caractère spécial. Ajouter ces règles à
la documentation serait inventer un contrat absent.

Le contrôle Angular éventuel aide l'utilisateur, mais seule la validation backend est autoritaire.
La primitive `HashPassword` reste volontairement cryptographique : elle ne porte pas à elle seule la
politique métier. Les services qui définissent un nouveau password appellent la politique avant le
hachage.

## 10. Le fake hash et l'anti-énumération au Login

Sans précaution :

```text
compte présent  → Argon2id coûteux
compte absent   → réponse presque immédiate
```

Ce contraste peut devenir un signal temporel. À la construction du service Auth, FoodShop génère une
empreinte Argon2id fictive. Si l'utilisateur est absent ou n'a pas encore de password, le service
vérifie le password présenté contre cette empreinte.

Cela rapproche les chemins de calcul, sans promettre une égalité temporelle parfaite. Le repository,
le réseau, PostgreSQL, l'ordonnanceur et les caches peuvent toujours varier.

Sous la limite, les situations suivantes deviennent publiquement 401 `invalid_credentials` :

- utilisateur absent ;
- password non défini ;
- password incorrect ;
- compte inactif.

Le compte inactif est testé après la vérification coûteuse. Une empreinte stockée corrompue reste en
revanche une erreur technique 500 : elle n'est pas transformée en mauvais password.

## 11. Une session serveur, pas un JWT

Après un Login réussi, FoodShop crée une ligne dans PostgreSQL. Le cookie ne contient ni rôle, ni type
client, ni profil signé autonome. Il contient un secret opaque qui permet de retrouver la session.

La table `sessions` conserve conceptuellement :

| Donnée | Rôle |
|---|---|
| `token_hash` | clé primaire, SHA-256 du secret de session |
| `user_id` | propriétaire de la session |
| `csrf_token_hash` | SHA-256 du secret CSRF associé |
| `created_at` | début de la session |
| `last_seen_at` | dernière activité retenue |
| `expires_at` | échéance absolue |
| `revoked_at` | révocation logique éventuelle |

Une session expirée peut rester physiquement présente. Sa validité est décidée à chaque accès.

## 12. Deux secrets indépendants

[`sessions.Service.Create`](../../api/internal/sessions/service.go) lit deux fois 32 octets via
`crypto/rand`, soit 256 bits d'entropie par secret :

```text
Session
├── authentication secret → retrouver et authentifier la session
└── CSRF secret           → prouver une mutation liée à cette session
```

Les octets sont encodés en Base64URL sans padding pour les cookies. PostgreSQL reçoit uniquement
`SHA-256(octets bruts)`, sur 32 octets. Le serveur redécode strictement le texte, exige la forme
canonique, recalcule l'empreinte et ne stocke jamais le secret brut.

Connaître le secret CSRF ne révèle pas le secret d'authentification. Ils ne sont pas
interchangeables.

## 13. Durées de session

| Frontière | Valeur HEAD | Conséquence |
|---|---:|---|
| durée absolue | 8 heures | l'activité continue ne prolonge pas `expires_at` |
| inactivité | 30 minutes | une absence d'activité suffisamment longue invalide la session |
| fréquence maximale de touch | une écriture toutes les 30 secondes | évite un UPDATE à chaque requête |

Les comparaisons sont strictes : atteindre exactement l'expiration ou la limite d'inactivité rend la
session invalide. La création et l'expiration utilisent un même instant logique du service.

## 14. Validation d'une session

```mermaid
flowchart TD
    A[Cookie session brut] --> B[Base64URL strict et canonique]
    B --> C[SHA-256 des 32 octets]
    C --> D[SELECT session JOIN user]
    D --> E{record cohérent ?}
    E -->|non| F[erreur technique]
    E -->|oui| G{révoquée, expirée ou inactive ?}
    G -->|oui| H[ErrInvalidSession → 401]
    G -->|non| I{last_seen récent ?}
    I -->|oui| J[Identity]
    I -->|non| K[UPDATE conditionnel]
    K -->|1 ligne| J
    K -->|0 ligne| L[relecture défensive]
    L --> J
    L --> H
```

L'ordre pertinent est : format et hash du cookie, lecture session+User, cohérence interne, révocation,
expiration absolue, inactivité, `users.active`, puis actualisation éventuelle. L'identité n'est remise
au handler qu'après tous ces contrôles.

Le repository joint `users` afin de relire email, rôle, type client et état actif. Une identité créée
au Login n'est donc pas considérée comme éternellement vraie.

## 15. `last_seen_at` et concurrence

Une session vue il y a moins de 30 secondes évite toute écriture. Au seuil, un `UPDATE` conditionnel
revérifie dans PostgreSQL : non-révocation, échéance, délai d'inactivité, compte actif et fenêtre de
touch.

`GREATEST(last_seen_at, now)` empêche une requête plus ancienne de faire reculer l'activité. La clause
de cutoff permet à une seule requête de gagner la fenêtre, même avec deux pools ou instances. Si
l'UPDATE affecte zéro ligne, le service relit la session : il distingue une course gagnée par une autre
requête d'une révocation, expiration ou désactivation survenue entre-temps.

Les tests couvrent les frontières temporelles, les changements concurrents et deux pools PostgreSQL.
Ils vérifient notamment qu'une rafale concurrente ne produit qu'une actualisation effective par
fenêtre.

## 16. Cookies en production et en développement

Après création réussie de la ligne session, le handler émet deux cookies partageant `Path`, `Secure`,
`SameSite` et `Expires`.

| Cookie production | HttpOnly | Secure | SameSite | Path | Domain |
|---|---:|---:|---|---|---|
| `__Host-foodshop_session` | oui | oui | Lax | `/` | absent |
| `__Host-foodshop_csrf` | non | oui | Lax | `/` | absent |

Le cookie session est `HttpOnly` parce que JavaScript n'a aucune raison de lire ce secret. Le
navigateur l'envoie automatiquement selon les règles du cookie.

Le préfixe `__Host-` impose, côté navigateur compatible, `Secure`, `Path=/` et l'absence de `Domain`.
Il réduit les possibilités de redéfinition depuis un sous-domaine. Les attributs FoodShop satisfont
ces contraintes.

Lorsque `COOKIE_SECURE=false` est explicitement autorisé en développement local HTTP, les noms sont :

- `foodshop_session` ;
- `foodshop_csrf`.

Le préfixe `__Host-` disparaît parce qu'il serait incompatible avec un cookie sans `Secure`. En
production, la configuration refuse `COOKIE_SECURE=false`.

Le cookie CSRF reste lisible par le frontend (`HttpOnly=false`) afin qu'Angular puisse recopier sa
valeur dans `X-CSRF-Token`. Il expire au même instant absolu que la session. Aucun des deux secrets ne
figure dans le JSON de réponse Login.

## 17. Pourquoi une protection CSRF ?

Le navigateur joint automatiquement un cookie de session à une requête autorisée par ses règles. Un
site tiers pourrait donc tenter de provoquer une mutation sans connaître ce cookie.

FoodShop exige une seconde preuve :

```text
cookie session envoyé automatiquement
    +
cookie CSRF lu par Angular
    ↓
header unique X-CSRF-Token
    +
hash CSRF lié à la ligne session
```

Le backend ne reprend pas le cookie CSRF comme preuve. Il exige exactement une valeur de header
`X-CSRF-Token`, redécode le secret, calcule SHA-256 puis compare l'empreinte avec
`subtle.ConstantTimeCompare`.

Cette comparaison évite un arrêt au premier octet différent. Elle ne rend pas constant le temps du
flux complet, qui inclut parsing, SQL et validations.

## 18. Requête authentifiée et mutation CSRF

### Lecture authentifiée

```mermaid
flowchart LR
    A[Cookie session] --> B[RequireAuthentication]
    B --> C[Session hash]
    C --> D[(PostgreSQL)]
    D --> E[Validation session + User]
    E --> F[Identity]
    F --> G[context.Context]
    G --> H[Autorisation]
    H --> I[Handler]
```

### Mutation

```mermaid
flowchart TD
    A[Cookie session] --> C[RequireMutationAuthentication]
    B[Header X-CSRF-Token] --> C
    C --> D[Valider d'abord la session]
    D --> E[Valider ensuite CSRF]
    E --> F[Touch éventuel]
    F --> G[Identity dans context]
    G --> H[Autorisation]
    H --> I[Handler]
```

L'ordre est important : une session invalide produit 401 même si le header CSRF est mauvais. Un CSRF
refusé produit 403 et ne prolonge jamais `last_seen_at`.

Les lectures GET protégées ne demandent pas la preuve CSRF dans le contrat actuel, car elles sont
conçues sans mutation. Ce constat décrit FoodShop ; il ne rend pas automatiquement sûr tout endpoint
GET d'une autre application.

## 19. Cookie et header uniques

`RequireAuthentication` accepte exactement un cookie session non vide. Deux cookies du même nom sont
ambigus, même si leurs valeurs sont identiques : le middleware répond 401 au lieu d'en choisir un.

Pour CSRF, le middleware exige exactement une occurrence du header. Une valeur absente ou multiple
devient une preuve vide, puis la validation de session a lieu avant le refus CSRF 403.

Le contexte reçoit uniquement une `sessions.Identity`. Ni secret brut, ni hash, ni ligne `Session`
complète n'y sont placés.

## 20. Quelles routes utilisent le middleware de mutation ?

HEAD enregistre **67 routes** avec `RequireMutationAuthentication` : 39 POST, 16 PUT, 9 DELETE et
3 PATCH. Elles sont regroupées ci-dessous sans masquer les exceptions publiques.

| Domaine | Routes protégées par session + CSRF |
|---|---|
| Checkout / Catalogue | `POST /orders/checkout`; `POST /catalog/cart/validate` |
| Orders Admin | `POST /admin/orders/{id}/validate`, `/mark-paid`, `/start-preparation`, `/start-delivery`, `/mark-delivered`, `/cancel`; `POST /admin/orders/{id}/items`; `PATCH` et `DELETE /admin/orders/{id}/items/{itemID}`; `POST /admin/orders/{id}/invoice/pdf` |
| Packaging / Stock | `POST /admin/companies/{companyId}/packaging-movements`; `POST /admin/stock/{productID}/adjust` |
| Claims / Replacements | `POST /admin/claims`; `POST /admin/claims/{id}/accept` et `/refuse`; `POST /admin/replacements/{id}/prepare` et `/deliver` |
| Users / password admin | `POST /admin/users`; `PUT /admin/users/{id}`; activation/désactivation; invitation/reset password |
| Companies / employees | création et update Company; activation/désactivation; association et activation/désactivation Employee |
| Settings | update seller et logo; planning Company; jours et exceptions de livraison; exceptions de dates Shop |
| Taxonomy | create/reorder/update/delete Categories et Subcategories |
| Products / import / images | validate import, apply import, create/publish/update/activate/deactivate/delete Product, replace/remove image |
| Promotions | upsert/delete par Product; create/update/disable global |

Le détail exact reste visible dans [`router.go`](../../api/internal/http/router.go). Toutes les routes
POST ne passent pas par ce middleware : Login, Logout, Contact, Forgot, Set et Reset Password ont des
preuves et contrats spécifiques. Logout effectue sa propre validation CSRF ; les liens Set/Reset
utilisent leur token à usage unique.

<details>
<summary>Inventaire exact des 67 patterns à la baseline</summary>

```text
POST   /orders/checkout
POST   /admin/orders/{id}/validate
POST   /admin/orders/{id}/mark-paid
POST   /admin/orders/{id}/start-preparation
POST   /admin/orders/{id}/start-delivery
POST   /admin/orders/{id}/mark-delivered
POST   /admin/orders/{id}/cancel
POST   /admin/companies/{companyId}/packaging-movements
POST   /admin/orders/{id}/invoice/pdf
POST   /admin/claims
POST   /admin/claims/{id}/accept
POST   /admin/claims/{id}/refuse
POST   /admin/replacements/{id}/prepare
POST   /admin/replacements/{id}/deliver
POST   /admin/orders/{id}/items
PATCH  /admin/orders/{id}/items/{itemID}
DELETE /admin/orders/{id}/items/{itemID}
POST   /admin/stock/{productID}/adjust
POST   /admin/users
PUT    /admin/users/{id}
POST   /admin/users/{id}/deactivate
POST   /admin/users/{id}/activate
POST   /admin/users/{id}/password-invitation
POST   /admin/users/{id}/password-reset
POST   /admin/companies
PUT    /admin/companies/{id}
POST   /admin/companies/{id}/deactivate
POST   /admin/companies/{id}/activate
POST   /admin/companies/{companyId}/employees
POST   /admin/companies/{companyId}/employees/{employeeUserId}/deactivate
POST   /admin/companies/{companyId}/employees/{employeeUserId}/activate
PUT    /admin/settings/seller
PUT    /admin/settings/seller/logo
DELETE /admin/settings/seller/logo
PUT    /admin/settings/company-shop-schedule
PUT    /admin/settings/delivery-days
POST   /admin/settings/delivery-exceptions
PUT    /admin/settings/delivery-exceptions/{id}
DELETE /admin/settings/delivery-exceptions/{id}
POST   /admin/settings/company-shop-date-exceptions
PUT    /admin/settings/company-shop-date-exceptions/{id}
DELETE /admin/settings/company-shop-date-exceptions/{id}
POST   /catalog/cart/validate
POST   /admin/categories
PUT    /admin/categories/order
PUT    /admin/categories/{id}
DELETE /admin/categories/{id}
POST   /admin/subcategories
PUT    /admin/subcategories/order
PUT    /admin/subcategories/{id}
DELETE /admin/subcategories/{id}
POST   /admin/products/import/validate
PUT    /admin/products/import
POST   /admin/products
POST   /admin/products/{id}/publications
PUT    /admin/products/{id}
PATCH  /admin/products/{id}
POST   /admin/products/{id}/activate
POST   /admin/products/{id}/deactivate
DELETE /admin/products/{id}
PUT    /admin/products/{id}/image
DELETE /admin/products/{id}/image
PUT    /admin/products/{id}/promotion
DELETE /admin/products/{id}/promotion
POST   /admin/promotions
PATCH  /admin/promotions/{id}
POST   /admin/promotions/{id}/disable
```

</details>

## 21. `Identity` n'est pas un `User` complet

La structure interne contient seulement :

```go
type Identity struct {
    UserID       int64
    Email        string
    Role         string
    CustomerType string
}
```

Elle ne contient ni password hash, ni `active`, ni session hash, ni permission Company. L'état actif
est vérifié avant de produire l'identité. Les autorisations Company sensibles relisent leurs faits en
base.

## 22. `/auth/me`

`GET /auth/me` est enveloppé par `RequireAuthentication` :

```text
cookie
  → validation PostgreSQL de la session
  → Identity dans le contexte
  → Handler.Me
  → 200 { user: { id, email, role, customer_type } }
```

Le handler `Me` ne relit pas lui-même le cookie ou la base. Il traduit l'identité déjà validée en DTO,
avec l'ID sous forme de chaîne. Il pose `Cache-Control: no-store` et ne renouvelle aucun cookie. Le
frontend l'utilise pour restaurer l'état de connexion après un rechargement.

## 23. Logout et révocation logique

`POST /auth/logout` n'utilise volontairement pas le middleware normal. Il doit pouvoir nettoyer le
navigateur même si le token est malformé, inconnu ou déjà absent.

Le contrat exact est :

1. zéro cookie session : effacer les deux cookies et répondre 204 ;
2. plusieurs cookies session : 400, aucun choix arbitraire ;
3. token malformé ou session inconnue : effacer les cookies et répondre 204 ;
4. session connue : exiger le CSRF associé, même si elle est expirée, inactive ou déjà révoquée ;
5. CSRF incorrect : 403 et ne pas effacer les cookies ;
6. panne technique : 500 et conserver les cookies pour permettre un nouvel essai ;
7. révocation réussie : renseigner `revoked_at`, effacer les deux cookies, répondre 204.

La révocation est logique : la ligne n'est pas supprimée. Le repository conserve la première date de
révocation et considère une répétition comme idempotente.

La suppression des cookies reprend les mêmes noms et attributs, avec valeur vide, date passée et
`Max-Age=0` sur le réseau.

## 24. Compte désactivé

Une ligne session techniquement présente ne suffit pas. Le repository joint `users.active` et le
service refuse une session dont le compte est devenu inactif.

La désactivation Admin d'un User révoque en plus, dans la même transaction, ses sessions encore non
révoquées. Une réactivation ne ressuscite pas ces sessions. Changer un password via un token révoque
également toutes les sessions actives du User.

La désactivation d'une Company suit un autre modèle : les autorisations Shop relisent `company.active`
et peuvent refuser l'accès sans prétendre que toute session du compte principal a disparu.

## 25. Rôles et types client

Les enums PostgreSQL sont distincts :

| Role | Signification backend | Accès général |
|---|---|---|
| `USER` | client direct | Shop individuel ou compte principal Company selon `CustomerType` |
| `EMPLOYEE` | personne pouvant agir pour des Companies autorisées | contexte Company explicite et revalidé |
| `ADMIN` | administration FoodShop | routes Admin après `RequireAdmin` |

| CustomerType | Sens |
|---|---|
| `INDIVIDUAL` | identité individuelle |
| `COMPANY` | compte principal client d'une entreprise |

La matrice SQL autorise exactement :

| Role | INDIVIDUAL | COMPANY |
|---|:---:|:---:|
| USER | oui | oui |
| EMPLOYEE | oui | non |
| ADMIN | oui | non |

`Role` et `CustomerType` ne sont donc pas deux noms pour le même concept.

## 26. `RequireAdmin` et les statuts 401/403

`RequireAdmin` suppose que l'authentification a déjà placé une identité dans le contexte. Il vérifie
uniquement `Role == "ADMIN"`.

```text
pas de session valide
  → RequireAuthentication
  → 401 unauthorized

session valide USER ou EMPLOYEE
  → RequireAdmin
  → 403 forbidden
```

Une identité absente à l'intérieur de `RequireAdmin` indique une composition interne incorrecte des
middlewares et produit 500, pas une nouvelle tentative d'authentification.

## 27. `RequireShopCustomer` et la production réelle

Le middleware générique `RequireShopCustomer` accepte uniquement :

- `USER + INDIVIDUAL` ;
- `USER + COMPANY`.

Il dérive ensuite l'audience Catalogue. Cependant, le serveur réel fournit un
`ShopStatusHandler.RequireCatalogAccess` au router. Cette frontière ajoute le calendrier Company et
permet aussi `EMPLOYEE + INDIVIDUAL` lorsqu'un `company_id` explicite est autorisé.

Il ne faut donc pas conclure que `RequireShopCustomer` décrit à lui seul tous les accès Shop de
production.

## 28. Employee, Company et compte principal

Une Company est une entité distincte. Son `main_account_user_id` désigne exactement un User principal
actif de type `USER + COMPANY` lors de son affectation. Un même User ne peut être compte principal que
d'une seule Company.

Un Employee reste un User `EMPLOYEE + INDIVIDUAL`. Son droit d'agir pour une Company vient d'une ligne
`company_employee_permissions`, pas de son `Identity` seule.

```mermaid
flowchart LR
    A[Employee Identity] --> B[company_id cible]
    B --> C[(Permission DB)]
    C --> D{Employee actif ?}
    D --> E{Permission active ?}
    E --> F{Company active ?}
    F --> G{Main account USER+COMPANY actif ?}
    G -->|oui| H[Contexte Company autorisé]
    D -->|non| I[refus]
    E -->|non| I
    F -->|non| I
    G -->|non| I
```

Les lectures de Companies accessibles et l'accès Catalogue rechargent ces faits en PostgreSQL : rôle
et type de l'Employee, `employee.active`, permission active, Company active, rôle/type/état du compte
principal. Une sélection `company_id` côté frontend ne confère aucun droit.

Pour les nouvelles opérations sensibles comme Checkout, le service relit aussi les données
autoritaires. L'état peut avoir changé depuis le Login ou depuis l'affichage du sélecteur.

Une permission inactive disparaît de la liste des Companies accessibles et interdit un nouveau
contexte Shop. Certaines lectures historiques suivent toutefois leur propre politique : les commandes
client créées par un Employee restent filtrées par créateur. Il faut lire le cas d'usage concerné au
lieu de généraliser la règle du Catalogue à tout l'historique.

## 29. Password tokens : modèle général

Le package [`passwordtokens`](../../api/internal/passwordtokens) gère deux purposes PostgreSQL :

| Purpose | Usage | Durée normale |
|---|---|---:|
| `INVITATION` | définir le premier password d'un compte | 48 heures |
| `RESET` | remplacer un password existant | 30 minutes |

Une commande terminal locale peut créer un RESET d'urgence de 15 minutes. Ce chemin n'invente pas un
acteur applicatif.

Chaque token utilise 32 octets de `crypto/rand`, encodés en Base64URL sans padding. Le lien transmis
contient la valeur brute ; PostgreSQL conserve uniquement SHA-256 des octets.

```text
token brut → lien envoyé ou affiché une fois
SHA-256(token brut) → user_password_tokens.token_hash
```

La table conserve aussi User, purpose, email au moment de l'émission, dates de création/expiration,
consommation/révocation et éventuel Admin initiateur.

Un changement réel de l'e-mail canonique du User révoque, dans la transaction de mise à jour, tous
ses tokens Password encore ouverts, qu'ils soient `INVITATION` ou `RESET`, même s'ils sont déjà
expirés. Les sessions restent actives et relisent l'identité courante depuis `users`. Aucun nouveau
token ni email n'est produit automatiquement : l'Admin doit explicitement renvoyer l'invitation si
le compte actif n'a pas encore de mot de passe.

## 30. Invitation Admin

Le flux réel est :

```text
Admin authentifié + CSRF
  → POST /admin/users/{id}/password-invitation
  → vérifier acteur ADMIN et cible
  → verrouiller le User cible
  → exiger cible active et sans password
  → autoriser aussi une cible ADMIN pour ce purpose INVITATION uniquement
  → révoquer l'ancienne invitation active
  → créer token INVITATION + security event
  → construire lien /set-password
  → envoyer l'email
```

Si la livraison échoue, le token nouvellement émis est révoqué et la route répond 503
`mail_delivery_failed`. Le token brut n'est ni journalisé ni renvoyé par l'API Admin.

`POST /auth/set-password` valide ensuite le token `INVITATION`, applique la politique, calcule Argon2id
avant la transaction puis consomme le token atomiquement avec l'écriture du password.

Cette permission ne s'étend pas au reset : un Admin dont le password est déjà défini ne peut recevoir
ni reset assisté par un autre Admin, ni reset terminal.

## 31. Forgot et Reset Password

`POST /auth/forgot-password` canonicalise l'email puis applique :

- 30 demandes par IP sur 15 minutes ;
- 5 demandes par email canonique sur 15 minutes.

Ce sont les seuls rate limits du handler Password Tokens. Set/Reset reposent sur la validité et
l'usage unique du token ; les actions Admin reposent sur session, CSRF et rôle Admin.

À la différence de Login, un dépassement, un email invalide, un compte absent, inactif ou sans password
ne produit pas de 429 ou de confirmation négative. La réponse reste 202 avec le message opaque : si un
compte correspond, un lien a été envoyé. Le traitement d'émission ou d'envoi peut être abandonné sans
changer ce contrat public.

Si le compte convient, le service crée un token `RESET`, journalise l'événement et demande au mailer
d'envoyer un lien `/reset-password`. Une erreur de construction ou d'envoi révoque le token.

`POST /auth/reset-password` exige ensuite un token RESET valide et un compte qui possède déjà un
password. `POST /auth/set-password` exige un token INVITATION et l'absence de password. Les noms ne
sont donc pas de simples alias : purpose, précondition et événement diffèrent.

## 32. Consommation atomique et usage unique

La consommation verrouille token et User avec `FOR UPDATE`, puis vérifie :

- purpose attendu ;
- `consumed_at` et `revoked_at` absents ;
- expiration future ;
- User actif ;
- email courant identique à `email_at_issue` ;
- état password compatible avec Invitation ou Reset.

Dans une seule transaction, elle :

1. écrit le nouveau hash Argon2id et `password_set_at` ;
2. marque le token consommé ;
3. révoque les autres tokens actifs du User ;
4. révoque toutes ses sessions actives ;
5. ajoute l'événement de sécurité ;
6. commit.

Le verrou et `consumed_at` empêchent deux consommations réussies du même token. Un token expiré,
révoqué, consommé, d'un mauvais purpose ou devenu incohérent produit la même erreur publique
`invalid_or_expired_token`.

La projection User Detail applique elle aussi cette liaison : une invitation ouverte n'est
`PENDING` que si `email_at_issue` correspond encore à l'e-mail courant. Un historique devenu
inutilisable après changement d'adresse est donc présenté comme `EXPIRED`, jamais comme un lien en
attente utilisable.

## 33. Événements de sécurité

La migration définit une table `security_events` append-only. Elle enregistre notamment :

- création d'utilisateur ;
- création et consommation d'invitation ;
- demande et achèvement de reset ;
- reset déclenché par Admin ou terminal ;
- changement de password.

Un trigger refuse UPDATE et DELETE. Ces événements servent à l'audit interne ; ils ne contiennent pas
le token brut ni le password. Le package passwordtokens écrit ses événements dans la même transaction
que l'émission ou la consommation correspondante.

La frontière email est volontairement courte ici : passwordtokens construit un message avec lien et
expiration, puis appelle `mailer.PasswordMailer`. La configuration SMTP et son exploitation seront
traitées dans SERVER-O.

## 34. Erreurs publiques d'authentification

| Situation | HTTP | Code public | Information masquée |
|---|---:|---|---|
| Login mal formé | 400 | `invalid_request` | détail du parseur et valeurs |
| média Login incorrect | 415 | `unsupported_media_type` | — |
| body Login trop grand | 413 | `payload_too_large` | contenu |
| credentials refusés | 401 | `invalid_credentials` | absence, password, état actif |
| rate limit Login | 429 | `rate_limit_exceeded` | dimension, compte, quota restant |
| session absente/invalide | 401 | `unauthorized` | cause exacte de l'invalidité |
| CSRF invalide | 403 | `csrf_invalid` | secret attendu |
| rôle interdit | 403 | `forbidden` | détails internes d'autorisation |
| Forgot valide ou silencieusement ignoré | 202 | pas de code d'erreur | existence et état du compte |
| password contraire à la politique | 400 | `invalid_password` | password reçu |
| token password invalide/expiré | 400 | `invalid_or_expired_token` | absence, purpose, état terminal, expiration |
| livraison Admin impossible | 503 | `mail_delivery_failed` | configuration et cause SMTP |
| panne technique | 500 | `internal_error` | SQL, stack et cause interne |

## 35. Défenses contre l'énumération

Trois mécanismes poursuivent un but commun :

1. le fake hash conserve un coût Argon2id lorsque le compte est absent ou sans password ;
2. `invalid_credentials` fusionne plusieurs causes de refus du Login ;
3. Forgot renvoie toujours la même réponse 202, y compris si aucune émission n'a lieu.

Ils réduisent les signaux directs. Ils ne prouvent pas qu'aucune observation statistique, latence
d'infrastructure ou autre endpoint ne permettra jamais une inférence.

## 36. Carte des menaces et frontières

| Risque ciblé | Frontière FoodShop |
|---|---|
| fuite d'un hash de password | Argon2id avec sel et coût mémoire |
| vol de session côté script | cookie `HttpOnly`, `Secure` en production, expiration |
| mutation provoquée par un site tiers | second secret, header CSRF et hash lié à la session |
| brute force | limites IP + identifiant, ou IP + email |
| utilisation d'un rôle insuffisant | autorisation backend après authentification |
| Employee agissant pour une autre Company | `company_id` explicite + permission DB rechargée |
| token password rejoué | verrou, état consommé/révoqué et transaction |

Cette table ne constitue pas un inventaire exhaustif de toutes les menaces.

## 37. Ce que le frontend ne peut pas garantir

```text
Angular guard              ≠ permission backend
validation de formulaire   ≠ politique password autoritaire
selectedCompanyId          ≠ permission Company
cookie présent             ≠ session valide
page Admin affichée        ≠ rôle Admin encore valide
```

Le frontend peut masquer une action, guider la saisie ou mémoriser un choix. Le backend relit les
secrets, états et permissions au moment de l'opération.

## 38. Comment lire ces flux dans le code

### Suivre Login

1. trouvez `POST /auth/login` dans `router.go` ;
2. ouvrez `auth.Handler.Login` ;
3. suivez `users.CanonicalizeEmail` ;
4. ouvrez `auth.Service.Authenticate` puis `users.Repository.FindByEmail` ;
5. comparez le chemin réel et le dummy hash ;
6. suivez `sessions.Service.Create` et le repository ;
7. revenez à la création des cookies ;
8. ouvrez les tests handler, service, intégration et rate limit.

### Suivre une requête protégée

1. lisez les wrappers dans `router.go` de l'extérieur vers l'intérieur ;
2. ouvrez `RequireAuthentication` ou `RequireMutationAuthentication` ;
3. suivez `sessions.Service.Validate...` ;
4. examinez la jointure session/User et le touch conditionnel ;
5. repérez `IdentityFromContext` dans l'autorisation ou le handler.

### Suivre une permission Employee

1. identifiez d'où vient le `company_id` ;
2. vérifiez la forme `EMPLOYEE + INDIVIDUAL` ;
3. trouvez la requête qui relit permission, Company et compte principal ;
4. vérifiez si le cas d'usage est une nouvelle mutation, un accès Catalogue ou une lecture historique ;
5. ne transférez pas automatiquement la règle d'un cas d'usage aux autres.

## 39. Exercices corrigés

### Exercice 1 — 401 ou 403 ?

**Question.** Une mutation Admin reçoit un cookie session valide d'un USER et un CSRF valide.

**Correction.** L'authentification réussit, puis `RequireAdmin` répond 403.

### Exercice 2 — CSRF absent avec session expirée

**Question.** Quel contrôle gagne dans `RequireMutationAuthentication` ?

**Correction.** La session est validée d'abord ; elle produit 401 avant l'évaluation publique du CSRF.

### Exercice 3 — Deux cookies identiques

**Question.** Le middleware peut-il choisir le premier ?

**Correction.** Non. Deux cookies du même nom sont ambigus et l'authentification répond 401.

### Exercice 4 — Email avec espaces

**Question.** `" user@example.invalid "` est-il simplement nettoyé ?

**Correction.** Non. Les espaces périphériques rendent l'email invalide.

### Exercice 5 — Hash ou chiffrement

**Question.** Peut-on retrouver le password original depuis `password_hash` ?

**Correction.** Le système n'en a pas besoin : il recalcule Argon2id avec le sel puis compare.

### Exercice 6 — Session active depuis neuf heures

**Question.** Des requêtes régulières peuvent-elles la maintenir valide ?

**Correction.** Non. L'expiration absolue de huit heures ne glisse pas.

### Exercice 7 — Touch concurrent

**Question.** Pourquoi relire après un UPDATE à zéro ligne ?

**Correction.** Une autre requête peut avoir gagné la fenêtre, mais la session peut aussi avoir été
révoquée, expirée ou désactivée. Seule la relecture tranche.

### Exercice 8 — Cookie CSRF seul

**Question.** Le navigateur peut-il muter sans header ?

**Correction.** Non. Le backend exige le header unique et le compare au hash de la session.

### Exercice 9 — Employee et Company

**Question.** Une `Identity` EMPLOYEE avec `company_id=7` suffit-elle ?

**Correction.** Non. La permission active et les états Employee, Company et compte principal sont
relus dans PostgreSQL.

### Exercice 10 — Forgot inexistant

**Question.** Quel statut révèle l'absence du compte ?

**Correction.** Aucun statut distinct : la réponse reste 202 et opaque.

### Exercice 11 — Invitation rejouée

**Question.** Peut-elle définir deux fois un password ?

**Correction.** Non. La première transaction marque le token consommé ; la seconde le refuse.

### Exercice 12 — Reset réussi

**Question.** Les anciennes sessions restent-elles utilisables ?

**Correction.** Non. La transaction de consommation révoque toutes les sessions actives du User.

## 40. Sources vérifiées

Ce chapitre a été recoupé avec :

- [`api/internal/auth`](../../api/internal/auth) pour Login, Argon2id, middleware, Me et Logout ;
- [`api/internal/sessions`](../../api/internal/sessions) pour secrets, persistance, validation, CSRF et concurrence ;
- [`api/internal/passwordtokens`](../../api/internal/passwordtokens) pour invitation, reset, événements et email ;
- [`api/internal/auth/passwordpolicy`](../../api/internal/auth/passwordpolicy) pour la politique commune ;
- [`api/internal/clientip`](../../api/internal/clientip) et [`api/internal/ratelimit`](../../api/internal/ratelimit) ;
- [`api/internal/users`](../../api/internal/users), [`api/internal/companies`](../../api/internal/companies),
  [`api/internal/orders`](../../api/internal/orders) et
  [`api/internal/catalogaudience`](../../api/internal/catalogaudience) pour les autorisations ;
- [`api/internal/http/router.go`](../../api/internal/http/router.go) et les tests associés ;
- les migrations sessions, identités, permissions Company, comptes principaux et password tokens.

## 41. Points à retenir

- L'authentification produit une identité ; l'autorisation décide ce qu'elle peut faire.
- Les mots de passe humains utilisent Argon2id ; les secrets aléatoires sont retrouvés par SHA-256.
- PostgreSQL stocke les hashes des secrets de session et CSRF, jamais leurs valeurs brutes.
- La session possède une expiration absolue, une limite d'inactivité et un touch borné sous concurrence.
- Le cookie session est HttpOnly ; le cookie CSRF permet au frontend de fournir un header distinct.
- Une mutation protégée valide session, CSRF, identité puis permission dans cet ordre.
- Rôle, type client, Company, compte principal et permission Employee sont des faits distincts.
- Les opérations sensibles rechargent les faits PostgreSQL qui ont pu changer depuis le Login.
- Les tokens d'invitation/reset sont courts dans le temps, hachés, révocables et consommés atomiquement.
- Fake hash, erreurs génériques et Forgot opaque réduisent l'énumération sans promettre un temps parfait.
