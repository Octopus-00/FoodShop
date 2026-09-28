# FoodShop — Documentation pédagogique du backend Go

## Objectif

Cette documentation apprend le backend Go à partir du vrai serveur FoodShop. Chaque notion
est reliée à un fichier, un flux ou un choix présent dans le dépôt. Elle s'adresse à une
personne qui connaît les bases de la programmation, mais découvre Go ou l'architecture d'un
serveur HTTP.

Le parcours expliquera progressivement comment le processus démarre, reçoit une requête,
applique les règles de sécurité et de métier, dialogue avec PostgreSQL, produit une réponse,
travaille en arrière-plan et s'arrête proprement.

## Comment utiliser cette documentation

Les documents sont conçus pour être lus dans l'ordre. Gardez le dépôt ouvert à côté du cours,
suivez les liens vers le code et reformulez chaque schéma avec vos propres mots.

Commencez par [SERVER-B — Démarrage, composition et architecture](SERVER-B-demarrage-et-architecture.md),
puis [SERVER-C — HTTP, routeur, validation et erreurs](SERVER-C-http-routeur-validation-erreurs.md),
[SERVER-D — Authentification, sessions, CSRF et permissions](SERVER-D-auth-sessions-csrf-permissions.md),
[SERVER-E — PostgreSQL, repositories, transactions, verrous et migrations](SERVER-E-postgresql-repositories-transactions-migrations.md),
[SERVER-F — Users, Companies, Employees et Profile](SERVER-F-users-companies-employees-profile.md),
[SERVER-G — Catalogue, Taxonomy et Products](SERVER-G-catalogue-taxonomy-products.md),
[SERVER-H — Promotions, Stock, Packaging, Storage et File Deletion](SERVER-H-promotions-stock-packaging-storage.md),
[SERVER-I — Money, Quantity, Pricing, TVA et arrondis](SERVER-I-money-quantity-pricing-tva-arrondis.md),
[SERVER-J — Checkout, idempotence et création de commande](SERVER-J-checkout-idempotence-creation-commande.md),
[SERVER-K — Lifecycle Admin Orders, validation et transitions](SERVER-K-admin-orders-lifecycle-validation.md),
[SERVER-L — Invoices, TVA, PDF et Credit Notes](SERVER-L-invoices-tva-pdf-credit-notes.md)
et [SERVER-M — Claims, décisions, outcomes et replacements](SERVER-M-claims-decisions-outcomes-replacements.md),
[SERVER-N — Delivery, calendriers, horaires Company et Seller Settings](SERVER-N-delivery-calendriers-settings.md),
puis [SERVER-O — Communication, observabilité et exploitation](SERVER-O-communication-observabilite-exploitation.md),
[SERVER-P — Tests Go, HTTP et PostgreSQL](SERVER-P-tests-go-http-postgresql.md) et enfin
[SERVER-Q — Audit final d'exhaustivité](SERVER-Q-audit-exhaustivite.md).
Ces premiers chapitres donnent la carte nécessaire pour aborder les domaines métier dans les
chapitres suivants.

## Parcours prévu

| Phase | Sujet |
|---|---|
| SERVER-A | Audit global du backend, utilisé comme référence de départ |
| SERVER-B | [Démarrage, composition et architecture du serveur](SERVER-B-demarrage-et-architecture.md) |
| SERVER-C | [HTTP, routeur, handlers, validation JSON et erreurs](SERVER-C-http-routeur-validation-erreurs.md) |
| SERVER-D | [Authentification, sessions, CSRF, mots de passe et permissions](SERVER-D-auth-sessions-csrf-permissions.md) |
| SERVER-E | [PostgreSQL, repositories, transactions, verrous et migrations](SERVER-E-postgresql-repositories-transactions-migrations.md) |
| SERVER-F | [Users, Companies, Employees et Profile](SERVER-F-users-companies-employees-profile.md) |
| SERVER-G | [Catalogue, Taxonomy et Products](SERVER-G-catalogue-taxonomy-products.md) |
| SERVER-H | [Promotions, Stock, Packaging, Storage et File Deletion](SERVER-H-promotions-stock-packaging-storage.md) |
| SERVER-I | [Money, Quantity, Pricing, TVA et arrondis](SERVER-I-money-quantity-pricing-tva-arrondis.md) |
| SERVER-J | [Checkout, idempotence et création de commande](SERVER-J-checkout-idempotence-creation-commande.md) |
| SERVER-K | [Lifecycle Admin Orders, édition, validation, stock et transitions](SERVER-K-admin-orders-lifecycle-validation.md) |
| SERVER-L | [Invoices, TVA, PDF et Credit Notes](SERVER-L-invoices-tva-pdf-credit-notes.md) |
| SERVER-M | [Claims, décisions, outcomes et replacements](SERVER-M-claims-decisions-outcomes-replacements.md) |
| SERVER-N | [Delivery, calendriers, horaires Company et Seller Settings](SERVER-N-delivery-calendriers-settings.md) |
| SERVER-O | [Communication, observabilité et exploitation](SERVER-O-communication-observabilite-exploitation.md) |
| SERVER-P | [Tests Go, HTTP et PostgreSQL](SERVER-P-tests-go-http-postgresql.md) |
| SERVER-Q | [Audit final d'exhaustivité](SERVER-Q-audit-exhaustivite.md) et [matrice des fichiers](SERVER-Q-matrice-fichiers.md) |

SERVER-A est un audit de référence et n'est pas matérialisé par un cours dans ce dossier.
SERVER-B constitue le premier cours pédagogique complet.

## Méthode pédagogique

Chaque sujet suit autant que possible cette progression :

```text
concept
  → fichier réel
  → extrait court
  → explication
  → schéma
  → exemple FoodShop
  → exercice
```

## Conventions de lecture

- Un chemin comme [`api/cmd/server/main.go`](../../api/cmd/server/main.go) est un lien vers le code.
- Les blocs `text` représentent des structures ou des flux conceptuels.
- Les blocs Go proviennent du projet, sauf lorsqu'ils sont signalés comme pseudo-code.
- Les diagrammes montrent les relations principales ; le code reste l'autorité.
- Aucune valeur de secret ou de credential n'est reproduite dans cette documentation.

## Index par sujet

| Besoin | Chapitre |
|---|---|
| Comprendre le démarrage et la configuration | SERVER-B |
| Suivre une requête et son contrat HTTP | SERVER-C |
| Étudier l'authentification et les permissions | SERVER-D |
| Comprendre PostgreSQL et les transactions | SERVER-E |
| Étudier Users et Companies | SERVER-F |
| Étudier Products et le Catalogue | SERVER-G |
| Étudier Promotions, Stock, Packaging et Storage | SERVER-H |
| Vérifier les calculs financiers | SERVER-I |
| Suivre Checkout et l'idempotence | SERVER-J |
| Suivre le lifecycle Admin d'une Order | SERVER-K |
| Comprendre Invoice, PDF et Credit Notes | SERVER-L |
| Comprendre Claims et Replacements | SERVER-M |
| Comprendre calendriers et Settings | SERVER-N |
| Exploiter et observer le serveur | SERVER-O |
| Lire et écrire les tests | SERVER-P |
| Vérifier la couverture fichier par fichier | SERVER-Q |

## Audit final et maintenance

SERVER-Q a audité la documentation au commit :

```text
90d0a4683abdd82aed46484aa770bbcbfd551f63
docs(backend): explain go http and postgresql testing
```

Le périmètre final compte 681 fichiers backend pertinents : 326 `COMPLETE`, 355 `SUFFICIENT`,
0 `PARTIAL` et 0 `MISSING`. Cette couverture mesure la capacité à comprendre les responsabilités
et workflows, pas une paraphrase de chaque ligne.

Après une évolution, mettez à jour le chapitre métier, puis les chapitres transversaux concernés
(HTTP, PostgreSQL, exploitation ou tests). Recomptez fichiers, packages, routes, repositories et
migrations, puis réauditez la matrice SERVER-Q et tous les liens locaux.
