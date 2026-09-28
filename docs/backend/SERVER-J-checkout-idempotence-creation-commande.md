# SERVER-J — Checkout, idempotence et création de commande

## Objectif

Ce chapitre suit le Checkout client de FoodShop au commit
`e6feeceeb7f8c82cc3048b422cca0f3490dbdc35`. Il explique le chemin complet et,
surtout, l'ordre de ses garanties :

```text
POST /orders/checkout
  → session + CSRF
  → JSON strict + Idempotency-Key
  → validation et canonicalisation
  → transaction PostgreSQL
  → propriétaire structurel + lookup idempotent
  → revalidation métier si création
  → calendrier Company
  → Products, TVA, Promotions et Stocks verrouillés
  → pricing exact + minimum
  → date de livraison + snapshots
  → numéro, Order, Items et événement CREATED
  → relecture du détail
  → COMMIT
  → réponse HTTP
```

Les calculs Money/Quantity sont détaillés dans
[SERVER-I](SERVER-I-money-quantity-pricing-tva-arrondis.md). Le lifecycle Admin, les Invoices et
les calendriers complets appartiennent aux chapitres suivants.

## 1. Carte quantitative

Le noyau nommé `checkout*` du package Orders contient neuf fichiers Go de production et seize
fichiers de tests. Il s'appuie directement sur huit unités de persistance : transaction,
Customer, idempotence, catalogue, calendrier Shop Company, calendrier de livraison, Order et
lecture du détail.

| Élément | Nombre | Détail |
|---|---:|---|
| fichiers `checkout*.go` de production | 9 | customer, décodage, DTO, erreurs, handler, pricing, request, retry, service |
| fichiers `checkout*_test.go` | 16 | unitaires, HTTP, PostgreSQL, concurrence et adversarial |
| interfaces de service principales | 6 | processor, customer resolver, pricing store, retry store, creation store, transaction runner |
| tables lues ou écrites directement | 17 | identité, catalogue, stock, calendriers et détail Order |
| tables écrites directement | 3 | `orders`, `order_items`, `order_events` |
| table alimentée par trigger | 1 | `pending_order_products` |
| classes de verrous métier explicites | 3 | `FOR UPDATE`, `FOR SHARE`, unicité PostgreSQL |

Sources principales :

- [`checkout_service.go`](../../api/internal/orders/checkout_service.go)
- [`checkout_retry.go`](../../api/internal/orders/checkout_retry.go)
- [`checkout_pricing.go`](../../api/internal/orders/checkout_pricing.go)
- [`checkout_request.go`](../../api/internal/orders/checkout_request.go)
- [`checkout_customer.go`](../../api/internal/orders/checkout_customer.go)
- [`checkout_http_handler.go`](../../api/internal/orders/checkout_http_handler.go)

## 2. Endpoint et middlewares

Le routeur enregistre exactement `POST /orders/checkout`. Le handler est enveloppé par
`requireMutationAuthentication` : une session valide est requise, puis la preuve CSRF est
contrôlée avant d'atteindre le handler. L'identité validée est placée dans le contexte.

Le routeur ne filtre pas un rôle particulier à cette frontière. `USER`, `EMPLOYEE` et même une
identité d'un autre rôle peuvent atteindre le service ; le service refuse ensuite les rôles et
combinaisons client qui ne correspondent à aucun Checkout autorisé.

| Situation | Réponse de frontière |
|---|---|
| session absente ou invalide | 401 par le middleware d'authentification |
| mutation sans CSRF valide | 403 par le middleware CSRF |
| méthode différente | 405 du `ServeMux`, avec la méthode autorisée |
| Checkout réussi | 200 JSON, `Cache-Control: no-store` |

## 3. Décodage HTTP strict

Le body est limité à 16 KiB. Il doit être un objet JSON UTF-8 et avoir exactement un header
`Content-Type`. Les formats acceptés sont `application/json` et
`application/json; charset=utf-8`, avec casse libre pour la valeur du charset.

Le décodeur refuse :

- un body vide ou une racine qui n'est pas un objet ;
- un JSON invalide ou du contenu après le premier document ;
- les champs inconnus, y compris avec une casse différente ;
- les champs dupliqués à n'importe quelle profondeur ;
- plusieurs valeurs `Content-Type` ou `Idempotency-Key` ;
- un payload dépassant 16 KiB.

Une mauvaise media type rend 415, un body trop grand 413, et les autres erreurs protocolaires
400 `invalid_request`.

## 4. Request DTO

Le body contient seulement :

