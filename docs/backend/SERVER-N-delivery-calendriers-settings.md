# SERVER-N — Delivery, calendriers, horaires Company et Seller Settings

## 1. Trois domaines voisins, trois responsabilités

FoodShop possède trois familles de configuration qui utilisent toutes des dates ou des heures,
mais ne répondent pas à la même question :

```text
Calendrier de livraison Company
  ├─ delivery_days : jours hebdomadaires disponibles
  ├─ delivery_date_exceptions : décisions datées available/unavailable
  └─ store_settings : timezone et cutoff

Ouverture du Shop Company
  ├─ store_hours : plages hebdomadaires
  ├─ company_shop_date_exceptions : exception datée
  └─ company_shop_date_exception_ranges : plages de cette exception

Identité du vendeur FoodShop
  ├─ seller_settings : identité et logo actuels
  ├─ invoices : snapshot historique du vendeur
  └─ file_deletion_outbox : suppression différée des anciens fichiers non historiques
```

Le calendrier de livraison choisit une **date de livraison**. Le planning Shop décide si un compte
principal Company peut consulter le catalogue et passer commande **maintenant**. Les Seller
Settings décrivent le vendeur FoodShop et alimentent les factures. Aucun de ces concepts ne doit
être déduit d'un autre.

Les packages administratifs principaux sont
[`deliverydays`](../../api/internal/deliverydays/),
[`deliveryexceptions`](../../api/internal/deliveryexceptions/),
[`schedule`](../../api/internal/schedule/),
[`shopexceptions`](../../api/internal/shopexceptions/) et
[`settings`](../../api/internal/settings/). Les règles consommées au checkout et par le catalogue
se trouvent dans [`orders`](../../api/internal/orders/).

## 2. Inventaire quantitatif

| Domaine | Go production | Tests Go | Handler | Service | Repository |
|---|---:|---:|---:|---:|---:|
| Delivery Days | 4 | 4 | 1 | 1 | 1 |
| Delivery Exceptions | 4 | 3 | 1 | 1 | 1 |
| Company Shop Schedule | 5 | 4 | 1 | 1 | 1 |
| Company Shop Date Exceptions | 4 | 3 | 1 | 1 | 1 |
| Seller Settings | 4 | 4 | 1 | 1 | 1 |
| **Total des cinq packages** | **21** | **18** | **5** | **5** | **5** |

À cela s'ajoutent dans Orders le calcul de delivery, deux loaders partagés, le service d'accès au
Shop, son handler et leurs tests. Les cinq packages exposent 17 routes Admin. Orders expose une
route authentifiée supplémentaire, `GET /shop/company-status`.

Les tables d'autorité sont `store_settings`, `delivery_days`, `delivery_date_exceptions`,
`store_hours`, `company_shop_date_exceptions`, `company_shop_date_exception_ranges` et
`seller_settings`. Les consommateurs écrivent aussi les snapshots dans `orders` et `invoices`; la
gestion du logo peut écrire dans `file_deletion_outbox`.

## 3. Les quatre concepts temporels

### 3.1 Date civile

Une date civile telle que `2026-09-28` désigne une case du calendrier. Elle n'est pas l'instant
`2026-09-28T00:00:00Z`. FoodShop la transporte en Go avec `time.Time`, mais n'utilise que ses
composants année/mois/jour. PostgreSQL la stocke en `DATE` et HTTP l'échange en `YYYY-MM-DD`.

Le service valide la forme canonique avec `time.Parse("2006-01-02", value)` puis vérifie que le
formatage redonne exactement la valeur reçue. Les exceptions de livraison et de Shop utilisent ce
contrat. Une date lue pour le calcul Company est ensuite reconstruite dans le fuseau configuré.

### 3.2 Heure locale

Une heure comme `10:30` indique une position dans une journée, sans date et sans fuseau autonome.
PostgreSQL emploie `TIME WITHOUT TIME ZONE`. Les APIs Admin de planning acceptent `HH:MM`; les
loaders savent lire la précision PostgreSQL jusqu'à la microseconde.

Orders encapsule le cutoff dans `LocalTime`, sous forme d'un nombre privé de microsecondes depuis
minuit. Cette valeur ne devient un instant que lorsqu'elle est comparée à un `logicalNow` converti
dans `store_settings.timezone`.

### 3.3 Timestamp

Un timestamp représente un instant sur la ligne du temps. Go utilise `time.Time` et PostgreSQL
`TIMESTAMPTZ`. Les champs de version `updated_at`, de création et de modification sont sérialisés en
UTC avec `RFC3339Nano`. Ils servent aussi de jetons de concurrence optimiste.

### 3.4 Timezone

Un fuseau donne aux instants une date et une heure locales, avec ses règles de changement d'heure.
Il ne faut jamais remplacer cette règle par un simple décalage UTC fixe.

| Règle | Fuseau | Source |
|---|---|---|
| delivery Individual | `Europe/Zurich` | constante Orders |
| delivery Company | configurable | `store_settings.timezone` |
| ouverture Shop Company | configurable | `store_settings.timezone` |
| date d'émission Invoice | configurable | `store_settings.timezone` |
| timestamps des DTO Admin | UTC | formatage HTTP |

Le code ne suppose donc pas `Europe/Zurich` partout. Il le fixe pour Individual, mais charge le
fuseau global pour Company et pour les factures.

### Tableau récapitulatif

