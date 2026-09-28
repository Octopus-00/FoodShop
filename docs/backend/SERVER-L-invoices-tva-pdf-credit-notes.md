# SERVER-L — Invoices, TVA, PDF et Credit Notes

## Objectif

Ce chapitre suit les données financières après la validation d'une commande, au commit
`b9d4a42161610666290e9e84073752c79f1f6b7f`. Il explique comment FoodShop matérialise une
Invoice, conserve ses snapshots, produit un PDF officiel et crée puis consomme les Credit
Notes issues des Claims.

[SERVER-I](SERVER-I-money-quantity-pricing-tva-arrondis.md) détaille les primitives de calcul.
[SERVER-K](SERVER-K-admin-orders-lifecycle-validation.md) couvre le lifecycle Admin de
l'Order. Ici, ces deux sujets servent de frontières : le centre du chapitre est la donnée
financière historique.

Quatre objets doivent rester distincts :

```text
Order
  commande commerciale et état opérationnel
       │ validation Admin atomique
       ▼
Invoice
  en-tête + snapshots + lignes + TVA + totaux persistés
       │ rendu à la demande
       ▼
PDF
  représentation binaire privée de l'Invoice

Claim ACCEPTED + outcome CREDIT_NOTE
       ▼
Credit Note
  avoir financier séparé, rattaché à l'Invoice source
```

Une Invoice n'est donc ni l'Order, ni son PDF. Une Claim décrit un problème ; une Credit Note
est l'une de ses matérialisations financières possibles.

## 1. Carte quantitative et fichiers d'entrée

Le package [`invoices`](../../api/internal/invoices/) contient 12 fichiers Go de production,
7 fichiers de tests Go et 2 fontes embarquées accompagnées de leur licence.

| Élément | Nombre | Responsabilité |
|---|---:|---|
| handlers HTTP | 2 | `Handler` Admin et `ClientHandler` client |
| services métier | 2 | `Issuer` pour l'émission, `PDFService` pour l'artefact |
| readers | 2 | `Reader` commun et `ClientReader` filtré par propriétaire |
| repository PDF | 1 | attachement concurrent d'un artefact officiel |
| endpoints Invoice | 7 | 4 Admin et 3 client |
| tables financières centrales | 6 | Invoice, lignes, TVA, Packaging, avoirs et usages |
| fichiers PDF dédiés | 3 | renderer, service et repository |

Les 12 fichiers se répartissent ainsi :

| Fichier | Rôle principal |
|---|---|
| [`model.go`](../../api/internal/invoices/model.go) | modèles, politiques documentaires et statut PDF |
| [`issuer.go`](../../api/internal/invoices/issuer.go) | création transactionnelle des snapshots Invoice |
| [`allocation.go`](../../api/internal/invoices/allocation.go) | allocation déterministe des arrondis aux lignes |
| [`number.go`](../../api/internal/invoices/number.go) | suffixe cryptographique du numéro |
| [`reader.go`](../../api/internal/invoices/reader.go) | projection agrégée Invoice |
| [`client_reader.go`](../../api/internal/invoices/client_reader.go) | ownership dans la requête SQL |
| [`handler.go`](../../api/internal/invoices/handler.go) | détail, logo, génération et PDF Admin |
| [`client_handler.go`](../../api/internal/invoices/client_handler.go) | détail, logo et PDF client |
| [`pdf_renderer.go`](../../api/internal/invoices/pdf_renderer.go) | composition des octets PDF |
| [`pdf_service.go`](../../api/internal/invoices/pdf_service.go) | orchestration Storage, hash et attachement |
| [`pdf_repository.go`](../../api/internal/invoices/pdf_repository.go) | choix atomique du PDF officiel |
| [`errors.go`](../../api/internal/invoices/errors.go) | erreurs de domaine |

## 2. Quand l'Invoice apparaît

Le Checkout crée une Order `PENDING`, sans Invoice. L'Invoice apparaît seulement pendant
`POST /admin/orders/{id}/validate`, après les étapes suivantes :

```text
verrouiller l'Order PENDING
  → relire et repricer strictement les OrderItems
  → vérifier le minimum Individual
  → mettre à jour les snapshots et totaux Order
  → consommer le stock et écrire les mouvements SALE
  → Issuer.Issue(...)
  → appliquer les Credit Notes disponibles
  → passer l'Order à VALIDATED et écrire l'event
```