```json
{
  "company_id": "21",
  "items": [
    { "product_id": "70", "quantity": "2" }
  ]
}
```

`company_id` est facultatif et réservé au contexte Employee. `product_id` et `company_id` sont
des BIGINT positifs encodés en chaînes canoniques : chiffres ASCII, sans signe ni zéro initial.
`quantity` reste une chaîne jusqu'au parseur exact de SERVER-I. L'`Idempotency-Key` est un
header, jamais une propriété du body.

## 5. Ce que le client ne choisit pas

| Donnée | Envoyée ? | Autorité serveur | Pourquoi |
|---|---:|---|---|
| acteur | non | session validée | empêche l'usurpation |
| Company cible | seulement son ID pour Employee | relations User/Company/permission | vérifie le mandat |
| propriétaire commercial | non | résolution transactionnelle | distingue acteur et propriétaire |
| prix | non | publication et Promotion verrouillées | prix autoritaire |
| TVA | non | Tax Category liée au Product | taux autoritaire |
| unité et poids KG | non | Product verrouillé | formule PACKAGE_V2 |
| stock | non | ligne `stocks` verrouillée | disponibilité courante |
| mode de paiement | non | type de client résolu | règle métier |
| identité/adresse client | non | User ou Company verrouillés | snapshot fiable |
| date de livraison | non | calendrier serveur | règle civile et cutoff |
| totaux | non | moteur Money | exactitude et TVA |
| numéro de commande | non | générateur cryptographique | unicité et format |

Le client contrôle uniquement la clé de répétition, une Company cible lorsqu'il est Employee,
les Products et les quantités demandées.

## 6. Validation avant transaction

`CheckoutService.Checkout` valide l'ID positif de l'identité et appelle
`ValidateCheckoutRequest` avant d'ouvrir PostgreSQL. Une requête doit contenir entre 1 et 150
lignes. Chaque Product ID doit être positif et unique. Les doublons sont refusés ; ils ne sont
jamais fusionnés.

Chaque Quantity est parsée exactement puis les items sont triés par Product ID croissant. La
fonction copie la slice et le pointeur Company : elle ne mute pas l'objet fourni par le handler.
Cette canonicalisation prépare à la fois le hash et un ordre de verrous déterministe.

## 7. Identité, propriétaire et acteur

L'Identity de session ne suffit qu'à choisir une route de résolution. Les faits persistés sont
rechargés sous verrous.

| Cas | `customer_user_id` | `company_id` | `created_by_user_id` | paiement |
|---|---:|---:|---:|---|
| Individual | User connecté | `NULL` | même User | `DELIVERY` |
| compte principal Company | compte principal | Company | même User | `INVOICE` |
| Employee pour Company | compte principal de la Company | Company | Employee | `INVOICE` |

`customer_user_id` désigne le propriétaire commercial de l'Order. `created_by_user_id`
enregistre la personne qui a réellement déclenché Checkout. Un Employee n'est donc jamais le
propriétaire économique de la commande Company.

## 8. Résolution structurelle avant idempotence

Avant le lookup, `resolveIdempotencyOwner` vérifie uniquement assez de structure pour retrouver
l'espace commercial : relations Company/compte principal, rôle structurel et permission
Employee/Company. Ces lectures sont transactionnelles et verrouillées, mais leurs indicateurs
`active` ne décident pas encore si une nouvelle commande peut être créée.

Cette séparation est intentionnelle : il faut retrouver une Order déjà créée même si, depuis
sa création, la Company, le compte, l'Employee ou sa permission ont été désactivés. Une
résolution structurelle réussie autorise seulement le lookup ; elle n'autorise jamais une
création.

Pour Individual, l'espace est directement le User de l'Identity et aucune lecture Customer
n'est nécessaire à cette première étape. Pour Company et Employee, les relations persistées
déterminent le compte principal et le Company ID réels.

## 9. `Idempotency-Key`

Une clé est obligatoire. `ValidateIdempotencyKey` exige :

- une chaîne UTF-8 non vide ;
- aucune espace en tête ou en fin ;
- au maximum 128 caractères Unicode ;
- aucune normalisation silencieuse.

Le code n'impose pas le format UUID. Une clé interne peut contenir des espaces ou caractères
Unicode si elle respecte les règles ci-dessus. PostgreSQL la stocke dans `VARCHAR(128)`.

Le problème résolu est celui d'une réponse perdue : le serveur peut avoir commité alors que le
client ne sait pas si la commande existe. Le client renvoie la même opération avec la même clé,
et le backend reconnaît le résultat au lieu de créer une seconde Order.

