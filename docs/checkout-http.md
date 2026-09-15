# API HTTP Checkout FoodShop — guide pédagogique

Le guide [`docs/checkout.md`](checkout.md) explique le métier Checkout : client,
catalogue, prix, stock, livraison, idempotence et transaction PostgreSQL. Le présent
guide explique comment ce métier devient accessible par HTTP. Il suit la requête
depuis le navigateur jusqu'à PostgreSQL, puis suit la réponse dans le sens inverse.

## 1. Que se passe-t-il lorsque le frontend envoie « Commander » ?

```text
Client HTTP
(futur Angular)
   ↓
POST /orders/checkout
   ↓
FoodShop API
   ↓
CheckoutService
   ↓
PostgreSQL
   ↓
réponse JSON
```

Dans ces schémas, Angular représente le futur client de FoodShop. La version 47F
livre l'API HTTP Checkout, mais pas encore l'écran Angular qui l'appellera.

### Le vocabulaire HTTP minimum

HTTP est le protocole d'échange entre un client et un serveur. Son vocabulaire
minimum se lit ainsi :

| Terme | Signification | Exemple FoodShop |
|---|---|---|
| Méthode | Action HTTP demandée | `POST` |
| Chemin | Adresse de la ressource | `/orders/checkout` |
| Header | Information accompagnant le message | `Idempotency-Key` |
| Body | Contenu principal envoyé | JSON des articles |
| Status code | Résultat numérique HTTP | 200, 400 ou 409 |
| Request / requête | Message client vers serveur | POST Checkout |
| Response / réponse | Message serveur vers client | Order en JSON |
| Endpoint | Méthode et chemin exposés ensemble | `POST /orders/checkout` |
| Handler | Code Go qui reçoit la requête et écrit la réponse | `Handler.Checkout` |
| Middleware | Handler qui enveloppe un autre Handler | Authentification et CSRF |
| DTO | Structure consacrée au transport des données | `checkoutRequestDTO` |

`POST` n'est pas un chemin. `/orders/checkout` n'est pas une méthode. Ensemble,
`POST /orders/checkout` désigne l'endpoint.

## 2. Le contrat public réel

```text
Méthode             POST
Chemin              /orders/checkout
Authentification    cookie de session FoodShop
Protection CSRF     header X-CSRF-Token
Format du body      application/json, éventuellement charset=utf-8
Idempotence         header Idempotency-Key unique
Taille maximale     16 KiB, soit 16 384 octets
Succès               200 OK
Cache                Cache-Control: no-store
```

Exemple conceptuel avec des valeurs exclusivement fictives :

```bash
curl -X POST http://localhost:8080/orders/checkout \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: CHECKOUT-ABC' \
  -H 'X-CSRF-Token: CSRF_EXEMPLE' \
  -H 'Cookie: foodshop_session=SESSION_EXEMPLE' \
  --data '{
    "company_id": "50",
    "items": [
      {"product_id": "10", "quantity": "1.500"}
    ]
  }'
```

`-X POST` choisit la méthode. Chaque `-H` ajoute un header. `--data` (forme longue
de `-d`) fournit le body JSON. `curl` propose aussi `-b` comme option dédiée aux
cookies, par exemple `-b "foodshop_session=SESSION_EXEMPLE"`; le header `Cookie`
utilisé ci-dessus est équivalent. La vraie valeur de session ou de CSRF ne doit jamais être copiée dans
une documentation, un log ou un dépôt Git.

Le résultat apparaît rapidement dans l'autre sens :

```http
HTTP/1.1 200 OK
Content-Type: application/json
Cache-Control: no-store

{"order":{"id":"42","company_id":null,"status":"PENDING"},"items":[],"events":[]}
```

Les données sont fictives ; la réponse complète est détaillée plus loin.

### Pourquoi les identifiants et la quantité sont-ils des chaînes ?

Un `BIGINT` PostgreSQL peut atteindre `9223372036854775807`. Cette valeur dépasse
`Number.MAX_SAFE_INTEGER` de JavaScript. Une chaîne conserve chaque chiffre :

```json
{"id":"9223372036854775807"}
```

Une quantité décimale doit également rester exacte. Le texte `"1.500"` arrive
intact au domaine Go, qui le transforme en milli-unités sans `float64`.

## 3. Vue globale du parcours

```text
Browser / Angular
      ↓ requête HTTP POST
http.ServeMux
      ↓ route exacte
RequireMutationAuthentication
      ↓ cookie Session + X-CSRF-Token
sessions.Identity dans context.Context
      ↓
orders.Handler.Checkout
      ↓ lit Idempotency-Key
décodage JSON strict
      ↓
checkoutRequestDTO
      ↓ conversion des IDs seulement
orders.CheckoutRequest
      ↓
orders.CheckoutService
      ↓ transaction
PostgreSQL
      ↓
orders.OrderDetail
      ↓
checkoutResponseDTO
      ↓ encoding/json
HTTP 200 + application/json + no-store
```

Chaque transition a une responsabilité unique :

| Responsabilité | Couche |
|---|---|
| Envoyer le protocole HTTP | Browser / Angular |
| Choisir le Handler | Router `http.ServeMux` |
| Prouver l'identité et le CSRF | Middleware Auth |
| Traduire HTTP vers le domaine | Handler Orders |
| Décider les règles Checkout | CheckoutService |
| Verrouiller et persister atomiquement | PostgreSQL |
| Traduire le domaine vers JSON | DTO de réponse et `encoding/json` |

## 4. Lire `net/http` dans le code Go

### Le contrat concret `http.Handler`

La bibliothèque standard définit essentiellement ce contrat :

```go
type Handler interface {
    ServeHTTP(ResponseWriter, *Request)
}
```

Un `http.Handler` est donc toute valeur qui sait recevoir un `ResponseWriter` et
un pointeur vers une `Request`. `ServeHTTP` est la méthode appelée par `net/http`
pour traiter une requête.

`http.HandlerFunc` est un adaptateur : il prend une fonction compatible et lui
donne une méthode `ServeHTTP`, afin qu'elle devienne un `http.Handler`.

```text
fonction orderHandler.Checkout
             ↓
http.HandlerFunc(orderHandler.Checkout)
             ↓
        http.Handler
             ↓
          ServeMux
```

Deux noms proches ne désignent pas le même objet :

- `http.Handler` est l'interface standard de Go ;
- `orders.Handler` est une structure FoodShop qui contient un
  `CheckoutProcessor` et expose la méthode `Checkout`.

La méthode centrale possède cette forme réelle :

```go
func (handler *Handler) Checkout(w http.ResponseWriter, r *http.Request)
```

- `func` déclare une fonction ou une méthode.
- `(handler *Handler)` est le **receiver** : cette fonction appartient à
  `*Handler`. Le pointeur donne accès à l'instance qui contient le Service.
- `Checkout` est le nom exporté de la méthode.
- `w` est la variable qui représente la réponse à construire.
- `http.ResponseWriter` est une interface : Go fournit l'implémentation réelle.
- `r` est la requête reçue.
- `*http.Request` est un pointeur, afin de transmettre une requête riche sans la
  recopier et de dériver une requête portant un nouveau contexte.

### `http.ResponseWriter`

