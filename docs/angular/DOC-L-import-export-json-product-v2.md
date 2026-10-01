# DOC-L — Import / Export JSON Product V2

## Objectifs

Ce chapitre suit le mécanisme réel d'import/export Products de FoodShop. Il explique comment le navigateur lit un fichier, comment l'API réalise un dry-run, comment l'utilisateur confirme l'import, comment Product V2 distingue création et mise à jour, et comment l'export déclenche un téléchargement.

Une première précision est essentielle : **Angular n'appelle pas `JSON.parse()` sur le document importé**. Il lit le fichier comme texte et envoie exactement ce texte au serveur. Le serveur parse et valide le JSON. Cette séparation protège le contrat et évite que le frontend réécrive silencieusement le document.

```mermaid
flowchart TD
  F[Fichier JSON] --> B[Sélection navigateur]
  B --> T[File.text]
  T --> L[Contrôles locaux taille/lecture]
  L --> D[POST dry-run avec texte exact]
  D --> V[Parsing et validation API]
  V --> P[Plan CREATE / UPDATE / erreurs]
  P --> U[Présentation Admin]
  U --> C[Confirmation]
  C --> I[PUT import avec même texte]
  I --> R[Résultat]
```

Le modèle Product et Package V2 est introduit dans [DOC-K](DOC-K-products-taxonomy-stock-promotions.md). La théorie des routes se trouve dans [DOC-C](DOC-C-routing-lazy-loading-layouts.md).

## 1. Pourquoi importer ou exporter ?

Le formulaire Admin crée ou modifie un Product à la fois. L'import traite un document contenant plusieurs Products et leurs publications. Cette opération réduit les saisies répétitives, mais un fichier externe peut être incomplet, incohérent, obsolète ou malveillant : il passe donc par une validation sans écriture avant confirmation.

L'export suit le sens inverse : FoodShop produit un document JSON stable à partir des Products présents. Le code confirme deux usages techniques : le téléchargement d'un état réimportable V1 et la préparation de modifications en masse. Il ne faut pas en déduire d'autres usages métier.

L'import ne supprime jamais un Product absent du fichier. Le dialogue le rappelle explicitement.

## 2. Inventaire des fichiers

| Classe | Fichier | Type | Responsabilité | Utilisé par | Utilise | Tests |
|---|---|---|---|---|---|---|
| Routing | `admin.routes.ts` | Route | Associe `/admin/products/import` à la page | Router Admin | `AdminProductImportPage` | Routes globales |
| Import Page | `pages/product-import/admin-product-import.ts` | Composant | Lecture, état, dry-run, confirmation, import | Route Import | Products API, Router, Web Crypto | `admin-product-import.spec.ts` |
| Import Page | `pages/product-import/admin-product-import.html` | Template | Sélection, résultats, erreurs, dialogue | Composant | Signals, CDK focus | Même spec |
| Import Page | `pages/product-import/admin-product-import.scss` | Styles | Présentation responsive | Template | Styles Admin | Validation visuelle |
| Export | `pages/products/admin-products.ts` | Page | Demande l'export et déclenche le download | Liste Products | API, Blob, DOM, URL | `admin-products.spec.ts` |
| Export | `pages/products/admin-products.html` | Template | Boutons Export et Import | Liste Products | Page | Même spec |
| Data access | `data-access/admin-products-api.service.ts` | Service/mapper | GET export, POST validate, PUT import | Pages Products/Import | HttpClient | service spec |
| JSON models | `data-access/admin-products-api.models.ts` | DTO/modèles | Plans V1/V2, opérations et erreurs | Service/page | `CatalogAudience` | service/page specs |
| Validation | `api/internal/products/import_validate_handler.go` | Frontière API | Parsing strict des documents V1/V2 | Endpoints Import | `encoding/json` | tests backend |
| Validation | `api/internal/products/import_validate.go` | Domaine backend | Produit le plan et les erreurs métier | Handler/service | Snapshot DB | tests backend |
| Export format | `api/internal/products/export_handler.go` | DTO HTTP | Construit le document export V1 | GET export | service Products | tests backend |
| Tests | `admin-product-import.spec.ts` | Tests composant | Workflow V1/V2, idempotence, erreurs | Import Page | doubles API | — |
| Tests | `admin-products-api.service.spec.ts` | Tests HTTP | Méthodes, body exact et mapping | Products API | HttpTestingController | — |
| Tests | `admin-products.spec.ts` | Tests export | Blob, nom et nettoyage URL | Products List | doubles navigateur | — |

