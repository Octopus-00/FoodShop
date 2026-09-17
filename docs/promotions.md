# Promotions produits FoodShop

## Objectif

L'API Promotions V1 permet à un administrateur de consulter, créer, remplacer
et supprimer la configuration promotionnelle d'un produit. Elle garantit qu'un
prix promotionnel reste strictement inférieur au prix normal et calcule son
applicabilité sans stocker ce résultat temporel.

## Architecture

```text
Admin HTTP
   ↓
Router
   ↓
Auth / CSRF / ADMIN
   ↓
Promotion Handler
   ↓
Promotion Service
   ↓
Promotion Repository
   ↓
PostgreSQL
```

Le serveur construit un unique Repository Products à partir du pool PostgreSQL.
Le Service Promotions réutilise ce repository comme lecteur de Product. Un
Repository Promotions, un Service et un Handler complètent ensuite la chaîne.

## Schéma PostgreSQL

La table `product_promotions`, créée avant l'étape 46, contient :

| Colonne | Rôle |
|---|---|
| `id BIGSERIAL PRIMARY KEY` | Identifiant de la promotion |
| `product_id BIGINT NOT NULL` | Product auquel appartient la promotion |
| `promotional_price_cents INTEGER NOT NULL` | Prix promotionnel en centimes CHF |
| `minimum_quantity INTEGER NULL` | Seuil en nombre de conditionnements ; `NULL` pour une promotion standard |
| `starts_at TIMESTAMPTZ NULL` | Début facultatif de l'applicabilité |
| `ends_at TIMESTAMPTZ NULL` | Fin facultative de l'applicabilité |
| `active BOOLEAN NOT NULL` | Choix administratif persistant |
| `created_at TIMESTAMPTZ NOT NULL` | Instant de création |
| `updated_at TIMESTAMPTZ NOT NULL` | Instant de dernière modification |

La clé étrangère vers `products(id)` conserve `ON DELETE CASCADE`. Supprimer un
Product supprime donc sa configuration promotionnelle courante.

## Migration 042

`042_enforce_product_promotions.sql` renforce la table existante sans la
recréer et sans corriger silencieusement les données :

- `uq_product_promotions_product_id` impose au plus une promotion par Product ;
- le prix promotionnel doit être strictement positif ;
- si les deux dates existent, `ends_at` doit être strictement postérieur à
  `starts_at` ;
- un trigger sur Promotion vérifie son prix face au prix normal ;
- un trigger sur Product protège l'invariant lors d'un changement du prix
  normal ;
- les violations de l'invariant croisé utilisent le SQLSTATE `23514` et la
  contrainte logique `chk_product_promotion_below_product_price`.

Le Migration Runner fournit la transaction. La migration ne contient donc pas
de `BEGIN` ou `COMMIT` manuel.

## Modèle Promotion

Le modèle Go `Promotion` représente la ligne persistée. Il contient les deux
identifiants, le prix, les dates, `Active` et les timestamps. Il n'a pas de tags
JSON : le Handler utilise un DTO public distinct.

La cardinalité V1 est :

```text
Product 1 ───── 0..1 Promotion
```

Le Repository utilise un UPSERT sur `product_id`. Une seconde configuration
met à jour la ligne existante, conserve son identifiant et son `created_at`, et
renouvelle `updated_at`.

## Règles métier

Une configuration valide respecte simultanément :

```text
promotional_price_cents > 0
promotional_price_cents < products.price_cents
minimum_quantity IS NULL OR minimum_quantity > 0
ends_at > starts_at              si les deux bornes existent
```

Un conflit est refusé. FoodShop ne modifie automatiquement ni le Product ni la
Promotion pour rendre les valeurs compatibles.

## Active et Effective

`active` est une décision administrative stockée. `effective` est calculé à un
instant donné :

```text
promotion.active
AND product.active
AND (starts_at IS NULL OR now >= starts_at)
AND (ends_at IS NULL OR now < ends_at)
```

Exemples :

- Product actif, Promotion active et dates courantes : `effective=true` ;
- Product inactif : `effective=false` ;
- Promotion future : `effective=false` ;
- Promotion expirée : `effective=false`.

Une Promotion peut rester `active=true` lorsque son Product est inactif. Elle
ne rend jamais le Product commandable et n'est pas désactivée automatiquement.

## Dates

Chaque borne est facultative. `starts_at=NULL` signifie qu'aucun début ne
retarde la Promotion. `ends_at=NULL` signifie qu'aucune fin ne l'arrête
automatiquement.

Le début est inclusif et la fin exclusive :

```text
starts_at <= now < ends_at
```

