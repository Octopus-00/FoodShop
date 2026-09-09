# Service Checkout FoodShop — guide pédagogique

Ce document explique le Service Checkout livré par le commit 47E. Il part de
questions simples — « qu'est-ce qu'une commande ? », « pourquoi une transaction ? » —
et conduit progressivement vers le code Go, PostgreSQL et les tests.

Le Checkout n'est pas encore une route HTTP. Un futur Handler transformera une
requête HTTP en `CheckoutIdentity` et `CheckoutRequest`, puis appellera le Service.
Tout ce qui est décrit ici correspond au code actuellement présent dans
`api/internal/orders`.

## 1. Qu'est-ce qu'un Checkout ?

Un Checkout transforme l'intention d'achat d'un client en commande persistée.

```text
Client
  → choisit deux Products
  → indique leurs quantités
  → confirme son panier
  → FoodShop vérifie le client, les produits, les prix et le stock
  → FoodShop calcule la TVA et la livraison
  → FoodShop crée une Order PENDING
```

Les termes ont des rôles différents :

| Terme | Signification dans FoodShop |
|---|---|
| Checkout | Opération qui contrôle et crée la commande initiale. |
| Order | En-tête de commande : client, statut, livraison, totaux et snapshots commerciaux. Un snapshot est une copie historique prise au moment de la commande. |
| OrderItem | Ligne historique d'un Product avec quantité, prix, TVA et snapshots du produit. |
| Stock | Quantité actuellement disponible pour un Product. Le Checkout la vérifie seulement. |
| Promotion | Prix temporaire éventuel choisi à un instant précis. |
| Invoice | Facture future. Le Checkout n'en crée aucune. |

Une idée doit rester claire pendant toute la lecture :

```text
Checkout PENDING
  ≠ validation par un administrateur
  ≠ consommation définitive du Stock
  ≠ mouvement SALE
  ≠ création d'une Invoice
```

`PENDING` signifie que la commande a été créée, mais qu'elle n'a pas encore été
validée par un administrateur. À ce stade, FoodShop vérifie le Stock sans le
consommer.

## 2. Vue globale du parcours

```text
CheckoutRequest
      ↓
Validation pure
      ↓
Idempotence
      ↓
Customer
      ↓
Products
      ↓
Promotions
      ↓
Stocks
      ↓
Money / TVA
      ↓
Minimum
      ↓
Delivery
      ↓
Order Number
      ↓
Transaction PostgreSQL
      ↓
Order PENDING
      ↓
OrderItems
      ↓
Pending Guards
      ↓
CREATED
      ↓
OrderDetail
```

Chaque flèche représente une dépendance logique :

1. La requête doit être syntaxiquement valide avant tout accès coûteux.
2. L'idempotence cherche d'abord si cette intention a déjà créé une Order.
3. Une nouvelle création exige un Customer actif et cohérent.
4. Les Products fournissent leurs snapshots, unités, prix et TVA.
5. Une Promotion peut remplacer le prix normal à `logicalNow`.
6. Le Stock est verrouillé et comparé aux quantités demandées.
7. Money calcule les lignes et les totaux sans nombre flottant.
8. Le minimum particulier est contrôlé sur le total HT arrondi.
9. Delivery calcule une date que le client ne peut pas choisir.
10. Le numéro est généré seulement lorsque tous les contrôles précédents passent.
11. PostgreSQL persiste atomiquement Order, Items et événement.
12. Les triggers créent les guards des Products d'une Order `PENDING`.
13. Le Service relit enfin l'`OrderDetail` réellement persisté.

L'ordre réel dans le code place l'ouverture de la transaction juste après la
validation et la capture de `logicalNow`. Ce nom désigne l'unique instant capturé
pour garder cohérents tous les calculs temporels d'un Checkout. Customer,
catalogue, livraison et écritures sont donc tous observés dans cette transaction.

## 3. Architecture par couches

```text
Futur HTTP
  │ traduira JSON, cookies et headers
  ▼
CheckoutService
  │ orchestre les étapes et leurs courts-circuits
  ▼
Domaine Orders
  │ Quantity, Money, pricing, Delivery, idempotence
  ▼
Repositories Orders
  │ lisent, verrouillent et écrivent
  ▼
PostgreSQL
    applique types, contraintes, FK, unicités et triggers
```

Cette séparation évite qu'une couche fasse le travail d'une autre. Le futur
HTTP ne calculera pas la TVA. Le Service n'écrit pas de SQL. Le Repository ne
décide pas du minimum CHF 40. PostgreSQL reste le dernier garant des relations
et de l'atomicité.

### Repères Go et PostgreSQL pour lire l'implémentation

| Notion | Comment la lire ici |
|---|---|
| `struct` | Groupe des champs nommés dans un type, par exemple une requête ou un résultat. |
| fonction | Opération appelée avec des arguments et qui retourne zéro, une ou plusieurs valeurs. |
| méthode | Fonction attachée à un type par un receiver, par exemple `service.Checkout(...)`. |
| `interface` | Petit contrat de méthodes. Un double de test ou un Repository réel peut le satisfaire. |
| pointeur `*T` | Référence vers une valeur `T`. Il permet aussi de représenter une donnée optionnelle avec `nil`. |
| slice `[]T` | Séquence de taille variable, utilisée pour les Items, Products et dates fermées. |
| `context.Context` | Transporte annulation et échéance à travers Service et appels PostgreSQL. |
| `error` et `nil` | Une erreur décrit un échec ; `nil` signifie ici qu'aucune erreur n'est retournée. |
| erreur sentinelle | Valeur stable reconnue avec `errors.Is`, indépendamment de son texte. |
| `time.Time` | Instant ou date manipulé avec une timezone explicite selon la règle concernée. |
| transaction | Ensemble d'opérations PostgreSQL validées ensemble par `COMMIT` ou annulées par `ROLLBACK`. |
| contrainte/FK/UNIQUE | Règle finale de cohérence appliquée par PostgreSQL, même si le Go a déjà validé. |
| trigger | Code PostgreSQL exécuté automatiquement lors de certaines écritures. |
| `FOR UPDATE` / `FOR SHARE` | Locks qui stabilisent les lignes lues pendant la décision de Checkout. |

## 4. Entrée et validation

### 4.1 Les quatre structures à distinguer

`CheckoutIdentity` décrit l'acteur authentifié : son `UserID`, son `Role` et
son `CustomerType`. Ces deux textes servent à choisir une première route. Les
faits persistants sont relus pour autoriser une nouvelle commande.

`CheckoutRequest` contient les données contrôlées par l'appelant :

- l'Idempotency-Key ;
- le `CompanyID` éventuel ;
- les Items.

`CheckoutItemRequest` contient un `ProductID` et une Quantity sous forme de
texte. Garder la quantité comme `string` à la frontière évite une conversion
intermédiaire en `float64` :

```text
"1.500"
  → ParseQuantity
  → 1 500 milli-unités exactes
  → Quantity
```

`ParsedCheckoutRequest` est la copie interne validée. Ses quantités sont déjà
parsées et ses Items sont triés par ProductID.

### 4.2 Lire réellement `CheckoutRequest`

Voici la structure telle qu'elle apparaît dans le code :

```go
type CheckoutRequest struct {
	IdempotencyKey string
	CompanyID      *int64
	Items          []CheckoutItemRequest
}
```

Lecture ligne par ligne :

- `type CheckoutRequest` déclare un nouveau type Go nommé `CheckoutRequest` ;
- `struct` indique que ce type regroupe plusieurs champs nommés ;
- `IdempotencyKey string` déclare un champ appelé `IdempotencyKey`, contenant
  du texte Go utilisé comme clé d'idempotence ;
- `CompanyID *int64` est un pointeur vers un entier signé de 64 bits. Dans cette
  structure précise, le pointeur sert à représenter une valeur optionnelle :
  `nil` signifie « aucune Company fournie », tandis qu'un pointeur vers la
  valeur `42` signifie « Company 42 » ;
- `Items []CheckoutItemRequest` est une slice, c'est-à-dire une séquence de
  taille variable. Chaque élément possède le type `CheckoutItemRequest`.

Un pointeur ne sert pas uniquement à représenter une valeur optionnelle dans
tout programme Go. C'est cependant son usage pour `CompanyID` ici :

