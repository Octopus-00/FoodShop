# SERVER-K — Lifecycle Admin Orders, édition, validation, stock et transitions

## Objectif

Ce chapitre suit une commande après le Checkout, au commit
`6c71bf709d86e2734930daa7d74ee4f8ee8e8ac9`. Il relie les endpoints Admin, les
snapshots historiques, la concurrence, le stock, la facture et l'historique d'événements.

[SERVER-J](SERVER-J-checkout-idempotence-creation-commande.md) s'arrête après la création
atomique d'une Order `PENDING`. SERVER-K commence avec cette Order persistée : Checkout est
la création client ; Admin Orders est son traitement opérationnel.

Le graphe réel est plus strict qu'un workflow générique :

```text
Checkout
   │ crée Order + Items + CREATED, sans réserver ni consommer le stock
   ▼
PENDING ── édition des lignes ──► PENDING
   │                              ADD / UPDATE / REMOVE + repricing + event
   ├── annulation ──────────────► CANCELLED (terminal)
   │                              aucun stock à rendre
   └── validation atomique
          repricing strict + minimum + stock + SALE + Invoice
          + Credit Notes disponibles + VALIDATED
                                  │
                                  ▼
                              VALIDATED
                                  │
                                  ▼
                             PREPARATION
                                  │
                                  ▼
                               DELIVERY
                                  │
                                  ▼
                              DELIVERED (terminal)
```

Le paiement est un axe parallèle : après validation, une Order peut passer de paiement
`PENDING` à `PAID` dans les états `VALIDATED`, `PREPARATION`, `DELIVERY` ou `DELIVERED`.

## 1. Carte quantitative

Le package [`orders`](../../api/internal/orders/) contient 61 fichiers Go de production et 92
fichiers de tests. Le noyau Admin Orders représente 28 fichiers de production nommés
`admin_order*.go` ou `admin_orders*.go`.

| Élément | Nombre | Portée exacte |
|---|---:|---|
| fichiers Go Orders de production | 61 | tout `api/internal/orders`, hors tests |
| fichiers de tests Orders | 92 | unitaires, HTTP et PostgreSQL |
| fichiers de production du noyau Admin | 28 | liste, détail, édition, validation, paiement et transitions |
| routes commençant par `/admin/orders` | 15 | 11 Orders et 4 Invoice/PDF |
| opérations Admin Orders transactionnelles | 9 | add, update, remove, validate, paid, preparation, delivery, delivered, cancel |
| statuts Order | 6 | `PENDING` à `CANCELLED` |
| statuts de paiement | 3 | `PENDING`, `PAID`, `OVERDUE` |
| types d'événements Order | 11 | lifecycle, édition et paiement |
| fichiers de persistance Admin dédiés | 9 | `admin_orders.go` et huit `*_repository.go` |

Les neuf fichiers de persistance Admin dédiés utilisent deux formes :

- `AdminOrderRepository` pour la liste et le détail en lecture ;
- `TransactionStore` pour toutes les mutations atomiques.

Le workflow réutilise aussi les repositories partagés du catalogue, de la lecture Order et du
settlement, le `PostgreSQLTransactor`, ainsi que l'Issuer du package Invoice.

## 2. Surface HTTP

Le routeur est l'autorité : [`router.go`](../../api/internal/http/router.go) exige une session
Admin sur toutes les routes et ajoute CSRF aux mutations.

| Méthode et route | Rôle |
|---|---|
| `GET /admin/orders` | liste paginée ou par curseur |
| `GET /admin/orders/{id}` | Order, Items et Events |
| `POST /admin/orders/{id}/items` | ajoute une ligne |
| `PATCH /admin/orders/{id}/items/{itemID}` | remplace la quantité d'une ligne |
| `DELETE /admin/orders/{id}/items/{itemID}` | retire une ligne |
| `POST /admin/orders/{id}/validate` | valide l'Order |
| `POST /admin/orders/{id}/mark-paid` | enregistre le paiement |
| `POST /admin/orders/{id}/start-preparation` | `VALIDATED → PREPARATION` |
| `POST /admin/orders/{id}/start-delivery` | `PREPARATION → DELIVERY` |
| `POST /admin/orders/{id}/mark-delivered` | `DELIVERY → DELIVERED` |
| `POST /admin/orders/{id}/cancel` | `PENDING → CANCELLED` |

Quatre routes supplémentaires sous le même préfixe concernent la lecture Invoice, son logo et
la création/lecture du PDF. Elles appartiennent au package `invoices`, pas au service Orders.

Les mutations, sauf `validate`, reçoivent un JSON strict contenant
`expected_updated_at`. `validate` exige au contraire un body vide et répond `204`. Les éditions
répondent `200` avec le détail recalculé ; les autres actions réussies répondent `204`.