L'API exige RFC3339 avec un décalage explicite. `Z`, `+02:00`, `-05:00` et les
fractions valides sont acceptés. Une heure locale comme
`2026-09-10T08:00:00` est refusée, car elle ne désigne pas un instant sans
ambiguïté.

## Prix promotionnel

Les montants utilisent des centimes CHF entiers, jamais des nombres flottants.
Pour un prix normal de `1000`, une Promotion à `800` est valide. Une Promotion
à `1000` ou `1100` est refusée.

Les validations du Service donnent un retour rapide. Le Repository, les
contraintes et les triggers PostgreSQL restent l'autorité face aux accès
concurrents et au SQL direct.

## Invariant lors d'une modification du Product

La présence d'une Promotion protège aussi les mises à jour du prix normal :

```text
prix normal initial : 1000
Promotion          : 800

nouveau prix 900 → accepté
nouveau prix 800 → refusé
nouveau prix 700 → refusé
```

Cette règle porte sur la configuration persistée. Elle s'applique même si la
Promotion est inactive, future ou expirée, ou si le Product est inactif. La
notion temporelle `effective` n'intervient pas dans cet invariant.

## Concurrence

Les écritures utilisent le même ordre de verrouillage :

```text
Promotion UPSERT : Product FOR UPDATE → écriture Promotion
Product UPDATE   : Product FOR UPDATE → lecture Promotion → écriture Product
```

L'ordre commun évite une inversion classique de verrous. Après le verrou
Product, aucune écriture concurrente ne peut rendre la comparaison obsolète
avant le commit. Les triggers PostgreSQL restent la dernière barrière.

## Repository

Le Repository Promotions fournit trois opérations :

- `GetByProductID` lit la configuration par Product ;
- `Upsert` verrouille le Product puis crée ou remplace la Promotion ;
- `DeleteByProductID` verrouille le Product puis supprime la Promotion si elle
  existe.

La suppression est idempotente pour un Product existant. Un Product absent
reste une erreur. Les erreurs PostgreSQL connues deviennent des sentinelles
métier, tandis que les causes techniques restent inspectables sans être
publiées dans les réponses HTTP.

## Service

Le Service valide l'identifiant, le prix et l'ordre des dates. Il charge le
Product pour vérifier que le prix promotionnel est inférieur au prix normal,
puis délègue au Repository.

Pour une réponse GET ou PUT, il capture `now` une seule fois et calcule
`PromotionState.Effective`. Il ne connaît ni HTTP, ni JSON, ni pgx.

## Handler

Le Handler traite le protocole HTTP : identifiant de chemin, Content-Type,
taille, JSON strict, dates RFC3339, DTO, headers, statuts et erreurs publiques.
Il ne contient ni requête SQL ni règle d'applicabilité temporelle.

L'API Admin courante expose `minimum_quantity` comme un entier JSON nullable.
`null` désigne une promotion standard ; une valeur positive désigne le nombre
minimal de conditionnements requis. `promotional_price_net_cents` reste le prix
promotionnel final en centimes. Pour PATCH, une propriété absente conserve le
seuil existant, tandis que `"minimum_quantity": null` le supprime.

PUT est un remplacement complet et exige les cinq propriétés suivantes :

```json
{
  "price_cents": 800,
  "minimum_quantity": null,
  "active": true,
  "starts_at": null,
  "ends_at": null
}
```

`product_id`, les timestamps et `effective` ne peuvent pas être fournis par le
client.

## Routes

| Méthode | Chemin | Action |
|---|---|---|
| `GET` | `/admin/promotions` | Lister les publications et leur Promotion pour une audience |
| `POST` | `/admin/promotions` | Créer une Promotion pour une audience |
| `PATCH` | `/admin/promotions/{id}` | Modifier une Promotion ; seuil absent conservé, `null` supprimé |
| `POST` | `/admin/promotions/{id}/disable` | Désactiver une Promotion sans modifier son seuil |
| `GET` | `/admin/products/{id}/promotion` | Lire la Promotion |
| `PUT` | `/admin/products/{id}/promotion` | Créer ou remplacer la Promotion |
| `DELETE` | `/admin/products/{id}/promotion` | Supprimer la Promotion |

Les trois routes par Product sont conservées comme contrat legacy pour
l'audience `INDIVIDUAL`. Elles transportent elles aussi `minimum_quantity` ; le
trigger de synchronisation ne modifie jamais une Promotion `COMPANY`. HEAD
emprunte GET et ne renvoie pas de corps. Il n'existe aucune route publique.

## Authentification et CSRF

GET et HEAD suivent :

```text
RequireAuthentication → RequireAdmin → Handler
```

POST, PATCH, PUT et DELETE suivent :