Le service [`AdminOrderValidationService`](../../api/internal/orders/admin_order_validation.go)
exécute toute cette chaîne dans la même transaction PostgreSQL. Il transmet au `Issuer` le
même exécuteur transactionnel ; `Issuer` ne commence et ne valide aucune transaction autonome.

Une Order encore `PENDING`, une Order annulée avant validation ou une validation qui échoue
n'a donc pas d'Invoice. Si le snapshot vendeur, le logo, la numérotation, une ligne, la TVA ou
l'application des avoirs échoue, PostgreSQL annule aussi les changements Order et Stock de
cette tentative.

Les types Individual et Company suivent le même déclencheur. Le type choisit cependant la
politique documentaire :

- Individual reçoit `STANDARD_V1` ;
- Company reçoit `COMPANY_PACKAGING_V2`.

Le mode de paiement n'empêche pas l'émission. Il appartient à l'Order et accompagne la
projection Invoice.

## 3. Identité, numéro et dates

`invoices.id` est la clé technique BIGINT. Les relations SQL et les routes continuent à
retrouver l'Invoice par `order_id`. `invoice_number` est la référence financière visible.

Le format actuel est :

```text
INV-YYYYMMDD-XXXXXX
```

La partie date est calculée à partir de l'instant logique de validation, converti dans le
fuseau de `store_settings.timezone`. Le suffixe comporte six caractères parmi `A-Z` et `0-9`.
[`NumberGenerator`](../../api/internal/invoices/number.go) lit `crypto/rand`. Il rejette les
octets 252 à 255 avant le modulo 36, ce qui évite un biais statistique.

L'INSERT utilise `ON CONFLICT (invoice_number) DO NOTHING`. Une collision produit une nouvelle
tentative, jusqu'à huit essais. L'épuisement devient `ErrNumberExhausted`. La contrainte unique
sur `order_id` impose une seule Invoice par Order ; sa violation devient
`ErrInvoiceAlreadyExists`.

Trois notions temporelles ne doivent pas être confondues :

| Valeur | Type | Sens |
|---|---|---|
| instant logique de validation | `time.Time` | source commune de l'émission |
| `invoice_date` | PostgreSQL `DATE` | date civile dans le fuseau configuré |
| `created_at` / `issued_at` HTTP | `TIMESTAMPTZ` | instant précis, rendu en UTC RFC3339Nano |

Le modèle n'a pas de date d'échéance.

## 4. En-tête et snapshots

L'Invoice persiste son propre en-tête historique. Sa structure de domaine regroupe l'identité,
la date, les snapshots vendeur et client, les totaux, la politique documentaire et les
métadonnées PDF. Elle charge aussi quelques états courants de l'Order, décrits plus loin.

### Snapshot vendeur

Pendant l'émission, `lockSeller` lit `seller_settings` et `store_settings` avec
`FOR SHARE OF s,st`. Le snapshot contient exactement :

- raison sociale, adresse, code postal, localité et pays ;
- UID et numéro de TVA optionnels ;
- e-mail et téléphone ;
- clé du logo et empreinte SHA-256 optionnelles.

Il ne contient aucune coordonnée bancaire. La paire logo est tout ou rien. Si un logo est
configuré, le `Issuer` ouvre le fichier et vérifie son empreinte avant l'INSERT. Un fichier
absent ou altéré fait échouer toute la validation.

Le snapshot protège l'histoire : modifier les Seller Settings demain ne réécrit pas une
ancienne Invoice. Le PDF futur utilisera lui aussi le snapshot de l'Invoice et non les
Settings courants.

### Snapshot client

Le `Source` fourni par Orders copie :

- numéro client optionnel ;
- nom, e-mail et téléphone optionnels selon les données historiques ;
- adresse, code postal, localité et pays de facturation.

Pour une Order Company, ces champs proviennent du snapshot commercial Company de l'Order ;
pour une Order Individual, ils proviennent du snapshot individuel. L'Invoice ne stocke pas le
compte principal ni l'Employee créateur, et elle ne possède pas de colonne `customer_type`.
La politique documentaire et l'Order liée fournissent les autres contextes nécessaires.

Modifier plus tard un Profile, une Company ou son compte principal ne modifie pas les valeurs
déjà copiées. La permission de lecture actuelle, elle, est réévaluée au moment de la requête.

## 5. Des OrderItems aux InvoiceItems

Le service Orders reprixant l'Order construit un `invoices.Source` à partir des OrderItems
fraîchement validés. Le `Issuer` ne relit jamais le Product courant.