Une réponse se construit dans cet ordre :

```go
w.Header().Set("Content-Type", "application/json")
w.Header().Set("Cache-Control", "no-store")
w.WriteHeader(http.StatusOK)
_ = json.NewEncoder(w).Encode(value)
```

1. `Header()` donne la collection des headers.
2. `Set` fixe une valeur.
3. `WriteHeader` envoie le status.
4. `Encode` écrit le body JSON.

Après le début du body, les headers sont déjà partis vers le client. Le Handler
ne peut donc plus remplacer proprement le status par un autre.

### `*http.Request`

La requête contient notamment :

- `r.Header` : `Content-Type`, `Idempotency-Key`, `X-CSRF-Token` ;
- `r.Body` : le flux JSON ;
- `r.Context()` : annulation, deadline et Identity ;
- les cookies lus par le middleware d'authentification.

Le Handler ne lit pas directement PostgreSQL. Il appelle le Service.

## 5. Router et méthodes HTTP

La route est enregistrée ainsi dans `api/internal/http/router.go` :

```go
mux.Handle("POST /orders/checkout",
    requireMutationAuthentication(http.HandlerFunc(orderHandler.Checkout)))
```

Depuis Go 1.22, un motif `ServeMux` peut contenir la méthode et le chemin.
`http.HandlerFunc` adapte une fonction ayant la signature HTTP à l'interface
`http.Handler`.

| Requête | Comportement réel |
|---|---|
| `POST /orders/checkout` | Middleware puis Checkout |
| `GET`, `PUT`, `DELETE`, `OPTIONS` sur ce chemin | 405, `Allow: POST` |
| `/orders/checkout/` | 404 |
| `/orders//checkout` | 301 vers le chemin nettoyé |

Le 301 provient du comportement standard de `ServeMux`, pas du Service Checkout.

## 6. Middleware, session et CSRF

Un middleware enveloppe le Handler suivant :

```text
Request
   ↓
RequireMutationAuthentication
   ├─ refus → réponse 401 ou 403
   └─ accepté
          ↓
     Checkout Handler
```

Le cookie identifie une session persistée. Le middleware la valide et construit
une `sessions.Identity`. Comme Checkout modifie l'état, une session seule ne
suffit pas : `X-CSRF-Token` apporte une preuve supplémentaire.

Sans cette preuve, un site malveillant pourrait tenter de faire envoyer une
requête avec le cookie que le navigateur joint automatiquement. Le token CSRF
n'est ni placé dans le body Checkout, ni transmis au Service Orders.

### Authentication et authorization

| Question | Responsable |
|---|---|
| « Qui es-tu ? » | Middleware d'authentification |
| « Peux-tu créer cette commande ? » | CheckoutService |

Un ADMIN possède une session valide : il est authentifié. Le Service le refuse
cependant avec 403, car son rôle n'est pas autorisé à commander dans ce parcours.

## 7. Context et Identity

Le middleware crée un contexte dérivé contenant uniquement l'Identity :

```text
Context initial + sessions.Identity
              ↓
           Handler
              ↓ r.Context()
       CheckoutService
              ↓
         PostgreSQL
```

Le contexte conserve aussi l'annulation et la deadline de la requête. Si le
client disparaît ou si le délai expire, cette information peut atteindre les
requêtes PostgreSQL.

Exemple concret :

```text
Client envoie POST Checkout
        ↓
Serveur commence le traitement
        ↓
Client ferme la connexion
        ↓
r.Context() est annulé
        ↓
Handler transmet CE MÊME Context
        ↓
CheckoutService le transmet aux Repository
        ↓
PostgreSQL/pgx peut interrompre le travail
        ↓
transaction non validée
```

Le Handler ne remplace pas ce contexte par `context.Background()`. Le faire
pourrait laisser le serveur poursuivre un travail devenu inutile après le départ
du client. L'interruption dépend du moment précis et de la propagation par Go,
pgx et PostgreSQL ; le contexte la rend possible sans promettre un arrêt instantané.

Dans le Handler, la conversion est volontairement étroite :

```go
ordersIdentity := CheckoutIdentity{
    UserID:       identity.UserID,
    Role:         identity.Role,
    CustomerType: identity.CustomerType,
}
```

L'email n'est pas transmis : il ne sert pas à la décision Checkout. Le Service
recharge les faits persistants nécessaires dans sa transaction.

## 8. L'interface `CheckoutProcessor`

```go
type CheckoutProcessor interface {
    Checkout(
        context.Context,
        CheckoutIdentity,
        CheckoutRequest,
    ) (OrderDetail, error)
}
```

- `type` nomme un type.
- `interface` décrit un contrat de méthodes.
- les trois paramètres sont le contexte, l'identité et la requête métier.
- les deux retours sont le détail de commande ou une erreur.

Go utilise la satisfaction implicite : `*CheckoutService` satisfait l'interface
parce qu'il possède exactement cette méthode. Un double de test peut satisfaire
le même contrat sans hériter d'une classe ni déclarer `implements`.

Le `Handler` conserve seulement cette dépendance :

```go
type Handler struct {
    checkout CheckoutProcessor
}
```

Il ne conserve aucune donnée propre à une requête et peut donc être partagé par
plusieurs requêtes simultanées.

## 9. DTO : séparer JSON et domaine

DTO signifie **Data Transfer Object**. Une structure HTTP dédiée évite de
sérialiser directement les structures métier ou PostgreSQL.

```text
JSON → checkoutRequestDTO → CheckoutRequest
OrderDetail → checkoutResponseDTO → JSON
```

La structure d'entrée réelle est :

```go
type checkoutRequestDTO struct {
    CompanyID *string                  `json:"company_id"`
    Items     []checkoutItemRequestDTO `json:"items"`
}

type checkoutItemRequestDTO struct {
    ProductID string `json:"product_id"`
    Quantity  string `json:"quantity"`
}
```

`*string` représente une valeur facultative : `nil` correspond à un champ absent
ou à `null`. `[]checkoutItemRequestDTO` est une slice, donc une séquence de taille
variable. Le tag ``json:"product_id"`` relie `ProductID` au nom JSON
`product_id`.

La casse est contrôlée explicitement. `items` est accepté ; `Items`, `productId`,
`Product_ID` et `Quantity` sont refusés.

## 10. Identifiants canoniques

`parseCheckoutHTTPID` transforme la représentation HTTP en `int64` :

```text
"10"                    → 10
"9223372036854775807"   → MaxInt64
"01", "-1", "+1"       → refus
"1e3", "1.0", " 1"     → refus
```

La fonction exige une chaîne non vide, un premier chiffre différent de zéro,
uniquement des chiffres ASCII, puis utilise `strconv.ParseInt`. Aucun nombre
flottant ne participe à cette conversion.

Le Handler ne parse pas la Quantity métier. Il garantit seulement qu'elle est
une chaîne JSON, puis le Service appelle `ParseQuantity` :

```text
"1.500" → transmis exactement
"1e3"   → transmis, puis refusé par le domaine
1.5     → refusé par HTTP car le type JSON est incorrect
```

## 11. Content-Type et limite de taille

`Content-Type` annonce le format du body. FoodShop accepte :