```text
RequireMutationAuthentication → RequireAdmin → Handler
```

Pour une mutation, l'ordre observable est session, preuve CSRF, identité, rôle
ADMIN, puis Handler. USER et EMPLOYEE reçoivent `403 forbidden`.

## DTO public

Une réponse contient seulement :

```json
{
  "promotion": {
    "id": "123",
    "product_id": "456",
    "price_cents": 800,
    "minimum_quantity": null,
    "active": true,
    "starts_at": null,
    "ends_at": null,
    "effective": true,
    "created_at": "2026-09-05T07:01:02Z",
    "updated_at": "2026-09-05T07:02:02Z"
  }
}
```

Les identifiants `BIGINT` deviennent des chaînes JSON afin de préserver leur
précision dans les clients JavaScript. Les timestamps sont normalisés en UTC.
`effective` n'est jamais stocké dans PostgreSQL.

## EffectivePrice

`EffectivePrice` est une fonction métier pure : elle ne consulte ni base, ni
HTTP, ni horloge globale. L'appelant lui fournit le prix normal, l'état du
Product, une Promotion éventuelle et un instant.

```text
Product
+
Promotion
+
Now
   ↓
EffectivePrice
   ↓
PriceCents
PromotionApplied
```

La fonction revient au prix normal si la Promotion ne s'applique pas ou si elle
reçoit un prix ou une plage de dates incohérents. Elle ne panique pas, ne borne
pas automatiquement une valeur et n'invente aucun prix.

## Erreurs HTTP

Toutes les réponses Promotions portent `Cache-Control: no-store`.

| Statut | Code public | Situation principale |
|---:|---|---|
| 400 | `invalid_request` | Identifiant, JSON, date ou valeur invalide |
| 401 | `unauthorized` | Session absente ou invalide |
| 403 | `csrf_invalid` | Preuve CSRF absente ou fausse sur une mutation |
| 403 | `forbidden` | Rôle différent de ADMIN |
| 404 | `not_found` | Product ou Promotion absent |
| 409 | `conflict` | Prix incompatible avec l'état Product/Promotion |
| 413 | `payload_too_large` | Corps supérieur à 16 KiB |
| 415 | `unsupported_media_type` | Content-Type non JSON |
| 500 | `internal_error` | Erreur technique masquée |

Les identifiants doivent être des entiers décimaux positifs canoniques tenant
dans `int64`. Zéro, signe, espaces, zéros initiaux et dépassement sont refusés.

## Validation E2E

Les tests traversent le vrai Router, les middlewares, le Handler, le Service,
les Repositories et PostgreSQL. Ils couvrent notamment création et mise à jour,
dates, Product inactif, conflits de prix, suppression idempotente, cascade,
sécurité ADMIN/CSRF, contraintes directes et concurrence Product–Promotion.

Les tests de concurrence utilisent deux connexions et des verrous contrôlés,
sans délai arbitraire. Les fixtures et tâches Outbox sont nettoyées après les
scénarios.

## Limites V1

Ne sont pas implémentés :

- plusieurs promotions par Product ;
- historique commercial détaillé des remises ;
- Orders, panier et checkout ;
- catalogue public et Angular ;
- campagnes ou filtres globaux Promotions ;
- combinaisons de plusieurs promotions sur une publication.

Les handlers actuels suivent aussi le comportement de `encoding/json` pour les
clés répétées : la dernière valeur gagne. Cette dette concerne la couche HTTP
transversale ; elle ne constitue pas une règle métier Promotions souhaitée.

## Future couche Orders

La couche métier Orders/checkout n'est pas encore implémentée. Son contrat
prévu est :

```text
charger Product
→ charger la Promotion éventuelle
→ capturer now
→ appeler promotions.EffectivePrice
→ snapshotter result.PriceCents dans order_items.unit_price_cents
```

La V1 prévoit de snapshotter uniquement le prix réellement payé. Elle n'ajoute
pas `original_price_cents`, `promotion_applied` ou un autre snapshot de la
Promotion en base.

## Points à retenir

- un Product possède au plus une Promotion configurée ;
- une Promotion est standard (`minimum_quantity=null`) ou conditionnée par un
  seuil entier strictement positif ;
- le prix promotionnel est positif et strictement inférieur au prix normal ;
- `active` est stocké, tandis que `effective` est calculé ;
- les dates suivent un début inclusif et une fin exclusive ;
- Product et Promotion utilisent un ordre de verrouillage commun ;
- `EffectivePrice` fournit une source métier centrale pour le prix applicable ;
- l'API est privée à ADMIN et protège toutes ses mutations par CSRF ;
- PostgreSQL garantit les invariants même face au SQL direct et aux accès
  concurrents.