| OrderItem validé | InvoiceItem persisté |
|---|---|
| Product ID optionnel | `product_id`, nullable et `ON DELETE SET NULL` |
| référence, nom, détail, origine | snapshots textuels |
| unité et quantité | `product_unit`, `quantity` |
| prix unitaire | `unit_price_cents` |
| taux de TVA | `vat_rate` |
| HT exact | `line_ht_exact_cents` |
| modèle de prix | `pricing_model` |
| poids du conditionnement | `package_weight_kg`, optionnel |
| allocation finale | HT, TVA et TTC entiers de la ligne |

`LEGACY` et `PACKAGE_V2` restent donc lisibles historiquement. Pour PACKAGE_V2, le poids par
conditionnement est conservé sur la ligne. La représentation Quantity demeure une chaîne
décimale exacte dans le domaine et le DTO ; son interprétation dépend du modèle figé.

Le HT exact vient du snapshot OrderItem. [`allocation.go`](../../api/internal/invoices/allocation.go)
ne reprice pas le catalogue : il distribue de façon déterministe les centimes arrondis afin
que la somme des lignes rejoigne les agrégats autoritaires de l'Order. Les restes puis l'ID de
la ligne donnent un ordre stable. La même règle distribue la TVA de chaque groupe.
L'arrondi cash reste uniquement sur l'en-tête : il n'est pas réparti artificiellement dans les
lignes, dont le TTC vaut HT alloué plus TVA allouée.

Une modification ou suppression ultérieure du Product ne reconstruit donc pas l'Invoice. Le
Product ID peut devenir NULL ; référence, nom, unité, quantité, prix, taux et montants restent.

## 6. TVA, totaux et politique d'arrondi

Chaque ligne conserve son taux et ses montants HT, TVA et TTC. La table
`invoice_vat_summaries` conserve en plus, pour chaque taux :

- `vat_rate` ;
- `taxable_base_exact_cents` ;
- `taxable_base_cents` ;
- `vat_amount_cents`.

La contrainte unique `(invoice_id, vat_rate)` garantit un groupe par taux. Les groupes viennent
des totaux validés de l'Order. SERVER-I explique leur calcul ; l'Invoice les fige.

Les agrégats persistés sur `invoices` sont :

- `total_ht_cents` ;
- `total_vat_cents` ;
- `cash_rounding_cents` ;
- `total_ttc_cents` ;
- `total_ttc_rounding_policy` ;
- `credit_applied_cents` ;
- `amount_due_cents`, colonne générée par PostgreSQL.

À l'émission, les quatre premiers et la politique sont copiés depuis l'Order validée. Ils ne
sont pas recalculés depuis le Product. Le `Issuer` vérifie néanmoins la cohérence
`TTC = HT + TVA + cash_rounding`, la plage `-2..2`, `CENT` avec delta nul et `CASH_0_05` avec
un TTC multiple de cinq.

`credit_applied_cents` commence à zéro. `amount_due_cents` vaut alors le TTC. PostgreSQL le
calcule toujours comme `total_ttc_cents - credit_applied_cents`.

### Paiement : donnée courante de l'Order

Le `Source` et le résultat immédiat de `Issue` transportent `PaymentMode` et `PaymentStatus`,
mais la table `invoices` ne les stocke pas. Le Reader central joint `orders` et lit
`o.payment_mode`, `o.payment_status` et `o.status` à chaque consultation.

Ainsi :

- les snapshots commerciaux et les totaux de facture sont historiques ;
- le mode, le statut de paiement et le statut Order affichés reflètent l'Order liée ;
- `locked=true` est un indicateur persisté, pas un verrou PostgreSQL ni une preuve que toutes
  les colonnes Invoice sont inmodifiables.

## 7. Particularité Company : Packaging

Une Invoice Company utilise `COMPANY_PACKAGING_V2`. À la livraison, Orders ajoute des lignes
dans `invoice_packaging_lines`. Elles copient pour chaque type :

- ID du type Packaging ;
- nom, valeur unitaire en centimes et ordre d'affichage ;
- quantité livrée et quantité retournée.

Ces lignes sont un snapshot documentaire. Modifier la configuration Packaging courante ne les
réécrit pas. Elles ne changent pas les totaux HT, TVA ou TTC de l'Invoice.

Le PDF Company n'est prêt qu'après l'état `DELIVERED` et la présence de lignes Packaging
valides. Le PDF Standard est prêt dès l'émission. Une fois attaché, un PDF reste `AVAILABLE`,
même si la politique serait autrement non prête.

## 8. Lecture, repositories et DTO

