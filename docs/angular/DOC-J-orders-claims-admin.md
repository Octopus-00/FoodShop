# DOC-J — Orders et Claims Admin

## Objectifs

DOC-H présentait les commandes et factures côté client. DOC-J suit maintenant les deux parcours
administratifs liés : gérer le cycle de vie d'une commande, puis traiter une réclamation attachée à
une ligne historique.

```text
/admin/orders
  → recherche, filtres et curseur
  → /admin/orders/:id
  → snapshot, lignes, totaux et événements
  → mutations de ligne et transitions
  → facture éventuelle

/admin/claims
  → statut et numéro métier de commande
  → /admin/claims/:id
  → Claim + OrderItem historique
  → refus ou acceptation
  → avoir ou remplacement
```

Les conventions communes de la zone sont détaillées dans
[DOC-I — Architecture Admin et data-access](DOC-I-architecture-admin-data-access.md). Le code audité
correspond au commit :

```text
abc148b44836fbd7d67fd484d2ad170eabf1e0e8
docs(angular): explain admin architecture and data access
```

## 1. Client et Admin ne voient pas la même projection

| Aspect | Client Order | Admin Order |
|---|---|---|
| But | consulter son historique | rechercher, inspecter et agir |
| Visibilité | ownership du client | zone réservée Admin |
| Liste | pagination numérotée | filtres riches et curseurs |
| Détail | lecture du snapshot autorisé | snapshot, acteurs, workflow et mutations |
| Actions | essentiellement navigation/facture | lignes, validation, paiement, préparation, livraison, annulation |
| Événements | sélection publique | événements administratifs autorisés |
| Facture | lecture/PDF selon droits | lecture, génération PDF et paiement |

Voir [DOC-H](DOC-H-commandes-factures-client.md) pour la projection client. Deux modèles séparés
empêchent une action ou une donnée administrative d'être exposée par simple réutilisation.

## 2. Inventaire Admin Orders

| Fichier | Type | Responsabilité | Utilisé par | Utilise | Tests |
|---|---|---|---|---|---|
| [`admin.routes.ts`](../../client/src/app/modules/admin/admin.routes.ts) | routes | liste, facture, détail | Router Admin | pages Orders | route spec |
| [`admin-orders.ts`](../../client/src/app/modules/admin/pages/orders/admin-orders.ts) et HTML | page liste | filtres, URL, curseurs, états | `/admin/orders` | Orders API, helpers | page spec |
| `admin-orders-state.ts` | helper | parse/sérialise l'état URL | liste et détail | ParamMap | helper spec |
| `admin-orders-date.ts` | helper | périodes et dates Zurich | liste | Intl/Date | helper spec |
| [`admin-order-detail.ts`](../../client/src/app/modules/admin/pages/order-detail/admin-order-detail.ts) et HTML | page détail | snapshot, transitions, lignes | `/admin/orders/:id` | quatre services API | page spec |
| [`admin-invoice.ts`](../../client/src/app/modules/admin/pages/invoice/admin-invoice.ts) et HTML | page facture | facture et PDF | `/admin/orders/:id/invoice` | Invoices API | page spec |
| `admin-orders-api.service.ts` | service | liste, détail, workflow, lignes | pages Orders/Claim Create | HttpClient, mappers | service spec |
| `admin-orders-api.models.ts` | DTO/models | projection de liste | service/mapper | aucun | mapper/service specs |
| `admin-orders-api.mapper.ts` | mapper | valide liste et curseurs | service | models | service specs |
| `admin-order-detail-api.models.ts` | DTO/models | détail, items, événements | détail/Claim Create | aucun | mapper spec |
| `admin-order-detail-api.mapper.ts` | mapper | valide snapshot et events | Orders service | models | mapper spec |
| `admin-invoices-api.models.ts` | modèle wire | Invoice, items et pricing | Invoice/Detail | aucun | service/page specs |
| `admin-invoices-api.service.ts` | service | invoice, génération et URL PDF | Invoice/Detail | HttpClient, validation | service spec |
| `admin-products-api.service.ts` + models | service annexe | recherche de produits et stock projeté | Order Detail | `/admin/products` | service/detail specs |
| `admin-packaging-types-api.service.ts` + models | service annexe | emballages lors de la livraison Company | Order Detail | HttpClient/mapper | service/detail specs |
| `admin-formatters.ts` | helper partagé | statuts, paiement, monnaie | liste/détail/invoice | fonctions pures | via pages |
| `product-quantity-display.ts` | helper partagé | quantité compacte | Order Detail | fonction pure | helper + page specs |