## 3. Modèle Order et identité métier

[`models.go`](../../api/internal/orders/models.go) sépare les informations opérationnelles des
snapshots commerciaux.

| Groupe | Champs structurants |
|---|---|
| identité | `id`, `order_number` |
| propriété | `customer_user_id`, `company_id`, `created_by_user_id`, `customer_type` |
| workflow | `status`, `payment_mode`, `payment_status` |
| livraison | `planned_delivery_date`, adresse figée |
| client | numéro, nom, e-mail et téléphone figés |
| finances | HT exact, HT, TVA, arrondi cash, TTC et politique d'arrondi |
| temps | `created_at`, `updated_at` |
| répétition Checkout | clé et hash d'idempotence |

`id` est la clé technique BIGINT employée par les routes et les relations SQL.
`order_number`, par exemple `FS-20260911-ZSEIGQ`, est la référence métier visible et
recherchable. La liste peut chercher un préfixe de numéro exact en priorité, mais une route
`/admin/orders/{id}` attend toujours l'ID numérique.

`customer_user_id` est le propriétaire commercial. `created_by_user_id` est l'acteur Checkout.
Pour une commande Company créée par un Employee, le premier reste le compte principal de la
Company et le second est l'Employee. `customer_type` fige `INDIVIDUAL` ou `COMPANY` ; il reste
l'autorité historique même si `company_id`, dont la FK est `ON DELETE SET NULL`, disparaît.

## 4. Statuts et graphe autorisé

Les enums Go et PostgreSQL ont exactement six statuts.

| Status | Signification | Actions métier autorisées | Prochain état | Terminal ? |
|---|---|---|---|---:|
| `PENDING` | créée, encore éditable, stock non consommé | lignes, validate, cancel | `VALIDATED` ou `CANCELLED` | non |
| `VALIDATED` | prix final, stock et Invoice matérialisés | mark-paid, start-preparation | `PREPARATION` | non |
| `PREPARATION` | préparation en cours | mark-paid, start-delivery | `DELIVERY` | non |
| `DELIVERY` | livraison en cours | mark-paid, mark-delivered | `DELIVERED` | non |
| `DELIVERED` | livraison terminée | mark-paid si encore `PENDING` | aucun | oui pour le statut |
| `CANCELLED` | Order annulée avant validation | aucune | aucun | oui |

Le code ne propose aucune transition inverse et aucune transition directe, par exemple
`VALIDATED → DELIVERY`. PostgreSQL limite les libellés par enum, tandis que les services,
leurs `UPDATE ... WHERE status=...` et les tests imposent le graphe.

`DELIVERED` est terminal pour le statut de commande, mais le paiement peut encore passer à
`PAID`. `CANCELLED` interdit aussi le paiement.

## 5. Status courant et historique d'événements

`orders.status` indique l'état courant. `order_events` explique comment l'Order y est arrivée.
Les deux ne sont pas interchangeables : un event n'applique aucun statut automatiquement.

| Event | Déclencheur | Acteur | Métadonnées de ligne |
|---|---|---|---|
| `CREATED` | Checkout | créateur réel | aucune |
| `ITEM_ADDED` | ajout Admin | Admin | item, Product, référence, nom, quantité après |
| `ITEM_UPDATED` | quantité Admin | Admin | mêmes snapshots, quantité avant/après |
| `ITEM_REMOVED` | retrait Admin | Admin | mêmes snapshots, quantité avant |
| `VALIDATED` | validation Admin | Admin | aucune |
| `PAYMENT_SETTLED_BY_CREDIT` | Credit Notes couvrent tout | Admin validateur | aucune |
| `PAYMENT_RECEIVED` | mark-paid | Admin | aucune |
| `PREPARATION_STARTED` | début préparation | Admin | aucune |
| `DELIVERY_STARTED` | début livraison | Admin | aucune |
| `DELIVERED` | livraison terminée | Admin | aucune |
| `CANCELLED` | annulation | Admin | aucune |

Un `OrderEvent` contient ID, Order ID, type, acteur nullable et timestamp. Il ne stocke pas de
couple générique `from_status/to_status`. Seuls les trois events de ligne portent des colonnes
structurées ; un CHECK PostgreSQL impose leurs combinaisons de NULL. Les identifiants Product
et Item de ces events ne sont volontairement pas des FK : retirer une ligne ne doit pas effacer
son histoire.

## 6. Liste Admin, filtres et pagination

Le flux de liste est :

```text
GET /admin/orders
  → Handler.ListAdminOrders
  → parseAdminOrderQuery
  → AdminOrderRepository
  → projection AdminOrderSummary
  → DTO JSON
```