Le Reader central réalise quatre lectures : en-tête joint à l'Order, Items, groupes TVA et
lignes Packaging. Il vérifie la politique documentaire, la politique d'arrondi et les triplets
de métadonnées PDF.

| Composant | Pool ou transaction | Reads | Writes |
|---|---|---|---|
| `Issuer` | exécuteur de la transaction Orders | Settings, timezone | Invoice, Items, TVA |
| `Reader` | exécuteur injecté | Invoice + Order, Items, TVA, Packaging | aucune |
| `ClientReader` | même Reader, clause ownership fixe | mêmes agrégats autorisés | aucune |
| `PDFRepository` | transaction propre issue du pool | Invoice `FOR UPDATE` | triplet PDF si absent |
| repository Claims | transaction de résolution | Claim, OrderItem, Invoice source | Credit Note |
| `TransactionStore` Orders | transaction de validation | Credit Notes disponibles | usages, soldes, settlement Invoice |

Les DTO Admin et client exposent en chaînes exactes les lignes, la TVA et les totaux. Ils
n'exposent ni clé Storage, ni SHA-256, ni version du template PDF, ni détail des usages
d'avoirs. L'Admin reçoit `pdf_status` et une `logo_url`; le client reçoit `has_pdf` et
`has_logo`, avec ses routes dédiées.

## 9. Endpoints et autorisation

| Méthode et route | Public visé | Effet |
|---|---|---|
| `GET /admin/orders/{id}/invoice` | Admin | détail structuré |
| `GET /admin/orders/{id}/invoice/logo` | Admin | logo snapshot vérifié |
| `POST /admin/orders/{id}/invoice/pdf` | Admin + CSRF | génère ou retrouve le PDF |
| `GET /admin/orders/{id}/invoice/pdf` | Admin | télécharge le PDF |
| `GET /orders/{id}/invoice` | client authentifié | détail autorisé |
| `GET /orders/{id}/invoice/logo` | client authentifié | logo autorisé |
| `GET /orders/{id}/invoice/pdf` | client authentifié | PDF déjà généré |

Le backend ne délègue jamais l'ownership au guard Angular :

- Individual : `o.customer_user_id` doit être l'utilisateur de session ;
- Company : la Company courante dont il est le `main_account_user_id` doit être celle de
  l'Order ;
- Employee : refusé avant toute lecture, sous forme de 404 ;
- Invoice étrangère et Invoice absente : même 404.

Une ancienne permission Employee, active ou inactive, ne donne donc aucun accès historique à
une Invoice. La lecture Company dépend du compte principal actuel.

## 10. Invoice et PDF sont deux objets

L'Invoice existe avant son PDF. Le PDF est une vue binaire des données déjà persistées : le
rendu n'édite ni prix, ni TVA, ni totaux.

```text
POST génération Admin
  → Reader.GetByOrderID
  → vérifier absence du PDF et readiness
  → PDFRenderer.Render(Invoice)
  → LocalDocumentStore.Save(bytes)
  → SHA-256 des bytes + version du template
  → PDFRepository.AttachIfAbsent
  → 201 si ce candidat devient officiel, sinon 200
```

Le renderer utilise `github.com/signintech/gopdf`. Les fontes Noto Sans Regular et Bold sont
embarquées dans le binaire avec `go:embed` ; aucun chemin machine n'est requis.

Le document A4 contient notamment l'identité et le logo vendeur, le destinataire, les
références Invoice et Order, la date civile, les lignes, le récapitulatif TVA, les totaux et le
pied de page paginé. PACKAGE_V2 peut afficher poids par conditionnement et poids total, puis la
section Packaging. Lorsqu'un avoir est appliqué, le PDF ajoute « Avoir appliqué » puis
« NET À PAYER ». Il lit pour cela les deux agrégats autoritaires de l'Invoice, sans recalculer
le solde.

Le template actuel des nouveaux artefacts est `invoice-v7`. Un artefact historique déjà
attaché conserve sa propre version.

### Logo

L'absence complète de logo est valide et le layout continue sans image. Si le snapshot annonce
un logo, le renderer exige la clé et le hash, ouvre un PNG ou JPEG de cinq Mio au maximum et
vérifie l'empreinte. Un fichier absent, invalide ou altéré produit `ErrSellerLogoMissing` et
aucun PDF officiel n'est attaché.

## 11. Storage, clé privée et intégrité

`LocalDocumentStore` écrit les PDF sous `STORAGE_ROOT`, avec une clé logique :

```text
invoices/<32 caractères hexadécimaux>.pdf
```

