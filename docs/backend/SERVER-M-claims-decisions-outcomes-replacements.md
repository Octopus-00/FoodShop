# SERVER-M — Claims, décisions, outcomes et replacements

## 1. Ce que modélise une réclamation

Dans FoodShop, une `Claim` est un dossier administratif portant sur une ligne historique de
commande. Elle ne représente ni la commande entière, ni une note de crédit, ni un remplacement.
Elle enregistre d'abord le problème signalé, la quantité concernée et son état de traitement.

Le code du domaine se trouve dans [`api/internal/claims/`](../../api/internal/claims/). Son modèle
principal est défini dans [`model.go`](../../api/internal/claims/model.go), ses règles dans
[`service.go`](../../api/internal/claims/service.go), ses requêtes PostgreSQL dans
[`repository.go`](../../api/internal/claims/repository.go) et son contrat HTTP Admin dans
[`admin_http.go`](../../api/internal/claims/admin_http.go).

Le graphe réel commence par `OPEN`, et non par `PENDING` :

```text
OrderItem historique
        │
        ▼
   Claim OPEN
        │ décision Admin
        ├──────────────────────────────► REFUSED (terminal)
        │
        ▼
     ACCEPTED (terminal pour la Claim)
        │
        ▼
 ClaimOutcome, exactement un
        ├──────── CREDIT_NOTE ────────► CreditNote
        │
        └──────── REPLACEMENT ────────► Replacement PENDING
                                                   │ préparation
                                                   ▼
                                              PREPARED
                                                   │ livraison
                                                   ▼
                                              DELIVERED
```

Une décision répond à « accepte-t-on le dossier ? ». Un outcome répond à « comment traite-t-on
matériellement le dossier accepté ? ». Cette séparation est essentielle : refuser une Claim ne
crée aucun outcome ; accepter une Claim crée un outcome et son entité spécialisée dans la même
transaction.

## 2. Inventaire du domaine

À la baseline de ce chapitre, `api/internal/claims/` contient :

| Élément | Nombre | Rôle |
|---|---:|---|
| fichiers Go de production | 5 | modèle, erreurs, repository, service et HTTP Admin |
| fichiers `*_test.go` | 4 | tests service, HTTP et intégrations PostgreSQL/concurrence |
| type de handler HTTP | 1 | `claims.Handler`, avec 7 méthodes d'endpoint |
| service métier | 1 | `claims.Service` |
| repository PostgreSQL | 1 | `PostgreSQLRepository`, plus son store transactionnel interne |
| endpoints client | 0 | aucune API Claims destinée aux clients |
| endpoints Admin | 7 | création, liste, détail, décision et lifecycle Replacement |
| décisions terminales | 2 | accepter ou refuser |
| outcomes | 2 | `CREDIT_NOTE` ou `REPLACEMENT` |
| blocs transactionnels du service | 4 | Create, resolve partagé par Accept/Refuse, Prepare et Deliver |

Les sept tables centrales sont `claims`, `claim_events`, `claim_outcomes`, `credit_notes`,
`replacements`, `replacement_events` et `active_replacement_products`. `stock_movements` est une
huitième table impliquée comme dépendance du workflow de préparation. `credit_note_usages`
appartient au règlement ultérieur des factures, décrit dans
[SERVER-L](SERVER-L-invoices-tva-pdf-credit-notes.md), et non à la création de la Claim.

Les valeurs métier sont :

| Concept | Valeurs exactes |
|---|---|
| statut Claim | `OPEN`, `ACCEPTED`, `REFUSED` |
| événement Claim | `CREATED`, `ACCEPTED`, `REFUSED` |
| outcome | `CREDIT_NOTE`, `REPLACEMENT` |
| statut Replacement | `PENDING`, `PREPARED`, `DELIVERED` |
| événement Replacement | `CREATED`, `PREPARED`, `DELIVERED` |

## 3. Pourquoi la Claim cible un OrderItem historique

Une Claim contient `order_id` et `order_item_id`. La paire est vérifiée par une clé étrangère
composite : la ligne doit réellement appartenir à la commande indiquée. La création verrouille la
ligne avec une requête équivalente à :

```sql
SELECT ...
FROM order_items
WHERE order_id = $1 AND id = $2
FOR UPDATE;
```

L'`OrderItem` contient les données figées au checkout. Le détail de Claim exploite notamment :

- la référence, le nom, le détail et l'origine du produit ;
- l'unité et la quantité commandée ;
- le prix unitaire, le taux de TVA et le montant exact de ligne ;
- le modèle de pricing et le poids du conditionnement nécessaires aux calculs `PACKAGE_V2` ;
- l'identifiant Product historique, lorsqu'il existe encore.

Le Product courant n'est donc pas la source du passé. Un renommage, un changement de prix, une
désactivation ou une suppression du Product ne réécrit pas la commande. La Claim demeure lisible
grâce aux snapshots `OrderItem`. Si le Product a déjà été supprimé, son identifiant peut être nul :
la création d'une Claim et un outcome `CREDIT_NOTE` restent possibles. Un outcome `REPLACEMENT`
exige en revanche encore un Product verrouillable, puisqu'il déclenche un travail logistique réel.

