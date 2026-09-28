# SERVER-H — Promotions, Stock, Packaging, Storage et File Deletion

## Objectif

Ce chapitre décrit cinq sous-systèmes du serveur FoodShop au commit
`19e3c8abdf85dfdfd39bad0c1a7131527210b37c`. Ils se croisent dans le catalogue,
les commandes et les fichiers, mais chacun possède sa propre autorité :

```text
Publication ── Promotion ── prix effectif
Product ────── Stock ────── Stock Movements
Company ────── Packaging ── Packaging Movements
Product/Invoice ── clé ──── STORAGE_ROOT
ancienne clé ───── Outbox ─ Worker ─ suppression physique
```

Le chapitre indique où interviennent le prix normal, le prix promotionnel, la quantité et le
stock. Les représentations exactes de `Quantity`, `ExactAmount`, `big.Int`, la TVA et les arrondis
seront étudiées dans SERVER-I.

## 1. Inventaire quantitatif

Le comptage porte sur les fichiers `.go` directement présents dans chaque package. Un fichier
peut réunir plusieurs responsabilités ; la colonne « service » suit les fichiers et types de
service nommés, pas toutes les fonctions métier.

| Package | Production | Tests | Handlers | Services | Repositories | Endpoints | Workers |
|---|---:|---:|---:|---:|---:|---:|---:|
| `promotions` | 10 | 8 | 2 | 2 | 3 | 7 | 0 |
| `stock` | 9 | 9 | 3 | 1 | 2 | 3 | 0 |
| `packaging` | 6 | 5 | 2 | 1 | 2 | 4 | 0 |
| `storage` | 2 | 2 | 0 | 0 | 0 | 0 | 0 |
| `filedeletion` | 2 | 2 | 0 | 0 | 1 | 0 | 1 |
| **Total** | **29** | **26** | **7** | **4** | **8** | **14** | **1** |

Sources principales :

- [`api/internal/promotions`](../../api/internal/promotions)
- [`api/internal/stock`](../../api/internal/stock)
- [`api/internal/packaging`](../../api/internal/packaging)
- [`api/internal/storage`](../../api/internal/storage)
- [`api/internal/filedeletion`](../../api/internal/filedeletion)
- [`api/internal/http/router.go`](../../api/internal/http/router.go)

## 2. Carte générale

```text
Product
├── Publication INDIVIDUAL ou COMPANY
│   └── Promotion propre à cette publication
├── Stock courant global
│   └── Stock Movements historiques
└── image_path
    └── fichier sous STORAGE_ROOT

Company
└── Packaging ledger
    ├── Packaging Types
    └── Packaging Movements
```

Une publication configure la vente d'un Product dans une audience. Le Stock reste global au
Product. Le Packaging présenté ici est un compte d'emballages d'une Company ; il ne décrit pas
le conditionnement commercial d'un Product.

## 3. Promotion : le concept

Le prix normal appartient à `catalog_product_publications.price_cents`. Une Promotion est une
règle séparée, facultative, qui peut remplacer ce prix au moment d'une projection ou d'un
pricing. Désactiver ou faire expirer la Promotion ne modifie donc pas le prix de publication.

## 4. Modèle Promotion

Le runtime moderne lit `catalog_product_promotions`. Une ligne contient un ID, la publication,
un prix promotionnel en centimes, un seuil minimal facultatif, deux bornes temporelles
facultatives, `active`, `created_at` et `updated_at`. Le modèle Go `Promotion` projette le lien
vers le Product pour être consommé par le Catalogue et Orders ; l'audience est retrouvée par la
publication, pas recopiée dans la Promotion.

La table historique `product_promotions` existe encore pour les routes legacy par Product. Les
routes Admin modernes utilisent la promotion de publication.

## 5. Promotion et audience

```text
Product P42
├── publication INDIVIDUAL ── 0 ou 1 promotion
└── publication COMPANY ───── 0 ou 1 promotion
```

La contrainte unique sur `publication_id` interdit deux promotions simultanées pour la même
publication. Le paramètre `customer_type` des routes Admin sélectionne l'audience ; son absence
vaut `INDIVIDUAL`. Le repository joint publication et Promotion, ce qui empêche de modifier une
promotion COMPANY par une requête INDIVIDUAL.

## 6. Représentation du prix promotionnel

PostgreSQL et Go utilisent un entier 32 bits de centimes (`INTEGER`, `int32`). Le JSON Admin
utilise également un nombre entier sous `promotional_price_net_cents`. Le prix doit être positif
et strictement inférieur au prix normal de la publication. Aucun `float` ne participe à cette
sélection.

## 7. Minimum quantity

`minimum_quantity` est un `INTEGER` PostgreSQL, un `*int32` en Go et un entier ou `null` en JSON.
`NULL` désigne une promotion standard. Une valeur positive désigne un nombre minimal de
conditionnements PACKAGE_V2. `MeetsMinimumCount` effectue la comparaison inclusive : au seuil,
la promotion s'applique à toute la quantité ; en dessous, le prix normal reste choisi.

## 8. Période Promotion

`starts_at` et `ends_at` sont des `TIMESTAMPTZ` nullables. Les comparaisons portent donc sur des
instants, y compris si les textes d'entrée utilisent des offsets différents.