## 10. Identité de l'opération idempotente

Trois éléments coopèrent :

```text
scope SQL       = (customer_user_id, idempotency_key)
contenu logique = company_id résolu + items canoniques
comparaison     = SHA-256(contenu logique)
```

La contrainte `uq_orders_customer_idempotency_key` permet la même clé à deux propriétaires
distincts. Un compte principal et ses Employees partagent en revanche le même espace, car ils
créent pour le même `customer_user_id`. Le Company ID résolu participe aussi au hash.

## 11. Canonicalisation et hash

`CanonicalCheckoutHash` copie et trie les items par Product ID. Chaque Quantity est rendue avec
`PostgreSQLString`, donc `1`, `1.0` et `1.000` deviennent la même représentation logique
`1.000`. Les doublons sont de nouveau rejetés défensivement.

Le format binaire est :

```text
"FOODSHOP-CHECKOUT"
version 1
marqueur Company + Company ID éventuel en big-endian
nombre d'items en uint32 big-endian
pour chaque item trié :
  Product ID int64 big-endian
  longueur uint32 de la Quantity canonique
  octets UTF-8 de la Quantity
```

Le SHA-256 de ces octets donne exactement 32 octets stockés en `BYTEA`. La version distingue
une future représentation canonique : changer le format sans version pourrait faire comparer
deux significations incompatibles. Ce hash sert à comparer une opération logique ; ce n'est ni
un secret, ni une signature, ni une authentification.

## 12. Début et frontière de transaction

L'instant logique est capturé une seule fois avant la boucle de tentatives. Chaque tentative
appelle `WithinTransaction` :

```text
BEGIN
  propriétaire structurel
  hash et lookup idempotent
  si absent : résolution métier, pricing et écritures
  relecture du détail
COMMIT

toute erreur du callback → ROLLBACK différé
échec du COMMIT         → erreur technique
```

Le service ne reçoit jamais un `pgx.Tx` ni un pool. Il reçoit un `TransactionStore` limité aux
opérations métier. Le contexte HTTP est transmis à Begin, aux requêtes, au Commit et au
Rollback.

## 13. Lookup idempotent dans la transaction

`FindByIdempotencyKey` lit `orders` par `(customer_user_id, idempotency_key)` et compare les 32
octets du hash :

| Résultat | Action |
|---|---|
| absent | poursuivre vers une création nouvelle |
| même hash | relire et retourner l'Order existante |
| hash différent | `ErrIdempotencyConflict` |

Un match ou mismatch saute entièrement la résolution métier complète, le calendrier, le
pricing, le stock et la génération de numéro. Le match reste donc rejouable si un acteur, une
permission, une Company, le Shop ou un Product sont devenus inactifs. Le mismatch reste un
conflit, car une clé ne peut pas être réaffectée à une autre demande.

## 14. Revalidation métier pour une création

Lorsque le lookup est absent, `resolveCheckoutCustomer` relit les mêmes faits et applique cette
fois les règles métier actuelles :

- rôle et customer type cohérents ;
- User, compte principal, Company et Employee actifs selon le cas ;
- permission Employee active ;
- nom Individual complet ;
- adresse de livraison complète ;
- relations Company/compte principal cohérentes.

Le propriétaire obtenu doit correspondre exactement au propriétaire structurel utilisé pour le
hash. Une session ancienne ne remplace donc jamais l'autorité de PostgreSQL.

### Individual

Le nom snapshoté est `first_name + " " + last_name`. Email, téléphone, customer number et
adresse viennent du User. Le User est à la fois propriétaire et acteur.

### Company principale

Le nom et l'adresse viennent de la Company. Email et téléphone préfèrent la valeur Company non
vide, puis celle du compte principal. Le compte principal est propriétaire et acteur.

### Employee

Le body doit contenir un `company_id` positif. Company, Employee, permission et compte
principal sont vérifiés. La Company et son compte principal fournissent les snapshots ;
l'Employee reste uniquement `created_by_user_id`.

## 15. Accès au Shop Company

Après l'idempotence et la revalidation, le compte principal Company passe par
`LoadCompanyShopDay` puis `IsCompanyShopOpenAt`. Le loader combine la timezone, les plages
hebdomadaires et l'exception de date éventuelle dans une seule lecture cohérente.

Une journée sans plage est fermée. Une exception de date remplace le planning hebdomadaire. Une
fermeture produit 409 `company_shop_closed` avant le pricing et avant toute écriture.