Les 32 caractères représentent 16 octets aléatoires. L'écriture passe par un fichier
temporaire, `Sync`, fermeture puis renommage atomique dans le dossier `invoices/`. Le resolver
refuse chemins absolus, traversées `..`, antislashs, deux niveaux ou extensions non PDF.

La table conserve ensemble :

- `pdf_path`, clé privée et jamais URL publique ;
- `pdf_sha256`, 32 octets ;
- `pdf_template_version`.

Un CHECK impose soit trois NULL, soit un triplet complet. À l'ouverture, `PDFService` relit
tout le fichier, compare SHA-256 puis replace le curseur au début. Un fichier absent ou altéré
devient `ErrPDFIntegrity`.

## 12. Frontière DB / filesystem et concurrence PDF

Storage et PostgreSQL ne partagent pas une transaction ACID. Le fichier candidat est publié
avant l'attachement DB. `PDFRepository.AttachIfAbsent` ouvre alors une courte transaction,
verrouille l'Invoice avec `FOR UPDATE` et :

1. retourne l'artefact existant s'il y en a déjà un ;
2. sinon remplit les trois colonnes en une seule mise à jour ;
3. valide la transaction.

En cas d'échec DB, le service supprime directement son candidat. Si deux générations courent,
chaque requête peut rendre et sauvegarder un candidat, mais le verrou choisit un seul officiel ;
le perdant supprime le sien et reçoit l'artefact gagnant.

Ce workflow n'utilise pas la File Deletion Outbox. Il n'existe pas de remplacement ni de
régénération d'un PDF attaché : un second POST retourne l'existant sans rendre ni écrire. Il
n'y a donc pas d'« ancien PDF » officiel à planifier pour suppression. Si le nettoyage direct
du candidat concurrent échoue, la requête remonte une erreur ; le code ne masque pas cet
orphelin potentiel.

Une erreur de génération PDF ne supprime pas l'Invoice : son existence précède la requête.
Elle reste lisible avec `has_pdf=false`, sauf si l'incohérence concerne déjà ses snapshots.

## 13. Téléchargement PDF et logo

Le téléchargement suit cette chaîne : autorisation, lecture Invoice, présence du triplet,
ouverture Storage, contrôle SHA-256, puis streaming HTTP.

Les headers PDF sont :

```text
Content-Type: application/pdf
Content-Disposition: attachment; filename="Facture-<invoice_number>.pdf"
Cache-Control: private, no-cache
ETag: "<sha256 hexadécimal>"
```

`If-None-Match` compatible produit `304`. `http.ServeContent` diffuse le fichier vérifié.

Le logo reste une ressource séparée du JSON afin de ne jamais exposer sa clé privée. Son
endpoint détecte strictement PNG ou JPEG, vérifie le hash et utilise un ETag avec
`private, max-age=31536000, immutable`. L'URL Admin est construite avec l'Order ID ; le DTO
client n'envoie que `has_logo`, son application connaît la route client.

## 14. De la Claim à la Credit Note

Une Credit Note n'est pas créée pendant la validation de l'Order source. Elle apparaît quand
un Admin accepte une Claim avec l'outcome `CREDIT_NOTE`. La création d'une Claim exige déjà une
Order `DELIVERED` ; la résolution revérifie cet état.

La transaction de résolution effectue :

```text
verrou Admin
  → Claim FOR UPDATE, encore OPEN
  → Order et propriétaire économique
  → verrou du propriétaire User ou Company
  → OrderItem snapshot
  → Invoice source FOR KEY SHARE
  → quantités CREDIT_NOTE déjà acceptées pour cet OrderItem
  → montant marginal
  → Claim ACCEPTED
  → ClaimOutcome CREDIT_NOTE
  → CreditNote initial = remaining
  → ClaimEvent ACCEPTED
  → relecture et validation du détail
```

Une erreur annule l'ensemble. Une Claim ne devient jamais la Credit Note : elle demeure la
demande et l'Outcome fait le lien un-à-un avec la matérialisation financière.

## 15. Modèle exact de Credit Note

Le modèle contient : ID, ClaimOutcome ID, Invoice source, propriétaire User ou Company,
montants initial et restant, Admin créateur et timestamp.

Il n'a actuellement :

- ni numéro métier d'avoir ;
- ni statut explicite ;
- ni lignes propres ;
- ni groupes TVA propres ;
- ni Order ID ou Claim ID dupliqué après la migration 067.

Ces relations se retrouvent par `claim_outcome_id` et `source_invoice_id`. `outcome_type` est
persisté pour la FK composite, mais le modèle Go ne l'expose pas : la contrainte impose
toujours `CREDIT_NOTE`.