```text
Individual : CompanyID = nil
Employee   : CompanyID = &42
```

Le symbole `&` signifie « prendre l'adresse de cette valeur ». En pratique, le
code crée une variable `companyID := int64(42)`, puis place `&companyID` dans la
requête.

Exemple de slice :

```text
Items = [
  Product 10, Quantity "2.000",
  Product 25, Quantity "1.500",
]
```

Le passage vers la représentation interne se lit ainsi :

```text
JSON / futur Handler
        ↓
CheckoutRequest
Quantity = "1.500"
        ↓ ValidateCheckoutRequest
        ↓ ParseQuantity
ParsedCheckoutRequest
Quantity = 1 500 milli-unités exactes
```

Le Service n'a plus besoin de parser cette quantité : le type `Quantity`
prouve qu'elle a déjà passé le parseur. `ValidateCheckoutRequest` construit en
outre une nouvelle slice triée par `ProductID` et copie `CompanyID`. La slice et
le pointeur appartenant à l'appelant ne sont jamais modifiés.

### 4.3 Règles de validation pure

Avant l'horloge, PostgreSQL et le générateur de numéro :

- `UserID` doit être strictement positif ;
- l'Idempotency-Key doit être du texte UTF-8 valide, sans espace ajouté, avec
  au plus 128 caractères Unicode ;
- la commande contient de 1 à 150 Items ;
- chaque `ProductID` est positif ;
- un même Product ne peut apparaître deux fois ;
- chaque Quantity est positive, sans exposant, virgule ou plus de trois
  décimales ;
- un `CompanyID` présent doit être positif.

Exemple accepté :

```text
key = "checkout-abc-123"
items = [{ product_id: 17, quantity: "1.500" }]
```

Exemples refusés :

```text
quantity = "1e3"        → syntaxe interdite
quantity = "0"          → quantité non positive
product_id = 0          → identifiant invalide
deux fois product_id 17 → doublon
151 Items               → limite dépassée
```

La fonction construit de nouvelles slices et copie `CompanyID`. Elle ne trie
donc jamais la slice fournie par l'appelant.

### 4.4 Lire une fonction Go et ses retours

La signature réelle de la validation est :

```go
func ValidateCheckoutRequest(request CheckoutRequest) (ParsedCheckoutRequest, error)
```

- `func` annonce une fonction ;
- `ValidateCheckoutRequest` est son nom ;
- `request CheckoutRequest` est son paramètre : la variable s'appelle `request`
  et son type est `CheckoutRequest` ;
- `(ParsedCheckoutRequest, error)` annonce deux valeurs de retour : la requête
  validée et une erreur éventuelle.

Une méthode ajoute un *receiver* entre `func` et son nom. Dans cette signature :

```go
func (service *CheckoutService) Checkout(
	ctx context.Context,
	identity CheckoutIdentity,
	request CheckoutRequest,
) (OrderDetail, error)
```

`(service *CheckoutService)` signifie que `Checkout` est une méthode du type
`CheckoutService`. `service` permet d'accéder à cette instance. Le retour suit
le motif Go fréquent `(value, error)` : une valeur utile et l'échec éventuel.

```go
parsed, err := ValidateCheckoutRequest(request)
if err != nil {
	return OrderDetail{}, err
}
```

`:=` déclare `parsed` et `err`. `err != nil` demande si une erreur existe. Si
c'est le cas, `return` arrête immédiatement la méthode et propage cette erreur.

### 4.5 Lire une interface Go

Le pricing dépend de cette interface réelle :

```go
type CheckoutPricingStore interface {
	LockProducts(context.Context, []int64) ([]LockedProduct, error)
	LockStocks(context.Context, []int64) ([]LockedStock, error)
}
```

Une `interface` décrit ce qu'une valeur doit savoir faire, sans imposer comment
elle le fait. `LockProducts` reçoit un `context.Context` et une slice d'IDs
`[]int64`, puis retourne une slice de Products verrouillés et une `error`.
`LockStocks` applique le même contrat aux Stocks.

Go n'exige aucune déclaration `implements CheckoutPricingStore` :

```text
CheckoutPricingStore
       ↑ mêmes méthodes et signatures
TransactionStore

CheckoutPricingStore
       ↑ mêmes méthodes et signatures
double de test
```

`TransactionStore` satisfait donc implicitement l'interface. Un double de test
peut aussi la satisfaire, ce qui permet de tester `PriceCheckout` sans ouvrir
une vraie connexion PostgreSQL.

### 4.6 Quantity et unité du Product

`ParseQuantity` accepte jusqu'à trois décimales, mais la granularité réellement
autorisée dépend ensuite de `Product.Unit` :

| Unités | Règle | Exemples |
|---|---|---|
| `KG`, `G`, `L`, `ML` | Jusqu'à trois décimales | `0.125 KG` et `1.500 L` sont acceptés. |
| `PIECE`, `BOUTEILLE`, `COLIS` | Nombre entier uniquement | `2.000 PIECE` est accepté ; `1.500 PIECE` est refusé. |
| unité inconnue | Refus | `1.000 PALETTE` est refusé. |

Cette seconde validation appartient à `ValidateQuantityForUnit`. Elle intervient
après `LockProducts` parce que la requête connaît la quantité, mais que l'unité
appartient au Product chargé depuis PostgreSQL.

Le texte protège aussi des approximations binaires. Un `float64` ne représente
pas toujours exactement un nombre décimal simple : conceptuellement,
`0.1 + 0.2` peut produire une valeur interne très légèrement différente de
`0.3`. FoodShop effectue plutôt ces conversions exactes :

```text
"0.125" → 125 milli-unités
"1.500" → 1 500 milli-unités
```

Aucun arrondi flottant n'intervient entre la requête et le domaine.

## 5. Résoudre Individual, Company et Employee

La résolution sépare l'acteur qui accomplit l'action, le propriétaire commercial
de la commande et l'entreprise éventuelle.

### 5.1 Individual

```text
USER + INDIVIDUAL

actor    ─┐
owner    ─┼─ même User
customer ─┘
CompanyID = nil
PaymentMode = DELIVERY
```

L'utilisateur doit être actif, garder le rôle `USER`, le type `INDIVIDUAL`, un
prénom, un nom et une adresse complète.

### 5.2 Compte principal Company

```text
USER + COMPANY
      │
      └── companies.main_account_user_id

actor = main account
owner = main account
Company = identité commerciale
PaymentMode = INVOICE
```

Le `CompanyID` n'est pas fourni dans la requête du compte principal : le
Repository le retrouve grâce à la relation persistante.

### 5.3 Employee

```text
Employee ───────────────► actor / CreatedByUserID
   │ permission active
   ▼
Company ────────────────► identité commerciale
   │ main_account_user_id
   ▼
Main account ───────────► owner / CustomerUserID
```

Un Employee doit fournir la Company cible. Son compte, la Company, sa permission
et le compte principal doivent être actifs. Ses coordonnées personnelles ne
deviennent jamais les coordonnées commerciales de l'Order.

### 5.4 Règles des snapshots Company

```text
customer_name   → Company
customer_number → main account
customer_email  → Company si non vide, sinon main account
customer_phone  → Company si non vide, sinon main account
delivery_*      → Company
```

Les valeurs choisies ne sont pas normalisées silencieusement. Une valeur
Company contenant du texte reste telle quelle ; une valeur absente ou composée
uniquement d'espaces déclenche le fallback.

## 6. Comprendre les snapshots

Un snapshot est une copie historique. Il protège la lecture d'une ancienne
commande contre les changements futurs du catalogue ou du client.

```text
Jour 1 : Product.name = "Tomates Premium"
         Checkout crée OrderItem.product_name = "Tomates Premium"

Jour 2 : Product.name = "Tomates Bio"

Ancienne Order : affiche toujours "Tomates Premium"
```

Le même principe s'applique au prix, au taux de TVA, à la référence, au détail,
à l'origine, au nom du client, à l'adresse et aux coordonnées commerciales.
Après qu'une Order quitte `PENDING`, son Product peut même être supprimé : la FK
rend alors `order_items.product_id` NULL, mais les snapshots restent lisibles.