Deux frontières sont importantes :

- Individual n'est pas soumis au planning Company ;
- Employee autorisé pour une Company contourne aussi ce contrôle d'ouverture dans le code
  actuel, tout en conservant le contexte Company pour le reste du Checkout.

Un replay idempotent est servi avant ce contrôle et reste donc disponible après fermeture.

## 16. Verrouillage du catalogue

`PriceCheckout` reçoit les items déjà triés. `LockProducts` déduplique et trie encore les IDs,
puis applique un ordre global :

1. Products et publication de l'audience par Product ID croissant, via une jointure et
   `FOR UPDATE` ;
2. Tax Categories distinctes par ID croissant, `FOR SHARE` ;
3. relecture des snapshots Product/publication ;
4. Promotion de chaque publication par Product ID croissant, `FOR SHARE`.

L'audience vaut INDIVIDUAL sans Company et COMPANY avec Company. L'absence de publication dans
l'audience est traitée comme Product introuvable. Une publication inactive produit
`ErrProductInactive`. Le code charge aussi l'état de la Tax Category, mais l'état inactive ne
bloque pas Checkout : son taux exact reste snapshoté, comportement explicitement testé.

Le verrou exclusif sur le Product/publication empêche leur modification pendant la création.
Le verrou partagé sur Tax Category et Promotion empêche leur mutation ou suppression
incompatible tout en autorisant d'autres lecteurs.

## 17. Prix effectif et snapshots de ligne

Pour chaque Product, le runtime courant crée une ligne PACKAGE_V2 :

```text
publication.price_cents
  + Promotion effective pour Quantity à logicalNow
  → UnitPriceCents
  + unité, poids KG et taux TVA autoritaires
  → LineHTExact
  → line_total_cents
```

Le snapshot prêt à écrire contient Product ID, référence, nom, détail, origine, unité,
Quantity, prix effectif, taux, base exacte, total de ligne, `PACKAGE_V2` et poids KG éventuel.
Le Product courant ne sera plus nécessaire pour afficher l'historique.

## 18. Verrouillage et contrôle du stock

Après avoir valorisé toutes les lignes, `LockStocks` verrouille chaque ligne `stocks` par Product
ID croissant avec `FOR UPDATE`. Une ligne absente devient `ErrStockNotFound`; zéro reste un stock
valide mais insuffisant pour toute Quantity positive. `StockMilliUnits.Covers` compare la
disponibilité à la Quantity demandée sans float.

Checkout ne décrémente jamais le stock et ne crée aucun mouvement `SALE` :

```text
Checkout PENDING : verrouille → contrôle → ne réserve pas → COMMIT
Validation Admin : reverrouille → recontrôle → décrémente
```

Deux Checkouts successifs peuvent donc constater la même disponibilité. Les verrous évitent un
snapshot concurrent incohérent pendant chaque transaction, mais une Order PENDING n'est pas une
réservation. La validation Admin est la frontière qui arbitre le stock réellement restant.

## 19. Pricing, totaux et minimum

Le détail des formules est dans SERVER-I. Checkout agrège les lignes exactes et produit :

- HT exact ;
- HT arrondi au CHF 0.05 ;
- groupes et total TVA ;
- TTC final ;
- `cash_rounding_cents` ;
- politique TTC `CASH_0_05`.

Pour Individual, `total_ht_cents` après arrondi au CHF 0.05 doit atteindre 4000 centimes, soit
CHF 40.00. L'échec produit `ErrMinimumOrderAmount`. Une Company n'a pas de minimum Checkout.

## 20. Mode de paiement

Le mode est déduit du client résolu : Individual devient `DELIVERY`, Company et Employee pour
Company deviennent `INVOICE`. Le client ne peut pas l'envoyer. Comme expliqué dans SERVER-I,
ce mode ne change pas la politique d'arrondi actuelle.

## 21. Date de livraison

Individual reçoit le lendemain civil à minuit dans `Europe/Zurich`, avec `AddDate` pour
respecter mois, année et changement d'heure.

Company charge `store_settings`, `delivery_days` et les `delivery_date_exceptions`, puis choisit
le prochain jour actif strictement futur dans la timezone configurée. Au cutoff ou après
(`now >= cutoff`), le premier jour hebdomadaire actif est sauté. Une exception décide seule
pour sa date. Employee suit ce calcul Company même s'il contourne les horaires d'accès au Shop.

Les timezones ont donc des rôles distincts :