Cette distinction complète les notions de quantité et de pricing de
[SERVER-I](SERVER-I-money-quantity-pricing-tva-arrondis.md) et le caractère historique d'une
commande décrit dans [SERVER-K](SERVER-K-admin-orders-lifecycle-validation.md).

## 4. Routes et permissions

Toutes les routes Claims sont montées dans la surface Admin du routeur
[`api/internal/http/router.go`](../../api/internal/http/router.go). Les mutations passent aussi par
la protection CSRF expliquée dans [SERVER-D](SERVER-D-auth-sessions-csrf-permissions.md).

| Méthode et route | Action | Réponse de succès |
|---|---|---|
| `GET /admin/claims` | lister et filtrer | page de résumés, `200` |
| `POST /admin/claims` | créer une Claim | Claim créée, `201` |
| `GET /admin/claims/{id}` | lire le détail complet | détail, `200` |
| `POST /admin/claims/{id}/accept` | accepter et matérialiser un outcome | détail, `200` |
| `POST /admin/claims/{id}/refuse` | refuser | détail, `200` |
| `POST /admin/replacements/{id}/prepare` | préparer et consommer le stock | détail, `200` |
| `POST /admin/replacements/{id}/deliver` | déclarer livré | détail, `200` |

| Action | Individual | Company main | Employee | Admin |
|---|---:|---:|---:|---:|
| créer une Claim | non | non | non | oui |
| lister/lire | non | non | non | oui |
| accepter/refuser | non | non | non | oui |
| préparer/livrer | non | non | non | oui |

Il n'existe pas de route client Claims. L'Admin crée le dossier à partir d'une commande livrée ;
le service ne reçoit donc pas un propriétaire économique fourni par la requête et n'effectue pas
un contrôle d'ownership client. Il verrouille en revanche l'utilisateur Admin actif dans chaque
transaction. Un changement ultérieur des permissions d'un Employee ne change rien aux lectures ou
actions Claims : l'Employee n'en possède aucune.

L'ownership historique demeure visible à travers la projection de la commande. Pour une note de
crédit, le propriétaire économique est dérivé de la commande : utilisateur pour une commande
Individual, Company pour une commande Company, y compris lorsqu'un Employee l'avait créée.

## 5. Créer une Claim

### 5.1 Contrat HTTP

`POST /admin/claims` accepte un objet JSON strict de taille bornée. Les champs sont :

```json
{
  "order_id": "123",
  "order_item_id": "456",
  "claimed_quantity": "2",
  "reason": "MISSING_PRODUCT",
  "description": null
}
```

Les identifiants sont des chaînes décimales canoniques positives et la quantité reste une chaîne
exacte. Les champs inconnus ou dupliqués, les données après l'objet, une query string ou un mauvais
Content-Type sont refusés. La description est facultative, limitée à 1 000 caractères Unicode. La
raison `OTHER` exige une description non vide après suppression des espaces périphériques.

Les six raisons sont :

| Valeur | Sens |
|---|---|
| `MISSING_PRODUCT` | produit manquant |
| `WRONG_PRODUCT` | mauvais produit |
| `QUALITY_PROBLEM` | problème de qualité |
| `WEIGHT_PROBLEM` | problème de poids |
| `DAMAGED_PRODUCT` | produit endommagé |
| `OTHER` | autre raison, avec description obligatoire |

### 5.2 Transaction de création

Le service valide d'abord la commande applicative, puis exécute une transaction :

```text
verrouiller l'Admin actif FOR SHARE
  → verrouiller la commande FOR SHARE
  → exiger status = DELIVERED
  → verrouiller l'OrderItem ciblé FOR UPDATE
  → interpréter la quantité avec le snapshot historique
  → sommer les Claims OPEN + ACCEPTED de cette ligne
  → vérifier somme existante + nouvelle quantité ≤ quantité commandée
  → INSERT Claim OPEN
  → INSERT ClaimEvent CREATED
  → COMMIT
```

Une erreur à n'importe quelle étape annule la Claim et son événement. Le statut admissible est
exactement `DELIVERED` : une commande simplement validée, préparée ou déjà dans un autre état ne
peut pas recevoir une Claim.

### 5.3 Quantité réclamée et capacité

La quantité est positive et parsée exactement comme un `NUMERIC(12,3)`. Son interprétation vient du
snapshot `OrderItem`, jamais du Product actuel :

| Pricing historique | Règle |
|---|---|
| `LEGACY`, `PIECE`/`BOUTEILLE`/`COLIS` | quantité entière |
| `LEGACY`, `KG`/`G`/`L`/`ML` | quantité fractionnaire historique autorisée |
| `PACKAGE_V2`, `PIECE`/`COLIS`/`BOUTEILLE`/`KG` | nombre entier de conditionnements |

Le calcul de capacité est :

```text
restant réclamable = quantité OrderItem
                   - somme des Claims OPEN et ACCEPTED
```

Une Claim `REFUSED` ne consomme plus de capacité. Une Claim `OPEN` la consomme déjà, afin que deux
dossiers encore indécis ne puissent pas dépasser la ligne commandée.