Ordre conseillé : routes → modèles liste → mapper → service → helpers état/date → page liste → modèles
détail → mapper → page détail → Invoice → specs.

## 3. Routes Orders

Toutes héritent du `adminGuard` placé sur `/admin` et du `AdminLayout`.

| URL | Page | Paramètre | Data-access |
|---|---|---|---|
| `/admin/orders` | `AdminOrdersPage` | filtres en query string | Orders API |
| `/admin/orders/:id/invoice` | `AdminInvoicePage` | ID interne Order | Invoices API |
| `/admin/orders/:id` | `AdminOrderDetailPage` | ID interne Order | Orders, Invoices, Products, Packaging Types |

La route facture précède `orders/:id`. Les filtres reçus sur la liste sont aussi transmis au lien
« Voir », puis reconstruits par le détail pour le lien retour.

## 4. Liste Orders

```text
AdminOrdersPage
├── ActivatedRoute + Router
├── AdminOrdersApiService
├── state = signal(AdminOrdersState)
├── result = signal(AdminOrdersCursorPage|null)
├── search = FormControl
├── loading/error
├── helpers d'URL et de dates
└── retryRequests = Subject
```

`queryParamMap` est la source de vérité. `readAdminOrdersState()` normalise les paramètres ; une URL
non canonique est remplacée. `combineLatest` associe l'URL et les demandes de retry, puis `switchMap`
annule logiquement le flux précédent lorsqu'un nouveau chargement commence.

La recherche attend 300 ms après la saisie non vide. Une chaîne vide part immédiatement ; une chaîne
de 1 caractère ou de plus de 100 caractères n'appelle pas l'API. Loading, erreur, aucun résultat,
résultats filtrés et pagination ont des rendus distincts.

## 5. Filtres Orders

| UI | État frontend | Query API | Contrat visible |
|---|---|---|---|
| Toutes / À traiter | `view` | `status=PENDING` seulement pour À traiter | toutes ou PENDING |
| Recherche | `q` trimé | `q` | commande ou client, 2–100 caractères |
| Type client | `customerType` | `customer_type` | INDIVIDUAL/COMPANY |
| Période | `period` | dates calculées | today, 7d, 30d, year, custom, all |
| Du/Au | `createdFrom/createdTo` | `created_from`, `created_to` | dates civiles valides |
| Navigation | `cursor` | `cursor` | jeton opaque, 512 caractères maximum |

La recherche est un champ `q` générique. Le frontend ne propose pas de filtre distinct pour l'ID
interne. L'exemple de saisie met en avant le numéro métier `FS-…`, mais le détail de la recherche
serveur reste son contrat propre.

La vue « À traiter » ignore la période et couvre toutes les dates. Une période personnalisée exige
deux dates et `from <= to`. Les bornes sont calculées en jours civils `Europe/Zurich`.

## 6. Pagination par curseur

La requête de liste courante envoie toujours `mode=cursor&limit=40`.

```text
première page sans cursor
  ← next_cursor, previous_cursor, has_next, has_previous
clic Suivant
  → même filtre + cursor=next_cursor
clic Précédent
  → même filtre + cursor=previous_cursor
```

Changer vue, recherche, type ou période remet le curseur à `null`. Un curseur rejeté par l'API avec
HTTP 400 est aussi supprimé. Le mapper vérifie que `has_next` correspond à la présence de
`next_cursor`, et de même pour previous. Un curseur convient aux listes qui grandissent : il ne
dépend pas d'un numéro de page dont le contenu peut se décaler pendant de nouvelles insertions.

## 7. API Orders