| Usage | Timezone |
|---|---|
| numéro d'Order | `Europe/Zurich` codée dans le générateur |
| livraison Individual | `Europe/Zurich` |
| accès Shop Company | `store_settings.timezone` |
| livraison Company et cutoff | `store_settings.timezone` |

## 22. Snapshots Customer et adresse

L'Order conserve customer type, customer number, nom, email, téléphone, adresse, code postal,
localité et pays. Pour Individual, ils proviennent du User ; pour Company, de la Company avec
fallback email/téléphone vers le compte principal.

Ces champs sont des snapshots. Si le profil, la Company ou l'adresse change demain, l'Order
créée aujourd'hui reste lisible avec l'identité et la destination qui ont fondé la commande.
Le même principe s'applique aux données Product de l'OrderItem.

## 23. Numéro de commande

`OrderNumberGenerator` produit :

```text
FS-YYYYMMDD-XXXXXX
```

La date vient de l'instant logique converti en `Europe/Zurich`. Le suffixe comporte six
caractères parmi 26 lettres majuscules et 10 chiffres, soit 36 possibilités par position. Le
générateur lit `crypto/rand`. Il rejette les octets 252 à 255 avant d'appliquer modulo 36, car
252 est le plus grand multiple de 36 inférieur à 256 ; chaque symbole garde ainsi la même
probabilité.

PostgreSQL impose le format par CHECK et l'unicité de `order_number`. Le repository ne convertit
en `ErrOrderNumberConflict` que la violation 23505 de la contrainte
`orders_order_number_key`.

## 24. Retry des collisions de numéro

Le coordinateur autorise au maximum trois transactions complètes. Une collision de numéro
rollbacke la tentative, puis la suivante recommence le lookup idempotent, les résolutions, les
verrous, le pricing et les écritures avec le même `logicalNow` mais un nouveau numéro.

Recommencer toute la transaction évite de conserver des décisions ou verrous d'une tentative
annulée. Si une autre requête a créé l'Order entre deux tentatives, le nouveau lookup trouve le
match et renvoie cette Order sans générer un autre numéro. Trois collisions rendent
`ErrOrderNumberRetriesExhausted` et aucune nouvelle Order ne subsiste.

## 25. Persistance atomique

Une fois toutes les décisions prises, `createCheckoutOrder` écrit dans cet ordre :

1. `orders` avec propriétaire, acteur, Company, états initiaux, livraison, snapshots Customer,
   clé/hash et totaux ;
2. `order_items`, triés par Product ID, avec tous les snapshots de ligne ;
3. `order_events` avec l'événement `CREATED` et le véritable acteur ;
4. relecture de l'Order, de ses Items et de ses Events.

L'Order commence en `PENDING`, avec `payment_status = PENDING`. Les triggers de la migration
047 alimentent `pending_order_products` pour protéger les Products référencés par une Order
PENDING ; Checkout n'écrit pas directement cette table.

Créer l'événement dans la même transaction garantit qu'une Order visible possède dès l'origine
son histoire. Une erreur d'Item, d'Event ou de relecture rollbacke aussi l'Order et les lignes de
garde créées par trigger.

## 26. Relecture avant COMMIT

`GetOrderDetail` relit successivement l'Order, ses Items et ses Events dans la transaction
courante. Le service obtient ainsi la représentation réellement persistée, avec IDs, timestamps,
defaults et ordre SQL, au lieu de reconstruire une réponse optimiste depuis les inputs.

Ce détail n'est envoyé qu'après le retour réussi de `WithinTransaction`, donc après COMMIT. Si
Commit échoue, le handler reçoit une erreur et ne publie pas le détail comme une réussite.

## 27. Réponse HTTP

Le succès est `200 OK`, `Content-Type: application/json` et `Cache-Control: no-store`. Le JSON
contient :

- `order` : IDs, numéro, propriétaire, Company, acteur, états, paiement, snapshots Customer et
  adresse, totaux, dates de création/mise à jour ;
- `items` : snapshots financiers et descriptifs ;
- `events` : au minimum `CREATED` lors d'une nouvelle commande.

Les IDs et montants exacts sont des chaînes. Les timestamps sont UTC RFC3339Nano. Le DTO
Checkout actuel ne publie pas `planned_delivery_date`, même si cette date est calculée et
persistée dans l'Order.

Un replay rend le même détail persistant avec 200 ; il ne distingue pas publiquement « créé »
de « déjà existant ».

## 28. Mapping des erreurs