Le verrou `FOR UPDATE` sur l'OrderItem sérialise deux créations concurrentes visant la même ligne.
La seconde transaction recalcule la somme après la première et ne peut pas sur-réclamer. Deux
lignes différentes n'utilisent pas le même verrou et peuvent progresser indépendamment.

Exemple : pour 5 pièces, une Claim de 2 puis une Claim de 3 sont valides. Une troisième de 1 est
refusée. Si la première Claim est ensuite refusée, ses 2 pièces redeviennent disponibles.

## 6. Statuts, décision et outcome

### 6.1 Machine d'état Claim

| Statut | Signification | Actions autorisées | Terminal ? |
|---|---|---|---:|
| `OPEN` | dossier créé, sans décision | accepter ou refuser | non |
| `ACCEPTED` | dossier accepté et outcome matérialisé | lecture | oui |
| `REFUSED` | dossier refusé, sans outcome | lecture | oui |

L'acceptation reçoit un objet `outcome` de type `CREDIT_NOTE` ou `REPLACEMENT`, ainsi qu'un
`decision_comment` facultatif. Le refus ne reçoit que ce commentaire. Sa limite est également de
1 000 caractères Unicode.

La transaction verrouille l'Admin, puis la Claim avec `FOR UPDATE`. Elle exige `OPEN` et met à jour
le statut avec un prédicat `WHERE status = 'OPEN'`. Une seconde décision, même identique à la
première, retourne un conflit : les décisions ne sont pas idempotentes au sens HTTP. Cette règle
rend un double clic sans double effet matériel, mais le second appel n'est pas un succès silencieux.

### 6.2 Decision et Outcome ne sont pas synonymes

| Notion | Question | Valeurs | Persistance |
|---|---|---|---|
| Decision | le dossier est-il accepté ? | `ACCEPTED` ou `REFUSED` | statut, résolution, Admin, commentaire, événement |
| Outcome | quel traitement pour une acceptation ? | `CREDIT_NOTE` ou `REPLACEMENT` | `claim_outcomes` et entité spécialisée |

```text
REFUSED  ──► aucune ligne claim_outcomes

ACCEPTED ──► une ligne claim_outcomes
                  ├─ CREDIT_NOTE ──► une ligne credit_notes
                  └─ REPLACEMENT ──► une ligne replacements
```

Le choix d'une chaîne n'est donc jamais suffisant. Le service crée l'outcome et sa matérialisation
dans la transaction de décision. La contrainte unique `claim_outcomes(claim_id)` interdit plusieurs
outcomes pour la même Claim. Les clés et contraintes de type imposent aussi qu'une `CreditNote`
référence un outcome `CREDIT_NOTE` et qu'un `Replacement` référence un outcome `REPLACEMENT`.

Le lecteur de détail vérifie en plus les invariants : `OPEN` ou `REFUSED` ne doivent avoir ni
outcome ni matérialisation ; `ACCEPTED` doit avoir un outcome et exactement la matérialisation du
type annoncé. Une incohérence en base devient une erreur technique.

## 7. Outcome CREDIT_NOTE

Le mécanisme financier complet est présenté dans [SERVER-L](SERVER-L-invoices-tva-pdf-credit-notes.md).
Dans le workflow Claims, l'acceptation suit ce parcours atomique :

```text
Claim FOR UPDATE
  → Order DELIVERED FOR SHARE
  → owner économique User ou Company FOR UPDATE
  → OrderItem historique FOR UPDATE
  → Invoice source FOR KEY SHARE
  → quantité CREDIT_NOTE acceptée avant/après
  → montant marginal F(après) - F(avant)
  → Claim ACCEPTED
  → ClaimOutcome CREDIT_NOTE
  → CreditNote(initial = remaining = montant marginal)
  → ClaimEvent ACCEPTED
  → COMMIT
```

La fonction financière utilise les snapshots d'unité, modèle de pricing, poids du conditionnement,
prix et TVA. Elle calcule le total de la quantité cumulée après l'acceptation, puis soustrait le
total déjà crédité. Cette méthode préserve les effets d'arrondi : deux Claims partielles doivent
additionner exactement au total d'une Claim globale. Les tests verrouillent notamment le partage
`108 + 107 = 215` centimes.

Un montant marginal inférieur à un centime déclenche `ErrCreditNoteAmountTooSmall`. Toute la
transaction est annulée : Claim encore `OPEN`, aucun outcome, aucune note et aucun événement
terminal. Le verrou du propriétaire économique sérialise la création d'avoirs avec leur
consommation par les factures. Deux soumissions de décision ne créent pas deux notes : la première
rend la Claim terminale et la seconde reçoit un conflit.

## 8. Outcome REPLACEMENT

### 8.1 Création du Replacement

Le Replacement est créé pendant l'acceptation, pas par une route autonome. Le service relit la
commande livrée et l'OrderItem historique, exige que son `product_id` existe encore, puis verrouille
ce Product avec `FOR KEY SHARE`.

FoodShop ne choisit pas un produit de substitution différent. Le Replacement cible le même
Product que l'OrderItem d'origine. À ce stade, le code vérifie son existence, mais ne revalide ni
son état actif, ni son audience, ni son unité courante, ni son stock. La quantité est interprétée
selon le snapshot historique.

