# SERVER-C — HTTP, routeur, handlers, validation JSON et erreurs

## Objectifs du chapitre

À la fin de ce document, vous saurez :

- suivre une requête depuis `http.Server` jusqu'à la réponse JSON ;
- lire les patterns du `ServeMux` moderne utilisé par FoodShop ;
- distinguer route publique, authentifiée, Shop, Admin et infrastructure privée ;
- comprendre l'empilement des middlewares et les valeurs placées dans `context.Context` ;
- lire les paramètres de chemin, query strings, headers et bodies ;
- reconnaître les protections des décodeurs JSON renforcés ;
- distinguer DTO HTTP, modèle métier et ligne PostgreSQL ;
- suivre une erreur interne jusqu'à son statut et son enveloppe HTTP neutre.

Ce chapitre décrit l'infrastructure HTTP commune. Il utilise plusieurs domaines comme exemples,
sans redocumenter leurs règles métier détaillées.

## 1. Le cycle de vie d'une requête

SERVER-B a montré comment FoodShop construit le serveur. Une fois `Serve` actif, une requête
suit ce parcours général :

```mermaid
flowchart TD
    A[TCP / HTTP request] --> B[http.Server]
    B --> C[HTTP Metrics middleware]
    C --> D[http.ServeMux]
    D --> E[Authentication middleware éventuel]
    E --> F[Permission / catalog access éventuel]
    F --> G[Handler]
    G --> H[URL, query, headers, body]
    H --> I[Validation structurelle]
    I --> J[Service]
    J --> K[Repository]
    K --> L[(PostgreSQL)]
    L --> M[Résultat ou erreur]
    M --> N[Response DTO / error mapping]
    N --> O[Status + headers + body]
```

Toutes les requêtes ne traversent pas chaque boîte. `/health` ne consulte aucun service ni
PostgreSQL. Une image produit renvoie un flux binaire. Une route publique n'utilise pas le
middleware de session. Le diagramme fournit une méthode de lecture, pas une obligation de
créer artificiellement toutes les couches.

## 2. FoodShop repose sur `net/http`

Le serveur utilise la bibliothèque standard [`net/http`](../../api/internal/http/router.go).
HEAD n'importe ni Chi, ni Gorilla Mux, ni Gin, ni Echo pour router les requêtes.

Depuis le `ServeMux` moderne de Go, un pattern peut associer directement une méthode et un
chemin :

```go
mux.HandleFunc("GET /health", HealthHandler)
mux.Handle("GET /admin/orders/{id}", handler)
```

Le pattern `GET /admin/orders/{id}` signifie : faire correspondre la méthode GET, le préfixe
fixe `/admin/orders/`, puis un segment variable nommé `id`. Le handler lit sa valeur avec :

```go
r.PathValue("id")
```

Exemples réels :

| Pattern | Ce qu'il illustre |
|---|---|
| `GET /health` | lecture simple sans paramètre |
| `POST /admin/categories` | mutation sur une collection |
| `GET /admin/orders/{id}` | paramètre de chemin |
| `PATCH /admin/orders/{id}/items/{itemID}` | ressource imbriquée avec deux paramètres |

Le `ServeMux` choisit le pattern le plus spécifique. Ainsi,
`GET /admin/products/export` reste distinct de `GET /admin/products/{id}` : le segment littéral
`export` est plus spécifique que le wildcard. L'ordre visuel de déclaration ne sert pas de
priorité comme dans certains routers frontend. Des patterns réellement conflictuels provoquent
un panic lors de leur enregistrement au lieu d'être résolus silencieusement par leur ordre.

## 3. Le router central

[`api/internal/http/router.go`](../../api/internal/http/router.go) contient `NewRouter`. Cette
fonction reçoit les handlers et middlewares déjà construits, crée un `*http.ServeMux`, enregistre
les patterns puis retourne le mux à `main.go`.

Le router ne contient pas toutes les opérations HTTP :

- il décide quelle chaîne de handlers correspond à une méthode et un chemin ;
- les handlers de domaine lisent les paramètres et bodies ;
- les services appliquent les règles métier ;
- les repositories parlent à PostgreSQL ;
- le middleware métrique est ajouté autour du router dans `main.go`.

```text
main.go
  ├── construit handlers et middlewares
  ├── appelle apihttp.NewRouter(...)
  ├── reçoit *http.ServeMux
  └── injecte Metrics(Router) dans http.Server
```

### Inventaire vérifié à la baseline

`router.go` contient exactement **123 déclarations applicatives** :

| Méthode | Nombre |
|---|---:|
| GET | 50 |
| POST | 45 |
| PUT | 16 |
| DELETE | 9 |
| PATCH | 3 |
| **Total** | **123** |

Le handler d'infrastructure ajoute **11 patterns pprof** : index, cmdline, profile, symbol,
trace et six profils nommés. Lorsque `ApplicationHandlers.Infrastructure` est fourni comme dans
le serveur réel, le mux expose donc **134 routes effectives**.

### Synthèse par famille

| Famille | Routes déclarées dans `router.go` | Protection principale |
|---|---:|---|
| Infrastructure | 3 | isolation réseau privée pour readiness/metrics ; health publique |
| Public | 6 | protections propres au handler : rate limit, CSRF conditionnel, validation stricte |
| Authenticated | 1 | session valide pour `/auth/me` |
| Shop / client authentifié | 13 | session, puis contexte/catalog access selon la route |
| Admin | 100 | session ou session+CSRF, puis rôle ADMIN |
| **Total** | **123** | |