Ordre de lecture conseillé : route, page TypeScript, template, modèles, service, tests de page, tests HTTP, puis contrat backend du format.

## 3. Route et vue générale

La route réelle est `/admin/products/import`. Le lien est présent dans le bloc « Gestion JSON » de `/admin/products` et conserve `customer_type` dans les query parameters.

```text
AdminProductImportPage
├── fichier et contenu sélectionnés
├── lecture locale
├── validation distante / dry-run
├── plan V1 ou V2
├── listes Create et Update
├── erreurs structurées
├── confirmation accessible
├── import réel
└── résultat final
```

Les principaux signals sont :

- `selectedFile` et `selectedContent` pour la sélection courante ;
- `validatedContent` pour le texte associé au dernier plan ;
- `idempotencyKey` pour un import V2 valide ;
- `validationResult` et `finalResult` ;
- `reading`, `validating`, `importing` ;
- `confirmDialog`, `localError`, `requestError`, `importConflict` ;
- `changeLimit` et `createLimit`, initialement à 25.

`readGeneration` et `requestGeneration` permettent d'ignorer une lecture ou une réponse devenue obsolète.

## 4. Sélection et lecture du fichier

Le template utilise :

```html
<input type="file" accept="application/json,.json">
```

`accept` guide le sélecteur, mais ne prouve pas que le contenu est du JSON. `selectFile()` récupère le premier `File`, conserve son nom et sa taille pour l'interface, puis appelle `await file.text()`.

```text
File sur disque
  → file.size vérifié
  → file.text()
  → string JavaScript exacte
  → selectedContent
```

Ce n'est pas un upload multipart ou binaire. Le service transmet ensuite la chaîne comme body `application/json`.

Les contrôles locaux sont volontairement limités :

| Contrôle Angular | Message | Effet |
|---|---|---|
| aucun fichier | aucun | résultats vidés, aucune requête |
| `size === 0` | « Le fichier JSON est vide. » | bloque Validate |
| plus de 8 Mio | « Le fichier dépasse la limite de 8 Mio. » | bloque Validate |
| `file.text()` échoue | « Impossible de lire ce fichier. » | bloque Validate |
| texte lu vide | message fichier vide | bloque Validate |

Angular n'utilise pas `file.type` pour accepter ou refuser le document. L'extension et le MIME déclaratif ne sont donc jamais une preuve de validité.

## 5. Pas de JSON.parse côté Angular

`selectedContent` est une `string`, pas un objet Product V2. La page n'appelle ni `JSON.parse`, ni validator de schéma local, et ne convertit pas le résultat en `unknown`.

Cette distinction corrige un piège fréquent :

```text
JSON syntaxiquement valide
≠ document FoodShop valide
```

Par exemple, `{"hello":"world"}` est du JSON valide, mais le serveur le refuse puisqu'il ne possède ni version, ni compteur, ni collection Products conformes.

La frontière non fiable est donc la chaîne brute. L'API la reçoit et effectue le parsing strict. Le frontend ne considère comme typé que le **plan de réponse** renvoyé par le serveur.

## 6. Deux formats compatibles

FoodShop accepte les schémas 1 et 2 :

| Version | Origine habituelle | Opérations | Identité |
|---|---|---|---|
| V1 | Export FoodShop actuel | Update ou unchanged | id, reference, expected_updated_at |
| V2 | Document d'import récent | Create et Update explicites | import_id pour Create ; identité persistée pour Update |

L'export actuel produit `schema_version: 1`. Product Import V2 est un format d'entrée enrichi permettant la création. Il n'est donc pas exact de dire que le bouton Export génère un document V2.

Une version autre que 1 ou 2 reçoit une erreur de schéma non supporté. Le frontend présente un HTTP 400 comme « Le fichier JSON est invalide ou son schéma n'est pas supporté. »