La ligne `replacements` fige :

- l'identifiant Product, tant que la relation courante peut être conservée ;
- la référence, le nom et l'unité historiques ;
- la quantité de la Claim ;
- l'adresse de livraison historique de la commande ;
- l'Admin créateur et la date de création.

Le statut initial est `PENDING` et un événement `CREATED` est inséré. Le détail futur affiche les
snapshots même si le Product change. La table auxiliaire `active_replacement_products`, maintenue
par triggers, empêche la suppression du Product tant que le Replacement est `PENDING` ou
`PREPARED`. Après `DELIVERED`, cette garde disparaît ; une suppression peut mettre `product_id` à
`NULL`, sans perdre les snapshots.

### 8.2 Machine d'état

```text
PENDING ── prepare ──► PREPARED ── deliver ──► DELIVERED
```

| Statut | Stock | Mouvement | Action suivante |
|---|---|---|---|
| `PENDING` | pas réservé | aucun | `prepare` |
| `PREPARED` | déjà décrémenté | exactement un `REPLACEMENT` | `deliver` |
| `DELIVERED` | aucune nouvelle action | mouvement historique conservé | aucune, terminal |

Il n'existe ni route d'annulation, ni retour vers `PENDING`, ni workflow automatique de restitution
du stock.

## 9. Préparer un Replacement

`POST /admin/replacements/{id}/prepare` accepte uniquement un objet JSON vide. Sa transaction suit
ce parcours :

```text
Admin actif FOR SHARE
  → Replacement FOR UPDATE
  → exiger PENDING et product_id non nul
  → lire NOW() dans PostgreSQL
  → calculer la date de livraison
  → UPDATE stock si quantity >= quantité demandée
  → INSERT stock_movement REPLACEMENT
  → UPDATE Replacement PREPARED
  → INSERT ReplacementEvent PREPARED
  → relire et valider le ClaimDetail
  → COMMIT
```

La date Individual est le lendemain civil selon le contrat actuel en `Europe/Zurich`. La date
Company utilise le loader partagé de configuration, le fuseau, l'heure de cutoff, les jours actifs
et les exceptions, puis `CalculateCompanyDeliveryDate`. Le Replacement ne recalcule pas lui-même
ces règles de calendrier.

Le décrément est une opération conditionnelle unique :

```sql
UPDATE stocks
SET quantity = quantity - $quantity
WHERE product_id = $product_id
  AND quantity >= $quantity
RETURNING ...;
```

L'`UPDATE` verrouille la ligne de stock. S'il ne retourne aucune ligne, le stock est absent ou
insuffisant et la préparation échoue. Le mouvement enregistre le type `REPLACEMENT`, la raison
« Préparation remplacement », les snapshots de référence et de nom, l'Admin, le Replacement et les
quantités avant/après. Un index unique partiel garantit au plus un tel mouvement par Replacement.

La création du Replacement n'avait réservé aucun stock. Un stock visible ou suffisant à cet instant
ne garantit donc rien à la préparation. Deux préparations du même Replacement sont sérialisées par
son verrou : la première passe à `PREPARED`, la seconde constate une transition interdite et reçoit
un conflit. Deux Replacements du même Product sont sérialisés par la ligne de stock ; le prédicat
empêche une quantité négative. La validation d'une commande et la préparation d'un Replacement
partagent aussi cette frontière de stock.

Si l'insertion du mouvement, le changement de statut, l'événement ou la relecture finale échoue,
PostgreSQL annule aussi le décrément. L'atomicité des transactions est détaillée dans
[SERVER-E](SERVER-E-postgresql-repositories-transactions-migrations.md) et le modèle Stock dans
[SERVER-H](SERVER-H-promotions-stock-packaging-storage.md).

## 10. Livrer un Replacement

`POST /admin/replacements/{id}/deliver` accepte également `{}`. Le service verrouille l'Admin et le
Replacement, exige `PREPARED` ainsi que des champs de préparation cohérents, prend l'heure de la
base, passe à `DELIVERED` et ajoute l'événement `DELIVERED` dans une transaction.

Aucun accès Stock ou calendrier n'a lieu ici : le stock a déjà été consommé lors de `PREPARED`.
Livrer un Replacement `PENDING`, relivrer un `DELIVERED` ou exécuter deux livraisons concurrentes
produit un conflit de transition. `DELIVERED` est terminal.

## 11. Liste et détail Admin

### 11.1 Liste

`GET /admin/claims` utilise une pagination par offset : `page=1` et `limit=40` par défaut, avec une
limite maximale de 100. Le tri est stable : `created_at DESC, id DESC`.

Les filtres sont `status`, `order_id` et `order_number`. `order_id` et `order_number` sont
mutuellement exclusifs. Le numéro métier doit respecter le format exact
`FS-YYYYMMDD-XXXXXX`, avec six caractères alphanumériques majuscules en suffixe. Un format invalide
donne `400`; un format valide qui n'existe pas donne une page vide avec `total = 0`. La liste
retourne des résumés, sans développer CreditNote ou Replacement.