Les 11 routes pprof sont ajoutées au groupe infrastructure et ne sont pas comprises dans ces
123 déclarations.

## 4. Routes publiques et routes protégées

### Sans middleware de session général

Les routes suivantes sont enregistrées directement :

- `GET /health` ;
- `GET /ready` et `GET /metrics/runtime` ;
- `POST /auth/login` ;
- `POST /auth/logout` ;
- `POST /contact` ;
- `POST /auth/forgot-password` ;
- `POST /auth/set-password` ;
- `POST /auth/reset-password` ;
- les 11 routes `/debug/pprof/...` ajoutées par l'infrastructure.

« Publique » signifie ici que le router n'exige pas d'abord une session FoodShop. Cela ne veut
pas dire « sans protection ». Login et Contact ont notamment un rate limit. Les routes de mot
de passe valident leurs tokens. Logout possède une logique particulière : si une session connue
est présentée, sa révocation exige la preuve CSRF ; une session absente ou déjà inconnue permet
quand même de nettoyer les cookies.

Readiness, métriques et pprof n'ont pas d'authentification métier. Leur autorité est la frontière
réseau : le serveur de production écoute en loopback et le Caddyfile refuse leur exposition
publique. Les appeler directement sur le port privé contournerait cette frontière et doit rester
réservé à l'exploitation locale.

### Lecture authentifiée

Une lecture privée utilise typiquement :

```go
requireAuthentication(auth.RequireAdmin(handler))
```

L'appel le plus extérieur est `requireAuthentication`. Il valide d'abord la session et place
l'identité dans le contexte. `RequireAdmin` peut ensuite lire cette identité et vérifier le rôle.

### Mutation authentifiée

Une mutation privée utilise typiquement :

```go
requireMutationAuthentication(auth.RequireAdmin(handler))
```

`RequireMutationAuthentication` valide la session **et** le header CSRF, puis fournit l'identité.
`RequireAdmin` vérifie ensuite le rôle. SERVER-D détaillera cookies, session et CSRF.

### Shop et contexte Company

Les routes Catalogue emploient cette forme :

```go
requireAuthentication(catalogAccess(handler))
```

En production, `catalogAccess` est `ShopStatusHandler.RequireCatalogAccess`. Après
l'authentification, ce middleware lit l'identité, valide l'éventuel `company_id`, contrôle
l'accès au catalogue, résout l'audience `INDIVIDUAL` ou `COMPANY`, puis place cette audience
dans le contexte. La mutation `/catalog/cart/validate` utilise la variante avec authentification
de mutation et CSRF.

Les routes client Orders exigent une session. Le service décide ensuite, selon l'identité et
le contexte Company, quelles commandes peuvent être lues ou créées.

## 5. Un middleware est un handler autour d'un handler

Un middleware reçoit un `http.Handler` et retourne un nouveau `http.Handler` :

```text
Request
  ↓
Metrics
  ↓
Authentication
  ↓
Authorization
  ↓
Domain Handler
  ↓
Response remonte à travers les couches
```

L'ordre compte. `RequireAdmin` ne relit ni cookie ni session ; il suppose que le middleware
d'authentification a déjà placé `sessions.Identity` dans le contexte. Appeler `RequireAdmin`
seul produirait une erreur interne, car cette composition serait incohérente.

| Middleware | Entrée requise | Vérifie ou ajoute | Utilisé où | Suite du cours |
|---|---|---|---|---|
| HTTP Metrics | requête reconnue ou non | durée, statut, octets, requêtes en vol par pattern | autour du mux entier, hors probes infrastructure | SERVER-O |
| `RequireAuthentication` | cookie de session unique | session ; ajoute `Identity` | lectures privées | SERVER-D |
| `RequireMutationAuthentication` | cookie et `X-CSRF-Token` uniques | session + CSRF ; ajoute `Identity` | mutations privées | SERVER-D |
| `RequireAdmin` | `Identity` déjà présente | rôle `ADMIN` | toutes les routes Admin | SERVER-D |
| `RequireShopCustomer` | `Identity` déjà présente | rôle/type client ; ajoute audience | repli Catalogue sans service Shop | SERVER-D |
| `RequireCatalogAccess` | identité et query Company | autorisation horaire/contexte ; ajoute audience | Catalogue réel | SERVER-D / calendrier |

Le middleware métrique est extérieur au mux : `httpMetrics.Middleware(router)`. Il observe donc
également les réponses 401, 403, 404 et 405 produites avant ou par le handler. Il exclut
explicitement `/health`, `/ready`, `/metrics/runtime` et `/debug/...` de son snapshot afin que
les probes ne faussent pas le trafic applicatif.

## 6. `context.Context` dans une requête

Chaque `*http.Request` possède un contexte accessible par `r.Context()`. Il peut transmettre :

- l'annulation lorsque le client ou le serveur abandonne le travail ;
- une deadline si une couche en a posé une ;
- quelques valeurs strictement liées à la requête.

FoodShop place réellement deux familles de valeurs typées dans ce contexte :

1. `sessions.Identity`, via une clé privée du package `auth` ;
2. `catalogaudience.Audience`, via une clé privée du package `catalogaudience`.