## 7. Structure Product V2 réelle

Le document racine V2 contient exactement :

```json
{
  "schema_version": 2,
  "product_count": 1,
  "products": [
    {
      "operation": "create",
      "import_id": "ail-aglione",
      "name": "Ail AGLIONE",
      "detail": null,
      "unit": "KG",
      "unit_quantity": null,
      "unit_content_value": null,
      "unit_content_unit": null,
      "weight_kg": "1.5",
      "origin": null,
      "tax_category_id": "2",
      "minimum_stock": "0",
      "publications": [
        {
          "customer_type": "INDIVIDUAL",
          "category_id": "4",
          "subcategory_id": "12",
          "price_cents": 3500,
          "active": true
        }
      ]
    }
  ]
}
```

Les IDs de l'exemple illustrent seulement les types ; ils ne constituent pas des valeurs à copier dans un autre environnement.

### Racine

- `schema_version` est le nombre `2` ;
- `product_count` est un entier égal à la longueur de `products` ;
- `products` est un tableau, limité côté API à 10 000 entrées.

### Champs communs Product

- `operation` vaut `create` ou `update` ;
- `name`, `detail`, `unit`, `origin` décrivent le Product ;
- `unit_quantity`, `unit_content_value`, `unit_content_unit`, `weight_kg` décrivent Package V2 ;
- `tax_category_id` est un ID canonique sous forme de chaîne ;
- `minimum_stock` est une quantité décimale sous forme de chaîne ;
- `publications` contient une ou plusieurs publications de catalogue.

Les champs descriptifs nullable sont représentés explicitement par `null` lorsque le contrat l'autorise. Une chaîne vide n'est pas automatiquement équivalente à `null` : la normalisation et la validation appartiennent au backend.

### Identité Create

Create exige `import_id`, une corrélation temporaire de 1 à 64 caractères respectant le motif serveur. Il interdit `id`, `reference` et `expected_updated_at`, car ces valeurs persistées n'existent pas encore.

### Identité Update

Update exige :

- `id`, chaîne d'identifiant technique ;
- `reference`, référence existante ;
- `expected_updated_at`, timestamp RFC3339Nano de concurrence optimiste.

Il interdit `import_id`.

## 8. Publication, Taxonomy, prix et Package V2

Chaque publication contient exactement :

| Champ | Type | Sens |
|---|---|---|
| `customer_type` | `INDIVIDUAL` ou `COMPANY` | Audience du catalogue |
| `category_id` | chaîne ID | Catégorie de cette audience |
| `subcategory_id` | chaîne ID | Sous-catégorie rattachée |
| `price_cents` | entier | Prix HT en centimes |
| `active` | booléen | Publication active ou inactive |

La Taxonomy est référencée par IDs, pas par noms. Angular n'essaie pas de résoudre ces IDs. Le backend vérifie la paire Category/Subcategory, son audience et son état.

Le prix utilise un entier de centimes : `3500` signifie CHF 35.00 HT. Cette représentation évite un nombre décimal monétaire flottant dans le document.

Les quantités Package V2 restent des chaînes décimales exactes ou `null`. Un colis de 24 bouteilles de 330 ml peut être décrit ainsi :

```json
{
  "unit": "COLIS",
  "unit_quantity": "24",
  "unit_content_value": "330",
  "unit_content_unit": "ML",
  "weight_kg": null
}
```

Le format reflète les contrôles Create/Edit étudiés dans DOC-K. Le backend applique les associations valides, notamment la paire contenu valeur/unité et le poids obligatoire pour KG.

Le stock courant, les mouvements, les promotions et l'image ne figurent pas dans Product V2. `minimum_stock` est un paramètre Product, distinct de la quantité disponible. Le dialogue précise que les nouveaux Products commencent avec un stock nul et que l'import ne modifie pas le stock courant des Products existants.

## 9. Validation locale et validation serveur

Le frontend ne valide pas la structure Product V2 avant la requête. Il apporte une réponse rapide uniquement pour la lecture et la taille.

```mermaid
flowchart LR
  F[Fichier non fiable] --> A[Angular: lisible, non vide, ≤ 8 Mio]
  A --> B[API: UTF-8, JSON, forme stricte]
  B --> C[Domaine: identités, Taxonomy, Package, prix, concurrence]
  C --> D[Plan typé pour l'UI]
```