### 11.2 Détail

`GET /admin/claims/{id}` projette :

- la Claim, sa résolution et ses événements ;
- la commande historique, son numéro et son contexte client/Company/créateur ;
- le snapshot complet de l'OrderItem ;
- l'outcome éventuel ;
- la CreditNote ou le Replacement correspondant ;
- les événements propres au Replacement.

Les identifiants et montants exacts sont sérialisés comme chaînes, les timestamps en UTC
RFC3339Nano et la date de livraison planifiée comme date civile `YYYY-MM-DD`.

## 12. Repositories, transactions et verrous

Le `PostgreSQLRepository` gère les lectures hors transaction. Le `PostgreSQLTransactor` ouvre une
transaction et fournit un `postgresTransactionStore` au callback du service. Ce store regroupe les
lectures verrouillées et toutes les écritures d'un workflow ; seul le retour sans erreur permet le
commit.

| Dépendance | Responsabilité |
|---|---|
| repository Claims | liste, détail, outcomes et projections historiques |
| transaction store Claims | locks, Claim/events/outcome/CreditNote/Replacement |
| Orders | snapshots, quantité, pricing et calendrier de livraison |
| Invoices | Invoice source et primitives de montant pour CreditNote |
| Stock | ligne de stock et mouvement `REPLACEMENT` |
| Products | présence et garde du Product d'un Replacement actif |
| Users/Companies | Admin actif et owner économique de CreditNote |

| Ressource | Verrou utilisé | Workflow principal |
|---|---|---|
| Admin | `FOR SHARE` | toutes les mutations |
| Order | `FOR SHARE` | création et décision |
| OrderItem | `FOR UPDATE` | capacité et calculs d'outcome |
| Claim | `FOR UPDATE` | accept/refuse |
| Product du Replacement | `FOR KEY SHARE` | acceptation `REPLACEMENT` |
| Invoice source | `FOR KEY SHARE` | acceptation `CREDIT_NOTE` |
| owner User/Company | `FOR UPDATE` | création/consommation des CreditNotes |
| Replacement | `FOR UPDATE` | prepare/deliver |
| Stock | verrou acquis par l'`UPDATE` conditionnel | prepare |

FoodShop utilise ici une concurrence pessimiste et des prédicats de statut. Il n'existe pas de
jeton optimiste `expected_updated_at`. Chaque opération ne traite qu'une Claim, une ligne ou un
Replacement ; elle n'a donc pas de liste d'identifiants applicative à trier. L'ordre des verrous est
fixe par workflow. Les triggers de garde Product ordonnent les identifiants OLD/NEW lorsqu'ils
doivent ajuster plusieurs références, ce qui réduit le risque d'interblocage.

### Tableau transactionnel

| Opération | Verrous remarquables | Écritures atomiques | Effet du rollback |
|---|---|---|---|
| Create Claim | Admin, Order, OrderItem | Claim OPEN + event CREATED | aucun dossier |
| Refuse | Admin, Claim | Claim REFUSED + event REFUSED | Claim reste OPEN |
| Accept CREDIT_NOTE | Admin, Claim, Order, owner, Item, Invoice | décision + outcome + CreditNote + event | aucune matérialisation |
| Accept REPLACEMENT | Admin, Claim, Order, Item, Product | décision + outcome + Replacement PENDING + events | aucune matérialisation |
| Prepare | Admin, Replacement, Stock | stock + movement + PREPARED + event | stock et statut inchangés |
| Deliver | Admin, Replacement | DELIVERED + event | reste PREPARED |

## 13. Contraintes PostgreSQL et migrations

Les contraintes complètent le service : relations Order/OrderItem, quantité positive, cohérence
des champs de résolution, unicité de l'outcome par Claim, correspondance entre type d'outcome et
entité spécialisée, unicité de chaque matérialisation, machine d'état Replacement et unicité du
mouvement Stock.

| Migration | Apport principal |
|---|---|
| [`024_claims.sql`](../../api/migrations/024_claims.sql) | Claims et événements initiaux |
| [`025_claim_outcomes.sql`](../../api/migrations/025_claim_outcomes.sql) | outcomes |
| [`032_fix_claim_outcome_unique.sql`](../../api/migrations/032_fix_claim_outcome_unique.sql) | unicité d'un outcome par Claim |
| [`066_harden_claims_foundation.sql`](../../api/migrations/066_harden_claims_foundation.sql) | durcissement statuts, résolution et événements |
| [`067_materialize_claim_credit_notes.sql`](../../api/migrations/067_materialize_claim_credit_notes.sql) | CreditNotes matérialisées |
| [`068_add_credit_note_settlement.sql`](../../api/migrations/068_add_credit_note_settlement.sql) | consommation des avoirs, hors création Claim |
| [`069_materialize_claim_replacements.sql`](../../api/migrations/069_materialize_claim_replacements.sql) | Replacements, lifecycle, événements et mouvement Stock |

La migration 069 remplace la fondation historique de Replacement issue de la migration 029. Il
faut lire l'état final du schéma, pas additionner naïvement toutes les versions successives.

## 14. Erreurs et statuts HTTP