| Concept | Type Go | Type PostgreSQL | HTTP | Sémantique de fuseau |
|---|---|---|---|---|
| date civile | `time.Time` réduit à Y/M/D | `DATE` | `YYYY-MM-DD` | interprétée dans le fuseau de la règle |
| heure locale | chaîne validée ou `orders.LocalTime` | `TIME WITHOUT TIME ZONE` | `HH:MM` | aucun fuseau avant association à une date |
| timestamp | `time.Time` | `TIMESTAMPTZ` | UTC `RFC3339Nano` | instant absolu |
| timezone | `string` puis `*time.Location` | `VARCHAR(100)` | nom IANA | règles locales et DST |

## 4. Quelle horloge utilise le serveur ?

Le checkout reçoit `time.Now` par défaut, mais `NewCheckoutServiceWithClock` permet d'injecter une
horloge dans les tests. `CompanyShopAccessService` possède la même frontière `func() time.Time`.
Chaque requête capture ainsi un instant logique unique au lieu de relire l'horloge pendant le
calcul.

Les repositories d'administration utilisent `NOW()` côté PostgreSQL pour avancer les versions, et
`GREATEST(NOW(), updated_at + INTERVAL '1 microsecond')` garantit une version strictement croissante
même lorsque deux écritures arrivent dans le même tick. Certaines autres opérations, comme la
préparation d'un Replacement décrite dans [SERVER-M](SERVER-M-claims-decisions-outcomes-replacements.md),
lisent également l'heure de la transaction PostgreSQL.

L'horloge injectable rend les frontières exactes, les changements de jour et la DST reproductibles
dans les tests sans modifier l'horloge de la machine.

## 5. Delivery Days

`delivery_days` représente la semaine récurrente globale des livraisons Company. Les jours suivent
ISO-8601 : lundi vaut 1 et dimanche 7. Chaque ligne contient `day_of_week`, `active`, `created_at` et
`updated_at`; la colonne jour est unique et bornée entre 1 et 7.

Le modèle Admin retourne toujours sept jours. Une mise à jour doit fournir les sept valeurs une
seule fois et conserver au moins un jour actif. Le service trie implicitement par numéro ISO.
Samedi et dimanche ne sont pas fermés par nature : leur booléen configuré est l'autorité.

### Routes

| Méthode | Route | Rôle |
|---|---|---|
| `GET` | `/admin/settings/delivery-days` | lire la semaine et sa version |
| `PUT` | `/admin/settings/delivery-days` | remplacer les sept états |

Les deux routes exigent un Admin authentifié; le `PUT` exige aussi la protection CSRF décrite dans
[SERVER-D](SERVER-D-auth-sessions-csrf-permissions.md). Le body strict contient
`expected_version` et `days`.

### Transaction et concurrence

La lecture utilise une transaction `REPEATABLE READ READ ONLY`. La mise à jour :

```text
BEGIN
  → SELECT store_settings ... FOR UPDATE
  → comparer updated_at à expected_version
  → UPDATE les 7 delivery_days via deux tableaux typés
  → vérifier exactement 7 lignes affectées
  → avancer store_settings.updated_at
  → relire le résultat
COMMIT
```

La version est donc `store_settings.updated_at`, partagée avec le Company Shop Schedule. Une
modification du planning Shop invalide aussi un ancien formulaire Delivery Days, et inversement.
Cette granularité protège un snapshot cohérent de la configuration globale.

## 6. Delivery Date Exceptions

Une exception de livraison remplace la règle hebdomadaire pour une date précise :

- `available=true` ouvre la date, même si son weekday est inactif;
- `available=false` ferme la date, même si son weekday est actif.

Le modèle contient un identifiant, `exception_date`, `available`, une raison facultative de 500
caractères Unicode au plus, puis `created_at` et `updated_at`. Une contrainte unique autorise une
seule décision par date. Le service n'impose pas une fenêtre passée/future : toute date civile
canonique dont l'année est au moins 1 est valide.

| Méthode | Route | Réponse |
|---|---|---|
| `GET` | `/admin/settings/delivery-exceptions` | liste triée par date puis ID |
| `POST` | `/admin/settings/delivery-exceptions` | création, `201` |
| `PUT` | `/admin/settings/delivery-exceptions/{id}` | remplacement, `200` |
| `DELETE` | `/admin/settings/delivery-exceptions/{id}` | suppression, `204` |

Create repose sur un `INSERT` atomique. Update et Delete ajoutent
`WHERE updated_at = expected_updated_at`; si aucune ligne ne change, le repository distingue ensuite
une version périmée d'un ID absent. Il n'ouvre pas de transaction explicite autour de cette
distinction. La contrainte unique protège les créations concurrentes et deux updates fondées sur la
même version ne peuvent pas réussir ensemble.

Ces mutations ne changent pas `store_settings.updated_at`. Leur concurrence est indépendante de
celle de Delivery Days et du Schedule.

## 7. Calcul de la date de livraison

La primitive centrale est
[`CalculateCompanyDeliveryDate`](../../api/internal/orders/delivery.go). Le loader partagé
[`LoadDeliveryConfiguration`](../../api/internal/orders/delivery_repository.go) lit, dans cet ordre :

1. le fuseau et le cutoff dans `store_settings`;
2. les sept états de `delivery_days`;
3. les exceptions comprises entre la date locale de départ et l'horizon de recherche.

Checkout appelle ces fonctions dans sa transaction. Une Claim Replacement réutilise le même loader
au moment de sa préparation. La configuration lue est un snapshot étroit, pas un nouvel objet
persisté.

### 7.1 Individual

Pour un client Individual, le résultat est toujours le lendemain civil en `Europe/Zurich`. Le code
utilise `AddDate(0, 0, 1)`, ce qui respecte changements de mois, d'année et d'heure d'été. Il ne
consulte ni Delivery Days, ni exceptions, ni cutoff.

Exemple : à un instant correspondant au 28 septembre 2026 à Zurich, la date planifiée est le 29
septembre 2026, quel que soit son weekday.