Le propriétaire est économique : Individual donne `owner_user_id`; Company, y compris une
commande créée par un Employee, donne `owner_company_id`. Un CHECK impose exactement l'un des
deux.

## 16. Montant marginal, TVA et arrondis

La Credit Note représente un montant TTC scalaire. Elle le calcule uniquement depuis les
snapshots de l'OrderItem : quantité, unité, modèle de prix, poids PACKAGE_V2, prix unitaire et
taux de TVA.

Pour toutes les Claims `CREDIT_NOTE` acceptées du même OrderItem, PostgreSQL calcule :

```text
Before = somme des quantités déjà acceptées
After  = Before + quantité de la Claim courante
montant courant = F(After) - F(Before)
```

`F` appelle `LineTTCCentsForPricingModel`, soit HT arrondi plus TVA arrondie sur le HT exact.
Le taux TVA est donc pris en compte, mais aucun détail HT/TVA n'est persisté sur la Credit Note.
Ce calcul est au centime et n'applique pas l'arrondi cash CHF 0.05 de l'Invoice.

Le calcul marginal empêche les écarts produits par des arrondis répétés. Le test PostgreSQL
de référence montre :

```text
F(0.500 × 199 à 8.10 %) = 108
F(1.000 × 199 à 8.10 %) = 215

premier avoir  = 108
second avoir   = 215 - 108 = 107
total          = 215
```

Deux calculs naïfs de 0.500 auraient donné 216. Pour PACKAGE_V2, le poids snapshot intervient
également ; un test couvre un avoir de 405 centimes. Un résultat inférieur à un centime produit
`ErrCreditNoteAmountTooSmall` avant la résolution, donc rollback complet.

La Credit Note n'a pas d'état `PENDING`. Sa disponibilité est son
`remaining_amount_cents > 0`; zéro signifie entièrement consommée.

## 17. Application automatique aux futures Invoices

Après l'émission d'une nouvelle Invoice, la même transaction de validation appelle
`SettleInvoiceCredits`. Le moteur :

1. verrouille le propriétaire économique (`users` ou `companies`) avec `FOR UPDATE` ;
2. charge ses Credit Notes positives, sauf celles dont l'Invoice source est l'Invoice cible ;
3. les verrouille `FOR UPDATE` dans l'ordre FIFO `created_at, id` ;
4. applique pour chacune le minimum entre solde de l'avoir et montant encore dû ;
5. insère une ligne `credit_note_usages` ;
6. décrémente `remaining_amount_cents` avec une condition de solde suffisant ;
7. fixe `invoices.credit_applied_cents` ;
8. vérifie la valeur générée `amount_due_cents`.

Le même avoir peut servir plusieurs Invoices et une Invoice peut recevoir plusieurs avoirs.
La paire `(credit_note_id, invoice_id)` est unique : le FIFO n'insère qu'un usage agrégé par
couple. `created_by_user_id` est NULL, car l'usage est automatique pendant la validation.

Les owners User et Company sont totalement séparés. Le verrou commun entre création d'avoir
et settlement empêche une création concurrente de se glisser entre la sélection et la
consommation.

Si `amount_due_cents` atteint zéro, l'Order cible devient aussi `PAID` et reçoit
`PAYMENT_SETTLED_BY_CREDIT`, après `VALIDATED`. Une couverture partielle laisse son paiement
`PENDING`. Le total TTC original, les lignes et les groupes TVA ne changent jamais : seul le
settlement agrégé et les usages expriment le règlement par avoir.

La source de l'avoir reste inchangée elle aussi. Accepter une Claim après livraison crée un
document financier séparé ; cela ne réduit pas rétroactivement le TTC de l'Invoice source.

## 18. Transactions et verrous

| Opération | Transaction | Verrous essentiels | Filesystem |
|---|---|---|---|
| création Invoice | transaction de validation Order | Order, Stock, Seller/Settings `FOR SHARE` | lecture/vérification logo seulement |
| génération PDF | aucune transaction globale | aucune pendant render/save | crée un candidat |
| attachement PDF | transaction courte propre | Invoice `FOR UPDATE` | candidat déjà créé |
| second POST PDF | lecture seule si PDF existe | aucun nouveau verrou | aucun nouveau fichier |
| création Credit Note | transaction Claim | Claim `FOR UPDATE`, owner `FOR UPDATE`, Invoice source `FOR KEY SHARE` | aucun |
| application Credit Note | transaction validation Order | owner puis notes FIFO `FOR UPDATE` | aucun |