| Validation | Autorité | Résultat |
|---|---|---|
| taille locale | Angular | erreur immédiate |
| contenu lisible | navigateur/Angular | erreur immédiate |
| `application/json`, UTF-8, racine objet | API | 400/413/415 |
| doublons de clés JSON et contenu après l'objet | API | 400 |
| version, clés et types | API | 400 |
| `product_count` égal à la longueur | API | 400 |
| maximum 10 000 Products | API | 400 |
| unité, Package, prix, Taxonomy, TVA | domaine backend | plan 422 |
| IDs/références/import_id dupliqués | domaine backend | erreurs structurées |
| version Product obsolète | backend | plan 409 |

Le serveur refuse les champs inconnus. V1 exige exactement toutes les clés prévues. V2 exige toutes les clés métier communes, autorise seulement les clés d'identité connues et contrôle leur présence selon `operation`. Une publication exige exactement ses cinq clés.

## 10. Dry-run

Un dry-run répond à la question « que ferait cet import ? » sans appliquer les mutations.

```mermaid
flowchart TD
  T[selectedContent exact] --> H[POST /admin/products/import/validate]
  H --> S[Parsing + snapshot serveur]
  S --> P[Plan]
  P --> M[Mapping DTO vers modèle Angular]
  M --> V[Résumé, opérations et erreurs]
```

`validateProductsImport(content)` envoie la chaîne exacte avec `Content-Type: application/json`. Le frontend ne construit pas un DTO de requête et ne sérialise pas une seconde fois le JSON.

### Réponse V1

Le plan V1 contient : `valid`, un résumé `total/updated/unchanged`, `changes`, `errors` et `errors_truncated`. Chaque change contient l'ID, la référence et la liste des champs modifiés.

### Réponse V2

Le plan V2 ajoute `created` et remplace `changes` par `operations` :

- Create : `operation`, `import_id`, `name`, `customer_types` ;
- Update : `operation`, `id`, `reference`, `fields`.

Il n'existe pas d'opération `ERROR`. Les erreurs sont dans le tableau séparé `errors`, avec `path`, `code` et `message`. `errors_truncated` indique que le serveur a arrêté la liste après sa limite.

Create signifie que le document porte `operation: create` et une identité temporaire valide. Update correspond à `operation: update` et à un Product existant identifié par ID et référence. Le matching final est réalisé par le backend, pas par la page.

## 11. Présentation du plan

Le template affiche :

- total de Products ;
- compteurs Create, Update et unchanged ;
- jusqu'à 25 créations, puis « Afficher davantage » ;
- jusqu'à 25 modifications, puis le même mécanisme ;
- pour Create : nom, `import_id` et audiences ;
- pour Update : référence, ID et champs modifiés ;
- les erreurs avec message, path et code.

`fieldLabel()` transforme les chemins connus en libellés humains. Il comprend les champs Product communs et les chemins `publications[INDIVIDUAL|COMPANY].…`. Un futur champ inconnu reste visible sous « Champ du produit » et son chemin brut est conservé.

Le bouton Import n'apparaît que si le plan est valide, contient au moins une création ou modification, possède le contenu validé, n'a pas déjà produit un résultat final et, pour V2, possède une clé d'idempotence.

Un plan valide sans action affiche « Aucune modification à appliquer. »

## 12. Confirmation et import réel

`requestImport()` ouvre un `alertdialog` avec focus piégé. Il résume les créations et modifications, rappelle les règles de non-suppression et de stock, puis précise que le serveur revalidera le document.

```mermaid
flowchart TD
  P[Plan valide et actionnable] --> C[Confirmation utilisateur]
  C --> U[PUT /admin/products/import]
  U --> RV[Revalidation serveur]
  RV --> TX[Application transactionnelle backend]
  TX --> R[AdminProductImportResult]
  R --> UI[Résultat final]
```

Le frontend renvoie exactement `validatedContent`, c'est-à-dire la même chaîne que celle utilisée pour le dry-run. Le serveur ne fournit pas de token de plan. Il reparse et revalide au moment du PUT.