La projection contient ID, numéro, type et nom client, Company éventuelle, états, TTC, création
et date planifiée. Elle ne charge ni Items ni Events.

| Paramètre | Contrat |
|---|---|
| `status` | l'un des six statuts |
| `q` | 2 à 100 caractères après trim, sans contrôle Unicode |
| `customer_type` | `INDIVIDUAL` ou `COMPANY` |
| `created_from` | date civile `YYYY-MM-DD` incluse |
| `created_to` | date civile `YYYY-MM-DD` incluse côté utilisateur |
| `limit` | 1 à 100, défaut 40 |
| `page` | pagination offset, défaut 1 |
| `mode=cursor` | active la pagination scalable |
| `cursor` | curseur opaque, seulement avec `mode=cursor` |

La recherche applique `order_number ILIKE prefix%` ou `customer_name ILIKE %texte%`. `%`, `_`
et `\` sont échappés : ce sont des caractères littéraux, pas des jokers fournis par le client.

Les dates sont des jours civils en `Europe/Zurich`. `created_from` devient le minuit local
inclus ; `created_to` devient le minuit local du lendemain, exclu. Cette borne semi-ouverte
reste correcte pendant les changements DST.

### Curseur opaque

L'ordre stable est `(created_at DESC, id DESC)`. L'ID départage deux commandes créées au même
instant. Le repository lit `limit + 1` pour déterminer l'existence d'une page suivante ou
précédente.

Le curseur interne est un JSON canonique encodé en Base64 URL sans padding. Il contient une
version, la position `(created_at, id)`, la direction et l'empreinte SHA-256 des filtres. Il
n'est pas signé et ne confère aucun droit ; chaque champ est revalidé. Changer un filtre rend le
curseur invalide. Le client doit le conserver comme une chaîne opaque, car sa représentation
interne n'est pas le contrat public.

## 7. Détail Admin et snapshots

`GET /admin/orders/{id}` appelle `GetOrderDetail`, qui réalise trois lectures déterministes :
Order, Items par ID, puis Events par `(created_at, id)`. La réponse contient ces trois groupes.
Elle n'embarque ni Invoice, ni Claims, ni Packaging : ces ressources ont leurs propres routes
ou services.

Une Order historique ne se reconstruit jamais depuis le profil, la Company, le Product ou la
Promotion actuels. Elle conserve :

- numéro, type, propriétaire et créateur ;
- coordonnées client et adresse de livraison ;
- date planifiée, modes et états ;
- totaux exacts et arrondis ;
- pour chaque Item : référence, nom, détail, origine, unité, quantité, prix, TVA, HT exact,
  total de ligne, modèle de pricing et poids du conditionnement.

`ProductID` est nullable car la suppression d'un Product fait `ON DELETE SET NULL`. Les autres
snapshots permettent encore d'afficher la ligne.

`pricing_model` distingue l'historique `LEGACY` du contrat `PACKAGE_V2`. Une simple lecture
utilise le snapshot existant. Une mutation autorisée d'une Order `PENDING` peut, elle,
revaloriser volontairement les lignes avec le catalogue actuel.

## 8. Concurrence optimiste avec `updated_at`

Les trois éditions de ligne, le paiement et les transitions opérationnelles exigent la valeur
`updated_at` lue par l'Admin. Le service verrouille d'abord l'Order avec `FOR UPDATE`, contrôle
le statut, puis compare l'instant par égalité exacte.

```text
Admin A lit updated_at = T0
Admin B verrouille, modifie et écrit updated_at = T1
Admin A verrouille ensuite et envoie encore T0
  → ErrStaleOrder
  → HTTP 409 stale_order
```

Si l'horloge applicative ne dépasse pas l'ancienne valeur, le service choisit
`old_updated_at + 1 microseconde`. La version progresse donc même avec une horloge figée.

La validation est différente : elle ne reçoit pas `expected_updated_at`. Le verrou et
`status == PENDING` sérialisent la décision. Deux validations concurrentes ont un seul gagnant ;
la seconde trouve l'état `VALIDATED` et reçoit un conflit.

## 9. Édition d'une Order `PENDING`

Les trois opérations passent par `AdminOrderEditService.edit` :

```text
BEGIN
  → LockOrder FOR UPDATE
  → exige PENDING
  → compare expected_updated_at
  → relit tous les Items
  → applique add/update/remove
  → verrouille Products, Tax Categories, Promotions et Stocks
  → reprice les lignes pertinentes
  → écrit snapshots + totaux + event
  → relit Order + Items + Events