## 7. Idempotence expliquée simplement

Un client peut double-cliquer, perdre la réponse HTTP ou réessayer après une
coupure réseau.

Sans idempotence :

```text
POST 1 → Order A
POST 2 → Order B
```

Avec l'Idempotency-Key `ABC123` :

```text
POST 1, key ABC123 → Order A
POST 2, key ABC123 → retrouve Order A
```

La clé seule ne suffit pas. FoodShop calcule aussi un hash de l'intention :

- `Match` : même propriétaire, même clé, même hash → historique ;
- `Mismatch` : même propriétaire et clé, hash différent → conflit ;
- `Absent` : aucune Order correspondante → création possible après tous les
  contrôles métier.

### 7.1 Hash canonique

Ces deux paniers ont la même intention :

```text
Product 5 × 1.000      Product 8 × 2.000
Product 8 × 2.000      Product 5 × 1.000
```

Le code trie d'abord les IDs, écrit une représentation binaire versionnée, puis
calcule SHA-256 :

```text
Company réelle ou absence
  + nombre d'Items
  + Product IDs triés
  + Quantities canoniques
  → SHA-256
```

Le hash n'inclut ni prix, ni Promotion, ni TVA, ni snapshots, ni livraison, ni
heure, ni numéro de commande. Ces valeurs sont des résultats serveur qui peuvent
évoluer entre deux instants ; elles ne décrivent pas la demande du client.

### 7.2 Historique et comptes inactifs

La résolution structurelle cherche seulement le propriétaire commercial et la
Company. Elle ignore les indicateurs `active` afin de permettre ceci :

```text
Order déjà créée + même key/hash + compte désormais inactif
  → Match
  → retourne l'Order historique
```

Mais une nouvelle intention reste interdite :

```text
nouvelle key + compte inactif
  → Absent
  → résolution métier complète
  → nouvelle Order refusée
```

Les relations nécessaires doivent toujours exister. Une permission Employee
physiquement supprimée empêche donc même la résolution structurelle et retourne
`ErrEmployeePermissionNotFound`.

### 7.3 Course concurrente

Deux transactions peuvent observer `Absent`, puis tenter le même INSERT. La
contrainte unique PostgreSQL choisit un gagnant. La perdante reçoit
`ErrIdempotencyKeyConflict`, rollback, puis ouvre une nouvelle transaction :

```text
nouveau lookup → Match    → historique
               → Mismatch → ErrIdempotencyConflict
               → Absent   → ErrIdempotencyReconciliationFailed
```

La relecture ne se fait jamais dans la transaction abortée.

## 8. Products, Promotions et Stock

### 8.1 Choisir le prix

```text
Product.price_cents
      │
      ├── aucune Promotion applicable → prix normal
      └── Promotion applicable        → prix promotionnel
                                           │
                                           ▼
                                    UnitPriceCents
```

Seule `promotions.EffectivePrice` choisit le prix. Le Checkout refuse un Product
inactif. Une Tax Category inactive ne rend pas le Product inutilisable : son
taux courant reste snapshoté dans l'Item.

### 8.2 Bornes temporelles d'une Promotion

```text
starts_at                         ends_at
    [──────── promotion active ────────)
    inclusif                       exclusif
```

- `logicalNow == starts_at` : Promotion applicable ;
- `logicalNow == ends_at` : Promotion terminée.

Exemple concret :

```text
starts_at = 10:00
ends_at   = 11:00

09:59 → prix normal
10:00 → Promotion active
10:59 → Promotion active
11:00 → prix normal
```

### 8.3 StockMilliUnits et Quantity

`Quantity` représente une demande et doit être strictement positive.
`StockMilliUnits` représente une disponibilité et peut valoir zéro.

```text
Stock = 5.000, demande = 3.000 → Covers = true
Stock = 5.000, demande = 6.000 → Covers = false
Stock = 0.000, demande = 1.000 → Covers = false
```

Le Checkout verrouille et vérifie le Stock. Il ne le décrémente pas.

## 9. Money sans flottants

### 9.1 Les types

| Type | Rôle |
|---|---|
| `UnitPriceCents` | Prix unitaire HT entier en centimes. |
| `ExactAmount` | Montant en millièmes de centime, avant arrondi. |
| `Cents` | Montant final entier en centimes. |
| `VATRate` | Taux en centièmes de pourcentage : 8,10 % devient 810. |
| `PricedLine` | Quantity, prix et taux nécessaires au calcul. |
| `Totals` | Total HT exact, HT arrondi, TVA, TTC et groupes TVA. |

Exemple :

```text
Quantity 0.125 × prix 199 cents
  = 24.875 cents exacts
  → ExactAmount
```

Tous les calculs utilisent des entiers et `math/big`. Aucun `float64` ne peut
introduire une approximation binaire.

### 9.2 Pourquoi ROUND(SUM) ?

Deux lignes valent chacune exactement 0.500 centime :

```text
Méthode FoodShop :
0.500 + 0.500 = 1.000 exact
ROUND(1.000) = 1 centime

Mauvaise méthode :
ROUND(0.500) + ROUND(0.500)
= 1 + 1
= 2 centimes
```

FoodShop somme les montants exacts puis arrondit la somme.

### 9.3 TVA

```text
lignes à 2.60 % ─► base exacte 2.60 % ─► TVA arrondie du groupe
lignes à 8.10 % ─► base exacte 8.10 % ─► TVA arrondie du groupe
                                             │
                                             ▼
                                      somme des TVA
```

Le total TTC est ensuite le total HT arrondi plus la somme des TVA par taux.

### 9.4 Minimum CHF 40

La règle porte sur le total HT arrondi, jamais sur le TTC :

```text
Individual : TotalHTCents >= 4000
Company    : aucun minimum
Employee   : aucun minimum, car il commande pour une Company
```

Les tests fixent précisément la frontière :

```text
CHF 39.994 exacts → 3999 cents après arrondi → refus
CHF 39.995 exacts → 4000 cents après arrondi → accepté
```

Cette règle se trouve une seule fois, dans `PriceCheckout`.

## 10. Delivery

### 10.1 Individual

FoodShop prend la date civile de `logicalNow` à Zurich et ajoute un jour civil :

```text
aujourd'hui à Zurich → demain à 00:00 Europe/Zurich
```

`AddDate` gère les fins de mois, fins d'année et changements d'heure. Aucune
configuration Company n'est lue.

### 10.2 Company et Employee

Le calcul utilise :

- le timezone de `store_settings` ;
- `company_order_cutoff` ;
- les jours actifs de `delivery_days` ;
- les décisions datées de `delivery_date_exceptions`.

Le jour choisi est toujours strictement futur.

Avec un cut-off à 10:00 et des livraisons mardi/jeudi :

```text
commande lundi 09:59:59 → mardi
commande lundi 10:00:00 → jeudi
commande lundi 10:00:01 → jeudi
```

À 10:00 exactement, le cut-off est atteint : le premier jour actif est sauté.

Si mardi porte une exception `available=false` :

```text
mardi normalement actif
  → fermé par exception
  → jeudi sélectionné
```

Une ligne `closed=false` ne ferme pas la journée.

## 11. Un seul logicalNow

Le coordinator appelle l'horloge exactement une fois par invocation valide.

Sans instant unique :

```text
Promotion à 09:59:59
Delivery à 10:00:00
Order Number à 10:00:01
→ résultats appartenant à trois instants différents
```

Avec `logicalNow` :

```text
pricing, Promotion, Delivery et chaque génération de numéro
→ reçoivent exactement le même time.Time
```

Même un retry de numéro conserve cet instant, tout en relisant les données
PostgreSQL dans une nouvelle transaction.

## 12. Numéro de commande et collisions

Format :

```text
FS-20260906-K7M4Q2
│  │        │
│  │        └─ 6 caractères aléatoires A-Z0-9
│  └────────── date logique Europe/Zurich
└───────────── préfixe FoodShop
```

`crypto/rand` fournit des octets imprévisibles adaptés aux identifiants. À
l'inverse, `math/rand` produit une suite pseudo-aléatoire prévisible à partir de
son état. Le générateur rejette aussi certains octets afin d'éviter un biais lors
de la conversion vers les 36 caractères autorisés.