```text
session validée
   ↓
Identity dans context
   ↓
permission / handler
   ↓
service(ctx, identity ou actor ID, ...)
```

`IdentityFromContext` réalise une assertion de type et retourne `(identity, ok)`. Ni le token de
session, ni son hash, ni le secret CSRF ne sont placés dans le contexte. Celui-ci n'est pas un
dictionnaire général destiné à remplacer les paramètres de fonction.

Les handlers transmettent aussi `r.Context()` aux services et repositories. Une annulation peut
ainsi atteindre `pgx` ou le mailer si l'opération appelée respecte le contexte.

## 7. Paramètres de chemin et IDs canoniques

Le mux extrait les wildcards, puis le handler appelle par exemple :

```go
raw := r.PathValue("id")
```

Plusieurs packages possèdent leur helper local d'ID. La règle renforcée courante est :

- uniquement des chiffres ASCII ;
- valeur strictement positive ;
- capacité `int64` ;
- représentation décimale canonique.

Ainsi `"12"` est accepté, tandis que `"0"`, `"-1"`, `"+12"`, `"01"`, une chaîne vide ou un
entier hors plage sont refusés. Categories vérifie la canonicalité en reparcourant
`strconv.FormatInt(id, 10) == value`; Claims et Orders refusent explicitement zéro et les zéros
initiaux avant `ParseInt`.

Cette convention est largement répétée, mais il n'existe pas à cette baseline un helper global
unique pour tous les packages. Il faut vérifier le handler concerné avant d'affirmer son contrat.

## 8. Query strings, filtres et pagination

Un handler peut lire `r.URL.Query()` ou parser `r.URL.RawQuery` avec `url.ParseQuery`. La query
est ensuite transformée en modèle interne avant l'appel au service.

### Paramètres inconnus

Les handlers renforcés refusent souvent les clés inconnues, les clés dupliquées et les valeurs
vides interdites :

- Categories accepte uniquement `customer_type`, avec valeur unique ;
- Claims accepte `page`, `limit`, `status`, `order_id`, `order_number` ;
- Admin Orders accepte `page`, `limit`, `status`, `q`, `mode`, `cursor`, `customer_type`,
  `created_from`, `created_to` ;
- Admin Products accepte son ensemble fermé de pagination, recherche, état et taxonomie ;
- Shop Status accepte au plus `company_id`.

Ce comportement appartient à chaque parser. Il ne faut pas supposer que toutes les routes du
dépôt partagent exactement la même politique.

### Pagination page/limit

Claims et plusieurs listes Admin utilisent :

```text
page  = 1 par défaut
limit = 40 par défaut
limit ≤ 100
```

Les valeurs positives doivent être canoniques. La réponse contient typiquement `items`, `page`,
`limit` et `total`; `total` est une chaîne lorsqu'il provient d'un `BIGINT`.

### Pagination par curseur

Admin Orders supporte également `mode=cursor`. `page` devient alors interdit et `cursor` est
facultatif pour la première page. Le curseur est un Base64 URL-safe opaque contenant version,
timestamp UTC, ID, direction et empreinte des filtres.

Il ne porte aucun droit d'accès : le serveur le décode strictement, exige sa représentation
canonique et vérifie que son empreinte correspond aux filtres courants. Modifier les filtres ou
le curseur produit une erreur 400. SERVER-K approfondira la pagination Orders.

## 9. Headers significatifs

| Header | Rôle réel |
|---|---|
| `Content-Type` | annonce JSON ou multipart ; les mutations concernées le valident |
| `X-CSRF-Token` | preuve liée à la session pour les mutations authentifiées |
| `Idempotency-Key` | identifie une tentative Checkout ou Product Import sans mettre la clé dans le body |
| `If-None-Match` | permet la réponse conditionnelle 304 pour images, logo et PDF |
| `ETag` | version opaque de la ressource binaire renvoyée |
| `Content-Disposition` | nom de téléchargement contrôlé pour export JSON ou facture PDF |

Pour le CSRF et l'idempotence, les helpers exigent une valeur unique. Accepter arbitrairement
la première occurrence rendrait un header dupliqué ambigu.

## 10. Content-Type et limites de body

Un endpoint JSON peut refuser un body correct si `Content-Type` n'annonce pas
`application/json`. Les décodeurs renforcés utilisent `mime.ParseMediaType`; plusieurs acceptent
soit aucun paramètre, soit uniquement `charset=utf-8`. Login accepte les paramètres parsés sans
imposer cette restriction supplémentaire. Il faut donc lire le helper du domaine.

FoodShop borne les bodies avant décodage, le plus souvent avec
`io.LimitReader(body, limite+1)`. Lire un octet supplémentaire distingue « exactement à la
limite » de « trop grand ». Les uploads multipart utilisent `http.MaxBytesReader` pour borner la
requête entière.

| Endpoint ou famille | Limite HEAD | Pourquoi |
|---|---:|---|
| Login, Categories, Claims, Users, Companies, Promotions, Checkout, Cart validation, Contact | 16 KiB | petits DTO JSON |
| Stock adjustment | 4 KiB | DTO très court |
| Company schedule | 64 KiB | structure hebdomadaire plus large |
| Product Import JSON | 8 MiB | document de lot |
| image produit / logo vendeur multipart | 5 MiB + 64 KiB d'enveloppe | fichier plus métadonnées multipart |
| certaines transitions sans body | lecture bornée à 1 octet ou DTO vide strict | refuser un payload inattendu |