| Méthode | HTTP | Endpoint | Requête | Réponse/mapper | Consommateur |
|---|---|---|---|---|---|
| `listCursor` | GET | `/admin/orders` | mode, limit, cursor, status, q, type, dates | cursor DTO → mapper | liste |
| `getOrder` | GET | `/admin/orders/{id}` | path ID | detail DTO → mapper | détail, Claim Create |
| `validateOrder` | POST | `/{id}/validate` | `null` | vide | détail |
| `markPaid` | POST | `/{id}/mark-paid` | `expected_updated_at` | vide | détail |
| `startPreparation` | POST | `/{id}/start-preparation` | version | vide | détail |
| `startDelivery` | POST | `/{id}/start-delivery` | version | vide | détail |
| `markDelivered` | POST | `/{id}/mark-delivered` | version + packaging éventuel | vide | détail |
| `cancelOrder` | POST | `/{id}/cancel` | version | vide | détail |
| `addOrderItem` | POST | `/{id}/items` | product, quantity, version | détail mappé | détail |
| `updateOrderItem` | PATCH | `/{id}/items/{itemId}` | quantity, version | détail mappé | détail |
| `removeOrderItem` | DELETE | `/{id}/items/{itemId}` | version dans body | détail mappé | détail |

Le service conserve aussi `list(page, limit, status)`, la variante paginée historique. La page liste
courante utilise `listCursor()`.

## 8. DTO, mapper et modèle Order

```text
API Go
  → AdminOrderDto / AdminOrderDetailDto
  → mapAdminOrdersCursorPage / mapAdminOrderDetail
  → AdminOrder / AdminOrderDetail
  → page
```

La liste retient ID, numéro métier, type et nom client, société, statut, paiement, TTC, création et
date prévue. Le détail ajoute ownership, créateur, adresse, totaux, `updatedAt`, lignes et événements.

Les mappers vérifient notamment IDs positifs, montants entiers canoniques, quantité à trois décimales,
dates, politiques d'arrondi, types d'événement et cohérence des snapshots d'événements de ligne.
`updated_at` reste une string exacte afin de préserver ses microsecondes lorsqu'il est renvoyé comme
jeton de concurrence optimiste.

## 9. ID interne et numéro métier

| Valeur | Exemple | Usage |
|---|---|---|
| `orders.id` | `3466` | route `:id`, endpoints, relations techniques |
| `order_number` | `FS-20260919-ABC123` | affichage, recherche, lien métier |

Le format présenté dans l'UI est `FS-YYYYMMDD-XXXXXX`. Le Router navigue avec l'ID interne, mais le
titre et les tableaux montrent `orderNumber`. L'Admin peut donc parler d'une commande sans exposer sa
clé de persistance comme identifiant métier.

## 10. Order Detail

La page récupère `:id` une fois depuis `ActivatedRoute.snapshot.paramMap`, puis appelle `getOrder()`.
Elle distingue loading, 404 et erreur générique. Après chargement elle affiche :

- en-tête, numéro et statut ;
- client, type, société, propriétaire et créateur ;
- adresse de livraison ;
- création, livraison prévue et paiement ;
- lignes historiques ;
- totaux HT, TVA, arrondi éventuel et TTC ;
- facture lorsqu'elle existe ;
- historique des événements ;
- actions permises par l'état courant.

Pour une Order non `PENDING`, la page tente aussi de charger l'Invoice. Une erreur Invoice laisse
simplement la carte absente. La route Invoice offre ensuite la facture complète et la génération du
PDF.

```text
AdminOrderDetailPage
├── Order + events
├── Invoice éventuelle
├── transitions Order
├── packaging Company
├── dialogs add/update/remove item
├── recherche Product
└── signaux séparés par action
```

## 11. Snapshots historiques et pricing

Une ligne contient encore référence, nom, détail, origine, unité, quantité, prix, TVA et total HT
enregistrés avec l'Order. Order Detail ne relit pas Product pour reconstruire ces valeurs. Product
courant intervient uniquement lors de la recherche d'un nouvel article.

Voir [DOC-H](DOC-H-commandes-factures-client.md) pour le principe général des snapshots.

Le modèle Order Detail ne transporte pas `pricing_model`. La distinction `LEGACY`/`PACKAGE_V2` est
réellement présente dans les items de l'Invoice Admin : le service valide les deux valeurs, refuse une
quantité fractionnaire `PACKAGE_V2`, et `formatAdminInvoiceQuantity()` retire les zéros d'un snapshot
V2 tout en préservant la quantité `LEGACY`.

## 12. Quantités Admin