COMMIT
→ détail JSON
```

Le stock est verrouillé et vérifié, mais jamais décrémenté pendant l'édition. Aucun mouvement
`SALE` n'est créé. L'UI peut proposer seulement des Products dont le stock est positif ; le
backend tranche toujours selon le stock verrouillé au moment de la mutation et vérifie que la
quantité demandée est couverte.

### Ajouter un Product

Le body contient `product_id`, `quantity` et `expected_updated_at`. Le service refuse plus de
150 lignes et un Product déjà présent. Il ajoute une candidate `PACKAGE_V2`, puis reprice toutes
les lignes.

`LockProducts` déduplique et trie les IDs croissants, verrouille la publication correspondant à
l'audience `INDIVIDUAL` ou `COMPANY`, verrouille les Tax Categories et Promotions, puis charge
les données courantes. `LockStocks` trie aussi les IDs et prend `FOR UPDATE`. Cet ordre commun
réduit le risque de deadlock.

Le Product ajouté doit exister dans la bonne publication et être actif. Sa référence, son nom,
son détail, son origine, son unité, son poids KG, son prix courant ou promotionnel et sa TVA
deviennent le nouveau snapshot. Les promotions quantity-aware sont évaluées avec la quantité
demandée et l'instant logique.

Un résultat de recherche UI n'est qu'une photographie : entre recherche et ajout, activité,
publication, prix, Promotion ou stock peuvent changer. Exemple : stock affiché 3, demande 4 ;
le stock verrouillé ne couvre pas la quantité, donc `ErrInsufficientStock`, HTTP 409, et toute
la transaction est annulée.

### Modifier une ligne

Seule la quantité change dans la requête. Une quantité identique est refusée. La ligne ciblée
doit encore référencer un Product actif ; ses snapshots et ceux des autres lignes actives sont
rafraîchis, puis les totaux sont recalculés. Une autre ligne devenue inactive est conservée avec
ses anciens snapshots pendant cette édition non stricte, mais elle bloquera la validation.

### Retirer une ligne

La ligne ciblée doit exister et l'Order doit en conserver au moins une. Il est permis de retirer
une ligne dont le Product est devenu inactif, tant que son `product_id` historique existe encore.
Le service reprice les lignes restantes, crée l'event avant le `DELETE`, puis met à jour les
snapshots actifs et les totaux. Une Order vide n'est donc jamais autorisée.

| Action | État | Repricing | Stock | Invoice | Event | Concurrence |
|---|---|---:|---|---:|---|---|
| add item | `PENDING` | oui | lock + contrôle | non | `ITEM_ADDED` | `updated_at` |
| update quantity | `PENDING` | oui | lock + contrôle | non | `ITEM_UPDATED` | `updated_at` |
| remove item | `PENDING` | oui | lignes restantes | non | `ITEM_REMOVED` | `updated_at` |

Le minimum Individual n'est pas vérifié par les mutations de ligne. Une Order peut donc rester
temporairement `PENDING` sous le minimum ; la validation finale la refusera.

## 10. Repricing : mutation présente, lecture historique

`repricePendingOrder` ne sert pas à afficher une ancienne commande. Il sert à réévaluer une
Order encore éditable ou à figer son dernier état lors de la validation.

```text
Order Items et quantités
  → Products/Publications courants de la bonne audience
  → Tax Categories + Promotions courantes
  → formule LEGACY ou PACKAGE_V2 portée par chaque ligne
  → HT exact + arrondi de ligne + TVA
  → regroupements TVA + HT + cash rounding TTC
  → nouveaux snapshots et totaux