Une collision de numéro se traite ainsi :

```text
Tx 1 → numéro déjà utilisé → INSERT échoue → ROLLBACK
Tx 2 → recheck idempotence → relit les faits → nouveau numéro → tentative
```

PostgreSQL considère une transaction ayant subi une erreur d'INSERT comme
abortée. Continuer à l'intérieur serait incorrect. FoodShop ouvre donc une
transaction neuve. Trois tentatives au maximum sont autorisées ; après trois
collisions, le Service retourne `ErrOrderNumberRetriesExhausted`.

## 13. Transactions, atomicité et locks

### 13.1 Transaction complète

```text
BEGIN
  ↓
Customer / Company / permission
  ↓
Products LOCK
  ↓
Tax Categories / Promotions LOCK
  ↓
Stocks LOCK
  ↓
Order
  ↓
Items
  ↓
CREATED
  ↓
Detail
  ↓
COMMIT
```

Une erreur à n'importe quelle étape conduit au `ROLLBACK`.

### 13.2 Atomicité et ACID

L'atomicité signifie « tout ou rien ». Exemple :

```text
Order insérée
Items insérés
CREATED échoue
```

Sans transaction, une Order incomplète resterait visible. Avec la transaction,
PostgreSQL annule Order, Items, guards et événements.

ACID résume quatre propriétés :

- **Atomicité** : tout réussit ou tout est annulé ;
- **Cohérence** : contraintes et invariants restent vrais ;
- **Isolation** : les transactions concurrentes ne voient pas un état partiel ;
- **Durabilité** : après commit, les données survivent à la fin de la requête.

### 13.3 Pourquoi verrouiller ?

Le Checkout verrouille Customer/Company, Products, Promotions et Stocks pour
conserver une vue métier stable :

```text
Checkout A lit Stock = 5
Admin tente Stock = 0

UPDATE Admin attend
Checkout termine sa transaction
UPDATE Admin peut continuer
```

Les tests PostgreSQL prouvent que ces UPDATE attendent le commit sans deadlock.

```text
LOCK ≠ RÉSERVATION DE STOCK
```

Un lock stabilise temporairement une ligne pendant la transaction : une autre
écriture incompatible doit attendre. Une réservation serait une décision métier
qui mettrait de côté ou réduirait une quantité disponible. Le Checkout 47E ne
fait que le premier.

## 14. Pending guards et événement CREATED

Pour chaque Product distinct d'une Order `PENDING`, les triggers de la migration
047 maintiennent une ligne dans `pending_order_products` :

```text
Order PENDING → dépend encore du Product → guard
```

Le guard empêche de supprimer ce Product. Il disparaît quand l'Order quitte
`PENDING`. Ce n'est ni une réservation de Stock, ni un mouvement `SALE`.

Après les Items, le Service insère exactement un événement `CREATED` :

```text
created_by_user_id = acteur réel
```

Pour une commande Employee, l'acteur est donc l'Employee, même si le propriétaire
commercial est le compte principal.

## 15. Quatre scénarios complets

### Scénario A — Individual

Supposons `logicalNow = 2026-09-07 14:00 Europe/Zurich` :

```text
Identity       → User 101, USER + INDIVIDUAL
Product 501    → unité KG, prix HT 2 000 cents/kg, TVA 2.60 %
Quantity       → "2.000" → 2 000 milli-unités
Stock          → 5.000 kg → couvre 2.000 kg
Promotion      → aucune
Total HT exact → 2.000 × 2 000 = 4 000 cents = CHF 40.00
Minimum        → 4 000 >= 4 000 → accepté
TVA            → 4 000 × 2.60 % = 104 cents = CHF 1.04
Total TTC      → 4 104 cents = CHF 41.04
Delivery       → 2026-09-08 à minuit, lendemain civil à Zurich
```

L'idempotence renvoie d'abord `Absent`, puis le profil, l'adresse, le Product et
le Stock sont vérifiés. La commande finale est `PENDING`, utilise `DELIVERY`, a
`CustomerUserID = 101` et `CreatedByUserID = 101`. Le Stock reste 5.000 kg.

### Scénario B — Company

```text
Main Account UserID → 200, USER + COMPANY
CompanyID           → 50
Company             → "Alpina Restaurant SA"
logicalNow          → lundi 2026-09-07 09:30 Europe/Zurich
jours actifs        → mardi et jeudi
cut-off             → 10:00
Total HT arrondi    → CHF 25.00
Delivery            → mardi 2026-09-08
```

Le compte principal ne fournit pas `CompanyID` : le Repository retrouve la
Company liée. CHF 25.00 est accepté, car le minimum de CHF 40 concerne seulement
Individual. L'Order `PENDING` utilise les snapshots d'« Alpina Restaurant SA »
et contient :

```text
CustomerUserID = 200
CreatedByUserID = 200
CompanyID = 50
PaymentMode = INVOICE
```

### Scénario C — Employee

```text
ACTOR
301 Employee

OWNER
200 Main Account

COMMERCIAL IDENTITY
50 Alpina Restaurant SA
```

L'Employee 301 fournit `CompanyID = 50`. FoodShop vérifie l'Employee, la
permission active, la Company et son compte principal. Pricing et Delivery
suivent les règles Company. L'Order contient :

```text
CustomerUserID = 200
CreatedByUserID = 301
CompanyID = 50
PaymentMode = INVOICE
```

Aucune coordonnée personnelle de l'Employee 301 ne rejoint les snapshots
commerciaux.

### Scénario D — répétition idempotente

```text
POST 1, Key = CHECKOUT-ABC
  → Absent
  → création Order 42

POST 2, Key = CHECKOUT-ABC, même hash
  → Match
  → retourne Order 42

NON exécuté au deuxième appel :
  ✗ nouvelle résolution Customer métier
  ✗ Product pricing
  ✗ vérification Stock
  ✗ calcul Delivery
  ✗ génération Order Number
  ✗ INSERT
```

Ces scénarios assemblent maintenant les règles isolées. La section suivante
explique comment les tests vérifient chacune de ces étapes et leurs interactions.

## 16. Les niveaux de tests

### Tests unitaires

Ils isolent une fonction avec des doubles. Exemple : vérifier que
`CalculateCompanyDeliveryDate` saute mardi au cut-off. Ils empêchent une erreur
locale de comparaison ou de calcul.

### Tests adversariaux

Ils essaient de casser l'orchestration : erreur à chaque étape, contexte annulé,
trois collisions, mutation d'entrée ou `Match` au milieu d'un retry. Ils
empêchent un appel trop tôt, un retry excessif ou une écriture après erreur.

### Tests PostgreSQL

Ils utilisent les vraies tables, contraintes, FK, triggers et transactions. Ils
prouvent notamment les guards, les snapshots persistés et le rollback complet.

### Tests de concurrence

Deux connexions travaillent simultanément. Ils vérifient les courses
d'idempotence et montrent que les UPDATE Customer, Product, Promotion et Stock
attendent les locks du Checkout.

Les fixtures portent des identifiants reconnaissables et sont supprimées après
chaque test. Les tests refusent aussi une base dont le nom n'est pas `foodshop`.

## 17. Catalogue pédagogique des 23 fichiers

### 1. `checkout_request.go`

- **Rôle :** définir l'entrée du Service et sa validation pure.
- **Pourquoi :** empêcher une donnée structurellement invalide d'atteindre la DB.
- **Types importants :** `CheckoutIdentity`, `CheckoutRequest`,
  `CheckoutItemRequest`, `ParsedCheckoutRequest`, `ParsedCheckoutItem`.
- **Fonctions importantes :** `ValidateCheckoutIdentity`,
  `ValidateCheckoutRequest`.
- **Entrées/sorties :** DTO contrôlé par l'appelant → copie canonique ou erreur.
- **Communique avec :** `quantity.go`, `idempotency.go`, `checkout_service.go`.
- **Exemple :** `"1.500"` devient une Quantity exacte et les IDs sont triés.
- **À retenir :** aucune transaction ni mutation de la requête.

### 2. `checkout_request_test.go`

- **Rôle :** exécuter la validation pure sans horloge ni PostgreSQL.
- **Pourquoi :** documenter ses frontières observables et empêcher leur régression.
- **Entrées/sorties :** requêtes valides ou volontairement invalides → résultat
  canonique ou erreur sentinelle attendue.