Order Detail utilise `compactProductQuantity(item.quantity)` puis affiche `item.product_unit`
séparément. Claims utilise `formatProductQuantity(value, unit)`, qui gère aussi le libellé complet et
le pluriel.

```text
snapshot Order : "5.000"
  → compactProductQuantity
  → "5" + unité du snapshot

snapshot Claim : "5.000" + "PIECE"
  → formatProductQuantity
  → "5 PIECES"
```

Le fichier partagé est aussi utilisé par Dashboard, Claims List/Detail, Product Create/Edit et Stock.
La centralisation garde précision, suppression des zéros et pluriels cohérents, avec une spec pure.
Elle ne modifie jamais la valeur stockée ou reçue de l'API.

## 13. Workflow Order

```mermaid
stateDiagram-v2
    [*] --> PENDING
    PENDING --> VALIDATED: validate
    PENDING --> CANCELLED: cancel
    VALIDATED --> PREPARATION: start-preparation
    PREPARATION --> DELIVERY: start-delivery
    DELIVERY --> DELIVERED: mark-delivered
```

Le paiement est un axe séparé. « Marquer comme payé » exige une Invoice, un paiement `PENDING` et un
statut parmi VALIDATED, PREPARATION, DELIVERY ou DELIVERED.

| Action UI | Condition visible | Endpoint | Pending | Succès |
|---|---|---|---|---|
| Valider | statut PENDING | `/validate` | `validating` | message + reload |
| Annuler | PENDING + paiement PENDING | `/cancel` | `cancelling` | message + reload |
| Marquer payé | Invoice + paiement PENDING + statut permis | `/mark-paid` | `markingPaid` | message + reload |
| Mettre en préparation | VALIDATED | `/start-preparation` | `startingPreparation` | message + reload |
| Démarrer livraison | PREPARATION | `/start-delivery` | `startingDelivery` | message + reload |
| Marquer livrée | DELIVERY | `/mark-delivered` | `markingDelivered` | message + reload |

Chaque action longue possède un dialog/alertdialog, une garde contre double soumission, un message
d'erreur et une restauration du focus. Pour une Company, la confirmation de livraison charge les
types d'emballages et transmet quantités livrées/retournées.

Angular masque les boutons impossibles et envoie la demande. L'API Go reste responsable de l'état
courant, des permissions, du stock, des montants et de la transaction. Modifier localement un signal
ou le DOM ne force donc aucune transition serveur.

## 14. Validation et stock

Lors de la validation, le frontend sait présenter ces erreurs :

| Code | Message UI | Suite |
|---|---|---|
| `insufficient_stock` | Stock insuffisant | rester sur le détail |
| `minimum_order_amount` | minimum CHF 40 HT non atteint | corriger la commande |
| `product_unavailable` | produit indisponible | corriger la commande |
| `invalid_transition` | commande déjà traitée | reload |

L'Admin demande une validation ; il ne calcule pas le stock autoritaire. Cette vérification appartient
au backend et peut encore échouer après une prévalidation visuelle.

## 15. Ajouter, modifier ou retirer une ligne

Les trois actions ne sont disponibles qu'en `PENDING`.

```text
Ajouter un produit
  → AdminProductsApiService.search(q)
  → GET /admin/products?page=1&limit=20&active=true&customer_type=INDIVIDUAL
  → produits avec stock_quantity déjà projeté
  → filtre local actif + stock exact > 0
  → sélection + quantité entière
  → POST /admin/orders/{id}/items
```

Le filtre local refuse inactif, stock absent, stock mal formé et zéro. Une seule recherche rapporte
produits et stock ; elle évite le schéma N+1 « une requête liste + une requête stock par produit ».

`stock > 0` signifie seulement que le produit peut être proposé. Avec 3 PIECES en stock, une demande
de 2 peut réussir ; une demande de 4 est encore envoyable par l'UI, puis le backend peut répondre
`insufficient_stock`. Le test correspondant confirme cette autorité serveur.

Update envoie une quantité entière positive ; remove envoie la version de l'Order. La réponse de ces
trois mutations est un `AdminOrderDetail` complet mappé, appliqué directement au signal.

### 15.1 Erreurs de modification

