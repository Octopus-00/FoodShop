# API de gestion des sous-catégories FoodShop

Cette API V1 permet à un administrateur de lister, créer, modifier et supprimer
les sous-catégories du catalogue. Une sous-catégorie appartient à une catégorie
parente. L'API conserve ce lien pendant toute la vie de la sous-catégorie.

## Architecture

```text
Client HTTP
    │ cookie de session (+ X-CSRF-Token pour une mutation)
    ▼
Router
    ▼
Authentification → contrôle CSRF pour une mutation → rôle ADMIN
    ▼
Handler
    ▼
Service
    ▼
Repository
    ▼
PostgreSQL
```

Chaque couche a une responsabilité précise :

- le Router associe les méthodes et chemins HTTP aux handlers, puis applique les
  contrôles de sécurité dans le bon ordre ;
- le Handler valide le protocole HTTP et transforme JSON en valeurs Go ;
- le Service applique les règles métier, notamment celles du nom ;
- le Repository exécute du SQL paramétré et traduit les résultats PostgreSQL ;
- PostgreSQL garantit les relations, les contraintes et l'unicité en présence
  de plusieurs requêtes concurrentes.

`api/cmd/server/main.go` construit cette chaîne avec le pool PostgreSQL HTTP
déjà utilisé par les catégories : Repository → Service → Handler → Router. Il
n'ouvre aucune connexion supplémentaire pour les sous-catégories.

## Migration 036

`036_enforce_subcategory_name.sql` complète les contraintes du schéma avec trois
objets :

- `chk_subcategory_name_normalized` exige un nom non vide, déjà débarrassé des
  espaces ASCII périphériques. `BTRIM(name)`, sans second argument, retire ici
  l'espace ASCII `U+0020` aux extrémités ;
- `subcategories_category_name_ci_uidx` rend unique la combinaison
  `(category_id, LOWER(name))`. Deux sous-catégories d'un même parent ne peuvent
  donc pas différer uniquement par la casse. Le même nom reste permis sous deux
  catégories différentes ;
- `idx_products_subcategory_id` indexe le côté enfant de la relation entre
  `products` et `subcategories`. PostgreSQL ne crée pas automatiquement cet
  index pour une clé étrangère. Il aide les recherches et la vérification de
  `ON DELETE RESTRICT` lors d'une suppression.

La migration ne contient ni transaction explicite ni correction de données. Le
Migration Runner fournit la transaction. Si des données existantes enfreignent
la nouvelle règle, la migration échoue au lieu de les modifier silencieusement.
L'index simple `idx_subcategories_category_id` existant n'est pas recréé.

## Modèle et règle du nom

Le modèle interne `Subcategory` contient l'identifiant, l'identifiant du parent,
le nom, l'état actif et les dates de création et de modification. Il ne porte
aucun tag JSON : le Handler utilise des DTO dédiés pour maîtriser la réponse
publique.

Le Service applique exactement cette règle au nom :

```go
strings.Trim(name, " ")
```

Cette expression retire uniquement les espaces ASCII `U+0020` au début et à la
fin. Les espaces internes, les tabulations et les espaces insécables restent
inchangés. Le Service ne normalise pas Unicode et ne convertit pas la casse.

Après ce retrait, le nom doit être un UTF-8 valide et contenir entre 1 et 255
runes Go. Une rune représente un point de code Unicode décodé ; cette limite ne
compte donc pas simplement les octets UTF-8.

Le Service ne valide pas les identifiants. La forme d'un identifiant reçu par
HTTP appartient au Handler, tandis que l'existence d'une ligne et les relations
appartiennent à PostgreSQL et au Repository.

## Parent obligatoire et immuable

À la création, `category_id` est obligatoire. Le Repository l'insère avec le
nom, et la clé étrangère exige que la catégorie parente existe. Une catégorie
inactive peut toujours recevoir une sous-catégorie depuis cette API
d'administration.

À la modification, `category_id` est interdit par le JSON strict. Ni le Service
ni la requête SQL `UPDATE` ne permettent de le changer. Une sous-catégorie ne
peut donc pas changer de parent via l'API V1.

## Repository

Le Repository exécute quatre opérations SQL paramétrées :

- `Create` insère `category_id` et `name`. La base fournit `active=true` par sa
  valeur par défaut ;
- `List` retourne toutes les lignes dans l'ordre `category_id ASC, id ASC` ;
- `Update` modifie uniquement `name`, `active` et `updated_at` ;
- `Delete` tente une suppression directe. Le nombre de lignes affectées indique
  si la sous-catégorie existait.

Les erreurs PostgreSQL attendues deviennent des erreurs sentinelles :

| Erreur | Signification |
|---|---|
| `ErrSubcategoryNotFound` | La sous-catégorie demandée n'existe pas |
| `ErrSubcategoryNameConflict` | Ce parent possède déjà ce nom, sans distinction de casse |
| `ErrSubcategoryInUse` | Un produit référence encore la sous-catégorie |
| `ErrParentCategoryNotFound` | La catégorie parente de la création n'existe pas |

Le mapping vérifie à la fois le SQLSTATE PostgreSQL et le nom exact de la
contrainte. Une autre clé étrangère ou contrainte ajoutée plus tard ne sera ainsi
pas classée par erreur comme un résultat métier connu. Les autres erreurs sont
conservées comme causes techniques, sans exposer leur texte dans la réponse HTTP.