Ces valeurs sont des choix de FoodShop, pas des recommandations HTTP universelles.

## 11. Du body JSON au DTO Go

Le parcours renforcé typique est :

```text
request body
  ↓ taille bornée
[]byte
  ↓ UTF-8 + objet racine + doublons
json.Decoder
  ↓ champs connus + un seul document
Request DTO
  ↓ formats / champs requis / enums
commande métier
```

Un DTO HTTP fixe le contrat réseau :

```go
type createCategoryRequest struct {
    Name   *string `json:"name"`
    Active *bool   `json:"active"`
}
```

Le tag `json:"name"` associe le champ Go `Name` à la clé réseau `name`. Les pointeurs permettent
ici de distinguer un champ absent d'une valeur zéro comme `false`.

Le DTO n'est ni le modèle métier `Category`, ni une ligne PostgreSQL. Le handler le convertit en
arguments du service, puis convertit le résultat métier en DTO de réponse.

### JSON valide ne signifie pas requête valide

`{"name":"A"}` est syntaxiquement du JSON, mais ne satisfait pas le DTO de création Categories
si `active` manque. De même, une chaîne peut être bien formée mais violer un enum ou une règle
du service.

### Unknown fields

`decoder.DisallowUnknownFields()` refuse un champ qui ne figure pas dans le DTO. Pour les objets
imbriqués de Cart validation, des méthodes `UnmarshalJSON` vérifient aussi les champs connus à
chaque niveau.

### Duplicate fields

Ce document est ambigu :

```json
{"quantity":"1","quantity":"5"}
```

`encoding/json` ne refuse pas automatiquement tous les doublons. Les décodeurs renforcés de
Categories, Claims, Cart validation, Checkout et plusieurs autres domaines parcourent donc les
tokens et mémorisent les clés déjà vues, y compris dans les objets imbriqués lorsque nécessaire.

Cette protection n'est pas universelle. Login refuse champs inconnus, `null` racine et trailing
JSON, mais son helper actuel ne possède pas de parcours explicite des clés dupliquées. SERVER-C
ne lui attribue donc pas cette garantie.

### Trailing JSON

Après le premier `Decode`, les helpers stricts effectuent un second décodage et exigent `io.EOF`.
Ils refusent ainsi deux documents concaténés :

```text
{"name":"A"}{"name":"B"}
```

### UTF-8 et objet racine

Les frontières renforcées vérifient `utf8.Valid(payload)`. Elles retirent les espaces extérieurs,
exigent un contenu non vide et souvent un premier caractère `{`. Un tableau, une chaîne, un
nombre ou `null` ne représente alors pas l'objet attendu.

## 12. Validation structurelle et validation métier

| Validation | Couche | Helper ou mécanisme | Exemple |
|---|---|---|---|
| méthode + chemin | Router | pattern `ServeMux` | `PUT /admin/categories/{id}` |
| session / CSRF / rôle | Middleware | `Require...` | ADMIN requis avant Categories |
| media type et taille | Handler | `mime.ParseMediaType`, `LimitReader` | JSON Categories ≤ 16 KiB |
| forme JSON | Handler | decoder, doublons, EOF | champs connus, objet unique |
| ID / timestamp / enum | Handler | parsers locaux | ID positif canonique |
| règle du cas d'usage | Service | types et sentinels métier | nom Category valide |
| conflit / persistance | Repository et DB | SQL, contraintes, transactions | nom déjà utilisé, version obsolète |

Le handler est responsable de la frontière HTTP : lire, parser, valider la structure, appeler le
service, mapper le résultat ou l'erreur, écrire la réponse. Il ne doit pas être confondu avec
toute la logique métier.

## 13. Exemple simple : Categories

### Lecture

`GET /admin/categories?customer_type=COMPANY` suit ce parcours :

1. Metrics mesure la requête.
2. Le mux choisit exactement `GET /admin/categories`.
3. `RequireAuthentication` valide la session et place `Identity` dans le contexte.
4. `RequireAdmin` vérifie `Role == "ADMIN"`.
5. `Handler.List` parse la query et résout l'audience.
6. `Service.List` reçoit le contexte et l'audience.
7. Le repository interroge PostgreSQL.
8. Le handler transforme chaque `Category` en `categoryDTO`.
9. Il écrit 200, `application/json`, `Cache-Control: no-store` et l'enveloppe JSON.

### Mutation

`POST /admin/categories?customer_type=INDIVIDUAL` ajoute deux étapes :

1. `RequireMutationAuthentication` valide session puis CSRF.
2. `decodeCategoryJSON` contrôle Content-Type unique, limite 16 KiB, UTF-8, objet racine,
   doublons, champs inconnus et trailing JSON.

Le handler exige `name` et `active`, puis appelle `Service.Create`. Un succès produit 201,
ajoute `Location: /admin/categories/<id>` et renvoie la catégorie persistée.

## 14. Exemple complexe : Claim

`POST /admin/claims/{id}/accept` reste une frontière HTTP relativement courte malgré un métier
transactionnel complexe :