- **Communique avec :** `checkout_request.go` et le parseur de Quantity.
- **Exemple :** une slice en ordre inverse produit une copie triée, tandis que
  la slice d'origine reste intacte.
- **Preuve :** limites 0/1/150/151, champs invalides, doublons, copie et tri.
- **Bug empêché :** ouvrir une transaction avec une requête invalide ou modifier
  la slice de l'appelant.
- **Tests importants :** `TestValidateCheckoutRequestItemCount` fixe les limites ;
  `TestValidateCheckoutRequestCopiesAndCanonicalizes` vérifie copie et tri ;
  `TestValidateCheckoutIdentity` refuse un identifiant non positif.
- **À retenir :** ce fichier fixe le contrat de la frontière du domaine.

### 3. `checkout_customer.go`

- **Rôle :** choisir et valider Individual, Company ou Employee.
- **Pourquoi :** distinguer acteur, propriétaire et identité commerciale.
- **Types importants :** `checkoutCustomerResolver`, `ResolvedCustomer` et les
  trois résultats de résolution du Repository.
- **Fonctions importantes :** `resolveCheckoutCustomer`,
  `resolveIndividualCustomer`, `resolveMainAccountCustomer`,
  `resolveEmployeeCustomer` et `resolvedCompanyCustomer`.
- **Entrées/sorties :** Identity + requête canonique + faits Repository →
  `ResolvedCustomer` ou erreur métier.
- **Communique avec :** `customer_repository.go`, `models.go`,
  `checkout_retry.go`.
- **Exemple :** Employee 30 commande pour Company 21, dont le compte principal
  12 devient propriétaire.
- **À retenir :** les snapshots Employee ne contiennent pas ses coordonnées.

### 4. `checkout_customer_test.go`

- **Rôle :** isoler la résolution Customer avec des stores contrôlés.
- **Pourquoi :** rendre chaque branche métier reproductible.
- **Entrées/sorties :** Identity, requête et faits simulés → Customer résolu ou
  erreur attendue.
- **Communique avec :** les fonctions privées de `checkout_customer.go` à
  travers leur API de package.
- **Exemple :** un Employee sans relation active reçoit l'erreur prévue avant la
  lecture du profil commercial.
- **Preuve :** routage des trois profils, états actifs, rôles/types, relations,
  profils et adresses.
- **Bug empêché :** confondre acteur et owner ou accepter une Company incohérente.
- **Tests importants :** `TestResolveCheckoutCustomerRoutesOnlyExpectedRepositoryMethod`
  contrôle le routage ; `TestResolveCheckoutCompanyContactFallbacks` fixe les
  fallbacks ; `TestResolveCheckoutEmployee` sépare acteur et propriétaire.
- **À retenir :** les doubles indiquent aussi quelles lectures doivent rester
  impossibles après un refus.

### 5. `checkout_customer_integration_test.go`

- **Rôle :** confronter les règles Customer au schéma et aux requêtes PostgreSQL réels.
- **Pourquoi :** détecter une divergence que les doubles unitaires masqueraient.
- **Entrées/sorties :** fixtures transactionnelles → snapshots et identifiants
  réellement chargés, puis rollback.
- **Communique avec :** PostgreSQL, le TransactionStore et la résolution Customer.
- **Exemple :** une adresse de livraison absente déclenche le fallback prévu.
- **Preuve :** résolution et fallback sur de vraies lignes PostgreSQL.
- **Bug empêché :** divergence entre doubles unitaires et colonnes réellement
  chargées par le Repository.
- **Test important :** `TestResolveCheckoutCustomerPostgreSQL` exerce les trois
  profils et les fallbacks contre le schéma réel.
- **À retenir :** ce test vérifie l'intégration sans conserver ses fixtures.

### 6. `checkout_pricing.go`

- **Rôle :** verrouiller le catalogue, choisir les prix, vérifier les unités et
  Stocks, puis calculer les totaux.
- **Pourquoi :** produire des snapshots déterministes avant persistance.
- **Types importants :** `CheckoutPricingStore`, `PricedCheckout`,
  `PricedCheckoutItem`.
- **Fonctions importantes :** `PriceCheckout`, `checkoutProductIDs`,
  `lockedProductsMatchRequest`, `lockedStocksMatchRequest`.
- **Entrées/sorties :** requête canonique + Customer + `logicalNow` → lignes et
  totaux, ou erreur.
- **Communique avec :** Promotions, Money, Quantity, Repository catalogue.
- **Exemple :** Promotion 900 cents remplace un prix normal de 1200 cents.
- **À retenir :** le minimum Individual est appliqué après `CalculateTotals`.

### 7. `checkout_pricing_test.go`

- **Rôle :** tester chaque règle de tarification avec des Products, Promotions et
  Stocks déterministes.
- **Pourquoi :** isoler précisément chaque décision de prix, unité, Stock et total.
- **Entrées/sorties :** requête canonique + catalogue simulé → lignes tarifées,
  totaux ou erreur.
- **Communique avec :** `checkout_pricing.go`, Money et Quantity.
- **Exemple :** un prix en Promotion exactement à sa borne de fin n'est plus actif.
- **Preuve :** bornes Promotion, unités, Stock, TVA inactive, minimum et
  `ROUND(SUM)`.
- **Bug empêché :** prix périmé, arrondi par ligne ou lecture Stock trop tôt.
- **Tests importants :** `TestPriceCheckoutUsesEffectivePriceBoundaries` fixe les
  bornes ; `TestPriceCheckoutMinimumUsesRoundedTotalHT` protège CHF 40 ;
  `TestPriceCheckoutTotalsRoundTheExactSumNotRoundedLines` protège `ROUND(SUM)`.
- **À retenir :** l'ordre des attentes vérifie aussi l'ordre des lectures.

### 8. `checkout_pricing_integration_test.go`

- **Rôle :** vérifier le pricing avec les types numériques et les locks du
  Repository réel.
- **Pourquoi :** compléter les doubles par les garanties effectives de PostgreSQL.
- **Entrées/sorties :** fixtures catalogue → snapshots tarifés observés dans une
  transaction annulée après le test.
- **Communique avec :** PostgreSQL, Promotions, Stocks et Money.
- **Exemple :** une mise à jour concurrente attend la fin du lock pris par Checkout.
- **Preuve :** vraies lectures Product/Promotion/Stock et locks PostgreSQL.
- **Bug empêché :** calcul correct en mémoire mais incohérent avec le schéma réel.
- **Tests importants :** `TestPriceCheckoutPostgreSQL` vérifie les données
  réelles ; `TestPriceCheckoutHoldsProductPromotionAndStockLocks` vérifie que les
  écritures concurrentes attendent.
- **À retenir :** ce fichier prouve la cohérence entre calcul Go et lecture SQL.

### 9. `delivery.go`

- **Rôle :** calcul pur des dates Individual et Company.
- **Pourquoi :** isoler calendrier, timezone, cut-off et exceptions du SQL.
- **Types importants :** `LocalTime`, `DeliveryConfiguration`, `civilDate`.
- **Fonctions importantes :** `CalculateIndividualDeliveryDate`,
  `CalculateCompanyDeliveryDate`, `validateDeliveryConfiguration`.
- **Entrées/sorties :** instant logique + configuration → minuit local futur.
- **Communique avec :** `delivery_repository.go`, `checkout_service.go`.
- **Exemple :** lundi à 10:00 avec mardi/jeudi actifs donne jeudi.
- **À retenir :** `AddDate` exprime un jour civil, pas 24 heures fixes.

### 10. `delivery_test.go`

- **Rôle :** exercer le calendrier pur sans dépendance à la base.
- **Pourquoi :** fixer les cas de bord civils et temporels de manière rapide et
  déterministe.
- **Entrées/sorties :** instant et configuration synthétiques → date calculée ou
  erreur de configuration.