```text
application/json
application/json; charset=utf-8
application/json; charset=UTF-8
```

Un header absent, `text/plain`, un autre charset, un paramètre supplémentaire ou
plusieurs valeurs produisent 415 `unsupported_media_type`.

Le body est lu ainsi :

```go
payload, err := io.ReadAll(io.LimitReader(r.Body, maxCheckoutBody+1))
```

`io.LimitReader` arrête la lecture après 16 385 octets. Cela permet de distinguer
une entrée autorisée de 16 384 octets d'une entrée trop grande, qui reçoit 413.

## 12. JSON strict

FoodShop vérifie successivement :

1. le media type ;
2. la taille ;
3. l'UTF-8 ;
4. un objet racine non vide ;
5. l'absence de propriétés dupliquées ;
6. les noms de champs exacts ;
7. les types JSON ;
8. l'absence d'une deuxième valeur JSON.

```json
{"items":[{"product_id":"10","quantity":"1.500"}]}
```

est accepté par la frontière HTTP. Les exemples suivants sont refusés :

```json
null
[]
{"Items":[]}
{"items":[],"unexpected":true}
{"items":[]} []
{"items":[{"product_id":10,"quantity":1.5}]}
```

### Champs inconnus et casse

```go
decoder.DisallowUnknownFields()
```

refuse un champ comme `unexpected`. `encoding/json` accepte toutefois par défaut
certaines variantes de casse et la dernière occurrence d'un champ dupliqué.
FoodShop ajoute donc `UnmarshalJSON`, `rejectUnknownCheckoutFields` et un parcours
des tokens pour imposer le contrat exact.

### Propriétés dupliquées

```json
{
  "product_id": "10",
  "product_id": "20"
}
```

est ambigu : différents intermédiaires pourraient choisir des valeurs différentes.
Le détecteur parcourt la structure JSON récursivement et mémorise les propriétés
de chaque objet. Il ne fait pas une recherche textuelle, et les chaînes contenant
le même texte ne sont donc pas des faux doublons.

## 13. `Idempotency-Key` côté HTTP

La règle métier détaillée se trouve dans `docs/checkout.md`. Côté transport, la
clé est un header et non une propriété du JSON :

```text
Idempotency-Key: CHECKOUT-ABC
```

Le code utilise :

```go
values := r.Header.Values("Idempotency-Key")
```

`Header.Get` ne permettrait pas de contrôler correctement plusieurs lignes.
`Header.Values` rend la liste brute : FoodShop exige exactement une valeur.
La valeur n'est pas nettoyée silencieusement ; le Service refuse la chaîne vide,
l'UTF-8 invalide, les espaces extérieurs et plus de 128 caractères. Une valeur
unique `A,B` reste autorisée par le contrat actuel.

La clé et son hash ne sont jamais présents dans la réponse.

## 14. Lire `Handler.Checkout` en sept étapes

Le corps réel peut se lire comme cette séquence :

```go
identity, ok := auth.IdentityFromContext(r.Context())
idempotencyKey, err := readCheckoutIdempotencyKey(r)
var dto checkoutRequestDTO
decodeCheckoutRequest(w, r, &dto)
request, err := checkoutRequestFromDTO(dto, idempotencyKey)
detail, err := handler.checkout.Checkout(r.Context(), checkoutIdentity, request)
writeCheckoutJSON(w, http.StatusOK, checkoutResponseFromOrderDetail(detail))
```

1. **Identity** : lire l'identité déposée par le middleware.
2. **Header** : exiger une seule `Idempotency-Key`.
3. **JSON** : lire strictement le body dans `dto`.
4. **Conversion** : transformer les IDs canoniques en `int64`.
5. **Service** : transmettre contexte, identité et requête.
6. **Réponse** : convertir `OrderDetail` en DTO public.
7. **HTTP 200** : encoder le JSON avec `no-store`.

`:=` déclare des variables locales et leur affecte les retours. `&dto` passe un
pointeur pour que le décodeur remplisse la structure. `err != nil` signifie que
l'appel a échoué. `return` arrête immédiatement le Handler après avoir écrit une
réponse d'erreur.

### Ce que le Handler ne fait pas

Le Handler ne :

- contrôle pas le stock ;
- calcule pas la TVA ;
- choisit pas la date de livraison ;
- décide pas des permissions Company ;
- écrit pas de SQL ;
- gère pas les retries de numéro de commande.

Il traduit HTTP vers le domaine, puis le domaine vers HTTP.

## 15. La réponse dédiée

La réponse possède trois parties :

```text
checkoutResponseDTO
├── order
├── items[]
└── events[]
```

Exemple compact :

```json
{
  "order": {
    "id": "42",
    "order_number": "FS-20260906-ABCDEF",
    "customer_user_id": "11",
    "company_id": null,
    "created_by_user_id": "11",
    "status": "PENDING",
    "payment_mode": "DELIVERY",
    "payment_status": "PENDING",
    "customer": {
      "number": "C-001",
      "name": "Élodie d'Exemple",
      "email": null,
      "phone": null
    },
    "delivery_address": {
      "address": "Rue Exemple 1",
      "postal_code": "1000",
      "locality": "Lausanne",
      "country": "CH"
    },
    "totals": {
      "total_ht_exact_cents": "4000.000",
      "total_ht_cents": "4000",
      "total_vat_cents": "324",
      "total_ttc_cents": "4324"
    },
    "created_at": "2026-09-06T18:30:00.123456Z",
    "updated_at": "2026-09-06T18:30:00.123456Z"
  },
  "items": [{
    "id": "101",
    "product_id": "10",
    "product_reference": "REF-10",
    "product_name": "Produit exemple",
    "product_detail": null,
    "product_origin": "CH",
    "product_unit": "PIECE",
    "quantity": "1.000",
    "unit_price_cents": 4000,
    "vat_rate": "8.10",
    "line_ht_exact_cents": "4000.000",
    "line_total_cents": "4000",
    "created_at": "2026-09-06T18:30:00.123456Z"
  }],
  "events": [{
    "id": "201",
    "event_type": "CREATED",
    "created_by_user_id": "11",
    "created_at": "2026-09-06T18:30:00.123456Z"
  }]
}
```

### Money, Quantity et dates

| Valeur | JSON | Pourquoi |
|---|---|---|
| `UnitPriceCents` | entier `int32` | Le prix catalogue unitaire tient dans ce domaine. |
| `ExactAmount` | chaîne | Conserve les millièmes de centime exacts. |
| `Cents` | chaîne | Peut dépasser la précision sûre JavaScript. |
| `VATRate` | chaîne | Préserve la représentation décimale. |
| `Quantity` | chaîne | Préserve les trois décimales exactes. |

La date de livraison planifiée reste calculée et persistée côté serveur, mais elle
n'est pas exposée dans la réponse client. Les champs `created_at` et `updated_at`
sont des instants UTC encodés en `RFC3339Nano`.

### `null`, champ absent, `[]`

`"company_id": null` dit explicitement qu'une commande n'appartient pas à une
Company. Les snapshots facultatifs, `product_id` historique et acteur d'événement
restent également présents avec `null`. Aucun tag `omitempty` ne les fait disparaître.