| Borne | Règle |
|---|---|
| `starts_at = NULL` | pas de borne de début |
| `ends_at = NULL` | pas de borne de fin |
| début présent | inclusif : effective lorsque `now >= starts_at` |
| fin présente | exclusif : non effective lorsque `now >= ends_at` |
| deux bornes | `ends_at` doit être strictement après `starts_at` |

Les réponses formatent les instants en UTC RFC3339Nano.

## 9. Active et effective

`active` est une décision administrative persistée. `effective` est une projection calculée à
un instant donné ; elle n'est jamais stockée.

| Product/publication | Promotion active | Dates | Quantité | Effective |
|---|---:|---|---|---:|
| inactive | oui | valides | seuil atteint | non |
| active | non | valides | seuil atteint | non |
| active | oui | avant début ou à/après fin | seuil atteint | non |
| active | oui | dans la période | sous le seuil | non |
| active | oui | dans la période | seuil atteint, ou aucun seuil | oui |

Le prix promotionnel invalide ou non inférieur au prix normal provoque aussi un retour défensif
au prix normal.

## 10. `EffectivePriceForQuantity`

[`pricing.go`](../../api/internal/promotions/pricing.go) expose une fonction pure :

```text
prix normal + état Product + Promotion + Quantity + instant logique
  → prix choisi + promotion_applied
```

Elle ne lit ni PostgreSQL ni l'horloge globale. L'appelant fournit `now`, ce qui garantit une
décision cohérente pour toutes les lignes d'une opération. `EffectivePrice`, sans quantité,
n'applique jamais une promotion à seuil.

## 11. Consommateurs du prix effectif

| Consommateur | Pourquoi |
|---|---|
| Catalogue | afficher le prix effectif standard et projeter l'offre à seuil |
| validation du panier | recalculer l'offre pour la quantité demandée |
| Checkout | créer les snapshots Order avec le prix autoritaire |
| édition Admin d'une Order PENDING | repricer les lignes modifiées ou ajoutées |
| validation Admin finale | repricer strictement avant les écritures terminales |

Ces chemins convergent sur les primitives Promotions ; ils ne font pas confiance à un prix reçu
du navigateur.

## 12. Routes Admin Promotions

| Méthode et route | Rôle |
|---|---|
| `GET /admin/promotions` | liste des publications, avec ou sans Promotion |
| `POST /admin/promotions` | création pour une publication/audience |
| `PATCH /admin/promotions/{id}` | remplacement des propriétés modifiables |
| `POST /admin/promotions/{id}/disable` | passe `active` à `false` |
| `GET /admin/products/{id}/promotion` | lecture legacy par Product |
| `PUT /admin/products/{id}/promotion` | upsert legacy par Product |
| `DELETE /admin/products/{id}/promotion` | suppression legacy par Product |

Les mutations passent par authentification de mutation, CSRF et rôle Admin dans le routeur.

## 13. Création d'une Promotion

```text
HTTP strict
  → audience + Product ID + prix + seuil + dates + active
  → AdminService valide la forme
  → BEGIN
  → SELECT publication ... FOR UPDATE
  → compare prix promotionnel < prix normal
  → INSERT catalog_product_promotions
  → COMMIT
  → DTO 201
```

Le body est limité à 16 KiB, doit être un objet JSON UTF-8 et refuse propriétés inconnues,
doublons et document trailing.

## 14. Mise à jour d'une Promotion

Le Product et l'audience restent immuables. Le repository verrouille en même temps la
publication et la Promotion avec `FOR UPDATE`, relit le prix normal, conserve le seuil si le
champ PATCH est absent, puis met à jour prix, seuil, période, état et timestamp. Un `null`
explicite retire le seuil.

## 15. Disable et delete

Le contrat moderne possède `disable`, qui conserve la ligne et son historique de configuration.
Il n'expose pas de DELETE Admin par ID. Le DELETE présent est la route legacy par Product ; il
supprime sa ligne `product_promotions` et reste idempotent si le Product existe sans Promotion.

## 16. Concurrence Promotion

Les DTO n'exposent ni version ni `expected_updated_at`. La concurrence est arbitrée par les
verrous PostgreSQL et les contraintes, donc le dernier update sérialisé peut gagner. Les
timestamps servent à l'affichage et au tri, pas à un contrôle optimiste HTTP.

## 17. Locks de pricing

Orders verrouille d'abord Products/publications par ID, puis les catégories fiscales et les
Promotions. La Promotion est lue `FOR SHARE` avant de produire les snapshots. Une mutation de
Promotion ne peut ainsi changer la règle au milieu du pricing transactionnel. Les Stocks sont
ensuite verrouillés `FOR UPDATE`, toujours dans un ordre d'IDs stable.

## 18. Contraintes Promotion

- une Promotion au plus par publication ;
- FK publication avec suppression en cascade ;
- prix promotionnel strictement positif ;
- fin strictement postérieure au début lorsque les deux existent ;
- seuil `NULL` ou strictement positif ;
- triggers maintenant prix promotionnel strictement inférieur au prix normal ;
- verrouillage de la publication dans les triggers pour rendre cette comparaison sûre.

## 19. Tests Promotion

Les tests purs couvrent états, bornes inclusives/exclusives, offsets temporels, seuil inclusif et
données défensivement invalides. Les tests Handler couvrent JSON strict, audience, DTO et erreurs.
Les tests PostgreSQL couvrent création, mise à jour, désactivation, isolation d'audience,
contraintes de prix et concurrence avec une modification du prix normal.

## 20. Stock : le concept