Le transport applique d'abord les erreurs communes : `415` pour un Content-Type incorrect, `413`
pour un body trop grand et `400` pour un JSON ou un paramètre invalide.

| Situation | Erreur de domaine représentative | HTTP |
|---|---|---:|
| identifiant, filtre, raison, quantité ou commentaire invalide | erreurs de validation | `400` |
| Admin absent/inactif/non autorisé | `ErrAdminNotAllowed` | `403` |
| Order, OrderItem, Claim ou Replacement absent | erreur `NotFound` correspondante | `404` |
| commande non livrée | `ErrOrderNotDelivered` | `409` |
| capacité de Claim dépassée | `ErrClaimQuantityExceeded` | `409` |
| Claim déjà résolue | `ErrClaimAlreadyResolved` | `409` |
| montant CreditNote inférieur à un centime | `ErrCreditNoteAmountTooSmall` | `409` |
| transition Replacement invalide | `ErrReplacementInvalidTransition` | `409` |
| stock Replacement insuffisant | `ErrReplacementInsufficientStock` | `409` |
| incohérence DB ou erreur PostgreSQL | erreur technique neutre | `500` |

`ErrReplacementProductUnavailable`, rencontré lorsqu'un Product historique n'est plus disponible
au moment de l'acceptation `REPLACEMENT`, n'a pas de mapping HTTP spécialisé dans le handler à cette
baseline : il suit donc la réponse technique neutre `500`. La documentation décrit ce comportement
exact sans lui inventer un statut métier.

## 15. Tests qui verrouillent le contrat

Les tests unitaires de [`service_test.go`](../../api/internal/claims/service_test.go) vérifient les
validations avant transaction, l'ordre des opérations, les rollbacks, les deux outcomes et les
transitions Replacement. [`admin_http_test.go`](../../api/internal/claims/admin_http_test.go) fige
le JSON strict, les paramètres, les DTO et le mapping d'erreurs.

Les intégrations PostgreSQL de
[`repository_integration_test.go`](../../api/internal/claims/repository_integration_test.go)
couvrent notamment :

- création et relecture, snapshots, unités `LEGACY` et `PACKAGE_V2` ;
- capacité avec Claims `OPEN`, `ACCEPTED` et `REFUSED` ;
- créations concurrentes sur la même ligne et indépendance de lignes différentes ;
- acceptation/refus, unicité, rollback et décisions concurrentes ;
- montant marginal, TVA/arrondis, montant trop petit et owner Company des CreditNotes ;
- Replacement `PENDING`, snapshots et protection contre la suppression Product ;
- préparation réussie, mouvement, stock insuffisant ou absent et rollback après consommation ;
- concurrence sur le même Replacement, sur le même Product et avec la validation Order ;
- calendrier Company avec cutoff et exceptions ;
- livraison sans second décrément, transition invalide, rollback et livraison concurrente.

[`credit_owner_serialization_integration_test.go`](../../api/internal/claims/credit_owner_serialization_integration_test.go)
vérifie la sérialisation par owner entre création et consommation d'avoirs, dans les deux ordres,
ainsi que l'indépendance d'owners différents.

## 16. Trois parcours complets

### Claim refusée

```text
Admin crée 2 PIECES sur une ligne DELIVERED de 5
  → Claim OPEN + CREATED
Admin refuse
  → Claim REFUSED + REFUSED
  → aucun ClaimOutcome
  → aucune CreditNote
  → aucun Replacement
  → les 2 pièces ne comptent plus dans la capacité utilisée
```

### Claim acceptée avec CreditNote

```text
Claim OPEN
  → verrou Claim + owner + Invoice + OrderItem
  → montant marginal issu des snapshots
  → Claim ACCEPTED
  → ClaimOutcome CREDIT_NOTE
  → CreditNote disponible
  → ClaimEvent ACCEPTED
```

### Claim acceptée avec Replacement

```text
Claim OPEN
  → Product historique encore présent
  → Claim ACCEPTED
  → ClaimOutcome REPLACEMENT
  → Replacement PENDING + CREATED
  → prepare : stock décrémenté + StockMovement + PREPARED
  → deliver : DELIVERED, sans second décrément
```

Si le stock était suffisant lors de l'acceptation mais disparaît avant `prepare`, l'acceptation et
le Replacement restent valides en `PENDING`; seule la préparation retourne le conflit de stock.

## 17. Grand diagramme du workflow

```text
POST /admin/claims
  │  TX: Admin S, Order S, OrderItem U
  │  vérifie DELIVERED + capacité
  ▼
Claim OPEN ── ClaimEvent CREATED
  │
  ├─ POST refuse ── TX: Claim U ──► REFUSED + ClaimEvent REFUSED
  │
  └─ POST accept ── TX: Claim U ──► ACCEPTED + ClaimOutcome + ClaimEvent ACCEPTED
                                      │
                         ┌────────────┴────────────┐
                         │                         │
                    CREDIT_NOTE              REPLACEMENT
                         │                         │
                 owner U, Invoice S          Product S
                 OrderItem U                 snapshots
                 montant marginal                 │
                         │                         ▼
                    CreditNote              Replacement PENDING
                                                   │
                                      POST prepare │ TX: Replacement U,
                                                   │     Stock UPDATE
                                                   ▼
                                      PREPARED + StockMovement
                                                   │
                                      POST deliver │ TX: Replacement U
                                                   ▼
                                              DELIVERED

S = FOR SHARE ou FOR KEY SHARE selon la ressource
U = verrou exclusif FOR UPDATE ou UPDATE de ligne
```