Les collections vides deviennent `"items":[]` et `"events":[]`. Le frontend peut
ainsi toujours les parcourir sans traiter un cas `null` supplémentaire.

### Encodage sûr

FoodShop utilise `encoding/json`, sans concaténer manuellement des fragments de
JSON. La bibliothèque échappe correctement guillemets, nouvelles lignes et
séquences HTML telles que `</script>`, tout en préservant l'Unicode.

## 16. Pourquoi création et replay renvoient 200

Une première création et un replay idempotent renvoient le même `OrderDetail`.
Le Service ne retourne pas un drapeau « created ». Le Handler répond donc 200
dans les deux cas, sans inventer un 201 ni une différence HTTP artificielle.

```text
premier POST       → 200 + Order 42
replay identique   → 200 + même Order 42
```

## 17. Erreurs publiques

```json
{
  "error": {
    "code": "conflict",
    "message": "Conflit avec l'état actuel de la commande."
  }
}
```

Le `code` est stable pour Angular. Le `message` est contrôlé par le serveur et
lisible par un humain.

| Status | Code | Exemple FoodShop |
|---:|---|---|
| 400 | `invalid_request` | ID non canonique ou Quantity invalide |
| 401 | `unauthorized` | session absente ou invalide |
| 403 | `csrf_invalid` | preuve CSRF absente ou incorrecte |
| 403 | `forbidden` | rôle ou permission Company refusé |
| 404 | `not_found` | Product ou Company introuvable |
| 409 | `conflict` | idempotence différente, stock insuffisant, Product inactif |
| 413 | `payload_too_large` | body supérieur à 16 KiB |
| 415 | `unsupported_media_type` | `text/plain` |
| 422 | `unprocessable_order` | minimum particulier CHF 40 non atteint |
| 500 | `internal_error` | panne PostgreSQL ou configuration interne |

400 signifie que la requête elle-même n'est pas valide. 422 signifie que son
protocole est valide, mais que la commande ne peut pas être traitée selon une
règle métier. 403 peut venir du middleware CSRF ou de l'autorisation métier.

Une erreur PostgreSQL reste privée. Le body ne contient jamais SQL, SQLSTATE,
nom pgx, secret, stack trace ou `err.Error()` brut.

Toutes les réponses Checkout, y compris les refus du middleware, portent
`Cache-Control: no-store`. Une commande peut contenir des informations personnelles
et transactionnelles qui ne doivent pas être stockées arbitrairement par un cache.

## 18. Wiring et injection de dépendances

`api/cmd/server/main.go` construit une seule fois :

```text
Pool PostgreSQL
      ↓
orders.NewTransactor
      ↓
orders.NewOrderNumberGenerator
      ↓
orders.NewCheckoutService
      ↓
orders.NewHandler
      ↓
apihttp.NewRouter
```

L'injection de dépendances se résume ainsi : **on construit une dépendance, puis
on la donne à l'objet qui en a besoin**. Le CheckoutService est construit, puis
`NewHandler(checkoutService)` le donne au Handler. Chaque objet reçoit ainsi ce
dont il a besoin au lieu de le créer à chaque requête. `main.go` assemble ; il ne contient
aucun SQL métier.

Le Router reçoit `*orders.Handler`, puis enregistre sa méthode. La direction reste :

```text
cmd/server → internal/http → orders.Handler → CheckoutService → Repository
```

Le Service ne connaît ni Router, ni cookie, ni JSON.

## 19. Scénarios guidés de bout en bout

Toutes les valeurs de cette section sont fictives.

### 23.1 Individual

```text
UserID          101
Role            USER
CustomerType    INDIVIDUAL
Session         SESSION_EXEMPLE
CSRF            CSRF_EXEMPLE
Idempotency-Key CHECKOUT-IND-001
```

```json
{
  "items": [
    {"product_id": "501", "quantity": "2.000"}
  ]
}
```

1. `ServeMux` reconnaît `POST /orders/checkout`.
2. Le middleware valide la session puis le CSRF.
3. L'Identity 101 entre dans le contexte.
4. Le Handler lit `CHECKOUT-IND-001`.
5. Il décode le JSON dans le DTO.
6. Le DTO transforme `"501"` en `int64(501)`.
7. La Quantity reste exactement `"2.000"`.
8. Le CheckoutService applique le métier 47E.
9. PostgreSQL crée une Order `PENDING`.
10. `OrderDetail` revient au Handler.
11. Le DTO de réponse transforme IDs et Money.
12. Le client reçoit HTTP 200.

```json
{
  "order": {
    "id": "42",
    "company_id": null,
    "status": "PENDING",
    "payment_mode": "DELIVERY"
  }
}
```

### 23.2 Employee commandant pour une Company

```text
Employee UserID      301
Main Account UserID  200
CompanyID             50
```

La session appartient à l'Employee 301. Le body contient :

```json
{
  "company_id": "50",
  "items": [
    {"product_id": "501", "quantity": "2.000"}
  ]
}
```

Router, middleware et Handler transportent l'Identity et `CompanyID` jusqu'au
Service. Le Handler ne calcule aucune relation d'entreprise. Le Service 47E
valide la permission et résout :

```text
ACTOR               = Employee 301
OWNER               = Main Account 200
COMMERCIAL IDENTITY = Company 50
```

La réponse contient donc :

```json
{
  "customer_user_id": "200",
  "created_by_user_id": "301",
  "company_id": "50"
}
```

### 23.3 Deux erreurs, deux couches

Une Quantity numérique est un mauvais type JSON :

```json
{"items":[{"product_id":"501","quantity":1.5}]}
```

```text
decoder HTTP → 400 invalid_request
CheckoutService jamais appelé
PostgreSQL jamais atteint
```

Avec `"quantity":"10.000"`, le JSON est valide. La requête atteint le Service,
qui peut découvrir que le stock est insuffisant :

```text
HTTP accepte → Service → ErrInsufficientStock → Handler → 409 conflict
```

| Cas | Couche qui refuse | Status |
|---|---|---:|
| `quantity: 1.5` en nombre JSON | Decoder HTTP | 400 |
| Stock insuffisant | CheckoutService | 409 |

### 23.4 Replay idempotent

```text
Premier POST
User 101 + CHECKOUT-ABC + Body X
→ 200 → Order "42"

Deuxième POST
même owner + même clé + même body
→ HTTP valide → Service trouve Match
→ Order existante "42" → 200
```

Lors d'un Match, le Service restitue l'historique. Il ne rejoue pas la création :

```text
✗ nouveau pricing
✗ nouvelle vérification Stock de création
✗ nouveau calcul Delivery
✗ nouveau numéro
✗ INSERT d'une nouvelle Order
```

## 20. Race Detector Go

```bash
go test -race ./internal/orders ./internal/http
```

Une race mémoire existe lorsque deux goroutines accèdent simultanément à la même
donnée mémoire, qu'au moins une écrit, et qu'aucune synchronisation correcte ne
les protège. Un Handler singleton qui placerait des données de requête dans un
champ mutable serait dangereux. Ici, le Handler partage seulement une dépendance
et garde toutes les variables propres à la requête en local.

| Type | Exemple | Détecté par |
|---|---|---|
| Race mémoire Go | Deux goroutines modifient le même champ Handler | `go test -race` |
| Course métier DB | Deux Checkout utilisent la même Idempotency-Key | Tests PostgreSQL de concurrence |