| Cause | HTTP | Code public |
|---|---:|---|
| body, IDs, clé, items ou Quantity invalides | 400 | `invalid_request` |
| media type incorrecte | 415 | `unsupported_media_type` |
| body > 16 KiB | 413 | `payload_too_large` |
| session invalide | 401 | middleware d'authentification |
| CSRF invalide | 403 | middleware d'authentification de mutation |
| Customer/Company/permission inactive ou rôle interdit | 403 | `forbidden` |
| Company ou Product absent | 404 | `not_found` |
| clé réutilisée autrement, Product inactif, stock absent/insuffisant | 409 | `conflict` |
| Shop Company fermé | 409 | `company_shop_closed` |
| profil/adresse incomplet, minimum, unité ou poids invalide | 422 | `unprocessable_order` |
| erreur SQL, incohérence, retries épuisés | 500 | `internal_error` |

Les messages sont neutres. Le handler ne sérialise jamais la cause PostgreSQL.

## 29. Rollback : scénarios

| Échec | Écritures persistantes de la tentative |
|---|---:|
| Product/publication absent | aucune |
| stock insuffisant | aucune |
| minimum non atteint | aucune |
| calendrier invalide | aucune |
| collision de numéro | aucune ; nouvelle transaction éventuelle |
| insert Items échoué | Order et gardes rollbackées |
| insert CREATED échoué | Order, Items et gardes rollbackés |
| relecture Detail échouée | toutes les écritures rollbackées |
| Commit échoué | pas de succès HTTP ; état final traité comme erreur technique |

Les tests PostgreSQL injectent des échecs après l'Order et après les Items et vérifient zéro
Order, Item, Event et garde résiduelle.

## 30. Contrainte d'idempotence

La migration 045 ajoute deux colonnes physiquement nullables pour préserver l'historique :
`idempotency_key VARCHAR(128)` et `idempotency_request_hash BYTEA`. Des CHECK `NOT VALID`
exigent les deux valeurs ensemble pour toute nouvelle ligne, une clé non vide sans espaces de
bord et un hash de 32 octets.

La contrainte décisive est :

```sql
UNIQUE (customer_user_id, idempotency_key)
```

Les lignes historiques NULL restent possibles ; chaque nouvelle Order Checkout fournit les
deux valeurs.

## 31. Course d'idempotence

Deux transactions peuvent toutes deux observer « absent ». Elles calculent et tentent ensuite
leur INSERT. PostgreSQL sérialise la contrainte unique : une seule gagne. Le repository traduit
la violation de `uq_orders_customer_idempotency_key` en `ErrIdempotencyKeyConflict`.

La transaction perdante est désormais en échec et doit se terminer. Le coordinateur attend son
rollback, puis ouvre une transaction de réconciliation qui relit la clé :

| État relu | Résultat |
|---|---|
| même hash | détail de l'Order gagnante |
| hash différent | `ErrIdempotencyConflict` |
| toujours absent | `ErrIdempotencyReconciliationFailed`, erreur technique |

Il ne tente jamais une création pendant la réconciliation. Les tests PostgreSQL concurrents
prouvent qu'avec le même hash les deux appels réussissent sur le même Order ID, avec exactement
une Order, un Item et un Event. Avec deux hashes, un seul réussit et l'autre reçoit le conflit.

## 32. Trois garanties différentes

| Mécanisme | Garantie |
|---|---|
| transaction PostgreSQL | atomicité d'une tentative serveur |
| Idempotency-Key + hash | répétition logique sûre entre plusieurs requêtes |
| unicité du numéro | aucun doublon de numéro commercial |
| bouton frontend désactivé | confort UX seulement |

Un bouton désactivé ne protège ni un retry réseau ni deux processus clients. L'unicité du numéro
ne sait pas que deux numéros différents représentent le même clic. La transaction ne relie pas
deux requêtes HTTP distinctes. Checkout a besoin des trois garanties backend.

## 33. Repositories et stores

| Frontière | Responsabilité | Locks/écritures |
|---|---|---|
| `PostgreSQLTransactor` | Begin/Commit/Rollback | transaction complète |
| Customer repository | User, Company, permission, compte principal | `FOR UPDATE` |
| idempotency repository | retrouver Order et comparer hash | lecture `orders` |
| catalog repository | publication, Product, taxe, Promotion | `FOR UPDATE`, `FOR SHARE` |
| stock dans catalog repository | disponibilité | `FOR UPDATE` |
| company shop schedule repository | plages effectives du jour | lecture snapshot de statement |
| delivery repository | timezone, cutoff, jours et exceptions | lectures ordonnées |
| order repository | Order, Items, CREATED | INSERT ; triggers de garde |
| order reader | détail complet | lectures Order/Items/Events |