### 7.2 Company avant le cutoff

La recherche commence demain. Pour chaque date candidate :

1. une exception présente décide seule;
2. sinon le weekday actif décide;
3. sinon la boucle passe à la date suivante.

Une exception ouverte peut donc sélectionner un jour hebdomadaire fermé, et une exception fermée
peut écarter un jour actif.

### 7.3 Cutoff inclusif

La comparaison réelle est :

```text
heure locale actuelle >= company_order_cutoff
```

Le cutoff et le fuseau sont stockés dans `store_settings` et installés par les migrations/données
initiales. Les APIs Delivery Days et Shop Schedule utilisent leur `updated_at` comme version, mais
ne modifient pas ces deux valeurs. Il n'existe à cette baseline aucune route Admin dédiée pour
changer directement `timezone` ou `company_order_cutoff`.

| Instant local | Traitement |
|---|---|
| une minute avant | recherche normale dès demain |
| exactement au cutoff | traitement après cutoff |
| une minute après | traitement après cutoff |

Après cutoff, l'algorithme cherche d'abord le premier **weekday actif** strictement futur, sans
consulter les exceptions pour cette étape de saut. Il commence ensuite la recherche effective le
jour suivant. À partir de là, chaque exception reprend sa priorité normale sur le weekday.

Exemple : mardi est le premier weekday actif après un lundi au cutoff. Mardi est sauté; la recherche
effective commence mercredi. Une exception ouverte mercredi peut alors choisir mercredi, sinon un
weekday actif ultérieur sera retenu.

Cette nuance explique pourquoi l'ordre exact n'est pas simplement « exceptions puis cutoff » :

```text
logicalNow
  → conversion dans store_settings.timezone
  → date locale + heure locale
  → si cutoff atteint : trouver et sauter le prochain weekday actif
  → parcourir les dates suivantes
       ├─ exception présente : available décide
       └─ sinon : delivery_days décide
  → date civile sélectionnée
```

La boucle est bornée à 3 660 jours, soit dix années de 366 jours. Cette limite empêche une boucle
sans fin face à une configuration pathologique. L'absence de jour actif ou l'absence de résultat
dans l'horizon produit `ErrInvalidDeliveryConfiguration`.

### 7.4 Snapshot dans Order

Checkout persiste le résultat dans `orders.planned_delivery_date`, de type `DATE`. Changer ensuite
Delivery Days ou une exception ne réécrit pas les Orders existantes; les tests d'intégration le
vérifient. Les transitions Admin utilisent cette date historique sans la recalculer. Le lifecycle
est détaillé dans [SERVER-K](SERVER-K-admin-orders-lifecycle-validation.md).

## 8. Company Shop Schedule

Le planning d'ouverture du Shop Company est distinct du calendrier de livraison. À la baseline de
ce chapitre, il est **global**, pas propre à chaque Company. Toutes les Companies principales
partagent `store_hours`, `company_shop_date_exceptions` et le fuseau de `store_settings`.

Le Schedule contient sept jours ISO. Chaque jour possède zéro, une ou plusieurs plages. Zéro plage
signifie fermé. Les heures publiques utilisent `HH:MM` et chaque plage suit `[open, close)` :
l'instant d'ouverture est inclus, l'instant de fermeture exclu.

Les plages :

- doivent être dans la même journée;
- peuvent finir à `24:00`;
- ne peuvent pas commencer à `24:00`;
- doivent avoir `start < end`;
- ne peuvent ni se chevaucher ni se toucher;
- sont triées par heure de début.

Une plage `18:00–02:00` est donc interdite. Pour un jour ouvert de 08:00 à 12:00 puis de 14:00 à
18:00, deux plages sont valides. Le Schedule n'impose pas de maximum explicite de plages par jour,
mais son body HTTP est borné à 64 KiB et PostgreSQL protège chevauchements et adjacences.

| Méthode | Route | Rôle |
|---|---|---|
| `GET` | `/admin/settings/company-shop-schedule` | lire fuseau, version et sept jours |
| `PUT` | `/admin/settings/company-shop-schedule` | remplacer toutes les plages |

La lecture utilise `REPEATABLE READ READ ONLY`. Le `PUT` verrouille `store_settings FOR UPDATE`,
compare la version partagée, supprime toutes les anciennes plages, insère les nouvelles, avance la
version puis relit le résultat dans une seule transaction. Toute erreur restaure l'ancien planning.

## 9. Company Shop Date Exceptions

Une exception datée remplace entièrement le planning hebdomadaire de sa date :

- aucun parent : utiliser les plages hebdomadaires;
- parent avec zéro plage : fermer toute la journée;
- parent avec des plages : utiliser exclusivement ces plages.

Elle peut donc fermer un jour normalement ouvert ou ouvrir un jour normalement fermé. La raison
facultative suit la limite Unicode de 500 caractères. Une date possède au plus un parent, et chaque
exception accepte au maximum 16 plages.

| Méthode | Route | Réponse |
|---|---|---|
| `GET` | `/admin/settings/company-shop-date-exceptions` | agrégats parent/plages |
| `POST` | `/admin/settings/company-shop-date-exceptions` | création, `201` |
| `PUT` | `/admin/settings/company-shop-date-exceptions/{id}` | remplacement atomique, `200` |
| `DELETE` | `/admin/settings/company-shop-date-exceptions/{id}` | suppression en cascade, `204` |

La liste utilise une transaction `REPEATABLE READ READ ONLY` pour ne pas combiner des parents et
des plages provenant de deux versions. Create, Update et Delete ouvrent chacun une transaction.
Update/Delete verrouillent le parent `FOR UPDATE` et comparent `updated_at`. Update remplace toutes
les plages dans la transaction. La clé unique date, la FK `ON DELETE CASCADE` et une exclusion GiST
protègent l'agrégat même sous concurrence.