Le Race Detector ne prouve pas l'idempotence PostgreSQL. Inversement, un test de
concurrence DB ne remplace pas le Race Detector Go.

## 21. Ce que 47F ne fait pas

47F ajoute la frontière HTTP du Checkout. Il ne :

- change pas les règles métier Checkout 47E ;
- décrémente pas le Stock ;
- crée pas de mouvement `SALE` ;
- crée pas d'`Invoice` ;
- crée pas le frontend Angular Checkout ;
- ajoute pas `GET /orders/{id}` ni de liste Orders ;
- ajoute pas la validation Admin ;
- ajoute pas le workflow de préparation ou livraison.

`POST /orders/checkout` crée ou retrouve une Order `PENDING`. Il ne finalise pas
la vente.

## 22. Disponible après 47F et travail futur

### Disponible après 47F

- `POST /orders/checkout` ;
- session et CSRF ;
- DTO et protocole JSON strict ;
- CheckoutService 47E ;
- création ou replay d'une Order `PENDING`.

### Futur

- écran Angular Checkout ;
- lecture du détail et liste Orders ;
- validation Admin ;
- préparation et livraison ;
- mouvement `SALE` ;
- `Invoice`.

## 23. Les vingt fichiers de 47F

Chaque fiche utilise la même structure afin de servir de catalogue de révision.

### 23.1 `api/internal/orders/checkout_http_handler.go`

#### Statut

Nouveau.

#### Rôle

Frontière HTTP qui orchestre la traduction requête/réponse.

#### Pourquoi ce fichier existe ou a changé

Rendre le CheckoutService accessible à net/http sans déplacer le métier dans HTTP.

#### Types / structures importants

CheckoutProcessor et Handler.

#### Fonctions / méthodes importantes

NewHandler, Handler.Checkout et writeCheckoutJSON.

#### Entrées

ResponseWriter, *Request, Identity, header et body JSON.

#### Sorties

HTTP 200 JSON ou enveloppe d’erreur publique.

#### Collaborations

auth.IdentityFromContext, décodeur, DTO et CheckoutService.

#### Exemple concret

handler.checkout.Checkout(r.Context(), identity, request) conserve le contexte.

#### À retenir

Le Handler traduit ; le Service décide.

### 23.2 `api/internal/orders/checkout_http_decode.go`

#### Statut

Nouveau.

#### Rôle

Valide le protocole entrant avant la conversion métier.

#### Pourquoi ce fichier existe ou a changé

Centraliser Content-Type, limite 16 KiB, UTF-8, JSON strict et Idempotency-Key.

#### Types / structures importants

Aucun type propre important ; deux erreurs sentinelles HTTP privées.

#### Fonctions / méthodes importantes

decodeCheckoutRequest, rejectDuplicateCheckoutJSONFields, isCheckoutJSONContentType et readCheckoutIdempotencyKey.

#### Entrées

Headers et flux r.Body.

#### Sorties

DTO rempli, ou réponse 400, 413 ou 415.

#### Collaborations

io, mime, encoding/json et helpers d’erreur HTTP.

#### Exemple concret

io.LimitReader lit au plus 16 385 octets.

#### À retenir

Les gardes de transport précèdent le Service.

### 23.3 `api/internal/orders/checkout_http_dto.go`

#### Statut

Nouveau.

#### Rôle

Définit les représentations JSON et les conversions HTTP/domaine.

#### Pourquoi ce fichier existe ou a changé

Stabiliser l’API, cacher les modèles internes et conserver les nombres exacts.

#### Types / structures importants

checkoutRequestDTO, checkoutItemRequestDTO et les DTO Order, Customer, Totals, Item et Event.

#### Fonctions / méthodes importantes

UnmarshalJSON, checkoutRequestFromDTO, parseCheckoutHTTPID et checkoutResponseFromOrderDetail.

#### Entrées

DTO d’entrée ou OrderDetail.

#### Sorties

CheckoutRequest ou checkoutResponseDTO.

#### Collaborations

encoding/json, strconv, time et types Orders.

#### Exemple concret

strconv.FormatInt transforme un BIGINT en chaîne JSON.

#### À retenir

Le domaine n’est jamais sérialisé directement.

### 23.4 `api/internal/orders/checkout_http_error.go`

#### Statut

Nouveau.

#### Rôle

Traduit les erreurs reconnues en réponses publiques.

#### Pourquoi ce fichier existe ou a changé

Empêcher la fuite des causes internes et fournir des codes stables à Angular.

#### Types / structures importants

checkoutErrorDTO et checkoutErrorEnvelope.

#### Fonctions / méthodes importantes

writeCheckoutServiceError, mapCheckoutError, isCheckoutRequestError et writeCheckoutError.

#### Entrées

Une error et un ResponseWriter.

#### Sorties

Status HTTP, code et message contrôlés.

#### Collaborations

errors.Is, sentinelles Orders, net/http et encoding/json.

#### Exemple concret

ErrStockNotFound devient 409 conflict.

#### À retenir

La classe de l’erreur compte ; son texte privé ne sort pas.

### 23.5 `api/internal/orders/checkout_http_handler_test.go`

#### Statut

Nouveau.

#### Rôle

Teste le Handler isolément avec un processeur espion.

#### Pourquoi ce fichier existe ou a changé

Prouver la traduction HTTP/domaine sans PostgreSQL.

#### Types / structures importants

checkoutProcessorSpy, checkoutIdentityValidator et structures de réponse utilisées par les assertions.

#### Fonctions / méthodes importantes

Helpers checkoutHandlerRequest, serveAuthenticatedCheckout et assertCheckoutSuccess.

#### Entrées

Requêtes httptest et résultats simulés du Service.

#### Sorties

Assertions sur appel, contexte, DTO et réponse.

#### Collaborations

orders.Handler, middleware Auth et httptest.

#### Exemple concret

La chaîne 1.500 doit parvenir inchangée au Service.

#### Tests importants

- `TestCheckoutHandlerIndividualSuccess` → prouve la réponse Individual et empêche une mauvaise conversion DTO.
- `TestCheckoutHandlerPreservesRequestStringsForService` → prouve la conservation des chaînes et empêche un parsing HTTP prématuré.
- `TestCheckoutHandlerEmployeePassesCompanyWithoutAuthorization` → prouve que le Handler transmet CompanyID et empêche une autorisation métier dans HTTP.

#### À retenir

Un test Handler cible la frontière, pas le métier.

### 23.6 `api/internal/orders/checkout_http_decode_test.go`

#### Statut

Nouveau.

#### Rôle

Teste chaque garde élémentaire du décodeur.

#### Pourquoi ce fichier existe ou a changé

Verrouiller le contrat de protocole indépendamment du Handler complet.

#### Types / structures importants

Aucun type de production ; failingCheckoutReader simule un échec de lecture.

#### Fonctions / méthodes importantes

decodeCheckoutForTest et les helpers de requête locaux.

#### Entrées

Content-Type, bodies et listes de headers variés.

#### Sorties

Succès de décodage ou erreur publique attendue.

#### Collaborations

checkout_http_decode.go et httptest.