| Code | Message |
|---|---|
| `stale_order` | commande modifiée entre-temps |
| `invalid_state` | commande plus modifiable |
| `insufficient_stock` | stock insuffisant |
| `product_unavailable` | produit indisponible |
| `duplicate_product` | produit déjà présent |
| `last_item` | dernière ligne non retirable |
| `invalid_quantity` | entier strictement positif requis |
| `not_found` | Order, ligne ou Product introuvable |

`stale_order` et `invalid_state` ferment le dialog et rechargent le détail.

## 16. Tests Orders

La couverture comprend route, liste, helpers état/date, services, mappers, détail, Invoice et
packaging. Exemples représentatifs :

- URL canonique, recherche temporisée, dates Zurich et curseurs précédent/suivant ;
- rejet d'un DTO ou événement de ligne incohérent ;
- une seule soumission pour chaque transition puis reload ;
- messages `stale_order`, `invalid_state` et stock ;
- filtre des résultats Product : actif + stock positif exact ;
- zéro/stock absent/inactif exclus avec une seule recherche ;
- quantité 4 avec stock 3 envoyée, puis erreur backend `insufficient_stock` ;
- format Invoice `PACKAGE_V2` et préservation `LEGACY` ;
- focus piégé/restauré dans les dialogs.

## 17. De l'OrderItem à la Claim

Une Claim porte sur une ligne persistée :

```mermaid
flowchart LR
    O[Order] --> I[OrderItem snapshot]
    I --> C[Claim]
    C --> D[Décision Admin]
```

Dans Order Detail, le lien « Créer une réclamation » apparaît sur chaque ligne seulement lorsque
l'Order est `DELIVERED`. Il navigue vers `/admin/claims/new?order_id=…&order_item_id=…`.

## 18. Inventaire Admin Claims

| Fichier | Type | Responsabilité | Utilisé par | Utilise | Tests |
|---|---|---|---|---|---|
| `admin.routes.ts` | routes | liste, create, détail | Router | pages Claims | route spec |
| [`admin-claims.ts`](../../client/src/app/modules/admin/pages/claims/admin-claims.ts) et HTML | page liste | statut, numéro Order, pagination | `/admin/claims` | Claims API, formatter | page spec |
| [`admin-claim-create.ts`](../../client/src/app/modules/admin/pages/claim-create/admin-claim-create.ts) et HTML | page create | contexte OrderItem + formulaire | `/admin/claims/new` | Orders + Claims API | page spec |
| [`admin-claim-detail.ts`](../../client/src/app/modules/admin/pages/claim-detail/admin-claim-detail.ts) et HTML | page détail | décision, avoir, remplacement | `/admin/claims/:id` | Claims API, formatters | page spec |
| `admin-claims-api.models.ts` | DTO/models | Claim, snapshot, outcome | service/mapper/pages | aucun | mapper/service specs |
| `admin-claims-api.mapper.ts` | mapper | valide tous les états | Claims service | models | mapper spec |
| `admin-claims-api.service.ts` | service | liste/create/décisions/replacement | pages Claims | HttpClient/mapper | service spec |
| `admin-formatters.ts` | helper | raisons, statuts, events, outcomes | pages Claims | fonctions pures | via pages |
| `product-quantity-display.ts` | helper | quantités avec unité | liste/détail | fonction pure | helper/page specs |

Ordre conseillé : routes → modèles → mapper → service → liste → create → détail → specs.

## 19. Routes Claims

| URL | Page | Entrée | Data-access |
|---|---|---|---|
| `/admin/claims` | `AdminClaimsPage` | menu Admin | Claims API |
| `/admin/claims/new` | `AdminClaimCreatePage` | Order livrée + IDs en query | Orders + Claims API |
| `/admin/claims/:id` | `AdminClaimDetailPage` | ID Claim | Claims API |

`claims/new` précède la route générique `claims/:id`.

## 20. Claims List et filtre Order

La page conserve items, loading, error, page, total, statut, `FormControl` du numéro et validité du
filtre. Les statuts proposés sont toutes, OPEN, ACCEPTED et REFUSED. La pagination est numérotée avec
40 résultats par page et un total exact conservé comme string/BigInt lors du calcul.

Le filtre utilise le numéro métier :

```text
FS-20260911-ZSEIGQ
  → trim
  → /^FS-[0-9]{8}-[A-Z0-9]{6}$/
  → query string order_number
  → AdminClaimsApiService
  → GET /admin/claims?...&order_number=FS-20260911-ZSEIGQ
```