1. le router applique authentification de mutation puis rôle ADMIN ;
2. le handler refuse une query string et parse l'ID canonique ;
3. le décodeur strict valide le body et l'objet `outcome` ;
4. `IdentityFromContext` fournit l'Admin authentifié ;
5. le handler construit `AcceptClaimCommand` ;
6. `Service.AcceptClaim` porte les verrous, transitions et créations atomiques ;
7. le handler mappe `ClaimDetail` vers le DTO de réponse ou une sentinel vers une erreur HTTP.

Le handler ne réimplémente ni la machine d'état, ni le calcul d'avoir, ni la gestion du stock du
remplacement. Cette délégation est précisément le rôle de la séparation Handler/Service.

## 15. Construire une réponse HTTP

Une réponse possède trois dimensions :

1. un statut, par exemple 200 ou 404 ;
2. des headers, par exemple `Content-Type` et `Cache-Control` ;
3. un body, souvent un DTO sérialisé par `json.Encoder`.

Les helpers de réponse sont principalement **locaux aux packages** : `writeCategoryJSON`,
`writeAdminClaimJSON`, `writeCheckoutJSON`, `writeProductJSON`, etc. Ils produisent des contrats
très proches, mais il n'existe pas un writer JSON global unique dans `internal/http`.

| Statut réellement utilisé | Sens dans FoodShop |
|---:|---|
| 200 OK | lecture ou mutation renvoyant un résultat |
| 201 Created | ressource créée, parfois avec `Location` |
| 202 Accepted | message Contact accepté pour traitement/envoi |
| 204 No Content | mutation réussie sans body, par exemple suppression ou activation |
| 304 Not Modified | ressource binaire inchangée selon ETag |
| 400 Bad Request | forme, paramètre ou validation d'entrée invalide |
| 401 Unauthorized | session absente/invalide ou credentials refusés |
| 403 Forbidden | identité connue mais permission/CSRF refusé |
| 404 Not Found | ressource absente ou volontairement masquée |
| 405 Method Not Allowed | produit automatiquement par le mux pour un chemin connu |
| 409 Conflict | état, version ou unicité incompatible |
| 413 Payload Too Large | body au-delà de la limite |
| 415 Unsupported Media Type | Content-Type absent ou non accepté |
| 422 Unprocessable Entity | document d'import lisible mais invalide champ par champ |
| 429 Too Many Requests | rate limit Login, Contact ou tokens |
| 500 Internal Server Error | panne technique neutralisée |
| 503 Service Unavailable | readiness PostgreSQL en échec |

Une réponse 204 ne contient pas de document JSON à décoder. Écrire un body après 204 violerait
le sens du statut et les handlers concernés s'arrêtent après `WriteHeader`.

## 16. DTO de réponse et formats réseau

Les DTO de sortie maîtrisent les champs exposés. Une structure DB ou métier peut évoluer sans
ajouter automatiquement une donnée au JSON public.

| Concept | Format réseau confirmé | Exemple conceptuel |
|---|---|---|
| ID PostgreSQL `BIGINT` | chaîne décimale | `"9223372036854775807"` |
| timestamp | chaîne RFC3339Nano, généralement normalisée UTC par le mapper | `"2026-09-28T10:20:30Z"` |
| date civile | `YYYY-MM-DD` | `"2026-09-28"` |
| heure de configuration | texte civil `HH:MM` ou forme contrôlée par le domaine | `"08:30"` |
| montant calculé | chaîne décimale exacte en cents | `"1000"` |
| prix unitaire de certains DTO | entier JSON lorsque le contrat utilise `int32` | `3500` |
| quantité | chaîne décimale canonique du type métier | `"2.000"` |
| enum | chaîne appartenant à l'ensemble du domaine | `"DELIVERED"` |

Les IDs sont généralement convertis avec `strconv.FormatInt`. Ce choix préserve leur texte exact
dans les clients JavaScript même au-delà de la précision sûre d'un `number`. Les tests HTTP
figent cette convention ; elle ne signifie pas que l'ID cesse d'être un entier dans PostgreSQL.

Une date civile, un timestamp et une heure locale ne sont pas interchangeables. Ajouter `Z` à
une date de livraison changerait son sens. SERVER-N approfondira calendriers et fuseaux.

## 17. Enveloppe et codes d'erreur

La forme commune observée est :

```json
{
  "error": {
    "code": "invalid_request",
    "message": "Requête invalide."
  }
}
```

`code` est stable et exploitable par le client. `message` est un texte humain. Les packages
construisent localement cette enveloppe, parfois avec des structs et parfois avec des maps.

| Catégorie | HTTP | Code JSON typique | Exemple FoodShop |
|---|---:|---|---|
| entrée invalide | 400 | `invalid_request` | ID ou query non canonique |
| média incorrect | 415 | `unsupported_media_type` | JSON attendu |
| body trop grand | 413 | `payload_too_large` | body > limite |
| non authentifié | 401 | `unauthorized` | session absente |
| interdit | 403 | `forbidden` ou `csrf_invalid` | rôle non Admin ou CSRF refusé |
| absent | 404 | `not_found` | Category ou Claim inexistante |
| conflit | 409 | code métier précis | `stale_category`, `claim_already_resolved` |
| rate limit | 429 | `rate_limit_exceeded` | trop de tentatives Login |
| technique | 500 | `internal_error` | panne DB ou incohérence interne |

### 400, 404 et 409