#### Exemple concret

Une deuxième valeur JSON doit produire 400.

#### Tests importants

- `TestDecodeCheckoutRequestContentType` → prouve les media types acceptés et empêche un format ambigu.
- `TestDecodeCheckoutRequestStrictBody` → prouve la forme JSON stricte et empêche les valeurs supplémentaires.
- `TestDecodeCheckoutRequestBodyLimit` → prouve la limite exacte et empêche une lecture excessive.

#### À retenir

Chaque garde du décodeur possède une preuve ciblée.

### 23.7 `api/internal/orders/checkout_http_dto_test.go`

#### Statut

Nouveau.

#### Rôle

Teste les conversions et représentations exactes des DTO.

#### Pourquoi ce fichier existe ou a changé

Empêcher arrondi, ID non canonique, mauvaise nullabilité ou alias de pointeur.

#### Types / structures importants

Aucun type de production ; les tests construisent OrderDetail et DTO réels.

#### Fonctions / méthodes importantes

Helpers mustCheckoutHTTPQuantity, mustCheckoutHTTPCents et fonctions de construction de fixtures.

#### Entrées

DTO, IDs limites, Money, timestamps et pointeurs.

#### Sorties

CheckoutRequest et checkoutResponseDTO vérifiés champ par champ.

#### Collaborations

checkout_http_dto.go et primitives Money/Quantity.

#### Exemple concret

MaxInt64 doit ressortir sous forme de chaîne.

#### Tests importants

- `TestCheckoutRequestFromDTO` → prouve la conversion de requête et empêche une mutation des données sources.
- `TestCheckoutRequestFromDTONilCompanyAndEmptyItems` → prouve nil et slice vide non-nil.
- `TestCheckoutRequestFromDTORejectsNonCanonicalIDs` → prouve le refus des IDs HTTP ambigus.

#### À retenir

Une conversion exacte est testée sans passer par le réseau.

### 23.8 `api/internal/orders/checkout_http_error_test.go`

#### Statut

Nouveau.

#### Rôle

Teste la matrice complète des erreurs publiques.

#### Pourquoi ce fichier existe ou a changé

Garantir status, code, no-store et confidentialité.

#### Types / structures importants

Aucun type propre important ; les tables de tests décrivent erreurs et résultats.

#### Fonctions / méthodes importantes

assertCheckoutErrorResponse.

#### Entrées

Sentinelles simples, enveloppées et erreur technique fictive.

#### Sorties

Réponses HTTP contrôlées.

#### Collaborations

checkout_http_error.go, errors.Join et httptest.

#### Exemple concret

Une erreur PostgreSQL fictive ne doit jamais apparaître dans le body.

#### Tests importants

- `TestWriteCheckoutServiceErrorMapping` → prouve chaque classe HTTP et empêche une sentinelle mal classée.
- `TestWriteCheckoutServiceErrorRecognizesWrappedCause` → prouve errors.Is et empêche la fuite d’une cause privée.

#### À retenir

Le mapping reste stable même si une erreur est enveloppée.

### 23.9 `api/internal/orders/checkout_http_adversarial_test.go`

#### Statut

Nouveau.

#### Rôle

Essaie volontairement de casser la frontière HTTP.

#### Pourquoi ce fichier existe ou a changé

Couvrir les combinaisons hostiles ou rares laissées par les tests nominaux.

#### Types / structures importants

countingInfiniteCheckoutReader, cancellingCheckoutProcessor et concurrentCheckoutProcessor.

#### Fonctions / méthodes importantes

Helpers checkoutHeaderContains, authenticatedCheckoutTestHandler et serveAuthenticatedCheckoutProcessor.

#### Entrées

JSON dupliqué, body infini, IDs Unicode, erreurs sensibles et goroutines.

#### Sorties

Refus sûrs, données exactes ou appels isolés.

#### Collaborations

Handler, middleware Auth, httptest et sync.

#### Exemple concret

24 requêtes parallèles ne doivent pas mélanger Identity et clé.

#### Tests importants

- `TestCheckoutHTTPAdversarialContentTypes` → prouve le contrôle strict des Content-Type.
- `TestCheckoutHTTPAdversarialJSON` → prouve le refus des formes JSON ambiguës.
- `TestCheckoutHandlerConcurrentRequestsRemainIsolated` → prouve l’isolation de 24 requêtes et empêche un état mutable partagé.

#### À retenir

Les tests adversariaux recherchent ambiguïtés, fuites et races.

### 23.10 `api/internal/http/orders_router_test.go`

#### Statut

Nouveau.

#### Rôle

Teste la route Checkout et son middleware dans ServeMux.

#### Pourquoi ce fichier existe ou a changé

Prouver le wiring sans base réelle.

#### Types / structures importants

orderProcessorDouble et checkoutRouterContextKey sont des types de test.

#### Fonctions / méthodes importantes

newOrdersRouter et checkoutRouterRequest.

#### Entrées

Méthodes, chemins, cookies, CSRF et Identity simulée.

#### Sorties

Status, Allow et appel du processeur.

#### Collaborations

NewRouter, Auth middleware et orders.Handler.

#### Exemple concret

GET /orders/checkout doit répondre 405 avec Allow POST.

#### Tests importants

- `TestRouterCheckoutAuthenticationAndCSRF` → prouve l’ordre session/CSRF/Service et empêche une route publique.
- `TestRouterCheckoutMethodsAndUnknownRoute` → prouve 405/404 et empêche une méthode non prévue.

#### À retenir

Le Router choisit route et protection, pas le métier.

### 23.11 `api/internal/http/orders_router_adversarial_test.go`

#### Statut

Nouveau.

#### Rôle

Teste les cas hostiles de sécurité et de chemin du Router.

#### Pourquoi ce fichier existe ou a changé

Garantir que la sécurité précède même un body ou des headers invalides.

#### Types / structures importants

checkoutUnreadBody simule un body qui signale toute lecture.

#### Fonctions / méthodes importantes

Aucun helper de production ; réutilise newOrdersRouter.

#### Entrées

Sessions invalides, CSRF multiples et chemins non canoniques.

#### Sorties

401/403/301/404 sans appel intempestif du Handler.

#### Collaborations

ServeMux, middleware Auth et doubles Router.

#### Exemple concret

Une requête sans session ne doit pas lire le body.

#### Tests importants

- `TestRouterCheckoutSecurityRunsBeforeRequestParsing` → prouve que le body reste non lu avant authentification.
- `TestRouterCheckoutAdversarialSessionsAndCSRF` → prouve le refus des sessions/CSRF ambigus.
- `TestRouterCheckoutOptionsAndPathCleaning` → prouve OPTIONS, slash final et double slash.

#### À retenir

Le middleware bloque avant le parsing Checkout.

### 23.12 `api/internal/http/orders_checkout_integration_test.go`

#### Statut

Nouveau.

#### Rôle

Traverse le stack HTTP réel jusqu’à PostgreSQL.

#### Pourquoi ce fichier existe ou a changé

Détecter les incompatibilités invisibles dans les tests isolés.

#### Types / structures importants

checkoutE2EFixture et checkoutE2EResponse sont des structures de test.

#### Fonctions / méthodes importantes