- **Communique avec :** uniquement `delivery.go` et la bibliothèque `time`.
- **Exemple :** un jour fermé force la recherche du prochain jour actif.
- **Preuve :** mois, année, DST, cut-off inclusif, futur strict et exceptions.
- **Bug empêché :** livraison le jour courant ou décalage d'une heure/date.
- **Tests importants :** `TestCalculateIndividualDeliveryDateUsesNextZurichCivilDay`
  couvre Zurich et DST ; `TestCalculateCompanyDeliveryDateCutoffAndStrictFuture`
  fixe le cut-off ; `TestCalculateCompanyDeliveryDateSkipsClosedDates` couvre les
  exceptions.
- **À retenir :** les cas de bord calendaires donnent le sens exact de la règle.

### 11. `delivery_repository.go`

- **Rôle :** charger le singleton boutique, les jours et exceptions fermées.
- **Pourquoi :** fournir au domaine un snapshot de configuration cohérent dans
  la transaction courante.
- **Types importants :** `DeliveryConfiguration`, `LocalTime` et
  `TransactionStore` comme source transactionnelle.
- **Fonctions importantes :** `LoadDeliveryConfiguration` et ses trois lectures
  privées des settings, jours et exceptions.
- **Entrées/sorties :** contexte + première date utile → configuration ou erreur.
- **Communique avec :** `TransactionStore`, `delivery.go`.
- **Exemple :** `closed=false` est lu mais n'entre pas dans `ClosedDates`.
- **À retenir :** zéro ou plusieurs `store_settings` sont explicitement refusés.

### 12. `delivery_repository_test.go`

- **Rôle :** valider le mapping SQL avec un faux TransactionStore.
- **Pourquoi :** provoquer précisément chaque anomalie sans dépendre d'une base.
- **Entrées/sorties :** lignes SQL simulées → `DeliveryConfiguration` ou erreur
  neutre du domaine.
- **Communique avec :** `delivery_repository.go` et les interfaces de transaction.
- **Exemple :** deux lignes singleton provoquent une erreur au lieu d'un choix
  arbitraire.
- **Preuve :** mapping, précision microseconde, jours, exceptions et erreurs SQL
  neutres.
- **Bug empêché :** accepter une configuration ambiguë ou exposer un détail DB.
- **Tests importants :** `TestLoadDeliveryConfigurationMapsSettingsDaysAndClosedDates`
  vérifie le mapping ; `TestLoadDeliveryConfigurationRejectsMissingOrMultipleSettings`
  protège le singleton ; `TestLoadDeliveryConfigurationReturnsNeutralSQLFailure`
  protège l'abstraction des erreurs SQL.
- **À retenir :** le Repository traduit les données ; il ne calcule pas la date.

### 13. `delivery_repository_integration_test.go`

- **Rôle :** vérifier que la configuration réellement stockée possède la forme
  attendue par le domaine.
- **Pourquoi :** contrôler le contrat entre le schéma PostgreSQL et les types Go.
- **Entrées/sorties :** base de test et exception temporaire → configuration
  relue, sans donnée persistante après rollback.
- **Communique avec :** PostgreSQL et `LoadDeliveryConfiguration`.
- **Exemple :** une exception fermée temporaire apparaît dans `ClosedDates`.
- **Preuve :** vraie configuration FoodShop, cut-off et rollback d'une exception
  temporaire.
- **Bug empêché :** interprétation différente entre mocks et PostgreSQL.
- **Test important :** `TestDeliveryConfigurationPostgreSQL` relit settings,
  jours actifs et exception temporaire dans la vraie base.
- **À retenir :** l'intégration couvre le contrat réel du schéma.

### 14. `checkout_retry.go`

- **Rôle :** coordonner idempotence, transactions et retries de numéro.
- **Pourquoi :** centraliser les seuls cas qui justifient une nouvelle transaction.
- **Types importants :** `idempotencyOwner`, `checkoutRetryStore`,
  `checkoutCreationStore`, `checkoutTransactionRunner`,
  `checkoutAttemptCoordinator`.
- **Fonctions importantes :** `coordinate`, `attempt`, `reconcile`,
  `lookupCheckoutIdempotency`, `resolveIdempotencyOwner`.
- **Entrées/sorties :** Identity + requête parsée + callback de création →
  `OrderDetail` ou erreur.
- **Communique avec :** Customer, hash canonique, Transactor, Service.
- **Exemple :** collision numéro, puis `Match` au deuxième lookup.
- **À retenir :** `logicalNow` est capturé avant la boucle et ne change pas.

### 15. `checkout_retry_test.go`

- **Rôle :** rendre visibles toutes les décisions du coordinateur et le nombre
  exact de transactions ouvertes.
- **Pourquoi :** protéger les courts-circuits et les limites de retry.
- **Entrées/sorties :** résultats d'idempotence/collisions programmés → Order
  historique, nouvelle Order ou erreur finale.
- **Communique avec :** `checkout_retry.go`, faux Transactor et faux Store.
- **Exemple :** après collision, un nouveau lookup peut trouver un `Match` et
  arrêter la création.
- **Preuve :** Match/Mismatch/Absent, propriétaires, trois collisions,
  réconciliation de course et priorité de l'idempotence.
- **Bug empêché :** recréer une Order historique ou relire dans une transaction
  abortée.
- **Tests importants :** `TestCheckoutCoordinatorMatchAndMismatchSkipBusinessResolution`
  protège les courts-circuits ; `TestCheckoutCoordinatorRetriesOrderNumberWithOneLogicalInstant`
  protège l'instant unique ; `TestCheckoutCoordinatorReconcilesIdempotencyRaceInNewTransaction`
  protège la course concurrente.
- **À retenir :** chaque tentative utilise une transaction distincte.

### 16. `checkout_service.go`

- **Rôle :** point d'entrée et assemblage du pipeline complet.
- **Pourquoi :** rendre explicite l'ordre des règles sans réimplémenter leur
  logique.
- **Types importants :** `CheckoutOrderNumberGenerator`, `CheckoutService`.
- **Fonctions importantes :** `NewCheckoutService`, `newCheckoutService`,
  `Checkout`, `createCheckoutOrder`, `checkoutDeliveryDate`,
  `checkoutItemRecords`.
- **Entrées/sorties :** contexte + Identity + Request → `OrderDetail`.
- **Communique avec :** validation, coordinator, pricing, Delivery et Repository.
- **Exemple :** après pricing, il construit `CreateOrderRecord`, puis Items et
  CREATED.
- **À retenir :** le Service orchestre ; il ne contient ni SQL ni calcul TVA.

### 17. `checkout_service_test.go`

- **Rôle :** vérifier l'assemblage nominal avec des dépendances observables, sans
  coût PostgreSQL.
- **Pourquoi :** rendre l'ordre du pipeline directement vérifiable.
- **Entrées/sorties :** scénarios métier simulés → `OrderDetail` et journal des
  appels effectués.
- **Communique avec :** `checkout_service.go` et les interfaces Checkout.
- **Exemple :** le générateur n'est appelé qu'après Customer, pricing et Delivery.
- **Preuve :** ordre complet, trois types de clients, arrêts sur erreur,
  `logicalNow`, champs transmis et retry du pipeline.
- **Bug empêché :** générer un numéro avant le Stock ou persister après une erreur.
- **Tests importants :** `TestCheckoutServiceValidatesBeforeClockAndTransaction`
  protège la frontière pure ; `TestCheckoutServiceCreatesIndividualCompanyAndEmployee`
  couvre les trois parcours ; `TestCheckoutServiceRetriesCompletePipelineWithSameLogicalNow`
  protège le retry complet.
- **À retenir :** ce fichier décrit le parcours nominal du Service.

### 18. `checkout_service_adversarial_test.go`

- **Rôle :** attaquer volontairement les hypothèses et les courts-circuits du
  Service.
- **Pourquoi :** prouver que les échecs inhabituels ne déclenchent aucun effet
  secondaire interdit.
- **Entrées/sorties :** données mutables, erreurs injectées et contexte annulé →
  refus contrôlé sans appel interdit.
- **Communique avec :** Service, coordinateur et doubles stricts.
- **Exemple :** l'épuisement de trois collisions ne déclenche jamais une quatrième
  tentative.
- **Preuve :** matrice invalide sans DB, courts-circuits historiques, contexte,
  aliasing, champs exacts et épuisement des retries.
- **Bug empêché :** mutation de l'entrée, quatrième tentative ou remplacement du
  contexte.