Le `FOR KEY SHARE` sur l'Invoice source protège la référence sans demander un verrou exclusif
sur ses autres colonnes. Le verrou owner donne un ordre commun aux créations et consommations
d'avoirs d'un même titulaire. Les transactions de Claim et d'Order garantissent qu'aucune
écriture financière partielle ne survit à une erreur.

## 19. Tables et contraintes structurantes

| Table | Contenu | Contraintes principales |
|---|---|---|
| `invoices` | en-tête, snapshots, totaux, settlement, PDF | numéros et Order uniques, totaux non négatifs, triplet PDF cohérent |
| `invoice_items` | snapshots des lignes | Invoice FK, quantité positive, montants non négatifs |
| `invoice_vat_summaries` | agrégats par taux | unique Invoice/taux |
| `invoice_packaging_lines` | snapshot Packaging Company | unique Invoice/type, quantités non négatives |
| `credit_notes` | avoir matérialisé | Outcome unique, source Invoice, owner XOR, `0 ≤ remaining ≤ initial` |
| `credit_note_usages` | application d'un avoir | montant positif, unique avoir/Invoice |

Les contraintes de settlement ajoutent aussi :

```text
0 ≤ credit_applied_cents ≤ total_ttc_cents
amount_due_cents = total_ttc_cents - credit_applied_cents
amount_due_cents ≥ 0
```

Les migrations structurantes sont 016–018 pour Invoice/Items/TVA, 027–028 pour les avoirs et
usages, 046 pour la précision financière, 052–053 pour le vendeur et l'intégrité PDF, 060–061
pour Packaging et la politique documentaire, 064 pour l'arrondi TTC, 067 pour la
matérialisation des outcomes `CREDIT_NOTE`, 068 pour le settlement et 071 pour les snapshots
Quantity V2.

## 20. Erreurs observables

| Situation | Domaine | Réponse HTTP typique |
|---|---|---|
| Invoice absente | `ErrNotFound` | 404 |
| Invoice étrangère ou Employee | masquée comme absente | 404 client |
| ID non canonique | validation HTTP | 400 |
| PDF Company pas encore prêt | `ErrPDFNotReady` | 409 Admin |
| PDF non généré | `ErrPDFNotGenerated` | 404 téléchargement |
| logo ou PDF altéré | intégrité | 500 neutre |
| rendu ou Storage en échec | erreur enveloppée | 500 neutre |
| PDF déjà présent | succès idempotent | 200, `has_pdf=true` |
| nouveau PDF attaché | succès création | 201, `has_pdf=true` |
| numéro épuisé / Invoice déjà créée | erreur d'émission | rollback validation |
| avoir inférieur à un centime | `ErrCreditNoteAmountTooSmall` | 409 Claim, rollback |
| Claim déjà résolue | `ErrClaimAlreadyResolved` | conflit, sans second avoir |
| incohérence settlement | `ErrInvalidCreditSettlement` ou erreur repository | rollback validation |

## 21. Ce que prouvent les tests

Les sept fichiers de tests du package Invoice couvrent les couches principales :

- [`allocation_test.go`](../../api/internal/invoices/allocation_test.go) : allocation stable des
  centimes entre lignes et groupes TVA ;
- [`number_test.go`](../../api/internal/invoices/number_test.go) : alphabet, rejet sans biais et
  erreurs de la source aléatoire ;
- [`reader_test.go`](../../api/internal/invoices/reader_test.go) : projection centrale,
  settlement exact, politiques et artefacts incohérents ;
- [`client_reader_test.go`](../../api/internal/invoices/client_reader_test.go) : ownership
  Individual/Company et exclusion Employee ;
- [`handler_test.go`](../../api/internal/invoices/handler_test.go) : DTO Admin, logo,
  génération, download et erreurs ;
- [`pdf_renderer_test.go`](../../api/internal/invoices/pdf_renderer_test.go) : pages,
  sections, caractères, logo, Packaging, arrondi et settlement ;
- [`pdf_service_test.go`](../../api/internal/invoices/pdf_service_test.go) : readiness,
  Storage, hash, attachement, réutilisation, concurrence simulée et nettoyage.

La création complète du `Issuer` et son rollback avec Orders sont surtout couverts par les
tests d'intégration PostgreSQL du package Orders ; le repository PDF est exercé via le service
et les scénarios HTTP/intégration, sans fichier `pdf_repository_test.go` dédié dans ce package.