### Tableau de concurrence

| Ressource | Jeton | Verrou/contrainte | Effet d'une version périmée |
|---|---|---|---|
| Delivery Days | `store_settings.updated_at` | singleton `FOR UPDATE` | `409 stale_delivery_days` |
| Delivery Exceptions | propre `updated_at` | prédicat UPDATE/DELETE + date unique | `409 stale_delivery_exception` |
| Shop Schedule | `store_settings.updated_at` | singleton `FOR UPDATE` | `409 stale_shop_schedule` |
| Shop Exceptions | propre `updated_at` | parent `FOR UPDATE` + date unique | `409 stale_company_shop_exception` |

## 10. Calcul du statut du Shop

Le loader
[`LoadCompanyShopDay`](../../api/internal/orders/company_shop_schedule_repository.go) exécute une
seule requête SQL. Il convertit l'instant en date locale avec `store_settings.timezone`, cherche le
parent d'exception et retourne soit ses plages, soit celles du weekday. La cohérence vient du
snapshot de statement PostgreSQL.

`IsCompanyShopOpenAt` délègue à `schedule.IsOpenAt`. La fonction convertit l'instant dans le fuseau,
calcule les microsecondes depuis minuit et recherche une plage contenant
`start <= current < end`.

`GET /shop/company-status` exige une session. Son contrat réel est étroit :

```json
{
  "open": true,
  "timezone": "Europe/Zurich"
}
```

Il ne retourne ni `until`, ni cutoff, ni prochaine ouverture. Il est destiné au compte principal
Company : `role=USER`, `customer_type=COMPANY`, sans `company_id` fourni. Un contexte invalide donne
`400`; une identité ou Company inactive/non autorisée donne `403`.

### Règle différente pour Main Account et Employee

Le comportement n'est pas identique :

| Identité | Autorisation Company | Planning horaire appliqué ? |
|---|---|---:|
| compte principal Company | Company active + compte actif | oui |
| Employee | permission active vers la Company, comptes actifs | non |
| Individual | aucun contexte Company | non applicable |

`AuthorizeCatalog` laisse un Employee autorisé accéder au catalogue sans lire le Schedule. Checkout
fait également `return nil` avant le calcul horaire lorsque `identity.Role == "EMPLOYEE"`. Cette
exception est un contrat actuel explicite dans le code et les tests; elle ne doit pas être remplacée
par une intuition selon laquelle tous les utilisateurs Company partagent la même règle temporelle.

La Company sélectionnée par l'Employee vient du contexte autorisé, pas d'une identité globale de
l'Employee. Voir [SERVER-F](SERVER-F-users-companies-employees-profile.md).

### Revalidation au checkout

Un affichage `open=true` ne réserve pas l'état. Entre une consultation à 10:00 et un checkout à
10:05, une plage peut se terminer ou un Admin peut modifier le planning. Pour le compte principal
Company, Checkout recharge le jour effectif et recalcule l'ouverture dans sa propre transaction,
avant le pricing et toute écriture Order. S'il est fermé, `ErrCompanyShopClosed` devient HTTP `409`
avec le code `company_shop_closed`. Cette frontière complète [SERVER-J](SERVER-J-checkout-idempotence-creation-commande.md).

## 11. Seller Settings

Les Seller Settings représentent l'identité globale du vendeur FoodShop. Ils ne représentent ni
une Company cliente, ni son planning, ni son adresse de livraison.

| Champ | Obligatoire | Validation principale | Consommateur |
|---|---:|---|---|
| `legal_name` | oui | non vide, max 255 octets côté Go | Invoice/PDF |
| `address` | oui | non vide, max 255 octets | Invoice/PDF |
| `postal_code` | oui | non vide, max 20 octets | Invoice/PDF |
| `locality` | oui | non vide, max 100 octets | Invoice/PDF |
| `country` | oui | non vide, max 100 octets | Invoice/PDF |
| `uid` | non | vide normalisé à `null`, max 50 octets | Invoice/PDF |
| `vat_number` | non | vide normalisé à `null`, max 50 octets | Invoice/PDF |
| `email` | oui | adresse exacte selon `net/mail`, max 255 octets | Invoice/PDF |
| `phone` | oui | non vide, max 50 octets | Invoice/PDF |
| logo path/hash | non | paire cohérente, SHA-256 sur 32 octets | Invoice/PDF et routes logo |
| `updated_at` | oui | version PostgreSQL | Admin concurrency |

Le service enlève les espaces périphériques. Les longueurs du formulaire Seller sont mesurées avec
`len`, donc en octets UTF-8 côté Go; les raisons d'exception, elles, sont comptées en runes Unicode.
Il n'existe aucun champ bancaire ou moyen de paiement dans `SellerSettings` à cette baseline.

### Routes Admin

| Méthode | Route | Rôle |
|---|---|---|
| `GET` | `/admin/settings/seller` | lire l'identité actuelle |
| `PUT` | `/admin/settings/seller` | modifier les champs texte |
| `GET` | `/admin/settings/seller/logo` | servir le logo actuel |
| `PUT` | `/admin/settings/seller/logo` | remplacer le logo |
| `DELETE` | `/admin/settings/seller/logo` | retirer le logo |

Toutes exigent Admin; les mutations exigent CSRF. Le DTO ne révèle ni clé de stockage ni hash : il
retourne `has_logo`, une URL Admin relative lorsque le logo existe, et `updated_at`.

### Concurrence des champs texte

