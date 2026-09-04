# API de gestion des catégories FoodShop

Cette API V1 permet à un administrateur de lister, créer, modifier et supprimer
les catégories du catalogue. Elle traverse les couches HTTP, métier et
persistance sans placer de règle SQL dans le handler.

## Architecture

```text
Client HTTP
    │ cookie de session (+ X-CSRF-Token pour une mutation)
    ▼
Router
    ▼
Middleware d'authentification ou de mutation
    ▼
RequireAdmin
    ▼
Handler catégories → Service catégories → Repository catégories → PostgreSQL
       JSON             règles métier          SQL paramétré        categories
```

`api/cmd/server/main.go` construit le repository avec le pool PostgreSQL, puis
injecte successivement le repository dans le service et le service dans le
handler. `api/internal/http/router.go` associe ensuite ce handler aux routes.

## Modèle PostgreSQL

La table `categories`, créée par la migration 006, contient :

| Colonne | Rôle |
|---|---|
| `id BIGSERIAL PRIMARY KEY` | Identifiant entier 64 bits unique |
| `name VARCHAR(255) NOT NULL` | Nom présenté dans le catalogue |
| `active BOOLEAN NOT NULL DEFAULT TRUE` | Activation logique |
| `created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()` | Instant de création |
| `updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()` | Instant de dernière modification |

Une catégorie inactive reste en base et continue d'être retournée par la liste
administrateur. La désactivation ne modifie ni les sous-catégories ni les
produits associés.

### Migration 035

`035_enforce_category_name.sql` renforce les règles déjà appliquées par le
service :

- le nom doit contenir entre 1 et 255 caractères PostgreSQL ;
- le premier et le dernier caractère ne peuvent pas être l'espace ASCII
  `U+0020` ;
- l'index unique `categories_name_ci_uidx` porte sur `LOWER(name)`.

L'unicité est donc insensible à la casse selon `LOWER` de PostgreSQL. Par
exemple, une catégorie `Boissons` empêche la création de `boissons`. Le service
reste responsable de normaliser l'entrée avant l'écriture, tandis que la base
garantit l'intégrité face aux accès concurrents ou aux autres clients SQL.

## Règles sur le nom

Le service retire uniquement les espaces ASCII `U+0020` situés au début et à la
fin. Il n'utilise pas une normalisation générale des espaces Unicode : une
tabulation ou une espace insécable n'est pas silencieusement transformée.

Après ce retrait, le texte doit être un UTF-8 valide et contenir de 1 à 255
runes Go. Compter les runes mesure les caractères Unicode décodés plutôt que les
octets de leur encodage UTF-8.

```text
"  Boissons  "
        │ retrait de U+0020 aux extrémités
        ▼
"Boissons"
        │ validation UTF-8 et 1..255 runes
        ▼
Repository → PostgreSQL
```

## Contrat HTTP

Toutes les réponses de cette API portent `Cache-Control: no-store`. Les
identifiants `BIGINT` sont encodés comme chaînes JSON afin de conserver leur
précision dans les clients JavaScript.

### `GET /admin/categories`

La route demande une session valide et le rôle exact `ADMIN`. Aucun header CSRF
n'est nécessaire, car cette lecture ne modifie pas l'état.

Réponse `200 OK` :

```json
{
  "categories": [
    {"id": "12", "name": "Boissons", "active": true}
  ]
}
```

La liste suit l'ordre croissant des identifiants et comprend les catégories
actives et inactives. `HEAD` suit la même route, sans corps reçu par le client.

### `POST /admin/categories`

Cette mutation exige une session, un `X-CSRF-Token` correspondant à la session
et le rôle `ADMIN`.

```json
{"name": "  Boissons  "}
```

Le service normalise le nom. PostgreSQL fournit `active=true`. Une création
réussie retourne `201 Created`, un header `Location: /admin/categories/{id}` et
le DTO `category`.

```text
JSON brut → Handler → Service trim/validation → Repository INSERT
                                                   │
                                                   ▼
                         201 + Location ← DTO ← RETURNING PostgreSQL
```

Le champ `active` n'est pas accepté à la création : le décodeur JSON refuse les
champs inconnus.

### `PUT /admin/categories/{id}`

La mutation exige les mêmes contrôles de session, CSRF et rôle. L'identifiant
doit être un entier décimal positif canonique : `12` est accepté, tandis que
`0`, `01`, un signe ou du texte est refusé.

Les deux champs sont obligatoires :

```json
{"name": "Épicerie", "active": false}
```

Le repository exécute l'écriture même lorsque les valeurs sont identiques et
renouvelle `updated_at` avec `NOW()`. Une réussite retourne `200 OK` et le DTO
mis à jour.

### `DELETE /admin/categories/{id}`

La mutation exige également session, CSRF et rôle administrateur. Une réussite
retourne `204 No Content`, sans corps.

```text
DELETE catégorie
    ├─ sous-catégorie liée → FK fk_subcategory_category → 409 conflict
    ├─ produit lié         → FK fk_product_category     → 409 conflict
    └─ aucune dépendance                               → 204
```

Le repository ne supprime aucune dépendance en cascade. PostgreSQL refuse la
suppression tant qu'une sous-catégorie ou un produit référence la catégorie.

## DTO et erreurs

Le DTO public d'une catégorie contient seulement `id`, `name` et `active`. Les
timestamps restent internes au modèle et à la persistance.

| Situation | Statut | Code JSON |
|---|---:|---|
| JSON ou identifiant invalide | 400 | `invalid_request` |
| Session absente ou invalide | 401 | `unauthorized` |
| Média autre que `application/json` | 415 | `unsupported_media_type` |
| Corps supérieur à 16 KiB | 413 | `payload_too_large` |
| CSRF absent ou incorrect sur une mutation | 403 | `csrf_invalid` |
| Utilisateur authentifié sans rôle ADMIN | 403 | `forbidden` |
| Nom déjà utilisé sans distinction de casse | 409 | `conflict` |
| Catégorie encore référencée | 409 | `conflict` |
| Catégorie absente lors d'un update/delete | 404 | `not_found` |
| Erreur technique | 500 | `internal_error` |

L'ordre des middlewares est observable : une session invalide produit 401
avant le contrôle CSRF ; avec une session valide, un CSRF invalide produit 403
avant le contrôle du rôle ; avec session et CSRF valides, un rôle insuffisant
produit `403 forbidden`.

## Responsabilités des couches

- Le **Handler** traite HTTP : media type, taille et forme du JSON, paramètre de
  chemin, statuts, headers et DTO.
- Le **Service** applique les règles métier : retrait des espaces ASCII,
  validation UTF-8 et limite de 255 runes.
- Le **Repository** exécute les requêtes SQL, récupère les valeurs avec
  `RETURNING` et traduit précisément les contraintes PostgreSQL connues.
- **PostgreSQL** garantit durablement les contraintes de nom, l'unicité et les
  clés étrangères, y compris en présence de requêtes concurrentes.

## Limites V1 et évolutions futures

- Il n'existe pas de route publique de lecture des catégories.
- Il n'existe pas de pagination, recherche, tri configurable ou filtre actif.
- Il n'existe pas d'API de gestion des sous-catégories dans ce périmètre.
- La désactivation ne se propage pas automatiquement aux éléments associés.
- L'unicité repose sur `LOWER` PostgreSQL, sans normalisation Unicode avancée.
- Une future version pourra ajouter pagination, filtres, audit et gestion des
  sous-catégories en conservant la séparation Handler/Service/Repository.