```text
Product       ce qui est vendu
stocks        quantité disponible maintenant
movements     journal expliquant les changements
```

Le journal ne remplace pas l'état courant et `stocks.quantity` n'est pas recalculé à chaque
lecture depuis les mouvements.

## 21. Modèle Stock

`stocks` contient un ID, un `product_id` unique, `quantity NUMERIC(12,3)` non négative et
`updated_at`. Le seuil appartient au Product sous `minimum_stock`; il n'est pas dupliqué dans la
table Stock. L'API les projette ensemble avec l'unité et le booléen `critical`.

## 22. Unité du Stock

Le Stock emploie la même unité vendue que le Product. Pour PACKAGE_V2, PIECE, COLIS, BOUTEILLE et
KG représentent tous un nombre de conditionnements. Pour KG, `weight_kg` influence le prix de la
ligne, pas le nombre de conditionnements retirés du Stock. Le stockage `NUMERIC(12,3)` conserve la
compatibilité historique ; SERVER-I détaillera sa représentation en milli-unités.

## 23. Stock courant

La ligne `stocks` est l'autorité opérationnelle. Une ligne absente est distincte d'une ligne à
zéro dans Checkout. La création Product moderne initialise un Stock à zéro ; le code de lecture
reste néanmoins défensif face aux données plus anciennes ou incohérentes.

## 24. Seuil et état critique

`minimum_stock` est un seuil d'alerte, jamais une réservation. L'unique prédicat partagé entre
Dashboard et liste Admin est :

```text
Product actif ET (Stock absent OU quantity <= minimum_stock)
```

La décision est calculée dans la projection SQL. Le Dashboard et la page Stock ne peuvent donc
pas diverger sur la définition de « critique ».

## 25. Routes Admin Stock

| Méthode et route | Rôle |
|---|---|
| `GET /admin/stock` | liste paginée, recherche, filtre `critical=true` |
| `POST /admin/stock/{productID}/adjust` | ajuste l'état courant |
| `GET /admin/stock/movements` | historique paginé et filtrable |

Il n'existe pas de route de détail Stock séparée.

## 26. Ajustement Stock

La requête contient exactement `quantity`, `expected_quantity` et `movement_type`. Les motifs
manuels permis sont `RECEIPT`, `ADJUSTMENT`, `LOSS` et `RETURN`.

```text
Admin request
  → parse Quantity exacte
  → BEGIN
  → Product actif FOR UPDATE
  → Stock FOR UPDATE, s'il existe
  → compare expected_quantity
  → vérifie le sens du motif
  → UPDATE/INSERT stocks
  → INSERT stock_movements
  → relit la projection
  → COMMIT
```

`RECEIPT` et `RETURN` exigent une hausse, `LOSS` une baisse, `ADJUSTMENT` toute différence non
nulle.

## 27. Expected quantity

`expected_quantity` implémente une concurrence optimiste explicite. Si l'Admin a vu 10, qu'une
autre transaction passe à 8, puis qu'il soumet une correction fondée sur 10, le repository
retourne `ErrStockConflict` et l'HTTP répond 409. Pour créer une ligne Stock absente, la valeur
attendue doit être `null`.

## 28. Atomicité et locks Stock

Le Product actif puis la ligne Stock sont verrouillés `FOR UPDATE`. L'état courant et le
mouvement sont écrits dans la même transaction. Un échec d'insertion du mouvement rollbacke donc
aussi le nouveau Stock ; un autre ajustement ne peut pas intercaler sa lecture.

## 29. Stock Movement

Une ligne conserve : ID, Product éventuellement encore présent, snapshots référence/nom, type,
amplitude positive, quantité avant, quantité après, raison facultative, acteur facultatif,
timestamp et, selon le type, Order Item ou Replacement. Les snapshots gardent le journal lisible
après suppression du Product.

## 30. Types de mouvements

| Type | Sens | Producteur principal |
|---|---|---|
| `RECEIPT` | entrée manuelle | ajustement Admin |
| `SALE` | sortie vendue | validation Admin Order |
| `ADJUSTMENT` | correction libre non nulle | ajustement Admin |
| `LOSS` | sortie pour perte | ajustement Admin |
| `RETURN` | entrée retournée | ajustement Admin |
| `REPLACEMENT` | sortie de remplacement | préparation Claim Replacement |

`quantity` représente l'amplitude positive ; `quantity_before` et `quantity_after` rendent le
sens visible.

## 31. Mouvement SALE

Lors de la validation Admin d'une Order, le repository revérifie et décrémente le Stock, puis
insère un `SALE` lié à l'Order Item. Le statut, les snapshots financiers, les mouvements et
l'Invoice participent à la même transaction. SERVER-K approfondira ce workflow.

## 32. Mouvement REPLACEMENT

La préparation d'un Replacement verrouille et consomme le Stock puis crée un mouvement
`REPLACEMENT` lié de façon unique au Replacement. Une insuffisance rollbacke la préparation.
SERVER-M détaillera le cycle Claims/Replacement.

## 33. Historique Stock

`GET /admin/stock/movements` utilise page/limit avec offset, tri `created_at DESC, id DESC`, et
accepte les filtres `type`, `product_id` et `q`. La recherche porte littéralement sur les
snapshots référence et nom ; `%`, `_` et `\` sont échappés. Le DTO ajoute l'acteur et l'Order
lorsque leurs relations existent.

## 34. Checkout et validation Admin

```text
Checkout
  → verrouille et contrôle disponibilité
  → crée une Order PENDING
  → ne décrémente pas le Stock