Les interfaces étroites empêchent `PriceCheckout` d'écrire le Stock et empêchent le service
d'exécuter du SQL arbitraire ou de sortir de la transaction.

## 34. Tables touchées

| Table | Opération Checkout |
|---|---|
| `users` | `FOR UPDATE` selon le propriétaire |
| `companies` | `FOR UPDATE` pour Company/Employee |
| `company_employee_permissions` | `FOR UPDATE` pour Employee |
| `orders` | lookup idempotent, INSERT, relecture |
| `products` | jointure verrouillée `FOR UPDATE` |
| `catalog_product_publications` | sélection d'audience et prix, jointure verrouillée |
| `tax_categories` | `FOR SHARE`, puis lecture du taux |
| `catalog_product_promotions` | `FOR SHARE` |
| `stocks` | `FOR UPDATE`, aucune modification |
| `store_settings` | timezone/cutoff et planning Shop |
| `store_hours` | plages Company hebdomadaires |
| `company_shop_date_exceptions` et ranges | exception d'accès Company |
| `delivery_days` | jours de livraison |
| `delivery_date_exceptions` | exceptions de livraison |
| `order_items` | INSERT puis relecture |
| `order_events` | INSERT `CREATED` puis relecture |
| `pending_order_products` | INSERT/cleanup par triggers 047 |

Checkout ne touche ni Invoice, ni Claim, ni Packaging, ni mouvement de Stock.

## 35. Ordre global des verrous

L'ordre stable réduit les interblocages et rend les interactions concurrentes prévisibles :

```text
propriétaire commercial
  Company éventuelle
  Users par ID croissant
  permission Employee éventuelle
Products/publications par Product ID croissant
Tax Categories par ID croissant
Promotions par Product ID croissant
Stocks par Product ID croissant
INSERT Order → Items triés → Event
```

Les tests PostgreSQL suspendent Checkout juste avant l'INSERT et vérifient qu'une mise à jour
concurrente du Product, de la Promotion, du Stock, de la Company, du compte principal ou de la
permission Employee attend bien la fin de la transaction.

## 36. Migrations structurantes

| Migration | Rôle pour Checkout |
|---|---|
| 003–005 | Users, Companies et permissions Employee |
| 010, 012–014 | Stocks, Orders, Items et Events |
| 019–021 | settings, jours de livraison et horaires |
| 043 | cohérence Company/compte principal et ordre de verrous associé |
| 045 | idempotence, formats, unicités et index |
| 046, 049 | montants exacts et total de ligne |
| 047 | garde des Products des Orders PENDING |
| 057, 059 | exceptions livraison et Shop Company |
| 062 | audiences, publications et promotions |
| 063–064 | arrondis HT/TTC et cash rounding |
| 071 | snapshots PACKAGE_V2 |
| 072 | seuil de promotion |
| 074 | `orders.customer_type` contractuel |

## 37. Carte des tests

| Famille | Garanties principales |
|---|---|
| request | limite 150, doublons, tri, copie, Quantity et clé |
| HTTP decode/handler/DTO/error | JSON strict, auth context, codes et sérialisation |
| customer | trois propriétaires, états, adresses et fallback |
| retry | replay inactif, mismatch, trois collisions, instant unique, réconciliation |
| pricing | audience, promotions, PACKAGE_V2, stock, minimum et Money |
| service | ordre du pipeline, snapshots, erreurs et contexte |
| PostgreSQL service | atomicité, races, verrous, suppressions et retries réels |
| delivery/company shop | timezone, cutoff inclusif, jours et exceptions |

Les scénarios les plus structurants sont : replay après désactivation ou fermeture ; course
même clé/même hash ; course même clé/hash différent ; collision de numéro ; échec Event ou
relecture ; stock inchangé ; verrou concurrent réellement bloqué.

## 38. Diagramme complet