## 18. Pièges fréquents

1. Une Claim ne porte pas sur toute l'Order : elle cible un `OrderItem` précis.
2. Une Claim n'est pas une CreditNote ; celle-ci n'existe qu'après un outcome accepté.
3. `OPEN` est le statut initial de Claim ; `PENDING` appartient au Replacement.
4. Decision et Outcome répondent à deux questions différentes.
5. Écrire `CREDIT_NOTE` ne suffit pas : la ligne `credit_notes` doit être créée atomiquement.
6. Le snapshot OrderItem fait foi pour l'histoire, pas le Product courant.
7. La quantité réclamée peut être inférieure à la quantité commandée.
8. Les Claims `OPEN` et `ACCEPTED` consomment la capacité ; les `REFUSED` non.
9. Créer un Replacement ne réserve aucun stock.
10. Le stock est décrémenté à `PREPARED`, pas à `PENDING` ni à `DELIVERED`.
11. Voir un Product ne garantit pas que son stock sera encore disponible à la préparation.
12. Un double submit n'a pas deux effets, mais le second appel retourne un conflit.
13. Une ligne Product supprimée n'efface pas les snapshots historiques.
14. Il n'existe pas de lifecycle d'annulation ou restitution Replacement.
15. Les routes sont exclusivement Admin ; il ne faut pas déduire des permissions depuis l'UI.

## 19. Exercices corrigés

### Exercice 1 — Identifier la racine historique

**Question.** Quelle ligne faut-il consulter pour connaître le prix d'une Claim ancienne ?

**Correction.** L'`OrderItem` historique. Le Product courant peut avoir un autre prix.

### Exercice 2 — Calculer la capacité

**Question.** Une ligne contient 8 pièces, avec des Claims `OPEN=2`, `ACCEPTED=3` et `REFUSED=1`.
Combien reste-t-il ?

**Correction.** `8 - 2 - 3 = 3`. La Claim refusée ne consomme pas la capacité.

### Exercice 3 — Trouver le statut initial

**Question.** Une nouvelle Claim est-elle `PENDING` ?

**Correction.** Non, elle est `OPEN`. `PENDING` est le statut initial du Replacement.

### Exercice 4 — Évaluer une quantité PACKAGE_V2

**Question.** `1.5 KG` peut-il être réclamé pour un OrderItem `PACKAGE_V2` ?

**Correction.** Non. La quantité représente des conditionnements et doit être entière, même pour
`KG`.

### Exercice 5 — Reconnaître une quantité LEGACY

**Question.** Une ligne historique `LEGACY KG` peut-elle porter une quantité fractionnaire ?

**Correction.** Oui. Le service conserve la sémantique du snapshot historique.

### Exercice 6 — Comprendre le verrou de création

**Question.** Pourquoi verrouiller l'OrderItem avant de sommer les Claims ?

**Correction.** Pour empêcher deux transactions de lire simultanément la même capacité restante et
de la dépasser ensemble.

### Exercice 7 — Distinguer refus et outcome

**Question.** Quel outcome crée une décision `REFUSED` ?

**Correction.** Aucun. Les outcomes ne concernent que les Claims `ACCEPTED`.

### Exercice 8 — Réagir à un double accept

**Question.** Le deuxième appel identique renvoie-t-il le détail comme un succès idempotent ?

**Correction.** Non. La Claim est déjà terminale et le service renvoie un conflit.

### Exercice 9 — Choisir le Product du Replacement

**Question.** L'Admin peut-il fournir l'identifiant d'un autre Product ?

**Correction.** Non. Le code reprend le Product historique de l'OrderItem.

### Exercice 10 — Situer la réservation

**Question.** Quel stock est réservé au moment de l'acceptation `REPLACEMENT` ?

**Correction.** Aucun. La consommation atomique a lieu pendant `prepare`.

### Exercice 11 — Expliquer un rollback Prepare

**Question.** Le stock a été décrémenté, puis l'insertion de l'événement échoue. Quel est le stock
final ?

**Correction.** Il revient à sa valeur initiale, car toutes les écritures appartiennent à la même
transaction.

### Exercice 12 — Éviter le double décrément

**Question.** `deliver` doit-il décrémenter le stock ?

**Correction.** Non. Le décrément et son mouvement ont déjà été faits à `PREPARED`.

### Exercice 13 — Interpréter un filtre

**Question.** Que renvoie un `order_number` syntaxiquement valide mais inconnu ?

**Correction.** `200` avec une liste vide et `total=0`, alors qu'un format invalide produit `400`.

### Exercice 14 — Supprimer un Product

**Question.** Peut-on supprimer le Product d'un Replacement `PREPARED` ?

**Correction.** Non. La garde `active_replacement_products` le protège jusqu'à `DELIVERED`.