newCheckoutE2EFixture, rawPost, assertPersistence et helpers de nettoyage.

#### Entrées

Fixtures réelles, sessions, requêtes HTTP et concurrence.

#### Sorties

Réponses HTTP et lignes PostgreSQL vérifiées puis nettoyées.

#### Collaborations

Router, Auth/CSRF, CheckoutService, Repository et pgxpool.

#### Exemple concret

Deux requêtes de même clé/hash retournent le même Order ID.

#### Tests importants

- `TestCheckoutHTTPPostgreSQLEndToEnd` → prouve Individual, Company, Employee, sécurité, protocole, métier et concurrence réels.

#### À retenir

L’E2E prouve l’assemblage complet et le nettoyage.

### 23.13 `api/internal/http/router.go`

#### Statut

Modifié.

#### Rôle

Ajoute le Handler Orders au constructeur et enregistre la route.

#### Pourquoi ce fichier existe ou a changé

Exposer Checkout sous session et CSRF sans déplacer sa logique dans le Router.

#### Types / structures importants

Aucun nouveau type ; NewRouter reçoit désormais *orders.Handler.

#### Fonctions / méthodes importantes

NewRouter.

#### Entrées

Handlers et fonctions middleware déjà assemblés.

#### Sorties

Un *http.ServeMux contenant POST /orders/checkout.

#### Collaborations

orders.Handler, Auth et autres modules HTTP.

#### Exemple concret

requireMutationAuthentication enveloppe orderHandler.Checkout.

#### À retenir

Le Router déclare une destination et sa protection.

### 23.14 `api/cmd/server/main.go`

#### Statut

Modifié.

#### Rôle

Assemble la chaîne Orders une fois au démarrage.

#### Pourquoi ce fichier existe ou a changé

Donner au Router un Handler réel relié au pool PostgreSQL.

#### Types / structures importants

Aucun nouveau type propre important.

#### Fonctions / méthodes importantes

run, avec NewTransactor, NewOrderNumberGenerator, NewCheckoutService et NewHandler.

#### Entrées

Pool, configuration et dépendances déjà construites.

#### Sorties

Router prêt ou erreur d’initialisation du générateur.

#### Collaborations

database, orders, auth et internal/http.

#### Exemple concret

NewHandler(checkoutService) injecte le Service construit.

#### À retenir

main assemble ; il ne contient aucun SQL métier.

### 23.15 `api/internal/http/router_test.go`

#### Statut

Modifié.

#### Rôle

Adapte les tests généraux au nouveau paramètre NewRouter.

#### Pourquoi ce fichier existe ou a changé

La signature du constructeur exige désormais un *orders.Handler chez tous ses appelants.

#### Types / structures importants

Types de doubles Auth, Category et Subcategory déjà présents ; aucun type Orders de production ajouté.

#### Fonctions / méthodes importantes

Helpers newCategoryRouter et newSubcategoryRouter adaptés.

#### Entrées

Handlers factices et middlewares des scénarios existants.

#### Sorties

ServeMux testé sur les routes existantes.

#### Collaborations

NewRouter et orders.NewHandler(nil), jamais appelé dans ces scénarios.

#### Exemple concret

Avant NewRouter(A,B,C), après NewRouter(A,B,C,OrdersHandler).

#### Tests importants

- `TestRouter` → prouve les routes publiques et empêche leur passage dans le mauvais middleware.
- `TestRouterMe` → prouve la route identité existante.
- `TestRouterLogout` → prouve que Logout conserve son contrat.

#### À retenir

Le métier existant ne change pas ; seul le wiring compile avec la nouvelle signature.

### 23.16 `api/internal/http/products_router_test.go`

#### Statut

Modifié.

#### Rôle

Adapte le Router de test Products au paramètre Orders.

#### Pourquoi ce fichier existe ou a changé

47F ne change pas Products ; tous les anciens appelants de NewRouter doivent fournir OrdersHandler.

#### Types / structures importants

productServiceDouble reste le double principal ; aucun nouveau type métier Products.

#### Fonctions / méthodes importantes

newProductRouter est adapté avec orders.NewHandler(nil).

#### Entrées

Service Products et validateur simulés.

#### Sorties

ServeMux Products identique fonctionnellement.

#### Collaborations

Products, Auth, NewRouter et placeholder Orders non appelé.

#### Exemple concret

L’absence du nouveau paramètre cassait la compilation, pas le métier Products.

#### Tests importants

- `TestRouterProductsReadAuthorization` → prouve la sécurité des lectures Products.
- `TestRouterProductsMutationPriority` → prouve l’ordre CSRF puis autorisation.
- `TestRouterProductsNoSessionAndUserAllRoutes` → prouve les refus des routes Products.

#### À retenir

Modification structurelle de constructeur uniquement.

### 23.17 `api/internal/http/promotions_router_test.go`

#### Statut

Modifié.

#### Rôle

Adapte les tests Router Promotions au paramètre Orders.

#### Pourquoi ce fichier existe ou a changé

47F ne change pas Promotions ; NewRouter impose une dépendance supplémentaire à chaque appelant.

#### Types / structures importants

promotionServiceDouble reste le double principal ; aucun type Orders de production ajouté.

#### Fonctions / méthodes importantes

newPromotionRouter et le test de priorité de route sont adaptés.

#### Entrées

Service Promotions, Product double et validateur.

#### Sorties

ServeMux Promotions au comportement inchangé.

#### Collaborations

Promotions, Products, Auth et placeholder Orders.

#### Exemple concret

Avant NewRouter sans Orders ; après le même appel avec orders.NewHandler(nil).

#### Tests importants

- `TestRouterPromotionsReadAuthorization` → prouve l’autorisation de lecture.
- `TestRouterPromotionsHEADUsesGETWithoutCSRF` → prouve le comportement HEAD existant.
- `TestRouterPromotionsMutationPriority` → prouve l’ordre de sécurité des mutations.

#### À retenir

L’adaptation préserve Promotions tout en compilant avec le nouveau Router.

### 23.18 `api/internal/products/handler_integration_test.go`

#### Statut

Modifié.

#### Rôle

Conserve l’intégration HTTP Products avec la nouvelle signature Router.

#### Pourquoi ce fichier existe ou a changé

47F ne change pas Products ; ce test construit le Router complet et doit fournir OrdersHandler.

#### Types / structures importants

Fixtures et doubles Products existants ; aucun nouveau type Orders.

#### Fonctions / méthodes importantes

TestProductHTTPIntegration et helpers Products existants.

#### Entrées

Requêtes Products et PostgreSQL réel.

#### Sorties

Réponses et persistance Products inchangées.

#### Collaborations

Products, NewRouter, Auth et orders.NewHandler(nil).

#### Exemple concret

Le Handler Orders factice n’est jamais atteint par les routes Products.

#### Tests importants

- `TestProductHTTPIntegration` → prouve que création, lecture et mutation Products fonctionnent encore et empêche une régression Router.

#### À retenir

Une adaptation de wiring ne signifie pas un changement métier.

### 23.19 `api/internal/products/filedeletion_integration_test.go`

#### Statut

Modifié.

#### Rôle

Conserve le test HTTP/worker de suppression de fichiers.

#### Pourquoi ce fichier existe ou a changé