- **400** : le serveur ne peut pas construire une demande valide à partir de l'entrée.
- **404** : la ressource ciblée n'existe pas ou ne doit pas être révélée à cet acteur.
- **409** : la demande est formée, mais l'état courant empêche l'opération, par exemple version
  optimiste obsolète ou Claim déjà résolue.

### 401 et 403

- **401** : aucune session valide n'établit l'identité ; Login utilise aussi 401 pour des
  credentials invalides avec un message anti-énumération.
- **403** : l'identité est connue, mais le rôle, le contexte ou la preuve CSRF interdit l'action.

SERVER-D précisera les nuances de sécurité.

## 18. Sentinels, wrapping et `errors.Is`

Un package peut déclarer une erreur de catégorie :

```go
var ErrCategoryNotFound = errors.New("category not found")
```

Le repository ou le service peut l'envelopper avec du contexte interne :

```go
fmt.Errorf("categories service: list: %w", cause)
```

`%w` préserve la chaîne de causes. Le handler utilise `errors.Is(err,
ErrCategoryNotFound)` pour reconnaître la catégorie sans comparer le texte de `err.Error()`.

Exemple de flux Categories :

```text
contrainte / résultat PostgreSQL
  ↓ repository reconnaît pg error ou absence
sentinel Category
  ↓ service peut envelopper avec %w
errors.Is dans handler
  ↓
404 not_found ou 409 métier
```

`errors.As` sert lorsqu'une erreur possède un type et des informations structurées. Les
repositories l'utilisent notamment pour extraire `*pgconn.PgError`, inspecter son code et parfois
son nom de contrainte. Products et Settings l'utilisent aussi pour reconnaître une erreur typée
de taille maximale. `errors.Is` répond « cette catégorie est-elle dans la chaîne ? » ;
`errors.As` répond « une valeur de ce type est-elle dans la chaîne ? ».

## 19. Neutraliser les erreurs techniques

Un handler ne copie pas directement `err.Error()` dans la réponse. Une panne DB, un chemin de
fichier, une contrainte SQL ou un détail interne devient généralement :

```text
HTTP 500
{"error":{"code":"internal_error","message":"Une erreur interne est survenue."}}
```

Le contexte technique peut rester dans la chaîne Go grâce à `%w`, mais la frontière HTTP le
remplace par une réponse neutre. Cela évite d'exposer SQL, stack, chemin filesystem ou secret.

À cette baseline, les handlers ne possèdent pas un logger central commun et la plupart des
mappings 500 n'écrivent pas individuellement la cause dans les logs. Le middleware métrique
compte le statut 500, tandis que les logs explicites se concentrent surtout sur le démarrage et
le worker. Il ne faut donc pas prétendre que chaque erreur HTTP technique est journalisée avec
sa cause ; SERVER-O analysera précisément l'observabilité.

## 20. Health, readiness, métriques et pprof

| Route | Ce qu'elle prouve | Dépendance |
|---|---|---|
| `GET /health` | le processus HTTP répond | aucune requête DB |
| `GET /ready` | PostgreSQL répond dans un délai de 1,5 s | `pool.Ping` |
| `GET /metrics/runtime` | snapshot pool, runtime Go et trafic HTTP | stats en mémoire, pas de requête SQL métier |
| `/debug/pprof/...` | profils de diagnostic du processus Go | runtime Go |

Health et readiness ne répondent pas à la même question : un processus peut être vivant alors
que PostgreSQL est indisponible. Readiness renvoie 503 et `{"status":"not_ready"}` sans exposer
l'erreur DB.

Pprof aide à examiner goroutines, heap, allocations, threads, blocages, mutex, CPU et traces.
Ces informations sont sensibles pour l'exploitation ; Caddy refuse `/debug` sur la frontière
publique. SERVER-O détaillera ces routes et leurs métriques.

## 21. Trois parcours complets

### A. GET Admin Categories réussi

```text
GET /admin/categories?customer_type=INDIVIDUAL
  → http.Server
  → Metrics
  → ServeMux
  → RequireAuthentication
  → session.Validate
  → Identity dans context
  → RequireAdmin
  → Categories.Handler.List
  → parse query
  → Categories.Service.List
  → Categories.Repository
  → PostgreSQL
  → []Category
  → []categoryDTO
  → 200 application/json, no-store
```

### B. POST Admin Categories réussi

```text
POST /admin/categories
  → Metrics
  → ServeMux
  → RequireMutationAuthentication
       session + X-CSRF-Token
  → Identity dans context
  → RequireAdmin
  → Handler.Create
       query + Content-Type + 16 KiB + strict JSON
  → Service.Create
  → Repository.Create
  → categoryDTO
  → 201 + Location + JSON
```

### C. Category absente ou version obsolète

```text
Repository result
  → ErrCategoryNotFound ou ErrStaleCategory
  → Service / wrapping éventuel
  → Handler: errors.Is
  → 404 not_found
     ou 409 stale_category
  → enveloppe JSON neutre
```

Un ID de chemin `01` n'atteint même pas le service : le parser du handler retourne directement
400 `invalid_request`.

## 22. Méthode de lecture du code HTTP

### Retrouver une route

1. Cherchez son URL dans `api/internal/http/router.go`.
2. Lisez la méthode HTTP dans le pattern.
3. Lisez les wrappers de l'extérieur vers l'intérieur.
4. Identifiez la méthode du handler.
5. Ouvrez son fichier et trouvez l'appel au service.
6. Ouvrez le test `*_router_test.go` pour la protection et le test du handler pour le contrat.