Le dialogue indique que l'import est transactionnel. Le contrat et les tests backend couvrent l'application cohérente ; l'implémentation SQL détaillée reste une responsabilité backend.

Après succès, la page affiche les compteurs. V2 liste également les créations avec leur nouvelle référence, leur nouvel ID et leur `import_id`. « Retour aux produits » transmet uniquement les compteurs created/updated dans l'état de navigation afin que la liste affiche un message.

## 13. Idempotence V2

Après un dry-run V2 valide, `productImportIdempotencyKey()` calcule :

```text
SHA-256 des octets UTF-8 du contenu exact
  → 64 caractères hexadécimaux
  → préfixe product-import-v2-
  → header Idempotency-Key du PUT
```

Les espaces, sauts de ligne et caractères Unicode participent au hash. Deux chaînes identiques obtiennent la même clé ; une différence de contenu obtient une autre clé.

Le service n'ajoute ce header que lorsqu'une clé lui est fournie. V1 n'en utilise pas. L'idempotence V2 permet à une relance manuelle avec le même contenu et la même clé de retrouver le résultat enregistré, sans créer un doublon. Une même clé associée à un contenu différent produit `idempotency_conflict`.

Scénario :

```text
Premier V2 Create
  → Product créé, résultat mémorisé
Même PUT exact et même clé
  → résultat idempotent, aucune seconde création
Document modifié
  → nouvelle clé, nouveau dry-run requis dans le parcours normal
```

Un import identique après succès n'est pas proposé depuis la même page, car `finalResult` masque l'action. Une erreur réseau permet une relance manuelle qui réutilise la clé stable.

## 14. Concurrence et obsolescence

Les flags `reading`, `validating` et `importing` désactivent les actions incompatibles et empêchent les doubles clics. Les compteurs de génération ignorent :

- le résultat tardif d'un ancien `file.text()` ;
- la réponse tardive d'une ancienne validation ou mutation.

Un HTTP 409 avec un plan stale affiche « Le catalogue a changé depuis la validation. Revalidez le fichier. » et propose explicitement Revalidate. Le PUT n'est jamais rejoué automatiquement.

Un `idempotency_conflict` est distingué du conflit stale et n'affiche pas le bouton Revalidate. Une erreur réseau générique autorise une nouvelle confirmation manuelle, avec la même clé et le même contenu.

## 15. État et reset de la page

```mermaid
stateDiagram-v2
  [*] --> AucunFichier
  AucunFichier --> Lecture: sélectionner
  Lecture --> Pret: texte lu
  Lecture --> ErreurLocale: vide/trop gros/illisible
  Pret --> Validation: Valider
  Validation --> PlanValide
  Validation --> PlanInvalide
  PlanValide --> Confirmation: actionnable
  Confirmation --> Import
  Confirmation --> PlanValide: annuler/Escape
  Import --> Succes
  Import --> PlanValide: erreur réessayable
  Import --> PlanInvalide: stale/422
  Succes --> ListeProduits
```

Toute nouvelle sélection appelle `clearResults()` : contenu validé, clé, plans, erreur de requête, conflit, dialogue et limites de preview sont réinitialisés. Le nouveau fichier devient l'unique source. Une sélection nulle laisse la page sans contenu actionnable.

Relancer Validate efface le résultat final, les limites et l'ancienne clé. Après succès, les données restent affichées jusqu'au retour à la liste ou à la sélection d'un autre fichier.

## 16. Erreurs

| Erreur | Détectée par | Moment | Message UI | Bloque l'import |
|---|---|---|---|---|
| fichier vide | Angular | sélection/lecture | fichier vide | oui |
| fichier > 8 Mio | Angular ou API | sélection/requête | limite 8 Mio | oui |
| lecture impossible | navigateur/Angular | lecture | impossible de lire | oui |
| JSON/schéma invalide | API | dry-run | JSON invalide ou schéma non supporté | oui |
| media type refusé | API | dry-run/import | fichier JSON requis | oui |
| erreur métier structurée | API | dry-run | message + path + code | oui |
| erreurs tronquées | API | dry-run | corriger celles affichées puis revalider | oui |
| catalogue obsolète | API | import | revalider le fichier | oui |
| clé/contenu incohérent | API | import V2 | clé de sécurité incohérente | oui |
| revalidation 422 | API | import | serveur a refusé les modifications | oui |
| erreur réseau/technique | transport | validate/import | message neutre, réessayer | oui pour cette tentative |