```text
HTTP POST
  │ session + CSRF
  ▼
JSON strict + header unique
  ▼
IDs + Quantity + clé validés, Items triés
  ▼
logicalNow capturé
  ▼
BEGIN tentative 1..3
  ├── propriétaire structurel verrouillé
  ├── canonical hash
  ├── lookup (owner, key)
  │    ├── match ───────────────► détail existant
  │    ├── mismatch ────────────► conflit
  │    └── absent
  ├── propriétaire métier revalidé
  ├── Shop Company vérifié si compte principal
  ├── Products/publications UPDATE lock
  ├── Tax Categories + Promotions SHARE lock
  ├── prix effectif + lignes exactes
  ├── Stocks UPDATE lock + contrôle
  ├── totaux + minimum
  ├── date de livraison
  ├── numéro FS
  ├── INSERT Order
  ├── INSERT Items
  ├── INSERT CREATED
  └── GetOrderDetail
       │
       ├── collision numéro → ROLLBACK → tentative suivante
       ├── course idempotence → ROLLBACK → transaction de réconciliation
       ├── autre erreur → ROLLBACK
       └── succès → COMMIT → HTTP 200
```

## 39. Exercices guidés

### Exercice 1 — rejouer une réponse perdue

Tracez deux appels identiques avec la même clé. Indiquez les étapes exécutées au premier appel,
puis celles sautées au replay. Expliquez pourquoi le second peut réussir après fermeture du
Shop.

### Exercice 2 — acteur et propriétaire

Pour un Employee qui commande pour une Company, retrouvez `customer_user_id`, `company_id` et
`created_by_user_id`, puis expliquez l'espace de clé partagé avec le compte principal.

### Exercice 3 — canonicalisation

Comparez `[P20 × 1, P10 × 2.0]` et `[P10 × 2.000, P20 × 1.000]`. Écrivez la séquence canonique
commune avant SHA-256.

### Exercice 4 — concurrence Stock

Deux Checkouts lisent dix unités disponibles et commandent chacun huit unités. Expliquez
pourquoi les deux Orders PENDING peuvent exister et à quelle frontière la seconde vente sera
refusée.

### Exercice 5 — rollback tardif

Supposez que l'INSERT Event échoue après Order et Items. Listez les lignes visibles après le
rollback, y compris `pending_order_products`.

## 40. Quiz

1. Pourquoi l'état `active` est-il ignoré pendant la résolution structurelle ?
2. Quels champs composent le scope SQL d'idempotence ?
3. Pourquoi Company ID appartient-il aussi au hash ?
4. Une clé doit-elle être un UUID ?
5. Pourquoi les Products sont-ils triés avant verrouillage ?
6. Checkout réserve-t-il le Stock ?
7. Sur quel montant le minimum Individual est-il testé ?
8. Qui est propriétaire d'une Order créée par un Employee ?
9. Pourquoi une collision de numéro relance-t-elle une transaction entière ?
10. Pourquoi la réconciliation utilise-t-elle une nouvelle transaction ?

Réponses : 1) pour retrouver un résultat historique malgré une désactivation ; 2)
`customer_user_id` et clé ; 3) pour distinguer le contexte commercial canonique ; 4) non ; 5)
pour un ordre de verrous déterministe ; 6) non ; 7) HT global arrondi ; 8) le compte principal
de la Company ; 9) la tentative précédente a rollbacké ses décisions et verrous ; 10) une
transaction ayant perdu une unicité ne peut pas continuer.

## 41. Travaux pratiques

### TP 1 — lire une requête de bout en bout

Partez d'un test HTTP Checkout, suivez sa requête dans le DTO, le service, le hash, les
repositories et la réponse. Notez où chaque valeur cesse d'être contrôlée par le client.

### TP 2 — dessiner la course idempotente

Reproduisez sur papier les deux transactions du test PostgreSQL concurrent. Placez le blocage
sur la contrainte unique, le commit gagnant, le rollback perdant et la relecture de
réconciliation.

### TP 3 — auditer un nouveau champ Checkout

Pour un champ hypothétique, décidez s'il appartient au body, au hash, au snapshot ou à une
autorité serveur. Listez les tests de replay, mismatch et concurrence nécessaires avant toute
implémentation.

## À retenir

- Checkout ne fait confiance au client que pour les IDs, quantités et contexte demandé.
- La session identifie l'acteur ; PostgreSQL résout le propriétaire commercial.
- Le lookup idempotent précède la revalidation métier complète afin de préserver les replays.
- La clé est scopée par propriétaire et le hash compare le contenu logique canonique.
- Une course d'unicité est réconciliée après rollback dans une nouvelle transaction.
- Products, taxes, Promotions, Stocks et propriétaires restent verrouillés jusqu'au COMMIT.
- Checkout contrôle le Stock sans le décrémenter : PENDING n'est pas une réservation.
- Prix, TVA, totaux, adresses et produits sont snapshotés atomiquement.
- Une collision de numéro relance au plus trois transactions avec le même instant logique.
- Order, Items, événement CREATED et détail retourné forment une seule unité atomique.