Validation Admin
  → reverrouille et reprice
  → revérifie disponibilité
  → décrémente le Stock
  → insère SALE
```

La disponibilité vue au Checkout n'est donc pas une réservation.

## 35. Course de Stock

Deux utilisateurs peuvent voir la même quantité. Le résultat garanti est celui de la transaction
backend qui acquiert les verrous. La seconde validation voit le Stock produit par la première et
réussit ou échoue selon la quantité restante.

## 36. Stock et Catalogue

Le Catalogue expose `available` à partir de `stock.quantity > 0`; la validation panier compare
ensuite la quantité demandée. Cette projection améliore l'interface, mais seule une transaction
Orders peut décider définitivement.

## 37. Stock et suppression Product

`stocks` est supprimé en cascade avec le Product. Les mouvements conservent leurs snapshots et
leur `product_id` peut devenir `NULL`. En revanche, `pending_order_products` interdit de supprimer
un Product encore requis par une Order PENDING.

## 38. Packaging : deux concepts distincts

| Product Package V2 | Company Packaging |
|---|---|
| conditionnement du produit vendu | emballage consigné suivi pour une Company |
| quantité du panier | ledger de mouvements |
| `unit`, `weight_kg`, snapshots de ligne | `packaging_types`, `packaging_movements` |
| intervient dans le pricing | valeur unitaire informative, hors totaux commerciaux |

## 39. Packaging Types

Un type contient ID, nom, valeur unitaire en centimes, état actif et ordre métier. Les types
actifs sont listés par `sort_order, id`. Nom sans espace périphérique, nom unique sans casse,
ordre positif unique et valeur non négative sont protégés en base.

## 40. Balance Company

Il n'existe pas de table de solde. La projection calcule :

```text
SUM(packaging_movements.quantity_delta)
par Company et Packaging Type
```

Les types actifs sans mouvement apparaissent à zéro. Un type inactif reste visible s'il possède
un historique, même lorsque sa somme revient à zéro.

## 41. Packaging Movements et ledger

Chaque mouvement contient Company, type, `quantity_delta`, type de mouvement, instant métier
`occurred_at`, Order facultative, raison facultative, acteur et timestamp de création. Le signe
fait partie du contrat : DELIVERY positif, RETURN négatif, ADJUSTMENT et OPENING_BALANCE non
nuls. Le ledger complet est l'autorité ; `Balance` n'est qu'une somme.

## 42. Routes Admin Packaging

| Méthode et route | Rôle |
|---|---|
| `GET /admin/packaging-types` | types actifs |
| `GET /admin/companies/{companyId}/packaging-balance` | solde dérivé |
| `GET /admin/companies/{companyId}/packaging-movements` | historique |
| `POST /admin/companies/{companyId}/packaging-movements` | mouvement manuel |

## 43. Ajustement Packaging

`RETURN` reçoit `quantity > 0` et le repository écrit son opposé. `ADJUSTMENT` et
`OPENING_BALANCE` reçoivent directement un `quantity_delta` non nul. Une raison non vide, trimée
et limitée à 500 caractères est obligatoire pour toute mutation manuelle.

Le repository verrouille la Company `FOR UPDATE`, exige qu'elle soit active, vérifie le type,
interdit un second OPENING_BALANCE du même type, insère le mouvement, recalcule le solde puis
commit.

## 44. Packaging et Order

Lors du passage d'une Order COMPANY de DELIVERY à DELIVERED, le serveur exige une ligne pour
chaque type actif. Il verrouille les types `FOR SHARE`, ordonne la saisie selon l'ordre serveur,
écrit les snapshots Invoice, puis crée un DELIVERY positif et/ou un RETURN négatif lorsque les
quantités sont non nulles. Une Order individuelle refuse ce bloc Packaging.

## 45. Snapshot Invoice

`invoice_packaging_lines` copie nom, valeur, ordre, quantité livrée et quantité retournée. Une
ancienne Invoice ne dépend donc pas d'un renommage ou d'une désactivation future du type. La
valeur unitaire reste informative et n'altère ni total, ni TVA, ni paiement. SERVER-L détaillera
le document.

## 46. Transaction Packaging

La transition DELIVERED, les mouvements Packaging, les snapshots Invoice et l'événement Order
sont atomiques. Les mouvements manuels emploient leur propre transaction et le verrou Company
sérialise notamment deux premiers OPENING_BALANCE concurrents.

## 47. Tests Packaging

Les tests couvrent ordre et filtrage des types, validation stricte des mouvements, balance
dérivée, signes, Company absente/inactive, unicité du solde initial, concurrence, lien Order et
rollback. Les tests Orders vérifient en plus snapshots Invoice et mouvements au passage DELIVERED.

## 48. Storage : références et octets

PostgreSQL conserve des clés portables et des métadonnées. Les octets résident dans le
filesystem sous `STORAGE_ROOT`.

| Ressource | Référence DB | Clé physique |
|---|---|---|
| image Product | `products.image_path` | `products/{id}/{token}.jpg|png` |
| logo vendeur | `seller_settings.logo_path` | `{namespace-serveur}/{token}.jpg|png` |
| PDF Invoice | métadonnée PDF Invoice | `invoices/{token}.pdf` |

Les API ne publient jamais le chemin absolu local.

## 49. `STORAGE_ROOT`

`config.Load` lit la variable d'environnement sans valeur de repli. Au démarrage, les
constructeurs Image et Document refusent une valeur vide, la nettoient, la rendent absolue,
créent le dossier avec le mode `0750`, puis vérifient qu'il s'agit d'un répertoire. La même
racine sert aux images, logos et documents.

## 50. Clés de stockage

Une clé est relative, portable et contrôlée par le serveur. Les noms de fichiers utilisent 16
octets aléatoires encodés en hexadécimal. Le nom fourni par l'utilisateur est ignoré. La DB ne
conserve ni octets, ni chemin absolu, ni URL publique.

## 51. Sécurité des chemins

Le resolver refuse clé vide, chemin absolu, antislash, deux-points, octet NUL et segments vides,
`.` ou `..`. Il combine ensuite racine et clé, calcule `filepath.Rel`, puis vérifie une seconde
fois que la destination reste sous la racine. Le DocumentStore restreint en plus le format à un
seul fichier `invoices/*.pdf`.

La racine doit rester privée et sans symlink hostile ; le code documente explicitement cette
condition d'exploitation.

## 52. Écriture d'un fichier

```text
contenu validé
  → génération d'une clé serveur
  → création du répertoire final
  → fichier temporaire dans ce répertoire
  → copie sensible au contexte
  → Sync + Close
  → Rename atomique vers la destination
  → clé retournée au domaine
  → attachement DB
```

Un échec avant `Rename` nettoie le temporaire. L'atomicité du `Rename` concerne le filesystem,
pas la transaction PostgreSQL.

## 53. Validation d'image Product

- flux borné à 5 MiB ;
- fichier non vide ;
- décodage réel JPEG ou PNG, sans confiance dans le nom/MIME client ;
- largeur et hauteur entre 1 et 4096 ;
- au plus 16 000 000 pixels ;
- décodage complet cohérent avec le format annoncé par le contenu ;
- extension finale `.jpg` ou `.png` choisie par le serveur.

La lecture revalide le type stocké avec `http.DetectContentType`.

## 54. Seller logo

Le logo réutilise la validation d'image et `SaveAsset` avec un namespace serveur. La DB conserve
clé et SHA-256. Au remplacement, l'ancienne clé entre dans l'Outbox seulement si aucune Invoice
ne la référence comme snapshot historique.

## 55. Invoice PDF

Le renderer produit les octets, le DocumentStore les écrit sous `invoices/`, puis le repository
enregistre la clé et les métadonnées autoritaires. Un fichier concurrent non retenu peut être
supprimé directement par compensation. La génération et le contenu PDF appartiennent à SERVER-L.

## 56. Deux systèmes sans transaction commune

PostgreSQL ne peut pas rollbacker un `os.Rename` ou `os.Remove`. Supprimer l'ancienne image avant
le commit risquerait une DB qui la référence encore ; committer puis supprimer directement
risquerait un fichier orphelin si le processus tombe. FoodShop sépare donc écriture de
l'intention et exécution physique.

## 57. File Deletion Outbox

```text
BEGIN mutation métier
  → remplacer/retirer la référence DB
  → INSERT file_deletion_outbox(old_key)
COMMIT

worker
  → réserve une tâche
  → Remove(old_key)
  → succès : processed_at
  → échec : attempts + next_attempt_at + erreur neutre
```

La tâche n'a aucune FK vers Product : elle doit survivre à sa suppression.

## 58. Modèle Outbox

La table contient ID, `storage_key`, `created_at`, `next_attempt_at`, `processed_at` nullable,
`attempt_count` et `last_error`. `processed_at IS NULL` signifie pending. L'index partiel
`(next_attempt_at, id)` ne contient que les tâches pending. La clé n'est volontairement pas
unique : deux intentions distinctes peuvent viser le même fichier.

## 59. Producteurs de l'Outbox

| Producteur | Ancienne clé mise en file |
|---|---|
| remplacement image Product | oui, si différente de la nouvelle |
| retrait image Product | oui |
| suppression Product | oui, si image personnalisée |
| remplacement/retrait logo | oui, sauf logo snapshoté par une Invoice |
| PDF Invoice | non dans l'Outbox générique actuelle |
| placeholder Product | jamais ; `image_path NULL` |

## 60. Démarrage et cycle du worker

Le serveur construit un Worker avec le pool et le même ImageStore, puis lance sa goroutine avant
de servir. Un cycle traite au plus 100 tâches. Il s'exécute immédiatement, puis toutes les 30
secondes. Une erreur DB termine le cycle courant ; le prochain tick reprend.

## 61. Réservation et `SKIP LOCKED`

Le repository ouvre une transaction, sélectionne la première tâche éligible par ID avec
`FOR UPDATE SKIP LOCKED`, avance `next_attempt_at` de cinq minutes comme lease, puis commit avant
de toucher au disque. Plusieurs workers peuvent réserver des tâches différentes sans attendre le
verrou d'un pair.

Le lease permet à une tâche de redevenir éligible après un crash. Le déploiement actuel démarre
un worker par processus ; le design supporte plusieurs processus sans affirmer qu'ils sont
présents en production.

## 62. Succès, retry et suppression idempotente

`Remove` considère un fichier déjà absent comme un succès. Le worker marque alors `processed_at`
et efface `last_error`. En cas d'échec physique, il incrémente le compteur en base, conserve la
tâche pending et planifie :

| Numéro d'échec | Délai |
|---:|---:|
| 1 | 1 minute |
| 2 | 5 minutes |
| 3 | 15 minutes |
| 4 | 1 heure |
| 5 et suivants | 6 heures |

Il n'existe pas d'abandon permanent automatique. Le texte persisté est neutre :
`file removal failed`.

## 63. Arrêt du worker

Le serveur crée un contexte enfant. Pendant le shutdown, son `defer` annule ce contexte puis
attend la fermeture de la goroutine avant de laisser fermer le pool. Le ticker est arrêté et les
lectures/écritures Storage observent aussi l'annulation du contexte.

## 64. Transaction Outbox

La mutation de référence et l'INSERT Outbox sont dans le même commit. Si l'INSERT échoue, la
référence Product ou logo rollbacke. Une fois le commit visible, l'intention de supprimer
l'ancien fichier est durable même si le processus s'arrête avant `Remove`.

## 65. Erreurs Storage

| Situation | Comportement |
|---|---|
| image trop grande/invalide | erreur de validation, aucun fichier final attaché |
| clé dangereuse | refus avant accès filesystem |
| écriture/sync/rename échoue | erreur technique, temporaire nettoyé |
| nouveau fichier écrit, attachement DB échoue | compensation `Remove(newKey)` |
| compensation échoue | erreur technique conserve les deux causes |
| ancienne suppression échoue | tâche replanifiée avec backoff |
| ancien fichier déjà absent | succès idempotent |
| DB échoue pour l'Outbox | mutation métier rollbackée |
| image référencée mais absente | erreur technique, aucun fallback silencieux |

## 66. Compensation après échec DB

`products.Service.ReplaceImage` écrit d'abord le nouveau fichier, puis appelle
`Repository.ReplaceImage`. Si PostgreSQL échoue, le service supprime immédiatement la nouvelle
clé, qui n'a jamais été commitée. Il ne touche pas à l'ancienne image. Cette compensation ferme
le principal trou entre écriture filesystem et attachement DB.

## 67. Tableau transversal des transactions

| Opération | Transaction | Locks | But |
|---|---|---|---|
| Create/Update Promotion moderne | oui | Publication, Promotion `FOR UPDATE` | comparer au prix normal et sérialiser |
| pricing Orders | transaction englobante | Product/Publication, Promotion `FOR SHARE`, Stock `FOR UPDATE` | snapshot cohérent |
| ajustement Stock | oui | Product puis Stock `FOR UPDATE` | état + mouvement atomiques |
| mouvement Packaging manuel | oui | Company `FOR UPDATE` | ledger et solde cohérents |
| Order DELIVERED Packaging | oui | Order + types `FOR SHARE` | statut, ledger, snapshots, événement |
| remplacement/retrait image | oui côté DB | Product `FOR UPDATE` | référence + Outbox |
| réservation Outbox | oui, brève | tâche `FOR UPDATE SKIP LOCKED` | lease concurrent |
| suppression fichier | hors transaction DB | aucun verrou DB conservé | ne pas bloquer PostgreSQL pendant I/O |

## 68. Repositories SERVER-H

| Repository | Responsabilité | Lecture/écriture | Contexte |
|---|---|---|---|
| `promotions.Repository` | legacy, Admin par audience, contraintes de prix | les deux | pool + transactions internes |
| `stock.Repository` | liste, ajustement, historique | les deux | pool + transaction Adjust |
| `packaging.Repository` | types, ledger, balance | les deux | pool + transaction mouvement |
| `filedeletion.Repository` | réserve et termine les tâches | les deux | transaction de lease + pool |
| `products.Repository` | attache image et produit Outbox | écriture | transactions internes |
| `settings.Repository` | attache logo et produit Outbox | écriture | transaction interne |
| `orders.TransactionStore` | SALE, REPLACEMENT et Packaging Order | écriture | transaction Orders existante |

`storage` n'est pas un repository PostgreSQL : ses stores encapsulent le filesystem.

## 69. Contraintes PostgreSQL principales

| Domaine | Barrières structurantes |
|---|---|
| Promotion | unique publication, FK, prix positif, dates ordonnées, seuil positif, triggers prix inférieur |
| Stock | un Stock par Product, quantité non négative |
| Stock Movement | amplitude positive, avant/après non négatifs, source SALE/Replacement cohérente et unique |
| Packaging | type/ordre uniques, signes par mouvement, raison, FK Company/Order/type/actor |
| Packaging Invoice | une ligne par Invoice/type, snapshots et quantités valides |
| Outbox | clé trimée non vide, attempts non négatif, index pending |

## 70. Migrations structurantes

- 009 puis 042 : Promotions legacy et invariants de prix ;
- 062 : publications et Promotions par audience ;
- 072 : seuil minimal de quantité ;
- 010 : Stock courant ;
- 011, 011_1, 040 et 047 : mouvements, snapshots, source SALE et garde PENDING ;
- 069 : source `REPLACEMENT` ;
- 060 et 061 : ledger Packaging, snapshots Invoice et politique documentaire ;
- 041 : File Deletion Outbox.

## 71. Familles d'erreurs

| Domaine | Erreurs métier typiques | Réponse publique typique |
|---|---|---|
| Promotion | données invalides, existe déjà, absente, prix en conflit | 400, 404, 409 ou 422 |
| Stock | quantité/type/sens invalide, conflit attendu, Product absent | 422, 409 ou 404 |
| Packaging | mouvement invalide, Company/type absent, inactive, opening déjà présent | 400, 404 ou 409 |
| Storage | contenu, limite, clé ou I/O invalide | validation contrôlée ou 500 neutre |
| Outbox | DB indisponible ou suppression physique impossible | cycle arrêté ou retry, détails non exposés |

## 72. Tests PostgreSQL importants

- `promotions/http_integration_test.go` : audience, mutations, prix, seuil et effets réels ;
- `stock/repository_integration_test.go` : filtres et définition critique ;
- `stock/adjustment_integration_test.go` : atomicité, expected quantity et concurrence ;
- `stock/movements_repository_integration_test.go` : types, snapshots et filtres ;
- `packaging/ledger_integration_test.go` : cycle du ledger, concurrence et cleanup ;
- `filedeletion/repository_integration_test.go` : lease, états et réservations concurrentes ;
- tests Orders/Claims : SALE et REPLACEMENT atomiques avec leur workflow.

## 73. Tests Worker

Les tests couvrent file présente, file vide, fichier déjà absent, suppression en échec,
persistance du retry, erreurs de réservation/mark, limite de 100 tâches, arrêt sur annulation et
deux réservations concurrentes portant sur deux IDs distincts.

## 74. Tests Storage

Les suites valident PNG/JPEG, contenu incomplet, dimensions, traversée de chemin, clés absolues,
extensions, namespace contrôlé, annulation, création/lecture/suppression et comportement
idempotent. Le DocumentStore possède ses propres cas de clé PDF sûre.

## 75. Cas : créer une Promotion COMPANY

L'Admin appelle `POST /admin/promotions?customer_type=COMPANY`. Le Handler parse strictement le
document, le service valide prix, seuil et dates, puis le repository verrouille la publication
COMPANY. Une publication absente donne 404 ; une promotion existante donne 409. Après commit, la
réponse 201 calcule son statut à l'instant logique du service.

## 76. Cas : promotion à seuil

Une Promotion a `minimum_quantity = 5`. Le Catalogue peut présenter l'offre, mais son prix
standard sans quantité reste normal. Pour une demande de quatre conditionnements,
`EffectivePriceForQuantity` garde le prix normal ; pour cinq ou plus, elle choisit le prix
promotionnel pour toute la ligne. Le calcul monétaire de cette ligne appartient à SERVER-I.

## 77. Cas : correction Stock de 10 vers 8

L'Admin envoie quantité 8, quantité attendue 10 et motif `LOSS` ou `ADJUSTMENT`. Sous verrou, le
repository confirme 10, écrit 8, puis crée un mouvement d'amplitude 2 avec `before=10` et
`after=8`. Une erreur de mouvement rollbacke le Stock.

## 78. Cas : deux actions sur le même Stock

Deux transactions lisent initialement 10. La première acquiert le verrou et passe à 8. La
seconde attend, relit 8 et échoue si elle attendait 10. Dans Orders, la seconde validation
revérifie de même la couverture après le commit de la première.

## 79. Cas : une Company reçoit et rend des emballages

À la livraison d'une Order COMPANY, 3 IFCO livrés créent `DELIVERY +3`; 1 IFCO rendu crée
`RETURN -1`. Le solde net augmente de 2. Un retour manuel ultérieur de 2 reçoit une quantité
positive dans l'API, puis le repository écrit `RETURN -2` avec raison et acteur.

## 80. Cas : remplacement d'image Product

```text
valider les octets
  → écrire nouvelle clé
  → BEGIN DB
  → verrouiller Product
  → image_path = nouvelle clé
  → Outbox(ancienne clé)
  → COMMIT
  → worker supprime l'ancien fichier
```

Si le commit DB échoue, le service compense en supprimant la nouvelle clé.

## 81. Cas : suppression physique en échec

La référence DB et la tâche Outbox sont déjà commitables ensemble. Si `Remove` échoue, le worker
ne restaure pas l'ancienne référence : il garde la tâche pending, incrémente `attempt_count`,
enregistre une erreur neutre et planifie le backoff. Aucun échec filesystem ne détruit
l'intention durable.

## 82. Cas : Product supprimé avec image

Le repository verrouille le Product, capture `image_path`, supprime la ligne puis insère la tâche
dans la même transaction. Les contraintes peuvent encore refuser le DELETE ; dans ce cas ni la
suppression DB ni l'Outbox ne sont commités et le fichier reste intact.

## 83. Cas : fichier déjà absent

Une tâche peut être rejouée après un crash survenu entre `Remove` et `MarkProcessed`. Comme
`Remove` accepte `os.ErrNotExist`, le replay marque simplement la tâche traitée. Cette
idempotence est indispensable au protocole au moins une fois.

## 84. Pièges fréquents

- `active` Promotion ne signifie pas `effective` maintenant.
- une promotion à seuil ne s'applique pas sans Quantity.
- le Stock critique n'est ni réservé ni forcément nul.
- le Checkout contrôle le Stock sans le décrémenter.
- Stock courant et Stock Movement ne sont pas interchangeables.
- Package V2 Product et Packaging Company sont deux domaines distincts.
- le solde Packaging est dérivé, pas stocké.
- PostgreSQL conserve des clés de fichiers, pas leurs octets.
- un commit DB ne peut pas englober `os.Remove`.
- `SKIP LOCKED` répartit les tâches ; il ne supprime pas le besoin d'un lease.

## 85. Exercices corrigés

1. **Où vit le prix normal COMPANY ?** Dans sa publication COMPANY.
2. **Une Promotion inactive est-elle supprimée ?** Non, elle reste persistée.
3. **Le seuil 5 s'applique-t-il à 5 ?** Oui, la comparaison est inclusive.
4. **Pourquoi fournir l'instant à la fonction de prix ?** Pour une décision pure et cohérente.
5. **Où est stocké le seuil critique ?** Sur Product, sous `minimum_stock`.
6. **Le Catalogue réserve-t-il le Stock ?** Non.
7. **Pourquoi écrire avant/après dans un mouvement ?** Pour rendre l'historique explicable.
8. **Qui crée SALE ?** La validation Admin Order.
9. **Qui crée REPLACEMENT ?** La préparation du Replacement Claim.
10. **Le solde Packaging a-t-il sa table ?** Non, il est la somme du ledger.
11. **Pourquoi snapshotter Packaging dans Invoice ?** Pour préserver le document historique.
12. **Que contient `image_path` ?** Une clé portable, jamais les octets.
13. **Pourquoi écrire via un temporaire ?** Pour ne publier qu'un fichier complet.
14. **Pourquoi l'Outbox n'a-t-elle pas de FK Product ?** La tâche doit survivre au Product.
15. **Un fichier absent fait-il échouer la tâche ?** Non, la suppression est idempotente.

## 86. Quiz expliqué

1. **Vrai ou faux : une Promotion appartient directement à une audience.** Indirectement, via sa publication.
2. **Vrai ou faux : `ends_at` est inclusif.** Faux, il est exclusif.
3. **Vrai ou faux : `effective` est une colonne.** Faux, c'est une projection.
4. **Vrai ou faux : le dernier update Promotion est rejeté par version HTTP.** Faux, aucune version n'est fournie.
5. **Vrai ou faux : un Stock absent vaut toujours zéro.** Faux, certains workflows le traitent comme incohérent.
6. **Vrai ou faux : `minimum_stock` réserve des unités.** Faux.
7. **Vrai ou faux : SALE peut ne pas avoir d'Order Item neuf.** Faux pour les nouvelles lignes.
8. **Vrai ou faux : tous les mouvements manuels peuvent diminuer.** Faux, le sens dépend du motif.
9. **Vrai ou faux : Product KG stocke des kilogrammes totaux en PACKAGE_V2.** Faux, des conditionnements.
10. **Vrai ou faux : Packaging influence le total Invoice.** Faux dans ce modèle.
11. **Vrai ou faux : un type inactif disparaît toujours du solde.** Faux s'il a un historique.
12. **Vrai ou faux : le nom original d'une image détermine sa clé.** Faux.
13. **Vrai ou faux : la DB stocke les PDF en BYTEA.** Faux.
14. **Vrai ou faux : le worker garde le verrou DB pendant `Remove`.** Faux.
15. **Vrai ou faux : les retries finissent par abandonner.** Faux, ils plafonnent à six heures.

## 87. TP 1 — suivre un pricing avec Promotion

1. Partez de `orders.PriceCheckout`.
2. Suivez `LockProducts`, le `FOR SHARE` Promotion et l'instant logique.
3. Comparez `EffectivePrice` à `EffectivePriceForQuantity`.
4. Repérez le snapshot du prix choisi.
5. Vérifiez qu'aucun prix client n'entre dans cette décision.

**Résultat attendu :** expliquer comment audience, seuil, dates et quantité convergent avant le
calcul monétaire.

## 88. TP 2 — suivre un ajustement Stock

1. Partez de `POST /admin/stock/{productID}/adjust`.
2. Relevez les trois propriétés JSON obligatoires.
3. Suivez les deux verrous et la comparaison attendue.
4. Identifiez les deux écritures atomiques.
5. Forcez mentalement un conflit entre deux Admins.

**Résultat attendu :** distinguer contrôle optimiste, verrou pessimiste, Stock courant et journal.

## 89. TP 3 — suivre une suppression de fichier

1. Partez de `products.Service.ReplaceImage`.
2. Suivez le temporaire, le `Rename` et la nouvelle clé.
3. Suivez `Repository.ReplaceImage` et l'INSERT Outbox.
4. Lisez `ReserveNext`, le lease et `SKIP LOCKED`.
5. Comparez succès, fichier absent, échec physique et crash après suppression.

**Résultat attendu :** expliquer pourquoi le système combine compensation immédiate et Outbox
durable sans prétendre disposer d'une transaction commune DB/filesystem.

## À retenir

- le prix normal appartient à la publication ; la Promotion choisit éventuellement un prix effectif ;
- le seuil Promotion est un nombre positif de conditionnements et sa comparaison est inclusive ;
- le Stock courant est l'autorité, les mouvements en sont le journal ;
- Checkout vérifie, tandis que la validation Admin décrémente et crée SALE ;
- Packaging Company est un ledger distinct du conditionnement Product ;
- les lignes Packaging Invoice sont des snapshots historiques ;
- `STORAGE_ROOT` contient les octets et PostgreSQL seulement des clés ;
- les écritures sont publiées par temporaire puis `Rename` ;
- l'Outbox coordonne durablement la DB avec une suppression filesystem différée ;
- le worker utilise lease, `SKIP LOCKED`, suppression idempotente et backoff sans abandon.