Des tests HTTP de routeur confirment les 7 routes et leurs middlewares. Les tests PostgreSQL
Orders vérifient que l'émission est atomique avec le stock et le statut, que l'Invoice est
unique, que les snapshots financiers survivent aux données courantes et que les lignes
Packaging sont figées. Il n'existe pas un test nommé pour chaque phrase « Seller change »,
« Customer change » et « Product change » ; la conservation vient aussi de colonnes snapshot
et de projections qui ne rejoignent pas les tables courantes.

Pour les Credit Notes, les suites Claims couvrent :

- création atomique avec Outcome et Event ;
- owner Individual, Company et commande créée par Employee ;
- Invoice source et snapshot OrderItem ;
- LEGACY et PACKAGE_V2 ;
- split marginal 108 + 107 = 215 ;
- quantité cumulée concurrente ;
- montant trop petit et rollback ;
- invariants de détail OPEN, REFUSED, REPLACEMENT et CREDIT_NOTE.

Les suites settlement Orders couvrent application partielle et totale, plusieurs avoirs,
plusieurs Invoices, séparation des owners, FIFO, très grands `NUMERIC(21,0)`, rollback forcé,
concurrence du même owner, absence de double consommation et event de paiement. Les tests PDF
vérifient aussi les trois rendus `0 / total`, partiel et `total / 0`.

## 22. Cas guidés

### Une Order est validée

L'Admin déclenche la validation. La transaction verrouille, reprice, consomme le stock, copie
les snapshots dans l'Invoice, ses Items et ses groupes TVA, applique d'éventuels avoirs, puis
valide l'Order. Un échec Invoice annule toutes ces écritures.

### Le vendeur change d'adresse

Les Seller Settings futurs changent. L'ancienne Invoice conserve son adresse copiée. Un PDF
pas encore généré utilise toujours ce snapshot historique.

### Le client ou la Company change

Le nom et l'adresse de l'ancienne Invoice restent ceux de l'Order facturée. L'autorisation
Company est toutefois vérifiée contre le compte principal courant lors de la lecture.

### Le Product change ou disparaît

Le nom, la référence, l'unité, le prix, le taux et les montants Invoice restent. La FK Product
peut devenir NULL sans effacer la ligne historique.

### L'Admin demande le PDF

Si la politique est prête et aucun artefact n'existe, le serveur rend les données persistées,
écrit un candidat privé, calcule son hash et l'attache. Le client peut ensuite le télécharger.
Si l'artefact existe, le POST répond avec celui-ci sans régénération.

### La génération PDF échoue

L'Invoice et ses montants restent persistés. Le candidat est supprimé lorsqu'il a déjà été
écrit mais n'a pas pu être attaché. `has_pdf` demeure faux.

### Une Claim crée un avoir puis une nouvelle Order le consomme

Après livraison, l'Admin accepte la Claim. Le serveur calcule le TTC marginal depuis le
snapshot de la ligne et crée une Credit Note au nom du propriétaire économique. Plus tard, la
validation d'une autre Order du même owner crée sa propre Invoice, consomme les avoirs FIFO,
enregistre chaque usage et expose :

```text
total_ttc_cents       inchangé
credit_applied_cents  somme effectivement appliquée
amount_due_cents      TTC - avoir appliqué
```

L'Invoice source et la Claim restent distinctes de ce règlement futur.

## 23. Schéma final

```text
Order PENDING
  │ validation Admin — une transaction PostgreSQL
  ├── OrderItems repricés ───────────┐
  ├── Stock + SALE                   │
  ├── Seller Settings snapshot       │
  └──────────────────────────────────▼
                                Invoice
                       ┌──────────┼───────────┐
                       │          │           │
                 InvoiceItems   VAT       Packaging
                 snapshots    summaries   snapshot Company
                       │
                       ├── Credit Notes disponibles
                       │      └── usages FIFO + remaining ↓
                       │
                       └── rendu Admin à la demande
                              ▼
                         bytes PDF
                              ▼
                  STORAGE_ROOT/invoices/<clé>.pdf
                              ▼
                 path + SHA-256 + template version

Claim OPEN sur Order DELIVERED
  │ Accept CREDIT_NOTE — une transaction PostgreSQL
  ▼
Claim ACCEPTED + Outcome + CreditNote + Event
                         │
                         └── disponible pour une future Invoice du même owner
```

La règle de lecture est simple : l'Order porte le workflow, l'Invoice porte les snapshots
financiers, la Credit Note porte une correction séparée et le PDF porte uniquement leur
présentation officielle.