- **Tests importants :** `TestCheckoutServiceRejectsEveryInvalidRequestBeforeClockAndTransaction`
  couvre la matrice invalide ; `TestCheckoutServiceDoesNotMutateOrAliasCallerInput`
  protège l'entrée ; `TestCheckoutServiceExhaustsThreeCompleteOrderNumberAttempts`
  fixe le plafond.
- **À retenir :** un test adversarial vérifie surtout ce qui ne doit pas arriver.

### 19. `checkout_service_integration_test.go`

- **Rôle :** parcourir le Service entier avec le Repository et les transactions
  réels.
- **Pourquoi :** vérifier l'assemblage que les tests unitaires simulent seulement.
- **Entrées/sorties :** fixtures complètes → Order/Items/Event persistés ou
  rollback total selon le scénario.
- **Communique avec :** tout le pipeline Checkout et PostgreSQL.
- **Exemple :** deux appels concurrents avec la même clé et le même hash convergent
  vers la même commande.
- **Preuve :** vrais Checkouts Individual/Company/Employee, livraison, courses
  même/différent hash et rollback Event.
- **Bug empêché :** orchestration unitaire correcte mais transaction réelle
  partielle ou idempotence concurrente défaillante.
- **Tests importants :** `TestCheckoutServicePostgreSQL` couvre les créations ;
  `TestCheckoutServicePostgreSQLConcurrentSameKey` couvre les appels concurrents ;
  `TestCheckoutServicePostgreSQLRollsBackAfterItems` prouve le rollback total.
- **À retenir :** c'est la preuve du parcours transversal de succès et d'échec.

### 20. `checkout_service_postgresql_adversarial_test.go`

- **Rôle :** vérifier les frontières les plus risquées avec le moteur PostgreSQL
  et de vraies connexions concurrentes.
- **Pourquoi :** exercer contraintes, triggers et attentes de locks dans leurs
  conditions réelles.
- **Entrées/sorties :** fixtures ciblées et opérations concurrentes → blocage,
  erreur ou état final précisément attendu.
- **Communique avec :** Service, Repository, contraintes, triggers et locks DB.
- **Exemple :** le test 3999/4000 cents protège exactement la frontière minimum.
- **Preuve :** seuil 3999/4000, calendrier, fallback, permission, Promotions,
  Stock, snapshots, guards, collisions, rollbacks et locks transversaux.
- **Bug empêché :** incohérence aux frontières réelles entre Service, Repository,
  triggers et concurrence.
- **Tests importants :** `TestCheckoutServicePostgreSQLMinimumAndIndividualCalendar`
  fixe le seuil et la date ; `TestCheckoutServicePostgreSQLGuardsSnapshotsAndHistoricalState`
  protège l'historique ; `TestCheckoutServicePostgreSQLHoldsAllBusinessLocksUntilCommit`
  vérifie les locks réels.
- **À retenir :** ces scénarios complètent les tests unitaires, ils ne les dupliquent
  pas.

### 21. `errors.go`

- **Rôle :** réunir les erreurs Repository et Service classifiables.
- **Pourquoi :** permettre `errors.Is` sans dépendre du texte ou de PostgreSQL.
- **Types importants :** des valeurs sentinelles de type `error`, regroupées par
  requête, Customer, Product/Stock, Money, Delivery, idempotence, numéro et
  Repository technique.
- **Fonctions importantes :** ce fichier ne définit pas de fonction ; les autres
  fichiers comparent ses sentinelles avec `errors.Is`.
- **Entrées/sorties :** aucune fonction métier ; ce sont des valeurs sentinelles.
- **Communique avec :** toutes les étapes Checkout et le futur Handler.
- **Exemple :** le futur HTTP pourra distinguer Stock insuffisant et panne DB.
- **À retenir :** aucune erreur ne décide encore d'un statut HTTP.

### 22. `models.go`

- **Rôle 47E :** fournir `ResolvedCustomer`, snapshots, commandes de création,
  Product/Stock verrouillés et résultats d'idempotence.
- **Ajout 47E :** `StockMilliUnits.Covers`.
- **Pourquoi :** donner des types précis au dialogue Service/Repository.
- **Types importants :** `ResolvedCustomer` réunit owner, actor et snapshots ;
  `LockedProduct` porte le catalogue stabilisé ; `StockMilliUnits` représente
  une disponibilité exacte ; `LockedStock` associe cette disponibilité à un
  Product ; `CreateOrderRecord` et `CreateOrderItemRecord` portent les écritures ;
  `IdempotencyMatch`, `IdempotencyMismatch` et `IdempotencyAbsent` décrivent les
  trois résultats du lookup.
- **Méthode importante :** `StockMilliUnits.Covers` compare une disponibilité à
  une Quantity sans exposer les champs entiers privés.
- **Entrées/sorties :** structures persistantes ou calculées.
- **Communique avec :** tout le package Orders et Promotions pour son snapshot.
- **Exemple :** `IdempotencyMatch` transporte l'Order déjà existante.
- **À retenir :** les pointeurs correspondent aux valeurs réellement optionnelles.

### 23. `money.go`

- **Rôle 47E :** calcul exact de prix, lignes, TVA et totaux.
- **Ajout 47E :** `Cents.AtLeastInt64` pour le minimum.
- **Pourquoi :** comparer directement 4000 cents sans texte ni flottant.
- **Types importants :** `UnitPriceCents` est le prix unitaire HT ;
  `ExactAmount` conserve les millièmes de centime ; `Cents` contient un montant
  arrondi ; `VATRate` conserve les centièmes de pourcentage ; `PricedLine`,
  `VATTotal` et `Totals` structurent l'agrégation.
- **Fonctions importantes :** `ExactLineAmount` multiplie Quantity et prix ;
  `RoundToCents` arrondit un montant exact ; `CalculateTotals` additionne puis
  calcule les groupes TVA ; `AtLeastInt64` compare le total au seuil. Les trois
  premières existaient avant 47E et sont réutilisées ; `AtLeastInt64` est
  l'enrichissement 47E.
- **Entrées/sorties :** types monétaires exacts → totaux ou erreur de domaine.
- **Communique avec :** `checkout_pricing.go` et les modèles persistants.
- **Exemple :** `total.AtLeastInt64(4000)` applique la frontière CHF 40.
- **À retenir :** les `big.Int` sont privés et copiés avant stockage.

## 18. Erreurs courantes à éviter

| Erreur | Signification | Étape |
|---|---|---|
| `ErrInvalidIdempotencyKey` | Clé vide, entourée d'espaces, invalide ou trop longue. | Validation |
| `ErrInvalidCustomerRole` | Route Identity ou faits persistants incompatibles. | Customer |
| `ErrEmployeePermissionInactive` | Association présente mais désactivée. | Customer |
| `ErrProductNotFound` | Product demandé absent. | Catalogue |
| `ErrProductInactive` | Product existant mais non commandable. | Pricing |
| `ErrStockNotFound` | Aucune ligne Stock. | Stock |
| `ErrInsufficientStock` | Quantité disponible trop faible. | Stock |
| `ErrMinimumOrderAmount` | Total HT Individual arrondi sous 4000 cents. | Pricing |
| `ErrDeliveryConfigurationMissing` | Aucun singleton boutique lisible. | Delivery |
| `ErrIdempotencyConflict` | Même clé mais intention différente. | Idempotence |
| `ErrIdempotencyReconciliationFailed` | La course perdue ne révèle encore aucune Order. | Réconciliation |
| `ErrOrderNumberRetriesExhausted` | Trois collisions de numéro. | Numéro |
| erreur technique/infrastructure | Requête PostgreSQL inattendue, incohérence interne, source aléatoire défaillante ou réconciliation impossible. | Interne |

Les familles se lisent ainsi :