Une valeur vide supprime `order_number`. Une valeur mal formée affiche une erreur et ne navigue pas.
Une valeur valide mais inconnue est une requête réussie avec liste vide. Le contrat frontend de liste
n'expose plus de filtre `order_id` ; les IDs internes subsistent dans Claim, les routes et la création.

Lors d'une erreur réseau, `items=[]` et `total='0'`. Le header peut donc afficher « 0 réclamation(s) »
alors que le panneau indique l'erreur. C'est le comportement actuel, potentiellement ambigu, documenté
ici sans correction. Un compteur de génération ignore les réponses obsolètes.

## 21. Claim Create

La page exige deux query params techniques canoniques : `order_id` et `order_item_id`. Elle charge
l'Order, vérifie `DELIVERED`, puis trouve la ligne exacte dans son snapshot.

Le formulaire contient :

- quantité positive avec au plus trois décimales ;
- motif parmi missing, wrong, quality, weight, damaged et other ;
- description de 1000 caractères maximum, obligatoire pour OTHER.

Le POST transmet IDs, quantité, motif et description. Le succès navigue vers le nouveau détail.
Les erreurs sont classées par champ ou contexte : `invalid_quantity`, `claim_quantity_exceeded`,
`invalid_reason`, `invalid_description`, `order_not_delivered`, `not_found`, `forbidden` et
`invalid_request`.

## 22. Claim Detail et snapshot

La page valide d'abord l'ID positif puis charge `getClaim(id)`. Elle distingue loading, 404, erreur et
détail. Le template montre :

- statut, motif, description et quantité réclamée ;
- lien vers l'Order par ID interne avec son numéro métier comme texte ;
- client/Company et auteur Employee éventuel ;
- ligne historique : référence, nom, détail, origine, unité, quantité, prix, TVA et total ;
- décision et commentaire ;
- avoir éventuel ;
- remplacement éventuel et son historique ;
- événements Claim ;
- formulaire Accept/Refuse seulement pour OPEN.

```text
Claim
  → order_id + order_item_id
  → AdminClaimDetailItem snapshot
      ├── productReference / productName
      ├── productDetail / productOrigin
      ├── productUnit / orderedQuantity
      ├── unitPriceCents / vatRate
      └── line totals
```

Aucune lecture du Product courant n'est faite. Le produit peut avoir changé ou disparu ; la Claim doit
rester fidèle à ce qui a été commandé.

### 22.1 Quantités affichées

Le formatter complet est appliqué à quatre emplacements fonctionnels :

1. quantité réclamée du résumé ;
2. quantité de la section Claim ;
3. quantité commandée dans l'OrderItem historique ;
4. quantité du Replacement avec `replacement.productUnit`.

Ainsi `5.000 PIECE` devient `5 PIECES`, `10.000 PIECE` devient `10 PIECES` et `1.500 KG` devient
`1.5 KG`. Il s'agit seulement de présentation.

## 23. Statuts, décision et outcome

| Statut API | Label | Action UI |
|---|---|---|
| `OPEN` | Ouverte | Accept ou Refuse |
| `ACCEPTED` | Acceptée | afficher outcome, puis workflow Replacement éventuel |
| `REFUSED` | Refusée | aucune nouvelle décision |

Accept exige un outcome et un commentaire optionnel de 1000 caractères. Refuse n'envoie aucun
outcome. Les endpoints retournent directement le `AdminClaimDetail` terminal, que la page place dans
son signal sans GET supplémentaire.

Les outcomes réellement autorisés sont :

| Valeur | Effet présenté |
|---|---|
| `CREDIT_NOTE` | avoir matérialisé avec montant, solde, facture source et owner |
| `REPLACEMENT` | remplacement avec snapshot logistique et cycle de livraison |

Il n'existe ni `REFUND` ni remboursement dans les types, radios ou mappers Admin actuels.

## 24. Workflow Replacement

```mermaid
stateDiagram-v2
    [*] --> PENDING: accept REPLACEMENT
    PENDING --> PREPARED: prepare
    PREPARED --> DELIVERED: deliver
```