Le `PUT` transporte `expected_updated_at`. Le repository effectue un unique `UPDATE ... WHERE id=1
AND updated_at=$expected`, puis avance la version. Deux écritures issues du même écran donnent un
succès et un `409 stale_seller_settings`. Le singleton est imposé par `id=1`.

La ligne est créée par migration. Si elle manque, la lecture Admin finit actuellement en erreur
technique `500`; l'émission d'Invoice retourne `ErrSellerMissing`. Le système ne fabrique pas une
identité vendeur implicite.

## 12. Logo vendeur, Storage et Outbox

Le remplacement accepte exactement une part multipart nommée `file`, avec un nom sans chemin. La
requête est bornée à 5 MiB plus 64 KiB d'enveloppe; le contenu image lui-même est borné à 5 MiB.
Le service décode réellement le fichier et accepte uniquement PNG ou JPEG, avec au plus 4096 × 4096
et 16 millions de pixels.

```text
multipart strict
  → lire et valider les bytes
  → SHA-256
  → SaveAsset(namespace="seller")
  → clé opaque seller/<aléatoire>.png|.jpg sous STORAGE_ROOT
  → transaction DB : seller_settings FOR UPDATE
  → remplacer path + hash et avancer updated_at
  → éventuellement inscrire l'ancienne clé dans file_deletion_outbox
```

Le fichier est écrit avant la transaction DB. Si la mise à jour DB échoue, le service supprime le
nouveau fichier en compensation. Le logo ancien n'entre dans l'outbox que si aucune Invoice ne
référence sa clé. Une clé snapshotée reste disponible pour l'histoire. Le worker d'outbox effectue
la suppression physique plus tard; cette frontière est détaillée dans
[SERVER-H](SERVER-H-promotions-stock-packaging-storage.md).

Replace/Remove Logo ne reçoivent pas de version attendue. Ils sérialisent la ligne avec `FOR UPDATE`
et appliquent la dernière mutation arrivée. Ils avancent néanmoins `updated_at`, ce qui rend périmé
un formulaire texte chargé avant le changement de logo.

La route GET relit les Settings, ouvre la clé sous `STORAGE_ROOT`, vérifie le type détecté PNG/JPEG
et sert le contenu avec un ETag issu du hash. Une paire logo absente donne `404`; une donnée stockée
incohérente donne une erreur technique.

## 13. Seller Settings vers Invoice et PDF

Au moment d'émettre une Invoice, l'issuer verrouille `seller_settings` et `store_settings` en
`FOR SHARE`, vérifie l'existence et l'intégrité SHA-256 du logo, puis copie les valeurs dans les
colonnes `seller_*` de l'Invoice.

```text
Seller Settings actuels
  │ FOR SHARE + vérification logo
  ▼
Invoice Seller Snapshot immuable
  ├─ API Admin/Client
  ├─ PDF
  └─ logo historique par clé + SHA-256
```

Changer le nom, l'adresse ou le logo après émission ne change donc jamais l'Invoice historique. Le
PDF lit le snapshot Invoice, pas la ligne Seller Settings actuelle. Si le logo actuel manque ou ne
correspond pas au hash au moment de l'émission, l'Invoice n'est pas créée. Les lecteurs, le rendu et
les routes logo historiques sont détaillés dans
[SERVER-L](SERVER-L-invoices-tva-pdf-credit-notes.md).

## 14. Carte des transactions

| Opération | Transaction explicite | Verrou/version |
|---|---:|---|
| Delivery Days GET | oui, read-only repeatable read | snapshot cohérent settings + jours |
| Delivery Days PUT | oui | `store_settings FOR UPDATE`, version partagée |
| Delivery Exception POST | non | INSERT + date unique |
| Delivery Exception PUT/DELETE | non | prédicat `updated_at`; lookup secondaire si échec |
| Shop Schedule GET | oui, read-only repeatable read | snapshot settings + plages |
| Shop Schedule PUT | oui | `store_settings FOR UPDATE`, version partagée |
| Shop Exception GET | oui, read-only repeatable read | parents + enfants cohérents |
| Shop Exception POST | oui | date unique, insert parent + plages |
| Shop Exception PUT/DELETE | oui | parent `FOR UPDATE`, version propre |
| Seller text PUT | requête atomique unique | `WHERE updated_at=expected` |
| Seller logo PUT/DELETE | oui pour DB | `seller_settings FOR UPDATE` + outbox |
| Shop status | non | un snapshot de statement SQL |
| Checkout | oui | recharge les règles et persiste la date Order |

## 15. Tables et migrations structurantes

| Table | Rôle |
|---|---|
| `store_settings` | singleton : timezone, cutoff et version partagée |
| `delivery_days` | sept décisions hebdomadaires de livraison |
| `delivery_date_exceptions` | override global par date |
| `store_hours` | plages hebdomadaires globales du Shop Company |
| `company_shop_date_exceptions` | parent d'override Shop par date |
| `company_shop_date_exception_ranges` | plages effectives de l'override |
| `seller_settings` | singleton de l'identité vendeur actuelle |
| `orders` | snapshot `planned_delivery_date` |
| `invoices` | snapshot `seller_*` et logo historique |
| `file_deletion_outbox` | suppression asynchrone d'une ancienne clé non historique |