Le frontend ne montre ni SQL, ni stack trace, ni détail technique brut.

## 17. Export

Le bouton Export se trouve dans `AdminProductsPage`, pas dans la page Import.

```mermaid
flowchart TD
  A[Admin clique Exporter JSON] --> G[GET /admin/products/export]
  G --> R[HttpResponse Blob]
  R --> O[URL.createObjectURL]
  O --> L[a temporaire avec download]
  L --> C[click programmatique]
  C --> X[URL.revokeObjectURL]
```

| Méthode | HTTP | Endpoint | Response | Filename | Consommateur |
|---|---|---|---|---|---|
| `exportProducts()` | GET | `/admin/products/export` | `HttpResponse<Blob>` | header `Content-Disposition` ou fallback | Products List |

Le `Blob` représente les octets JSON en mémoire. `URL.createObjectURL(blob)` crée une URL temporaire utilisable comme `href`. La page crée un élément `<a>`, lui affecte `href` et `download`, l'ajoute brièvement au document, déclenche `click()`, puis le retire. `URL.revokeObjectURL()` libère toujours la ressource, y compris grâce au bloc `finally`.

`productExportFilename()` préfère `filename*=UTF-8''…`, puis `filename="…"`. Il n'accepte qu'un nom JSON sans slash, backslash ni caractère de contrôle. Toute valeur absente ou dangereuse devient `foodshop-products.json`. Le backend actuel propose `foodshop-products-YYYY-MM-DD.json`.

Un flag `exporting` empêche deux exports simultanés. Les erreurs produisent un message contrôlé sans faux toast de succès.

## 18. Format Export V1 et round-trip

Le document exporté contient exactement :

```text
schema_version: 1
exported_at: timestamp UTC RFC3339Nano
product_count: nombre de Products
products: tableau ordonné
```

Chaque Product exporte ID, référence, version `expected_updated_at`, champs Product/Package, Tax Category, seuil et publications. Le Stock courant, les Promotions et les images sont volontairement absents.

```mermaid
flowchart LR
  F[FoodShop] --> E[Export V1]
  E --> J[Fichier JSON]
  J --> D[Dry-run V1]
  D --> U[Update ou unchanged]
  U --> F
```

Les tests backend couvrent le round-trip d'un export réel : le document peut être revalidé sans écriture et ses données pertinentes sont conservées. Cela ne signifie pas une égalité byte-for-byte : `exported_at`, ordre/encodage ou version optimiste peuvent évoluer.

L'export V1 ne crée pas de Products inconnus. Il sert au round-trip Update. Pour Create, il faut un document V2 avec `operation` et `import_id`.

## 19. Sécurité et encodage

- un fichier local est une donnée non fiable, même s'il porte `.json` ;
- `accept` améliore le sélecteur, sans valider le contenu ;
- Angular impose 8 Mio et le serveur répète sa propre limite ;
- le serveur exige du JSON `application/json` et des octets UTF-8 valides ;
- les doublons de clés, champs inconnus et JSON supplémentaire après l'objet sont refusés ;
- les IDs restent des chaînes pour préserver les grands entiers ;
- les prix restent des centimes entiers ;
- les quantités restent des chaînes exactes ;
- le dry-run ne remplace jamais la revalidation du PUT.

Le frontend n'a pas de traitement spécifique du BOM. Le contrat observable garantit surtout la chaîne issue de `File.text()` et la validation UTF-8 stricte du serveur.

## 20. Doublons et champs optionnels

Le serveur détecte les duplications métier : Product ID, référence, `import_id` Create et audience de publication. Ces erreurs sont renvoyées avec un chemin précis.

Product V2 distingue les clés métier communes, obligatoires même lorsqu'elles valent `null`, et les clés d'identité conditionnelles :