### Exercice 15 — Identifier l'owner d'un avoir

**Question.** Un Employee crée une commande Company, puis une Claim devient `CREDIT_NOTE`. Qui est
l'owner économique ?

**Correction.** La Company, jamais l'Employee.

## 20. Quiz expliqué

1. **Combien d'outcomes une Claim acceptée possède-t-elle ?** Exactement un, garanti par le service
   et une contrainte unique.
2. **Une Claim `OPEN` consomme-t-elle la capacité ?** Oui, pour empêcher les sur-réclamations avant
   décision.
3. **Quel statut Order autorise Create Claim ?** `DELIVERED` uniquement.
4. **Qui peut appeler les routes Claims ?** Un Admin actif ; aucune route client n'existe.
5. **Le Product actuel fournit-il le prix de l'avoir ?** Non, les snapshots OrderItem le font.
6. **Quand la CreditNote est-elle créée ?** Dans la transaction qui accepte la Claim.
7. **Pourquoi le montant CreditNote est-il marginal ?** Pour que les Claims fractionnées conservent
   exactement le résultat arrondi de la quantité cumulée.
8. **Un Replacement peut-il employer un autre Product ?** Non dans le contrat actuel.
9. **`PENDING` signifie-t-il stock réservé ?** Non.
10. **Quand apparaît le mouvement `REPLACEMENT` ?** Pendant la transition vers `PREPARED`.
11. **Deux préparations peuvent-elles rendre le stock négatif ?** Non : verrous et `UPDATE`
    conditionnel sérialisent la consommation.
12. **Que fait un deuxième `deliver` ?** Il reçoit un conflit de transition.
13. **Existe-t-il une annulation Replacement ?** Non.
14. **Pourquoi conserver référence/nom/unité dans Replacement ?** Pour préserver l'histoire après
    modification ou suppression du Product.
15. **Une incohérence entre outcome et matérialisation est-elle tolérée ?** Non, le détail la traite
    comme une erreur technique.

## 21. Travaux pratiques guidés

### TP 1 — Suivre Create Claim

1. Ouvrez [`admin_http.go`](../../api/internal/claims/admin_http.go) et trouvez le décodage strict de
   `POST /admin/claims`.
2. Relevez la conversion des identifiants et de `claimed_quantity`.
3. Dans [`service.go`](../../api/internal/claims/service.go), suivez `CreateClaim` jusqu'au callback
   transactionnel.
4. Dans [`repository.go`](../../api/internal/claims/repository.go), retrouvez les locks Order et
   OrderItem, puis la somme des Claims existantes.
5. Vérifiez que `InsertClaimEvent` précède le commit.
6. Dans les tests PostgreSQL, retrouvez le scénario de deux créations concurrentes sur la même
   ligne et expliquez pourquoi une seule peut consommer le reliquat.

### TP 2 — Suivre Accepted vers CreditNote

1. Partez du handler `AcceptClaim` et notez la structure exacte du body.
2. Suivez la branche `ClaimOutcomeCreditNote` dans le service.
3. Dressez l'ordre des locks Claim, Order, owner, OrderItem et Invoice.
4. Retrouvez `LoadAcceptedCreditQuantityRange` et expliquez `Before`/`After`.
5. Reliez le calcul à `LineTTCCentsForPricingModel` dans Orders.
6. Listez les quatre écritures terminales : résolution, outcome, note et événement.
7. Trouvez le test du montant trop petit et vérifiez que la Claim reste `OPEN`.

### TP 3 — Suivre Replacement, Stock et Deliver

1. Suivez la branche `ClaimOutcomeReplacement` et relevez tous les snapshots persistés.
2. Vérifiez qu'aucune lecture de stock n'y réserve une quantité.
3. Suivez `PrepareReplacement`, le calcul de date et l'`UPDATE` conditionnel du stock.
4. Repérez la création du `stock_movement` et sa référence au Replacement.
5. Provoquez mentalement une erreur après ce mouvement et expliquez le rollback.
6. Suivez `DeliverReplacement` et confirmez l'absence de second accès Stock.
7. Comparez les tests concurrents « même Replacement » et « même Product » : le premier protège la
   transition, le second protège la quantité disponible.

## 22. Pour continuer

Ce chapitre s'appuie sur :

- [SERVER-D — Authentification, sessions, CSRF et permissions](SERVER-D-auth-sessions-csrf-permissions.md) ;
- [SERVER-E — PostgreSQL, repositories et transactions](SERVER-E-postgresql-repositories-transactions-migrations.md) ;
- [SERVER-H — Promotions, Stock, Packaging et Storage](SERVER-H-promotions-stock-packaging-storage.md) ;
- [SERVER-I — Money, Quantity, Pricing, TVA et arrondis](SERVER-I-money-quantity-pricing-tva-arrondis.md) ;
- [SERVER-K — Lifecycle Admin Orders](SERVER-K-admin-orders-lifecycle-validation.md) ;
- [SERVER-L — Invoices, PDF et Credit Notes](SERVER-L-invoices-tva-pdf-credit-notes.md).

SERVER-N poursuivra le parcours backend avec le prochain domaine prévu par l'index.