| Famille | Exemples | Sens |
|---|---|---|
| Request | `ErrInvalidIdempotencyKey`, `ErrTooManyItems` | Entrée structurellement invalide. |
| Customer | `ErrCustomerInactive`, `ErrEmployeePermissionInactive` | Acteur ou propriétaire non autorisé pour une nouvelle Order. |
| Product / Stock | `ErrProductInactive`, `ErrInsufficientStock` | Catalogue ou disponibilité incompatibles. |
| Money | `ErrMinimumOrderAmount`, erreurs de montant hors plage | Calcul ou règle monétaire impossible. |
| Delivery | `ErrDeliveryConfigurationMissing`, configuration invalide | Date de livraison impossible à déterminer. |
| Idempotence | `ErrIdempotencyConflict`, erreur de réconciliation | Répétition incompatible ou course non réconciliable. |
| Order Number | `ErrOrderNumberRetriesExhausted` | Trois collisions successives. |
| Repository technique | erreur SQL inattendue ou incohérence interne | Défaillance interne, pas nécessairement faute du client. |

Exemple de distinction :

```text
ErrInsufficientStock
  → erreur métier compréhensible
  → pourra être traduite proprement par le futur HTTP

erreur PostgreSQL inattendue
  → cause technique
  → journal interne
  → future réponse HTTP générique
```

Le futur Handler ne devra jamais exposer directement SQL, SQLSTATE, pgx ou les
messages internes de PostgreSQL. Les codes HTTP précis appartiennent à 47F et ne
sont pas définis ici.

Pièges de conception :

- utiliser `float64` pour Quantity ou Money ;
- arrondir chaque ligne avant la somme ;
- vérifier l'activité avant un `Match` historique ;
- générer un numéro avant le pricing ou la livraison ;
- réutiliser une transaction PostgreSQL après un INSERT échoué ;
- décrémenter le Stock pendant la création `PENDING` ;
- utiliser les coordonnées Employee comme snapshots Company ;
- laisser le client choisir prix, TVA, statut ou date de livraison.

## 19. Ce que Checkout ne fait pas

Checkout ne :

- décrémente pas le Stock ;
- réserve pas le Stock ;
- crée pas de mouvement `SALE` ;
- crée ni Invoice, ni InvoiceItem, ni résumé TVA de facture ;
- valide pas la commande au nom d'un administrateur ;
- décide pas d'un statut HTTP ;
- lit pas directement JSON, cookies ou headers ;
- accepte pas de `planned_delivery_date` fourni par le client.

Ces responsabilités appartiennent à de futures étapes, notamment le Handler de
47F et le workflow de validation Admin.

## 20. Comment lire le code

Ordre conseillé :

1. `checkout_request.go` pour comprendre les entrées sûres ;
2. `checkout_service.go` pour voir le parcours général ;
3. `checkout_retry.go` pour les branches Match/Mismatch/Absent ;
4. `checkout_customer.go` pour acteur, owner et Company ;
5. `checkout_pricing.go` pour le catalogue, le Stock et les totaux ;
6. `money.go` et `quantity.go` pour l'arithmétique exacte ;
7. `delivery.go`, puis `delivery_repository.go` ;
8. les Repositories 47D pour voir le SQL réel ;
9. les tests unitaires pour les règles isolées ;
10. les tests adversariaux et PostgreSQL pour les garanties transversales.

Cet ordre commence par le vocabulaire public, montre ensuite l'orchestration,
puis descend vers les détails. Il évite de lire une requête SQL sans encore
savoir pourquoi elle existe.

Pour lire une fonction Go, repérer successivement :

```text
nom et paramètres
→ valeurs de retour
→ validations immédiates
→ appels externes dans leur ordre
→ branches d'erreur
→ valeur finalement construite
```

Une interface étroite comme `CheckoutPricingStore` décrit seulement ce dont une
fonction a besoin. Elle facilite les tests et empêche le domaine d'utiliser par
accident une opération Repository sans rapport.

## 21. Fiche de révision

1. Checkout crée une Order initiale `PENDING`.
2. La validation pure précède l'horloge et PostgreSQL.
3. Quantity reste du texte à la frontière puis devient un entier exact.
4. Aucun calcul Money n'utilise `float64`.
5. Les Items sont canoniquement triés par ProductID.
6. L'idempotence précède Customer métier, pricing et Stock.
7. Un `Match` retourne immédiatement l'historique.
8. Un compte inactif peut relire une ancienne Order, pas en créer une nouvelle.
9. Pour Employee, actor et owner sont différents.
10. Les snapshots commerciaux Employee viennent de Company/main account.
11. Une Promotion commence inclusivement et finit exclusivement.
12. Products, Promotions et Stocks sont verrouillés.
13. Checkout vérifie le Stock mais ne le consomme pas.
14. Les lignes exactes sont additionnées avant l'arrondi.
15. La TVA est groupée et arrondie par taux.
16. Le minimum Individual porte sur le HT arrondi.
17. Company et Employee n'ont pas de minimum CHF 40.
18. `logicalNow` est unique, y compris pendant les retries.
19. Individual reçoit demain civil à Zurich.
20. Company utilise jours actifs, cut-off et exceptions.
21. Une collision numéro ouvre une nouvelle transaction complète.
22. Trois collisions sont le maximum.
23. Toute erreur avant commit annule Order, Items, guards et CREATED.
24. Les guards protègent les Products sans réserver le Stock.
25. Checkout ne crée ni SALE ni Invoice.

## 22. Quiz

1. Pourquoi `CheckoutItemRequest.Quantity` n'utilise-t-elle pas `float64` ?
2. Quelle différence existe entre actor et owner pour une commande Employee ?
3. Pourquoi l'idempotence est-elle vérifiée avant Products et Stock ?
4. Que signifie `Match` ?
5. Pourquoi le hash trie-t-il les Product IDs ?
6. À 10:00 exactement, comment agit un cut-off fixé à 10:00 ?
7. Pourquoi FoodShop additionne-t-il les montants exacts avant l'arrondi ?
8. Checkout `PENDING` décrémente-t-il le Stock ?
9. Que se passe-t-il si `InsertCreatedEvent` échoue après les Items ?
10. Pourquoi une collision de numéro utilise-t-elle une nouvelle transaction ?

### Réponses

1. Pour éviter les approximations binaires et préserver jusqu'à trois décimales
   exactes.
2. L'Employee est l'actor qui agit ; le compte principal Company reste l'owner
   commercial.
3. Pour qu'une répétition retourne l'historique sans recalculer ni reverrouiller
   inutilement des données susceptibles d'avoir changé.
4. Une Order existe déjà pour le même owner, la même clé et le même hash.
5. Pour que deux paniers identiques présentés dans un ordre différent aient le
   même hash canonique.
6. Le cut-off est atteint, donc le premier jour actif futur est sauté.
7. Arrondir chaque ligne pourrait accumuler une erreur différente de l'arrondi
   du véritable total.
8. Non. Il le verrouille et le vérifie seulement.
9. Toute la transaction rollback : Order, Items, guards et événement disparaissent.
10. L'erreur d'INSERT a aborté la transaction PostgreSQL ; les faits doivent en
    outre être relus avant une nouvelle tentative.

## 23. Checklist de couverture 47E

- [x] `api/internal/orders/checkout_customer.go`
- [x] `api/internal/orders/checkout_customer_integration_test.go`
- [x] `api/internal/orders/checkout_customer_test.go`
- [x] `api/internal/orders/checkout_pricing.go`
- [x] `api/internal/orders/checkout_pricing_integration_test.go`
- [x] `api/internal/orders/checkout_pricing_test.go`
- [x] `api/internal/orders/checkout_request.go`
- [x] `api/internal/orders/checkout_request_test.go`
- [x] `api/internal/orders/checkout_retry.go`
- [x] `api/internal/orders/checkout_retry_test.go`
- [x] `api/internal/orders/checkout_service.go`
- [x] `api/internal/orders/checkout_service_adversarial_test.go`
- [x] `api/internal/orders/checkout_service_integration_test.go`
- [x] `api/internal/orders/checkout_service_postgresql_adversarial_test.go`
- [x] `api/internal/orders/checkout_service_test.go`
- [x] `api/internal/orders/delivery.go`
- [x] `api/internal/orders/delivery_repository.go`
- [x] `api/internal/orders/delivery_repository_integration_test.go`
- [x] `api/internal/orders/delivery_repository_test.go`
- [x] `api/internal/orders/delivery_test.go`
- [x] `api/internal/orders/errors.go`
- [x] `api/internal/orders/models.go`
- [x] `api/internal/orders/money.go`