`PENDING` affiche « Préparer » et appelle `/admin/replacements/{id}/prepare`. `PREPARED` affiche
« Marquer livré » et appelle `/deliver`. `DELIVERED` ne propose plus d'action.

Le modèle conserve produit/référence/nom/unité/quantité, adresse, date prévue, admins et timestamps,
ainsi que les events CREATED/PREPARED/DELIVERED. La quantité utilise son `productUnit` historique et
ne dépend pas du Product courant.

## 25. API Claims

| Méthode | HTTP | Endpoint | Request/query | Réponse | Mapper | Page |
|---|---|---|---|---|---|---|
| `list` | GET | `/admin/claims` | page, limit, status, order_number | page DTO | page mapper | liste |
| `getClaim` | GET | `/admin/claims/{id}` | path ID | detail DTO | detail mapper | détail |
| `createClaim` | POST | `/admin/claims` | Order/Item, quantité, motif, description | Claim DTO | Claim mapper | create |
| `acceptClaim` | POST | `/{id}/accept` | outcome + commentaire | detail DTO | detail mapper | détail |
| `refuseClaim` | POST | `/{id}/refuse` | commentaire | detail DTO | detail mapper | détail |
| `prepareReplacement` | POST | `/admin/replacements/{id}/prepare` | `{}` | detail DTO | detail mapper | détail |
| `deliverReplacement` | POST | `/admin/replacements/{id}/deliver` | `{}` | detail DTO | detail mapper | détail |

## 26. Modèles et mapper Claims

```text
AdminClaimSummary
├── AdminClaim
├── AdminClaimOrder
└── AdminClaimSummaryItem

AdminClaimDetail
├── Claim + Order + AdminClaimDetailItem
├── events
├── outcome?
├── creditNote?
└── replacement?
```

Le mapper protège des IDs ou quantités non canoniques, enums inconnus, timestamps invalides,
ownership d'avoir incohérent, montant restant supérieur au montant initial et mauvais enchaînement
des events Replacement.

Il vérifie aussi les invariants de résolution : OPEN n'a aucun outcome ; REFUSED n'en a aucun ;
ACCEPTED en a exactement un. CREDIT_NOTE exige une CreditNote sans Replacement ; REPLACEMENT exige
un Replacement sans CreditNote.

## 27. Erreurs et pending Claims

| Contexte/code | Message ou comportement |
|---|---|
| `claim_already_resolved` | déjà traitée, puis reload |
| `credit_note_amount_too_small` | montant insuffisant pour un avoir |
| `invalid_outcome` | choisir Avoir ou Remplacement |
| `invalid_decision_comment` | commentaire invalide |
| Claim 404 | réclamation introuvable |
| 403 décision | accès refusé |
| `replacement_insufficient_stock` | stock insuffisant pour préparer |
| `invalid_replacement_transition` | état déjà changé, puis reload |
| `replacement_not_found` | remplacement introuvable, puis reload |

La liste utilise `loading`; le détail ajoute `decisionPending` et `replacementPending`. Les deux
familles d'actions ont leurs erreurs séparées, ce qui évite qu'une erreur logistique remplace le
message de décision.

## 28. Tests Claims

Les specs couvrent notamment :

- liste loading/empty/error/retry et réponse obsolète ignorée ;
- statut/page/numéro métier reflétés dans l'URL ;
- trim d'un `FS-…`, suppression du filtre vide et blocage d'un format invalide ;
- URL HTTP exacte avec `order_number` ;
- contexte Create invalide, Order non livrée, Item absent et validations de formulaire ;
- OPEN/ACCEPTED/REFUSED et outcomes exclusifs ;
- CreditNote Individual/Company et grands montants exacts ;
- Replacement PENDING/PREPARED/DELIVERED, events et transitions ;
- messages d'erreur décision/remplacement ;
- quatre quantités Claim Detail formatées : `5.000 PIECE → 5 PIECES` et `1.500 KG → 1.5 KG`.

La spec de page prouve l'intégration dans le DOM ; la spec de `product-quantity-display` vérifie la
fonction indépendamment de Claim Detail.

## 29. Orders et Claims ensemble

```mermaid
flowchart TD
    O[Order] --> I[OrderItem snapshot]
    I --> C[Claim OPEN]
    C --> R[REFUSED]
    C --> A[ACCEPTED]
    A --> CN[CREDIT_NOTE]
    A --> RP[REPLACEMENT]
    RP --> PR[PREPARED]
    PR --> DL[DELIVERED]
```