```

Une ligne existante conserve son `pricing_model`. Une nouvelle ligne Admin emploie
`PACKAGE_V2`. Cela évite de transformer une ancienne quantité pondérale `LEGACY` en nombre de
conditionnements. En mode non strict d'édition, une ligne inactive reste inchangée ; en mode
strict de validation, toute ligne orpheline ou inactive échoue.

## 11. Validation Admin, transaction centrale

[`admin_order_validation.go`](../../api/internal/orders/admin_order_validation.go) orchestre le
passage `PENDING → VALIDATED`. Voici l'ordre réel :

| Étape | Lock, lecture ou écriture | Échec |
|---|---|---|
| 1 | `BEGIN` | aucune écriture |
| 2 | Order `FOR UPDATE` | absent ou non `PENDING` |
| 3 | relire tous les Items | Order vide/incohérente |
| 4 | Products/publications `FOR UPDATE`, Tax/Promotions `FOR SHARE` | Product absent/inactif |
| 5 | Stocks `FOR UPDATE`, IDs croissants | ligne absente ou quantité insuffisante |
| 6 | reprice strict et calcule les totaux | Quantity/Money invalide |
| 7 | minimum HT Individual, pas Company | `ErrMinimumOrderAmount` |
| 8 | réécrire tous les snapshots Item et les totaux Order | erreur SQL |
| 9 | décrémenter chaque Stock et insérer son `SALE` | quantité devenue insuffisante |
| 10 | émettre Invoice, Items et TVA avec le même executor transactionnel | erreur Invoice |
| 11 | verrouiller le propriétaire économique et appliquer les Credit Notes FIFO | erreur settlement |
| 12 | écrire `VALIDATED` et l'event `VALIDATED` | conflit ou erreur SQL |
| 13 | si reste à payer = 0, écrire `PAID` et `PAYMENT_SETTLED_BY_CREDIT` | erreur SQL |
| 14 | `COMMIT` | rollback sur erreur de commit |

La validation utilise donc les prix, Promotions, TVA, activité et stock courants, pas simplement
les prix du Checkout. Elle remplace les snapshots `PENDING` par les valeurs autoritaires au
moment de la décision Admin. Le minimum de CHF 50.00 HT est revérifié pour Individual ; Company
n'a pas ce minimum.

Le stock a seulement été contrôlé au Checkout et lors des éditions. Il n'a été ni réservé ni
consommé. La validation doit le revérifier sous verrou. Pour chaque ligne, une CTE conditionnelle
fait :

```text
UPDATE stocks
SET quantity = quantity - requested
WHERE quantity >= requested
RETURNING quantity_before, quantity_after

→ INSERT stock_movements(type = SALE, order_item_id, snapshots, actor)
```

Une ligne affectée signifie décrément et mouvement `SALE` ensemble. L'index unique partiel
interdit deux `SALE` pour le même Order Item.

### Invoice et Credit Notes

L'Issuer reçoit la même transaction PostgreSQL. Il copie les coordonnées, lignes, TVA et totaux
définitifs dans Invoice. `UNIQUE(invoices.order_id)` impose au plus une facture par Order.

Le settlement verrouille ensuite le User propriétaire ou la Company, puis les Credit Notes
disponibles dans l'ordre `(created_at, id)`. Il exclut l'Invoice source, crée les usages,
diminue les soldes et met à jour `credit_applied_cents`. Si l'avoir couvre tout, l'Order devient
aussi `PAID` et reçoit l'event dédié.

Une erreur Invoice ou settlement survient avant le commit : snapshots, totaux, décréments,
`SALE`, Invoice, usages, statut et events sont tous rollbackés. Il est impossible d'obtenir une
Order validée avec un stock non consommé, ou un stock consommé sans Invoice.

La réponse de validation est `204` après le commit ; elle ne relit pas le détail. Le client fait
une lecture séparée s'il souhaite l'état complet.

### Double validation

La validation n'est pas une commande idempotente qui retourne succès deux fois. Le premier
appel gagne. Un second appel, séquentiel ou concurrent, rencontre un statut non `PENDING`, donne
`ErrInvalidOrderTransition`, puis HTTP 409 `invalid_transition`. Les tests vérifient une seule
Invoice, un seul `SALE`, un seul event et un seul décrément.

## 12. Transitions après validation

Préparation, livraison et livraison terminée suivent le même patron :

```text
BEGIN
  → LockOrder FOR UPDATE
  → exige l'unique statut source
  → compare expected_updated_at
  → UPDATE conditionnel du statut + updated_at
  → INSERT event avec l'Admin