Le test construit NewRouter ; le nouveau paramètre Orders est donc obligatoire sans changer FileDeletion.

#### Types / structures importants

Fixtures FileDeletion existantes ; aucun type Orders propre.

#### Fonctions / méthodes importantes

TestFileDeletionWorkerHTTPIntegration.

#### Entrées

Requêtes image, worker, stockage et PostgreSQL.

#### Sorties

Suppression et nettoyage identiques à avant 47F.

#### Collaborations

Products, FileDeletion, NewRouter et placeholder Orders.

#### Exemple concret

orders.NewHandler(nil) satisfait seulement la construction du Router.

#### Tests importants

- `TestFileDeletionWorkerHTTPIntegration` → prouve le parcours HTTP vers worker et empêche une régression de câblage.

#### À retenir

Les dépendances de construction touchent parfois des tests fonctionnellement voisins.

### 23.20 `api/internal/promotions/http_integration_test.go`

#### Statut

Modifié.

#### Rôle

Conserve l’intégration Promotions/PostgreSQL avec NewRouter.

#### Pourquoi ce fichier existe ou a changé

47F ne change pas Promotions ; ce constructeur de Router doit désormais fournir OrdersHandler.

#### Types / structures importants

Fixtures promotionHTTP existantes ; aucun type Orders propre.

#### Fonctions / méthodes importantes

promotionHTTPRouter et TestPromotionHTTPPostgreSQL.

#### Entrées

Requêtes Promotions authentifiées et base réelle.

#### Sorties

Réponses/persistance Promotions inchangées.

#### Collaborations

Promotions, Products, Auth, NewRouter et placeholder Orders.

#### Exemple concret

La route Promotion n’appelle jamais le Handler Orders nil.

#### Tests importants

- `TestPromotionHTTPPostgreSQL` → prouve le parcours Promotion réel et empêche qu’Orders masque ou casse sa route.

#### À retenir

Tous les appelants d’une signature modifiée doivent être adaptés.

## 24. Comment lire les familles de tests

### Tests unitaires

Ils isolent une petite responsabilité : DTO, décodage, mapping d'erreur ou Handler.
Par exemple, `TestCheckoutRequestFromDTORejectsNonCanonicalIDs` prouve que `"01"`
n'atteint jamais le Service comme identifiant valide.

### Tests adversariaux

Ils essaient volontairement de casser l'API : doublon JSON, body énorme,
`Content-Type` multiple, chiffres Unicode ou erreur contenant un secret.

### Tests Router

Ils prouvent que la méthode et le chemin sélectionnent le bon Handler, que la
session et le CSRF passent avant lui, et que l'Identity est transmise sans décision
métier dans le Router.

### Test E2E PostgreSQL

```text
httptest → Router → middleware → Handler → Service → PostgreSQL
```

Il prouve la compatibilité réelle de toutes les couches : schéma, transactions,
DTO, cookies, headers et réponses. Un test Handler isolé ne peut pas détecter une
requête SQL incompatible ou une course d'unicité PostgreSQL.

## 25. Concurrence et idempotence

```text
deux POST simultanés
même owner + même clé + même hash
              ↓
        même Order persistée
        deux réponses 200
```

```text
deux POST simultanés
même owner + même clé + hashes différents
              ↓
        une réponse 200
        une réponse 409
        une seule Order
```

Le Handler étant sans état de requête partagé, la synchronisation et l'unicité
restent dans le Service et PostgreSQL, là où elles peuvent être garanties.

## 26. Fiche de révision

### Route

`POST /orders/checkout`.

### Sécurité

Cookie de session et header CSRF sont vérifiés par
`RequireMutationAuthentication` avant le Handler.

### HTTP

- Router : choisit la route et le middleware.
- Middleware : authentifie et protège la mutation.
- Context : transporte Identity, annulation et deadline.
- Handler : traduit HTTP ↔ domaine.
- DTO : sépare le contrat JSON des structures internes.

### Exactitude

BIGINT, Quantity, Cents, ExactAmount et VATRate utilisent des chaînes JSON.
Seul `UnitPriceCents`, borné par `int32`, est un entier JSON.

### Protocole

Body UTF-8 limité à 16 KiB, JSON strict et une seule `Idempotency-Key` transmise
sans normalisation.

### Status

`400 / 401 / 403 / 404 / 409 / 413 / 415 / 422 / 500` ; création et replay
réussis utilisent tous deux 200.

### Cache

Un cache HTTP est un mécanisme qui peut conserver une réponse pour la réutiliser.
`Cache-Control: no-store` demande de ne pas conserver les réponses Checkout.

### Tests

- unitaires : DTO, decoder, erreurs et Handler ;
- adversariaux : entrées hostiles et confidentialité ;
- Router : route, méthode, middleware et Identity ;
- E2E PostgreSQL : chaîne complète réelle ;
- Race Detector : accès mémoire concurrents dangereux.

### Concurrence

Race mémoire Go et course métier PostgreSQL sont deux problèmes différents et
nécessitent deux familles de tests.

## 27. Quiz de compréhension

1. Pourquoi les BIGINT sont-ils des chaînes JSON ?
2. Pourquoi Checkout exige-t-il un CSRF alors que le client possède déjà un cookie ?
3. Quelle différence existe entre 400 et 422 ?
4. Pourquoi `Handler.Checkout` ne vérifie-t-il pas le Stock ?
5. Pourquoi utiliser `Header.Values` plutôt que `Header.Get` pour `Idempotency-Key` ?
6. Pourquoi création et replay retournent-ils tous deux 200 ?
7. Que transporte `r.Context()` ?
8. Que prouve un test Handler isolé ?
9. Que prouve en plus un test E2E HTTP/PostgreSQL ?
10. Quelle différence existe entre Race Detector Go et test de concurrence PostgreSQL ?

### Réponses courtes

1. Parce qu'un BIGINT PostgreSQL peut dépasser la précision entière sûre de
   JavaScript ; une chaîne conserve tous ses chiffres.
2. Parce que le navigateur joint automatiquement le cookie. Le header CSRF est
   une preuve supplémentaire qu'un site tiers ne peut pas simplement provoquer.
3. 400 signifie que la requête ou sa valeur est invalide ; 422 signifie que le
   protocole est valide mais qu'une règle métier, comme le minimum, bloque l'ordre.
4. Parce que le Handler traduit HTTP. Le Service contrôle le Stock dans la
   transaction avec les autres règles métier.
5. Parce que `Header.Values` révèle plusieurs valeurs, alors que `Header.Get`
   pourrait en masquer la multiplicité.
6. Parce que le Service retourne le même `OrderDetail` sans indiquer au Handler
   s'il provient d'une création ou d'un Match historique.
7. Identity, annulation, deadline et autres valeurs liées à la vie de la requête.
8. La traduction HTTP/domaine, les réponses et les appels au processeur, sans
   prouver le Router ni PostgreSQL.
9. La compatibilité de Router, middleware, Handler, Service, SQL, contraintes et
   sérialisation dans une même exécution réelle.
10. Le Race Detector recherche des accès mémoire Go non synchronisés. Le test DB
    vérifie les résultats métier de transactions simultanées ; aucun ne remplace l'autre.