## Service

Le Service connaît le modèle métier, mais ni HTTP, ni JSON, ni pgx. Il normalise
et valide le nom pour `Create` et `Update`, puis appelle le Repository. `List` et
`Delete` délèguent directement. Les erreurs du Repository sont propagées sans
ajouter un wrapper qui gênerait leur identification avec `errors.Is`.

## Handler et contrat JSON

Le Handler accepte uniquement `Content-Type: application/json` pour POST et PUT.
Il limite le corps à 16 KiB, exige un UTF-8 valide, refuse les champs inconnus,
les documents multiples et les données supplémentaires après le JSON.

Les identifiants HTTP sont des entiers décimaux ASCII, canoniques, strictement
positifs et compatibles avec `int64`. Par exemple, `12` est accepté tandis que
`01`, `+1`, `0` et une valeur hors de `int64` sont refusés.

Les `BIGINT` sont exposés sous forme de chaînes JSON pour conserver leur valeur
exacte dans un client JavaScript :

```json
{
  "subcategory": {
    "id": "42",
    "category_id": "7",
    "name": "Fruits frais",
    "active": true
  }
}
```

POST renvoie `201 Created` et un header
`Location: /admin/subcategories/{id}`. PUT exige `name` et `active`. DELETE
ignore volontairement son corps et son `Content-Type`, puis répond `204 No
Content` sans corps. Les dates `created_at` et `updated_at` restent internes et
ne sont jamais exposées dans les DTO HTTP.

## Routes et sécurité

L'API expose exactement ces quatre routes :

| Méthode | Chemin | Action |
|---|---|---|
| `GET` | `/admin/subcategories` | Lister |
| `POST` | `/admin/subcategories` | Créer |
| `PUT` | `/admin/subcategories/{id}` | Modifier |
| `DELETE` | `/admin/subcategories/{id}` | Supprimer |

Il n'existe aucun endpoint public, aucun GET de détail et aucun PATCH dans la
V1. Le `ServeMux` moderne permet également à HEAD d'emprunter la route GET.

La lecture suit cet ordre :

```text
session valide → rôle ADMIN → Handler
```

Les mutations suivent cet ordre :

```text
session valide → preuve CSRF valide → rôle ADMIN → Handler
```

Une session invalide produit `401 unauthorized`. Une session valide accompagnée
d'une preuve CSRF absente ou incorrecte produit `403 csrf_invalid`. Une session
et une preuve CSRF valides avec un rôle USER ou EMPLOYEE produisent `403
forbidden`. Le Handler n'est appelé qu'après ces contrôles.

## Erreurs HTTP

| Statut | Code public | Cas principaux |
|---|---|---|
| `400` | `invalid_request` | JSON ou identifiant invalide, champs absents ou interdits |
| `404` | `not_found` | Parent ou sous-catégorie absent |
| `409` | `conflict` | Nom déjà utilisé sous le parent ou sous-catégorie liée à un produit |
| `413` | `payload_too_large` | Corps supérieur à 16 KiB |
| `415` | `unsupported_media_type` | Content-Type JSON absent ou incorrect |
| `500` | `internal_error` | Erreur technique non publiable |

Les réponses de cette API utilisent `Cache-Control: no-store`. Les erreurs
techniques sont masquées : aucun texte SQL ou détail interne n'entre dans le
contrat public.

## Validation réelle HTTP et PostgreSQL

La validation E2E de l'étape 44 a exercé la chaîne complète sur PostgreSQL :

- création réelle et retrait des espaces ASCII périphériques ;
- doublon sous le même parent refusé avec `409`, mais même nom sous un autre
  parent accepté avec `201` ;
- parent absent refusé avec `404` et parent inactif accepté ;
- modification réelle du nom et de l'état actif, sans changement de parent ;
- suppression libre avec `204` et suppression d'une sous-catégorie utilisée par
  un produit refusée avec `409` ;
- accès USER et EMPLOYEE refusés, et CSRF exigé avant le contrôle ADMIN pour les
  mutations ;
- comportement HEAD et réponses `405 Method Not Allowed` vérifiés ;
- fixtures produit, sous-catégories, catégories, comptes et sessions nettoyées
  après les contrôles.

## Limite connue pour Products

La table `products` possède à la fois `category_id` et `subcategory_id`. Chaque
colonne possède sa propre clé étrangère, mais PostgreSQL n'impose pas encore que
la sous-catégorie choisie appartienne à la catégorie stockée sur le même
produit. Cette cohérence sera traitée pendant l'étape Products.

## Points à retenir

- le Handler protège le contrat HTTP, le Service porte les règles métier et le
  Repository traduit PostgreSQL ;
- le parent est obligatoire à la création et immuable dans la V1 ;
- l'unicité du nom est insensible à la casse à l'intérieur d'une catégorie ;
- les mutations exigent session, CSRF puis rôle ADMIN dans cet ordre ;
- les identifiants `BIGINT` deviennent des chaînes JSON et les timestamps restent
  internes ;
- les contraintes PostgreSQL complètent les validations Go face aux accès
  concurrents.