| Opération | Requis | Interdit |
|---|---|---|
| Create | `import_id` + champs communs | id, reference, expected_updated_at |
| Update | id, reference, expected_updated_at + champs communs | import_id |

Les champs inconnus sont refusés. Un champ optionnel nullable présent avec `null` reste différent d'une clé absente lorsque la forme stricte exige la clé.

## 21. Mappers et types Angular

| Type/fonction | Entrée | Sortie/rôle | Moment |
|---|---|---|---|
| `AdminProductImportV1PlanDto` | réponse V1 snake_case | enveloppe dry-run/update | validate/import |
| `AdminProductImportV2ValidationPlanDto` | opérations V2 sans IDs Create persistés | preview | dry-run |
| `AdminProductImportV2ResultDto` | opérations Create avec ID/référence | résultat final | import |
| `mapProductImportPlan()` | union DTO V1/V2 | union discriminée `schemaVersion` | dry-run |
| `mapProductImportResult()` | union résultat | résultat V1/V2 | PUT |
| `AdminProductImportError` | path/code/message | affichage d'erreur | dry-run/import |
| `importPlanFromFailure()` | HTTP 409/422 | plan structuré si forme minimale valide | erreurs |
| `productImportIdempotencyKey()` | contenu exact | clé SHA-256 V2 | après dry-run valide |

Le discriminant `schemaVersion` est ajouté par les mappers à partir de la présence d'`operations`. Les champs `import_id`, `customer_types` et `errors_truncated` deviennent camelCase.

## 22. Service HTTP

```typescript
exportProducts(): Observable<HttpResponse<Blob>>
validateProductsImport(content: string): Observable<AdminProductImportPlan>
importProducts(content: string, idempotencyKey?: string): Observable<AdminProductImportResult>
```

Le service centralise URL, méthode, headers et mapping. Validate utilise POST `/admin/products/import/validate`. Apply utilise PUT `/admin/products/import`. Tous deux envoient le même texte avec `Content-Type: application/json`. V2 ajoute exactement un header `Idempotency-Key` fourni par la page.

## 23. Tests

### Page Import

Les scénarios représentatifs vérifient :

- input accessible, accept JSON et conservation de l'audience ;
- fichiers vide et trop gros, et lecture obsolète ignorée ;
- compatibilité V1, limite initiale de 25 et libellés de champs ;
- résumé V2 mixte Create/Update et audiences ;
- Create seul actionnable et zero-action inerte ;
- hash SHA-256 stable pour le contenu exact ;
- même contenu/clé lors d'une relance réseau manuelle ;
- remplacement du fichier qui invalide plan et clé ;
- conflit stale exigeant une revalidation explicite ;
- conflit idempotent distinct ;
- erreurs structurées et navigation finale.

### Service

`HttpTestingController` vérifie GET/POST/PUT, URLs, chaîne de body inchangée, `Content-Type`, header idempotent et mapping des plans V1/V2. Les tests utilisent `flush()` pour simuler les réponses sans serveur réel.

### Export

La liste Products vérifie le Blob, le nom fourni par `Content-Disposition`, `createObjectURL`, le clic, `revokeObjectURL`, l'absence de double requête et les noms dangereux remplacés par le fallback.

## 24. Tableau des étapes Import

| Étape | Entrée | Traitement | Sortie | Peut échouer ? | Responsable |
|---|---|---|---|---|---|
| Sélection | File | premier fichier | `selectedFile` | oui | navigateur/Angular |
| Lecture | File | `file.text()` | string | oui | navigateur |
| Contrôle local | taille/string | vide et 8 Mio | contenu sélectionné | oui | Angular |
| Dry-run | string | POST exact | DTO plan | oui | API |
| Mapping | DTO | V1/V2 camelCase | modèle plan | oui | service Angular |
| Preview | plan | compteurs/listes | UI | non métier | page |
| Clé V2 | string | SHA-256 UTF-8 | Idempotency-Key | oui | Web Crypto |
| Confirmation | plan | alertdialog | accord utilisateur | annulation | page |
| Import | même string | PUT + revalidation | résultat | oui | API/backend |
| Final | résultat | compteurs/corrélations | UI/navigation | — | page |

## 25. Flux complets

### Import