### Lire un handler

1. Quels paramètres de chemin lit-il ?
2. Quelles queries accepte-t-il ?
3. Quels headers exige-t-il ?
4. Quelle limite applique-t-il au body ?
5. Quelle forme JSON et quels champs valide-t-il ?
6. Quelle commande transmet-il au service ?
7. Comment mappe-t-il les erreurs ?
8. Quel statut, quels headers et quel DTO renvoie-t-il ?

### Retrouver une erreur depuis son code JSON

Pour `stale_category` :

```text
rechercher "stale_category"
  → writeCategoryServiceError
  → errors.Is(err, ErrStaleCategory)
  → rechercher ErrStaleCategory
  → service / repository
  → test HTTP + test métier + test DB
```

Cette méthode part du contrat visible et remonte vers sa cause sans supposer où elle est créée.

## 23. Pièges fréquents

- Croire que toutes les routes sont publiques parce qu'elles partagent le même mux.
- Lire les wrappers de middleware dans le mauvais ordre.
- Confondre authentification, autorisation Admin et validation CSRF.
- Supposer que toutes les mutations utilisent POST : FoodShop emploie aussi PUT, PATCH et DELETE.
- Penser que `r.PathValue` valide l'ID : il extrait seulement du texte.
- Accepter `01` parce que `ParseInt` sait le lire : FoodShop exige souvent une forme canonique.
- Ignorer les query params inconnus ou dupliqués.
- Décoder un body avant de le borner.
- Croire que `DisallowUnknownFields` détecte les clés dupliquées.
- Généraliser le décodeur strict Categories à Login ou à tous les endpoints.
- Confondre DTO HTTP, modèle métier et row SQL.
- Envoyer `err.Error()` au client.
- Confondre 400, 404 et 409.
- Attendre un body JSON après 204 ou 304.
- Croire que health garantit la disponibilité de PostgreSQL.
- Exposer pprof parce qu'il n'a pas de middleware de session.
- Représenter un `BIGINT` en nombre JavaScript sans vérifier le contrat string.
- Traiter une date civile comme un timestamp UTC.

## 24. Exercices corrigés

### Exercice 1 — Compter les routes

**Question.** Combien de patterns sont déclarés dans `router.go` et combien sont effectifs avec
pprof ?

**Correction.** 123 dans `router.go`, plus 11 pprof, soit 134.

### Exercice 2 — Lire les wrappers

**Question.** Dans `requireAuthentication(auth.RequireAdmin(handler))`, qui s'exécute d'abord ?

**Correction.** `RequireAuthentication`, car il enveloppe le handler déjà décoré par
`RequireAdmin`.

### Exercice 3 — Trouver un paramètre

**Question.** Comment le handler lit-il `{itemID}` ?

**Correction.** Avec `r.PathValue("itemID")`, puis un parser valide le texte.

### Exercice 4 — Expliquer 01

**Question.** Pourquoi `01` peut-il être refusé alors que sa valeur numérique est 1 ?

**Correction.** La représentation n'est pas canonique ; plusieurs helpers exigent que le texte
reformaté soit identique à l'entrée.

### Exercice 5 — Query inconnue

**Question.** Que devient `GET /admin/claims?surprise=1` ?

**Correction.** Le parser Claims refuse la clé inconnue et le handler renvoie 400
`invalid_request`.

### Exercice 6 — Cursor ou page

**Question.** Peut-on fournir `mode=cursor` et `page=2` à Admin Orders ?

**Correction.** Non. Le parser interdit `page` en mode cursor.

### Exercice 7 — Body trop grand

**Question.** Pourquoi lire `limite+1` octets ?

**Correction.** Pour distinguer un body exactement à la limite d'un body qui la dépasse.

### Exercice 8 — Champ inconnu et doublon

**Question.** `DisallowUnknownFields` suffit-il à refuser deux clés `name` ?

**Correction.** Non. Categories effectue un parcours séparé des tokens pour les doublons.

### Exercice 9 — Identité

**Question.** Le handler Admin relit-il le cookie pour connaître l'utilisateur ?

**Correction.** Non. Le middleware a placé une `Identity` typée dans le contexte.

### Exercice 10 — 204

**Question.** Quel JSON faut-il décoder après une suppression Categories réussie ?

**Correction.** Aucun : la réponse est 204 No Content.

### Exercice 11 — 401 ou 403

**Question.** Un USER authentifié appelle une route Admin. Quel statut est attendu ?

**Correction.** 403, car l'identité est connue mais le rôle est interdit.

### Exercice 12 — Erreur enveloppée

**Question.** Pourquoi employer `errors.Is` plutôt qu'une égalité de texte ?

**Correction.** `errors.Is` traverse les erreurs enveloppées par `%w` et reconnaît la catégorie
sans dépendre du message.

### Exercice 13 — Health ou ready

**Question.** Quelle route prouve que PostgreSQL répond ?

**Correction.** `/ready`; `/health` prouve seulement que le processus HTTP répond.

### Exercice 14 — ETag

**Question.** Quel statut peut éviter de retransmettre une image inchangée ?

**Correction.** 304 Not Modified si `If-None-Match` correspond à l'ETag courant.

### Exercice 15 — Erreur SQL