| Migration | Apport |
|---|---|
| [`019_store_settings.sql`](../../api/migrations/019_store_settings.sql) | timezone et cutoff |
| [`020_delivery_days.sql`](../../api/migrations/020_delivery_days.sql) | semaine de livraison |
| [`021_store_hours.sql`](../../api/migrations/021_store_hours.sql) | premier planning Shop |
| [`031_seed_initial_data.sql`](../../api/migrations/031_seed_initial_data.sql) | configuration initiale |
| [`048_enforce_single_store_settings.sql`](../../api/migrations/048_enforce_single_store_settings.sql) | singleton settings |
| [`052_add_seller_settings_and_invoice_snapshot.sql`](../../api/migrations/052_add_seller_settings_and_invoice_snapshot.sql) | vendeur + snapshot Invoice |
| [`056_store_hours_multi_ranges.sql`](../../api/migrations/056_store_hours_multi_ranges.sql) | plages multiples |
| [`057_create_delivery_date_exceptions.sql`](../../api/migrations/057_create_delivery_date_exceptions.sql) | exceptions de livraison |
| [`058_drop_legacy_store_exceptions.sql`](../../api/migrations/058_drop_legacy_store_exceptions.sql) | retrait de l'ancien modèle |
| [`059_create_company_shop_date_exceptions.sql`](../../api/migrations/059_create_company_shop_date_exceptions.sql) | exceptions Shop agrégées |

## 16. Erreurs publiques principales

| Situation | Réponse |
|---|---|
| date, weekday, heure, plage ou JSON invalide | `400 invalid_request` |
| body trop grand | `413 payload_too_large` |
| mauvais Content-Type | `415 unsupported_media_type` |
| version Delivery Days périmée | `409 stale_delivery_days` |
| date Delivery Exception dupliquée | `409 delivery_exception_date_exists` |
| version Delivery Exception périmée | `409 stale_delivery_exception` |
| version Shop Schedule périmée | `409 stale_shop_schedule` |
| date Shop Exception dupliquée | `409 company_shop_exception_date_exists` |
| version Shop Exception périmée | `409 stale_company_shop_exception` |
| exception absente | `404 not_found` |
| contexte Company non applicable/requis | `400` avec code dédié |
| accès Company refusé | `403 forbidden` |
| Shop fermé au checkout | `409 company_shop_closed` |
| Seller Settings invalides | `422 invalid_seller_settings` |
| version Seller périmée | `409 stale_seller_settings` |
| logo Admin absent | `404 not_found` |
| Settings manquants/incohérence DB | `500` neutre, ou erreur technique interne au workflow |

## 17. Ce que vérifient les tests

### Delivery Days et exceptions

Les tests couvrent la semaine complète, l'ordre ISO, au moins un jour actif, le JSON strict, la
version partagée et deux updates concurrentes. Les intégrations vérifient l'atomicité et que les
autres colonnes de `store_settings` restent inchangées. Les exceptions testent date canonique,
raison Unicode, unicité par date, stale/not found, concurrence et invariance de la configuration
globale.

### Calcul Delivery Date

Les tests Orders couvrent : lendemain Individual à Zurich, strict futur Company, avant/au/après
cutoff, samedi/dimanche selon configuration, exception ouverte et fermée, priorité des exceptions,
DST, horizon invalide et conservation des dates déjà snapshotées dans les Orders.

### Schedule et Shop Exceptions

Les tests vérifient plusieurs plages, jour fermé, ordre, chevauchement, adjacency, `24:00`, bornes
`[start,end)`, weekend, fuseau et DST. Les intégrations Shop Exception couvrent création/update/
delete atomiques, contraintes parent-enfants, dates dupliquées, concurrence et priorité totale de
l'exception sur la semaine.

Les tests d'accès montrent explicitement la différence Main Account/Employee : le compte principal
est bloqué hors horaires; l'Employee autorisé passe sans lecture Schedule. Ils vérifient également
le refus avant toute lecture horaire pour un Employee sans permission.

### Seller Settings

Les tests couvrent normalisation, champs obligatoires et optionnels, email, JSON strict, version
concurrente, upload multipart, PNG/JPEG, taille et contenu, hash, clés opaques, compensation après
échec DB, remplacement/retrait avec outbox et absence de création d'Invoice par l'administration.
Les tests Invoices couvrent ensuite snapshot, logo intact/altéré et rendu PDF.

## 18. Cas pédagogiques

### Individual

Un Individual checkout le 28 septembre 2026 à 23:30, heure de Zurich. Le service construit la date
locale, ajoute un jour civil et persiste `2026-09-29`. Le cutoff et les calendriers Company ne sont
pas lus.

### Company une minute avant le cutoff

Supposons un cutoff à 10:00 et mardi actif. Lundi à 09:59, la recherche commence mardi. Sans
exception mardi, la date est mardi.

### Company exactement au cutoff

Lundi à 10:00 satisfait `now >= cutoff`. Le premier weekday actif, mardi, est sauté. La recherche
reprend mercredi; une exception ouverte mercredi peut le sélectionner, sinon elle continue.

### Exception fermée

Mercredi est normalement actif mais possède `available=false`. La boucle ignore mercredi et teste
jeudi. L'Order créée auparavant pour mercredi n'est pas réécrite.

### Exception ouverte

Dimanche est inactif mais possède `available=true`. Si dimanche est dans la portion effective de la
recherche, il peut devenir la date de livraison.

### Statut Shop

Un Employee sélectionne Company A à 14:30. Le backend valide sa permission et l'activité de la
Company et des comptes, puis l'autorise sans lire le planning. Pour le compte principal de Company
A, le backend chargerait les plages globales de cette date, appliquerait l'exception éventuelle et
testerait 14:30 dans `[start,end)`.

### Changement de Schedule

Un compte principal voit le Shop ouvert, puis un Admin ferme la plage avant Checkout. La vue
précédente n'est qu'une information. Checkout recharge le jour effectif et refuse la commande avant
pricing et écriture.

### Changement du vendeur

Une Invoice contient le nom et le logo A. L'Admin configure ensuite le nom et le logo B. Les futures
Invoices prennent B; l'ancienne continue à lire A dans son snapshot.