```mermaid
flowchart TD
  F[File] --> X[File input]
  X --> T[File.text]
  T --> A[Angular: vide/taille/lecture]
  A -->|texte exact| D[POST dry-run]
  D --> J[API JSON strict]
  J --> M[Validation Product V1/V2]
  M --> P[Plan]
  P --> U[Preview Admin]
  U --> C[Confirm]
  C -->|même texte + clé V2| I[PUT import]
  I --> R[Revalidation + transaction]
  R --> O[Result]
```

### Export

```mermaid
flowchart TD
  A[Admin] --> E[Exporter JSON]
  E --> G[GET export]
  G --> B[Blob JSON V1]
  B --> O[Object URL]
  O --> L[Lien temporaire download]
  L --> F[Fichier]
  F --> C[Revoke Object URL]
```

## 26. Comment lire ce code

Pour la page Import :

1. inventorier les signals ;
2. suivre l'événement du file input ;
3. constater l'absence de `JSON.parse` ;
4. suivre le texte jusqu'au POST dry-run ;
5. lire les unions V1/V2 ;
6. vérifier `canImport()` ;
7. suivre le dialogue puis le PUT ;
8. observer reset, générations et erreurs ;
9. confirmer chaque branche avec les specs.

Pour le format JSON :

1. lire `schema_version` ;
2. vérifier les clés racine ;
3. comparer `product_count` et `products` ;
4. identifier `operation` ;
5. contrôler l'identité Create ou Update ;
6. lire les champs Product et Package ;
7. examiner chaque publication ;
8. distinguer `null`, absence et chaîne vide ;
9. laisser le backend valider Taxonomy et règles métier.

Pour le service : endpoint, méthode, body exact, headers, DTO, mapper, Observable, erreurs, puis `HttpTestingController`.

## 27. Pièges débutant

- Croire qu'Angular exécute `JSON.parse` : ici, il transmet le texte exact.
- Croire que `JSON.parse` suffirait à valider Product V2.
- Faire confiance à `.json`, au MIME déclaré ou au nom du fichier.
- Confondre dry-run sans écriture et import réel.
- Modifier le texte entre dry-run et PUT : la page conserve précisément `validatedContent`.
- Confondre l'export V1 avec l'import V2 Create.
- Utiliser un nombre JavaScript pour les IDs `BIGINT`.
- Utiliser un float pour un prix au lieu de centimes entiers.
- Croire qu'un Product absent sera supprimé.
- Croire que `minimum_stock` est le stock courant.
- Réessayer automatiquement un conflit stale : l'UI demande une revalidation explicite.
- Oublier de libérer une Object URL après téléchargement.

## 28. Points à retenir

- Le navigateur lit le fichier avec `File.text()` ; il n'upload pas un fichier multipart.
- Angular ne parse pas la structure Product : l'API valide le JSON strictement.
- Le dry-run est obligatoire dans le parcours UI avant tout import actionnable.
- Le PUT renvoie exactement le contenu validé et le serveur le revalide.
- V1 est le format exporté, réimportable pour Update ; V2 ajoute Create et Update explicites.
- V2 utilise une clé SHA-256 dérivée des octets UTF-8 exacts.
- Les erreurs métier sont structurées par path, code et message.
- Le backend reste l'autorité pour la Taxonomy, Package, prix, concurrence et transaction.
- L'export utilise Blob, Object URL, lien temporaire puis nettoyage.

## 29. Préparer les IDs de taxonomie après la migration 079

La migration 079 crée les 7 Categories et 36 Subcategories INDIVIDUAL nécessaires au nouveau
catalogue, mais leurs IDs `BIGSERIAL` dépendent de l'environnement. Un document Product Import V2
doit donc être construit après la migration, à partir des IDs réellement retournés par l'Admin ou
lus dans la base en résolvant les noms FR et l'audience `INDIVIDUAL`.

Chaque opération Create conserve ensuite ces valeurs sous forme de chaînes JSON dans
`publications[].category_id` et `publications[].subcategory_id`. Le dry-run vérifie la paire exacte,
son audience et son état actif. La migration 079 ne crée aucun Product ni Publication : elle rend
seulement les 36 paires de taxonomie disponibles pour ce contrôle.