| Concept | Orders | Claims |
|---|---|---|
| Identifiant présenté | `orderNumber` | ID Claim + numéro Order lié |
| Route liste | `/admin/orders` | `/admin/claims` |
| Route détail | `/admin/orders/:id` | `/admin/claims/:id` |
| Snapshot | lignes et événements | OrderItem, outcome et replacement |
| Workflow | PENDING à DELIVERED/CANCELLED | OPEN à ACCEPTED/REFUSED |
| Actions | lignes, validation, paiement, livraison | décision, préparation/livraison replacement |
| Quantités | helper compact + unité | formatter complet + unité snapshot |
| API | `AdminOrdersApiService` | `AdminClaimsApiService` |
| Mapper | liste + détail Orders | Claim/Detail complet |

## 30. Flux de données

```mermaid
flowchart LR
    A[Admin] --> L[Orders List]
    L --> S[AdminOrdersApiService]
    S --> API[API Go]
    API --> M[DTO + mapper]
    M --> D[Order Detail]
    D --> X[Action]
    X --> API
    API --> D
```

```mermaid
flowchart LR
    A[Admin] --> L[Claims List]
    L --> F[status + order_number]
    F --> API[Claims API]
    API --> D[Claim Detail + snapshot]
    D --> X[Decision/outcome]
    X --> API
    API --> D
```

## 31. Frontend et backend

| Angular | API Go |
|---|---|
| affiche et formate | autorise la ressource |
| sérialise filtres/cursors | exécute la recherche réelle |
| prévalide formulaires | revalide le contrat métier |
| masque actions incompatibles | verrouille et vérifie l'état courant |
| masque Product stock zéro | vérifie le stock dans la transaction |
| envoie `expected_updated_at` | détecte la concurrence |
| présente les erreurs publiques | protège les détails internes |

Les protections frontend améliorent l'expérience. Elles ne constituent jamais l'autorité métier.

## 32. Méthode de lecture

Pour Order Detail : route → ID → service → mapper → modèle → lignes historiques → actions → stock →
template → tests. Pour Claims List : filtres → état/forme → validation `order_number` → query API →
page DTO → pagination → erreur → tests. Pour Claim Detail : route ID → API → modèle → OrderItem
snapshot → quantités → statut → outcome → Replacement → actions → tests.

## 33. Exercices

1. Suivez `FS-20260919-ABC123` depuis le champ de recherche jusqu'à `HttpParams`.
2. Expliquez pourquoi une Order PENDING peut modifier ses lignes mais ne peut pas créer une Claim.
3. Retrouvez les deux contrôles distincts qui empêchent de sélectionner un Product sans stock.
4. Listez les invariants vérifiés par le mapper pour ACCEPTED + CREDIT_NOTE.
5. Comparez le rôle de `updatedAt` sur Order et de `loadGeneration` sur Claim Detail.

### Corrigé indicatif

1. FormControl → state URL `q` → `AdminOrdersCursorRequest.q` → `listCursor()`.
2. Les mutations de ligne sont PENDING ; le lien Claim et la page Create exigent DELIVERED.
3. Filtre `isAvailableAdminProduct()` et contrôle transactionnel du backend.
4. Claim résolue, outcome lié, CreditNote liée, aucun Replacement et ownership valide.
5. Le premier est un jeton de concurrence serveur ; le second ignore une réponse frontend obsolète.

## 34. Points à retenir

- Orders Admin utilise une liste cursor-based dont l'URL porte les filtres.
- ID interne et numéro métier ont des rôles différents.
- Order Detail affiche des snapshots et compose plusieurs services ciblés.
- Le workflow visuel reflète les états, mais le backend décide chaque transition.
- La recherche Product transporte déjà `stock_quantity`, sans N+1.
- Une quantité supérieure au stock reste contrôlée par le backend.
- Une Claim appartient à un OrderItem historique d'une Order livrée.
- Le filtre Claims utilise `order_number`, pas l'ID interne.
- Les outcomes actuels sont seulement CREDIT_NOTE et REPLACEMENT.
- Le mapper Claims verrouille les combinaisons de résolution et les cycles Replacement.