### Remplacement du logo

Le service sauvegarde une nouvelle clé opaque, verrouille Seller Settings, remplace la paire
clé/hash et place l'ancienne clé dans l'outbox seulement si aucune Invoice ne la référence. Une
ancienne Invoice conserve donc un fichier vérifiable par SHA-256.

## 19. Diagrammes complets

### Delivery

```text
logicalNow
  ├─ Individual
  │    └─ Europe/Zurich → lendemain civil
  │
  └─ Company
       ├─ store_settings.timezone + cutoff
       ├─ delivery_days
       ├─ si cutoff atteint : saut du prochain weekday actif
       └─ recherche effective
            ├─ delivery exception présente → available décide
            └─ sinon → weekday actif décide
                 ↓
          orders.planned_delivery_date (snapshot DATE)
```

### Shop Company

```text
session
  → identité et contexte Company autorisés
       ├─ Employee autorisé → accès sans décision horaire
       └─ Main Account Company
            → logicalNow dans store_settings.timezone
            → date locale
            → exception datée ?
                 ├─ oui : plages exceptionnelles, zéro = fermé
                 └─ non : plages hebdomadaires
            → current dans [start,end) ?
            → OPEN/CLOSED
            → Checkout refait la même décision
```

### Seller Settings

```text
Admin Seller Settings actuels
  ├─ champs texte avec expected_updated_at
  └─ logo dans STORAGE_ROOT + path/hash en DB
           │
           ├─ remplacement → outbox si aucune Invoice ne référence l'ancien
           └─ émission Invoice
                  → snapshot seller_* + logo path/hash
                         ├─ API Invoice
                         └─ PDF historique
```

## 20. Priorités et frontières

| Domaine | Règle régulière | Exception | Temps courant | Résultat |
|---|---|---|---|---|
| Delivery Company avant cutoff | weekday | remplace le weekday | départ demain | prochaine date disponible |
| Delivery Company au/après cutoff | saute d'abord un weekday actif | prioritaire ensuite | comparaison `>=` | date après le saut |
| Shop Main Account | plages weekday | remplace toutes les plages | appartenance `[start,end)` | ouvert/fermé |
| Shop Employee | aucune décision horaire | non lue | non lu | accès selon permission |

| Setting | Portée | Consommateur | Concurrence |
|---|---|---|---|
| timezone/cutoff | global | Delivery, Shop, Invoice | singleton DB |
| Delivery Days | global Company | Checkout/Replacement | version partagée settings |
| Delivery Exception | globale | Checkout/Replacement | version par ligne |
| Shop Schedule | global Company | Catalogue/Checkout Main | version partagée settings |
| Shop Exception | globale | Catalogue/Checkout Main | version par agrégat |
| Seller Settings | vendeur global | Invoice/PDF | version propre |
| Company/Employee permission | par relation | accès contexte Company | état courant en DB |

## 21. Pièges fréquents

1. Une date civile n'est pas un timestamp UTC à minuit.
2. `HH:MM` n'est pas un instant tant qu'une date et un fuseau ne lui sont pas associés.
3. Delivery Days et Shop Schedule répondent à deux questions différentes.
4. Delivery Exception et Shop Exception utilisent des tables et des effets différents.
5. Seller Settings décrivent FoodShop, pas une Company cliente.
6. Le Shop Schedule est global à cette baseline, malgré son nom Company.
7. L'Employee autorisé n'est actuellement pas soumis au planning horaire.
8. `open=true` dans le frontend ne garantit pas que Checkout acceptera plus tard.
9. La frontière exacte du cutoff est inclusive et ne doit pas être devinée.
10. Un weekend n'est pas fermé automatiquement; sa configuration décide.
11. Une exception de livraison peut ouvrir un weekday fermé.
12. Une exception Shop avec zéro plage ferme la journée.
13. Une plage ne traverse jamais minuit; `24:00` n'est admis qu'en fin.
14. Les Settings actuels ne remplacent jamais le snapshot d'une Invoice.
15. Le fichier logo et la ligne Seller Settings sont deux ressources coordonnées, pas une seule.

## 22. Exercices corrigés

### Exercice 1 — Classer une valeur

**Question.** `2026-12-25` est-il un instant ?

**Correction.** Non. C'est une date civile sans heure ni fuseau.

### Exercice 2 — Interpréter `10:00`

**Question.** Peut-on convertir `10:00` en UTC sans autre information ?

**Correction.** Non. Il faut une date et un fuseau.

### Exercice 3 — Numéro de weekday

**Question.** Quel numéro représente dimanche ?

**Correction.** 7, selon ISO-8601; lundi vaut 1.

### Exercice 4 — Valider une semaine Delivery

**Question.** Sept jours tous inactifs sont-ils valides ?

**Correction.** Non. Le service exige au moins un jour actif.

### Exercice 5 — Appliquer une exception ouverte

**Question.** Vendredi est inactif mais possède `available=true`.

**Correction.** Vendredi est disponible lorsque la recherche effective l'atteint.

### Exercice 6 — Appliquer une exception fermée

**Question.** Mardi est actif mais possède `available=false`.

**Correction.** Mardi est écarté et la recherche continue.

### Exercice 7 — Tester le cutoff

**Question.** `now` est exactement égal au cutoff. Est-on avant cutoff ?

**Correction.** Non. La condition `>=` applique le traitement après cutoff.

### Exercice 8 — Conserver une ancienne Order

**Question.** Un Admin ferme demain après qu'une Order a déjà reçu cette date.

**Correction.** L'Order garde son snapshot; seules les nouvelles décisions utilisent la nouvelle
configuration.