COMMIT
```

Elles ne modifient ni lignes, ni prix, ni totaux, ni stock, ni Invoice, ni PDF. Une répétition est
un conflit, pas un succès silencieux.

Pour une Order Individual, `mark-delivered` refuse toute propriété `packaging`. Pour une Order
Company, elle exige au contraire un tableau couvrant exactement tous les Packaging Types actifs,
dans n'importe quel ordre. Dans la même transaction, elle trouve l'Invoice, verrouille les types,
crée les snapshots `invoice_packaging_lines`, enregistre les mouvements `DELIVERY` positifs et
`RETURN` négatifs non nuls, puis passe à `DELIVERED` et écrit l'event.

## 13. Paiement

`payment_mode` vaut `DELIVERY` pour Individual et `INVOICE` pour Company ; aucune route Admin
ne le modifie. `payment_status` possède trois valeurs :

| État | Workflow actuel |
|---|---|
| `PENDING` | état initial ; peut passer à `PAID` |
| `PAID` | terminal pour le paiement ; un second mark-paid est refusé |
| `OVERDUE` | valeur du modèle, sans transition applicative implémentée ici |

`mark-paid` est permis de `VALIDATED` jusqu'à `DELIVERED`, exige une Invoice existante sous
`FOR KEY SHARE`, compare `updated_at`, écrit `PAID` puis `PAYMENT_RECEIVED` dans une transaction.
Il ne modifie ni le mode de paiement, ni l'Invoice, ni ses montants.

Le paiement et une transition de statut utilisent le même verrou Order et le même token
`updated_at`. S'ils partent du même snapshot, un seul réussit ; l'autre reçoit `stale_order`,
relit, puis peut être rejoué si son action reste permise. Cela évite une mise à jour perdue.

## 14. Annulation

L'annulation réelle est volontairement étroite : seulement une Order `PENDING` dont le paiement
est `PENDING`. Elle compare `updated_at`, écrit `CANCELLED` et l'event dans la même transaction.
Il n'existe ni motif d'annulation, ni suppression d'Item, ni modification d'Invoice.

Le stock n'est pas restauré, car aucune Order validée ne peut être annulée par cette route et une
Order `PENDING` n'a jamais consommé le stock. `CANCELLED` répété produit `already_cancelled` ; un
autre statut produit `invalid_state`.

La date planifiée ne possède aucune mutation Admin dans ce lifecycle. Elle reste le snapshot
calculé au Checkout ; les calendriers sont traités dans un chapitre ultérieur.

## 15. Individual, Company et Employee

La majorité du graphe est commune. Les différences observables sont :

| Sujet | Individual | Company, y compris créée par Employee |
|---|---|---|
| audience du catalogue | `INDIVIDUAL` | `COMPANY` |
| propriétaire économique | `customer_user_id` | `company_id` |
| créateur | client | principal ou Employee réel |
| minimum à la validation | oui | non |
| paiement par défaut | `DELIVERY` | `INVOICE` |
| Packaging à `DELIVERED` | propriété interdite | inventaire complet obligatoire |
| Credit Notes | owner User | owner Company |

L'Admin Detail expose séparément `customer_user_id`, `company_id`, `created_by_user_id` et le
snapshot `customer_type`. Il peut donc montrer le propriétaire et l'acteur d'une commande créée
par Employee sans attribuer la propriété économique à l'Employee.

## 16. Erreurs et réponses HTTP

| Situation | Erreur domaine principale | HTTP/code |
|---|---|---|
| ID ou JSON invalide | validation de frontière | 400 `invalid_request` |
| Order/Item/Product absent | `ErrOrderNotFound` etc. | 404 `not_found` |
| ancien `updated_at` | `ErrStaleOrder` | 409 `stale_order` |
| transition interdite | `ErrInvalidOrderTransition` | 409 `invalid_state` ou `invalid_transition` |
| Product déjà dans l'Order | `ErrDuplicateOrderProduct` | 409 `duplicate_product` |
| Product inactif | `ErrProductInactive` | 409 `product_unavailable` |
| stock absent/insuffisant | `ErrStockNotFound` / `ErrInsufficientStock` | 409 `insufficient_stock` |
| dernière ligne retirée | `ErrLastOrderItem` | 422 `last_item` |
| trop de lignes | `ErrTooManyItems` | 422 `too_many_items` |
| quantité invalide | erreurs Quantity | 422 `invalid_quantity` |
| minimum non atteint | `ErrMinimumOrderAmount` | 422 `minimum_order_amount` |
| Invoice absente pour paiement | `ErrInvoiceRequired` | 409 `invoice_required` |
| paiement déjà reçu | `ErrPaymentAlreadyRecorded` | 409 `already_paid` |
| Packaging invalide | `ErrInvalidPackaging` | 400 `invalid_request` |
| échec Invoice/DB inattendu | erreur technique encapsulée | 500 `internal_error` |

Les messages PostgreSQL ne sortent jamais dans la réponse publique. Les erreurs techniques
provoquent le rollback et deviennent un message neutre.

## 17. Transactions, verrous et tables

| Opération | Transaction | Verrous principaux | Écritures | Event |
|---|---:|---|---|---|
| liste/détail | non explicite | aucun métier | aucune | non |
| add/update/remove | oui | Order, Products, Tax, Promotions, Stocks | Items, Order totals | item event |
| validate | oui | Order, catalogue, Stocks, owner, Credit Notes | Items, Order, Stocks, movements, Invoice, settlement | 1 ou 2 |
| mark-paid | oui | Order, Invoice key-share | Order payment | received |
| start-preparation | oui | Order | Order status | preparation |
| start-delivery | oui | Order | Order status | delivery |
| mark-delivered | oui | Order, Packaging Types pour Company | status, packaging snapshots/movements | delivered |
| cancel | oui | Order | Order status | cancelled |

| Composant de persistance | Responsabilité |
|---|---|
| `AdminOrderRepository` | liste offset/cursor et détail |
| `TransactionStore.LockOrder` | sérialisation de toute décision sur l'Order |
| repository d'édition | snapshots Item, suppression et totaux `PENDING` |
| `catalog_repository.go` | Products, Tax, Promotions et Stocks verrouillés |
| repository de validation | décrément + `SALE`, statut et event |
| `InvoiceIssuer` | Invoice dans la transaction appelante |
| Credit Settlement repositories | owner, Credit Notes, usages et montant dû |
| repositories de transitions | UPDATE conditionnels de statut |
| repository de paiement | Invoice requise et `PENDING → PAID` |
| repository Packaging | Invoice, types, lignes et mouvements |
| `order_reader.go` | Order, Items, Events |
| `PostgreSQLTransactor` | begin, commit et rollback différé |

Les tables principales sont `orders`, `order_items`, `order_events`, `products`,
`catalog_product_publications`, `tax_categories`, `catalog_product_promotions`, `stocks`,
`stock_movements`, `invoices`, `invoice_items`, `invoice_vat_summaries`, `credit_notes`,
`credit_note_usages`, `packaging_types`, `invoice_packaging_lines` et `packaging_movements`.

## 18. Garanties PostgreSQL importantes

Les services définissent le workflow ; la base ajoute des garde-fous structurels :

- enums pour statuts, paiement, events et pricing model ;
- numéro Order unique et format contrôlé ;
- une ligne par `(order_id, product_id)` tant que le Product est référencé ;
- quantités et montants non négatifs, structure `LEGACY/PACKAGE_V2` cohérente ;
- FK Items/Events en cascade avec l'Order ;
- Product de l'Item en `ON DELETE SET NULL` pour préserver les snapshots ;
- CHECK structurant les trois formes d'events de ligne ;
- un seul `SALE` par Order Item et `SALE` obligatoirement lié à un Item ;
- une seule Invoice par Order ;
- triggers `pending_order_products` qui protègent les Products des Orders `PENDING` sans créer
  de réservation de stock ;
- index chronologique `(created_at DESC, id DESC)` pour la liste Admin.

Une contrainte enum empêche un libellé inconnu, mais elle ne sait pas que `PREPARATION` doit
suivre `VALIDATED`. Cette règle reste dans les services et leurs UPDATE conditionnels.

## 19. Ce que les tests verrouillent

### Liste et détail

Les tests unitaires et HTTP figent la projection, les IDs en chaînes, les snapshots, l'ordre des
events, les erreurs neutres et l'autorité de `customer_type`. Les tests PostgreSQL couvrent
pagination offset, recherche littérale, curseurs avant/arrière, identité des filtres, type client,
dates civiles, DST et usage de l'index chronologique.

### Édition

`admin_order_edit_integration_test.go` couvre la séquence add/update/remove, repricing, events,
absence de mouvement Stock avant validation, quantité finale du `SALE`, doublon, stale update,
Product inactif, retrait d'une ligne inactive, dernière ligne, statuts interdits, concurrence et
rollback. Les tests de repricing couvrent `LEGACY`, poids `PACKAGE_V2` et Promotion à seuil.

### Validation

Les suites couvrent succès, stock exact, plusieurs lignes, stock manquant/insuffisant, rollback,
minimum Individual, exemption Company, Product inactif, repricing final, tous les statuts non
`PENDING`, double validation, deux validations concurrentes et deux Orders concurrentes sur le
même stock. Les tests Invoice vérifient unicité, snapshots, TVA, arrondis et rollback en cas
d'échec. Les tests Credit Notes couvrent aucun/partiel/complet, owner User/Company, FIFO,
concurrence et rollback à chaque étape.

### Transitions, paiement et Packaging

Chaque transition a des tests HTTP stricts et PostgreSQL : unique état source, stale version,
répétition, concurrence, event unique, snapshots financiers inchangés et concurrence avec
mark-paid. Le paiement couvre Invoice requise, états autorisés, déjà payé, absence de perte de
mise à jour et paiement après livraison. Packaging couvre l'inventaire complet des types actifs,
les snapshots Invoice, les mouvements Company et le refus pour Individual.

L'annulation possède des tests unitaires de validation des arguments et des tests HTTP du
contrat public ; son service reste simple et transactionnel, mais il n'existe pas de grande suite
PostgreSQL dédiée comparable aux transitions de préparation/livraison.

## 20. Cas pédagogiques

### Admin ajoute deux unités

1. L'Admin envoie Product, quantité `2` et `updated_at`.
2. Le service verrouille l'Order et confirme `PENDING` + version.
3. Il relit les Items, refuse doublon et limite.
4. Il verrouille le Product dans l'audience, sa TVA, Promotion et Stock.
5. Il choisit le prix effectif, calcule `PACKAGE_V2`, vérifie le stock.
6. Il insère l'Item, rafraîchit les autres lignes actives, écrit `ITEM_ADDED` et les totaux.
7. Il relit le détail, commit, puis répond.

### Le stock passe de 10 à 1

Une valeur affichée ou contrôlée précédemment n'accorde aucun droit. L'ajout ou la validation
verrouille la ligne Stock actuelle. Si la quantité demandée n'est plus couverte, le backend rend
409 et rollback. La base ne devient jamais négative.

### Deux Admin modifient la même Order

Le verrou sérialise les transactions. Le premier met à jour `updated_at`. Le second, qui porte
l'ancienne valeur, reçoit `stale_order`. Il doit relire avant de décider à nouveau.

### Validation réussie

L'Order est verrouillée, ses lignes sont repricées, le minimum est contrôlé, les Stocks sont
verrouillés puis consommés avec leurs `SALE`. L'Invoice est émise, les avoirs disponibles sont
appliqués, le statut et les events sont écrits, puis un seul commit rend tout visible.

### Échec Invoice après préparation du décrément

Le décrément et son mouvement ont eu lieu dans la transaction, pas encore durablement. L'Issuer
retourne une erreur ; `WithinTransaction` ne commit pas et son rollback différé annule Stocks,
mouvements, repricing et toute ligne Invoice partielle. L'Order reste `PENDING`.

### Transition invalide

Demander `start-delivery` depuis `VALIDATED` échoue : seul `PREPARATION` est accepté. Aucun
statut et aucun event ne change.

### Annulation avant et après validation

Depuis `PENDING/PENDING`, cancel écrit `CANCELLED` sans toucher au stock. Après validation,
l'action est refusée ; le système ne possède donc aucun workflow de restitution du stock pour
une annulation post-validation.

## 21. Pièges fréquents

- `PENDING` ne signifie ni stock réservé ni prix définitivement acquis.
- `pending_order_products` protège la suppression d'un Product ; ce n'est pas une réservation.
- le résultat d'une recherche Product ne garantit pas qu'un ajout ultérieur réussira.
- `stock > 0` ne signifie pas que la quantité demandée est disponible.
- un snapshot Order Item n'est pas le Product actuel.
- une lecture historique ne déclenche jamais le repricing.
- l'édition non stricte peut tolérer une autre ligne inactive ; la validation stricte la refuse.
- `updated_at` est le token de concurrence, pas seulement une date décorative.
- validation répétée signifie conflit, pas succès idempotent.
- status courant et event history répondent à deux questions différentes.
- `DELIVERED` termine le statut, mais un paiement tardif reste possible.
- `OVERDUE` existe dans le modèle sans workflow Admin dédié.
- Claims ne font pas partie du DTO Order Detail ; ils ont leur propre API.
- une erreur après un décrément préparé n'échappe pas à la transaction.

## 22. Parcours de lecture conseillé

1. [`models.go`](../../api/internal/orders/models.go) pour le vocabulaire.
2. [`admin_orders_http.go`](../../api/internal/orders/admin_orders_http.go) et
   [`admin_orders.go`](../../api/internal/orders/admin_orders.go) pour la liste.
3. [`admin_orders_cursor.go`](../../api/internal/orders/admin_orders_cursor.go) et
   [`admin_orders_dates.go`](../../api/internal/orders/admin_orders_dates.go).
4. [`admin_order_detail_http.go`](../../api/internal/orders/admin_order_detail_http.go) et
   [`order_reader.go`](../../api/internal/orders/order_reader.go).
5. [`admin_order_edit.go`](../../api/internal/orders/admin_order_edit.go) puis
   [`admin_order_repricing.go`](../../api/internal/orders/admin_order_repricing.go).
6. [`catalog_repository.go`](../../api/internal/orders/catalog_repository.go) pour l'ordre des
   verrous.
7. [`admin_order_validation.go`](../../api/internal/orders/admin_order_validation.go) et son
   repository.
8. [`credit_settlement.go`](../../api/internal/orders/credit_settlement.go).
9. Les services preparation, delivery, delivered, payment et cancellation.
10. Les tests d'intégration portant les mêmes noms.

Exercice : prenez une Order Company créée par Employee, ajoutez une ligne, imaginez une baisse
de stock, puis suivez sur papier les tables lues, verrouillées et écrites jusqu'à `DELIVERED`.
À chaque étape, distinguez propriétaire économique, acteur, snapshot, état courant et event.