**Question.** Une erreur SQL inattendue doit-elle apparaître dans `message` ?

**Correction.** Non. Le client reçoit un code et un message internes neutralisés.

## 25. Quiz expliqué

1. **FoodShop utilise-t-il Gin ?** Non, son router repose sur `net/http.ServeMux`.
2. **L'ordre de déclaration départage-t-il `/export` et `/{id}` ?** Non, le mux choisit le
   pattern le plus spécifique.
3. **Toutes les routes directes sont-elles sans protection ?** Non ; les handlers publics ont
   leurs propres validations, rate limits ou tokens.
4. **Un GET Admin exige-t-il le CSRF ?** Non ; il exige session et rôle Admin.
5. **Une mutation Admin exige-t-elle seulement le rôle ?** Non ; session et CSRF précèdent le rôle.
6. **Le contexte contient-il le token de session ?** Non ; il contient l'identité typée.
7. **Toutes les queries inconnues sont-elles forcément ignorées ?** Non ; plusieurs parsers les refusent.
8. **Toutes les listes utilisent-elles page/limit ?** Non ; Admin Orders propose aussi un cursor.
9. **`application/json` suffit-il pour un upload image ?** Non ; l'upload attend multipart/form-data.
10. **Tout JSON syntaxiquement valide est-il accepté ?** Non ; le contrat structurel et le métier
    appliquent d'autres validations.
11. **Login détecte-t-il explicitement les clés dupliquées ?** Pas dans son helper actuel.
12. **Un ID `BIGINT` est-il généralement un nombre JSON ?** Non ; les DTO l'exposent généralement
    comme chaîne.
13. **Un statut 409 indique-t-il une panne DB ?** Non ; il représente normalement un conflit
    d'état, de version ou d'unicité connu.
14. **Les causes 500 sont-elles envoyées au client ?** Non ; la réponse est neutralisée.
15. **Pprof est-il protégé par une session Admin ?** Non ; sa protection est la frontière réseau privée.

## 26. TP guidés

### TP 1 — Suivre une lecture Admin

1. Trouvez `GET /admin/categories` dans `router.go`.
2. Écrivez les middlewares dans leur ordre d'exécution.
3. Ouvrez `categories.Handler.List`.
4. Suivez `categoryAudience`, le service et le repository.
5. Repérez le mapping `toCategoryDTO` et le writer JSON.
6. Vérifiez les cas 401, 403, 400 et 500 dans les tests router/handler.

**Résultat attendu.** Un diagramme complet de la requête au JSON, sans attribuer le parsing de
query au router ni la lecture SQL au handler.

### TP 2 — Comparer deux décodeurs

1. Ouvrez `categories.decodeCategoryJSON`.
2. Ouvrez `auth.Handler.Login`.
3. Comparez Content-Type, limite, UTF-8, racine, champs inconnus, doublons et trailing JSON.
4. Notez les garanties communes et les différences.

**Résultat attendu.** Categories refuse explicitement les doublons ; Login n'offre pas cette
garantie spécifique à HEAD. Les deux bornent le body, vérifient JSON et refusent le trailing.

### TP 3 — Remonter une erreur métier

1. Cherchez `stale_category`.
2. Identifiez la sentinel reconnue par le handler.
3. Retrouvez où le repository la produit.
4. Vérifiez l'usage de `%w`, `errors.Is` ou `errors.As` sur le chemin.
5. Ouvrez les tests qui figent le statut et le code JSON.

**Résultat attendu.** Une explication séparant cause PostgreSQL, catégorie métier interne et
contrat HTTP public.

## 27. Sources vérifiées

Ce chapitre a été recoupé avec :

- [`api/internal/http/router.go`](../../api/internal/http/router.go) et ses tests router ;
- [`api/internal/auth/middleware.go`](../../api/internal/auth/middleware.go), Login, Logout et Me ;
- les handlers et tests de [`categories`](../../api/internal/categories),
  [`products`](../../api/internal/products), [`orders`](../../api/internal/orders),
  [`claims`](../../api/internal/claims), [`users`](../../api/internal/users),
  [`companies`](../../api/internal/companies), [`stock`](../../api/internal/stock) et
  [`settings`](../../api/internal/settings) ;
- [`api/internal/observability`](../../api/internal/observability) pour métriques, readiness et pprof ;
- [`deploy/Caddyfile`](../../deploy/Caddyfile) pour la frontière privée des routes infrastructure.

## 28. Points à retenir

- Le `ServeMux` standard associe méthode et chemin à une chaîne de handlers.
- Le router assemble ; chaque domaine garde son parsing, ses DTOs et son mapping d'erreurs.
- L'ordre des middlewares garantit qu'identité et audience existent avant les permissions et handlers.
- Path, query, headers et body sont quatre entrées distinctes à valider.
- Les décodeurs stricts bornent le body et peuvent refuser UTF-8 invalide, racine incorrecte,
  champs inconnus, doublons et trailing JSON, mais leurs garanties varient selon le domaine.
- Le handler valide le protocole ; le service porte le métier ; le repository porte la persistance.
- Les erreurs internes peuvent rester enveloppées en Go tout en devenant un contrat HTTP neutre.
- Les formats string des IDs, timestamps, dates, montants et quantités font partie du contrat.
- Health, readiness, metrics et pprof ont des buts différents et des frontières d'exposition différentes.