### Exercice 9 — Lire une plage

**Question.** Une plage `08:00–12:00` est-elle ouverte à 12:00 ?

**Correction.** Non. La fin est exclusive.

### Exercice 10 — Fermer par exception

**Question.** Comment une Shop Exception ferme-t-elle toute la journée ?

**Correction.** Le parent existe avec zéro plage enfant.

### Exercice 11 — Ouvrir par exception

**Question.** Une date sans plage hebdomadaire reçoit une exception `09:00–11:00`.

**Correction.** Elle est ouverte seulement sur cette plage.

### Exercice 12 — Comparer Main et Employee

**Question.** Un Employee autorisé est-il bloqué par un Schedule fermé ?

**Correction.** Non dans le contrat actuel; sa permission est vérifiée mais le Schedule n'est pas
lu.

### Exercice 13 — Résoudre un conflit partagé

**Question.** Un formulaire Delivery Days reste ouvert pendant une modification du Schedule.

**Correction.** Son ancienne version `store_settings.updated_at` devient périmée; le PUT retourne
`409`.

### Exercice 14 — Remplacer un logo historique

**Question.** L'ancien logo est référencé par une Invoice. Entre-t-il dans l'outbox ?

**Correction.** Non. Sa clé doit rester disponible pour le document historique.

### Exercice 15 — Modifier le vendeur

**Question.** Changer l'adresse actuelle modifie-t-il un PDF déjà fondé sur une Invoice ?

**Correction.** Non. Le PDF lit le snapshot Seller de l'Invoice.

## 23. Quiz expliqué

1. **Quel type SQL stocke une date de livraison ?** `DATE`, car elle n'est pas un instant.
2. **Quel type SQL stocke une heure de planning ?** `TIME WITHOUT TIME ZONE`.
3. **Où est le cutoff ?** Dans le singleton `store_settings`.
4. **Le cutoff concerne-t-il Individual ?** Non, seulement le calcul Company.
5. **Exactement au cutoff, quelle branche s'applique ?** La branche après cutoff grâce à `>=`.
6. **Les exceptions priment-elles sur les weekdays ?** Oui pendant la recherche effective.
7. **Combien de jours l'algorithme peut-il chercher ?** 3 660 au maximum.
8. **Le planning Shop est-il par Company ?** Non, il est global à cette baseline.
9. **Une journée peut-elle avoir plusieurs plages ?** Oui.
10. **Deux plages peuvent-elles se toucher à 12:00 ?** Non; elles doivent être fusionnées ou
    séparées.
11. **Que renvoie company-status ?** Seulement `open` et `timezone`.
12. **Checkout fait-il confiance au statut précédemment affiché ?** Non, il recalcule.
13. **Quelle version partagent Delivery Days et Schedule ?** `store_settings.updated_at`.
14. **Le hash du logo est-il exposé par l'API Settings ?** Non.
15. **Pourquoi conserver une ancienne clé logo ?** Une Invoice peut la référencer avec son hash.

## 24. Travaux pratiques guidés

### TP 1 — Suivre une Delivery Date Company

1. Ouvrez [`delivery_repository.go`](../../api/internal/orders/delivery_repository.go).
2. Relevez l'ordre des trois lectures SQL.
3. Construisez un calendrier avec mardi et jeudi actifs.
4. Dans [`delivery.go`](../../api/internal/orders/delivery.go), suivez un lundi avant cutoff, au
   cutoff, puis après cutoff.
5. Ajoutez une exception fermée jeudi et une exception ouverte vendredi.
6. Vérifiez la priorité et notez la date civile finale.
7. Retrouvez le test correspondant dans `delivery_test.go`.

### TP 2 — Suivre le statut Shop avec exception

1. Partez de `GET /shop/company-status` dans le routeur.
2. Suivez `CompanyShopAccessService.Status` et l'autorisation Main Account.
3. Dans `LoadCompanyShopDay`, observez comment l'existence du parent empêche le fallback weekly.
4. Essayez mentalement zéro plage, une plage et aucune exception.
5. Vérifiez les bornes dans `schedule.IsOpenAt`.
6. Comparez ensuite `AuthorizeCatalog` pour un Employee et expliquez l'absence de lecture Schedule.

### TP 3 — Suivre Seller Settings vers Invoice

1. Lisez `settings.Service.Update` et le prédicat de version du repository.
2. Suivez `ReplaceLogo` depuis le multipart jusqu'à `seller/<clé opaque>`.
3. Repérez la compensation si la DB échoue.
4. Dans `invoices.Issuer`, trouvez le `FOR SHARE`, la vérification SHA-256 et l'INSERT des colonnes
   `seller_*`.
5. Modifiez mentalement les Settings après commit de l'Invoice.
6. Vérifiez dans le reader et le PDF renderer que le snapshot Invoice reste la source.

## 25. Références et suite

Ce chapitre complète :

- [SERVER-D — Authentification, sessions, CSRF et permissions](SERVER-D-auth-sessions-csrf-permissions.md) ;
- [SERVER-F — Users, Companies, Employees et Profile](SERVER-F-users-companies-employees-profile.md) ;
- [SERVER-H — Promotions, Stock, Packaging et Storage](SERVER-H-promotions-stock-packaging-storage.md) ;
- [SERVER-J — Checkout et idempotence](SERVER-J-checkout-idempotence-creation-commande.md) ;
- [SERVER-K — Lifecycle Admin Orders](SERVER-K-admin-orders-lifecycle-validation.md) ;
- [SERVER-L — Invoices, PDF et Credit Notes](SERVER-L-invoices-tva-pdf-credit-notes.md).

La prochaine étape est **SERVER-O — Communication, observabilité et exploitation**.
