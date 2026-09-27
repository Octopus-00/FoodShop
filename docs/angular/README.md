# FoodShop — Documentation pédagogique Angular

## Objectif

Cette documentation permet d'apprendre Angular à partir du vrai frontend de FoodShop.
Elle ne décrit pas une application fictive : chaque notion est reliée à un fichier, un flux
ou un choix actuellement présent dans le dépôt.

Le but est de comprendre progressivement comment le navigateur charge FoodShop, comment
Angular construit l'application, comment les pages communiquent avec l'API Go et comment
les différentes fonctionnalités sont organisées.

## Public cible

Ce parcours s'adresse notamment :

- à une personne qui débute avec Angular ;
- à un développeur junior qui connaît déjà un peu HTML, CSS et JavaScript ;
- à une personne qui reprend le projet FoodShop ;
- à un développeur backend qui souhaite comprendre le frontend ;
- à toute personne qui veut relier les concepts Angular à une application réelle.

## Comment utiliser cette documentation

Les documents sont conçus pour être lus dans l'ordre. Chaque phase s'appuie sur les notions
présentées dans les phases précédentes.

Commencez par [DOC-B — Démarrage et structure](DOC-B-demarrage-et-structure.md), puis lisez
[DOC-C — Routing, lazy loading et layouts](DOC-C-routing-lazy-loading-layouts.md), puis
[DOC-D — Authentification, session, CSRF et guards](DOC-D-auth-session-csrf-guards.md), puis
[DOC-E — Signals, RxJS et gestion d'état](DOC-E-signals-rxjs-gestion-etat.md), puis
[DOC-F — Catalogue et composants Shop](DOC-F-catalogue-et-composants-shop.md), puis
[DOC-G — Panier, contexte Company et Checkout](DOC-G-panier-contexte-company-checkout.md), puis
[DOC-H — Commandes et factures client](DOC-H-commandes-factures-client.md), puis
[DOC-I — Architecture Admin et data-access](DOC-I-architecture-admin-data-access.md), puis
[DOC-J — Orders et Claims Admin](DOC-J-orders-claims-admin.md), puis
[DOC-K — Products, Taxonomy, Stock et Promotions Admin](DOC-K-products-taxonomy-stock-promotions.md), puis
[DOC-L — Import / Export JSON Product V2](DOC-L-import-export-json-product-v2.md), puis
[DOC-M — Comprendre et tester une application Angular](DOC-M-tests-angular.md), puis
[DOC-N — Styles, responsive et Angular Material](DOC-N-styles-responsive-angular-material.md), puis
[DOC-O — Exercices guidés et parcours de lecture autonome](DOC-O-exercices-parcours-lecture.md).
Consultez ensuite les compléments [DOC-P1 — Public, Auth, Profile et shell Shop](DOC-P1-public-auth-profile-shell-shop.md)
et [DOC-P2 — Admin Users, Companies, Settings et services transverses](DOC-P2-admin-users-companies-settings.md),
puis l'[audit final DOC-P](DOC-P-audit-exhaustivite.md) et sa
[matrice exhaustive](DOC-P-matrice-fichiers.md).

Pendant la lecture :

1. gardez le dépôt ouvert à côté de la documentation ;
2. suivez les liens vers les vrais fichiers ;
3. lisez d'abord le rôle général du fichier ;
4. revenez ensuite sur les extraits expliqués ;
5. dessinez les flux avec vos propres mots ;
6. terminez les exercices avant de consulter leur corrigé.

## Parcours prévu

| Phase | Sujet |
|---|---|
| DOC-A | Audit global du frontend, utilisé comme référence de départ |
| DOC-B | [Démarrage Angular et structure globale](DOC-B-demarrage-et-structure.md) — terminé |
| DOC-C | [Routing, lazy loading et layouts](DOC-C-routing-lazy-loading-layouts.md) — terminé |
| DOC-D | [Authentification, session, CSRF et guards](DOC-D-auth-session-csrf-guards.md) — terminé |
| DOC-E | [Signals, RxJS et gestion de l'état](DOC-E-signals-rxjs-gestion-etat.md) — terminé |
| DOC-F | [Catalogue et composants Shop](DOC-F-catalogue-et-composants-shop.md) — terminé |
| DOC-G | [Panier, contexte Company et checkout](DOC-G-panier-contexte-company-checkout.md) — terminé |
| DOC-H | [Commandes et factures client](DOC-H-commandes-factures-client.md) — terminé |
| DOC-I | [Architecture Admin et couche data-access](DOC-I-architecture-admin-data-access.md) — terminé |
| DOC-J | [Orders et Claims Admin](DOC-J-orders-claims-admin.md) — terminé |
| DOC-K | [Products, Taxonomy, Stock et Promotions Admin](DOC-K-products-taxonomy-stock-promotions.md) — terminé |
| DOC-L | [Import / Export JSON Product V2](DOC-L-import-export-json-product-v2.md) — terminé |
| DOC-M | [Comprendre et tester une application Angular](DOC-M-tests-angular.md) — terminé |
| DOC-N | [Styles, responsive et Angular Material](DOC-N-styles-responsive-angular-material.md) — terminé |
| DOC-O | [Exercices guidés et parcours de lecture autonome](DOC-O-exercices-parcours-lecture.md) — terminé |
| DOC-P1 | [Public, Auth, Profile et shell Shop](DOC-P1-public-auth-profile-shell-shop.md) — complément terminé |
| DOC-P2 | [Admin Users, Companies, Settings et services transverses](DOC-P2-admin-users-companies-settings.md) — complément terminé |
| DOC-P | [Audit final d'exhaustivité](DOC-P-audit-exhaustivite.md) et [matrice fichier par fichier](DOC-P-matrice-fichiers.md) — terminé |

DOC-A est un audit de référence. Il n'est pas nécessairement matérialisé par un document
dans ce dossier. DOC-B constitue le premier cours pédagogique complet.

## Parcours débutant final

- **Découverte** : DOC-B → DOC-C → DOC-D → DOC-E.
- **Shop** : DOC-F → DOC-G → DOC-H → DOC-P1.
- **Admin** : DOC-I → DOC-J → DOC-K → DOC-L → DOC-P2.
- **Autonomie** : DOC-M → DOC-N → DOC-O.
- **Vérification** : DOC-P et sa matrice exhaustive.

## Index par sujet

| Je veux comprendre… | Document |
|---|---|
| Démarrage et structure | DOC-B |
| Routing et layouts | DOC-C |
| Authentification et guards | DOC-D |
| Signals, RxJS et état | DOC-E |
| Catalogue Shop | DOC-F |
| Panier, Company et checkout | DOC-G |
| Commandes et factures client | DOC-H |
| Architecture Admin | DOC-I |
| Orders et Claims Admin | DOC-J |
| Products, Taxonomy, Stock et Promotions | DOC-K |
| Import/Export JSON | DOC-L |
| Tests | DOC-M |
| Styles et responsive | DOC-N |
| Lecture autonome du code | DOC-O |
| Public, Profile et shell Shop | DOC-P1 |
| Users, Companies, Settings et Packaging | DOC-P2 |
| Couverture d'un fichier précis | DOC-P et sa matrice |

La couverture finale auditée est de 422 fichiers pertinents : 151 `COMPLETE`, 271
`SUFFICIENT`, 0 `PARTIAL` et 0 `MISSING`.

## Méthode pédagogique

Chaque sujet suit autant que possible la progression suivante :

```text
concept
  → fichier réel
  → extrait de code réel
  → explication
  → schéma
  → exemple FoodShop
  → points à retenir
  → exercice
```

Les extraits restent courts. La documentation apprend à lire le code du dépôt au lieu de le
recopier intégralement.

## Conventions de lecture

- Un chemin comme [`client/src/main.ts`](../../client/src/main.ts) est un lien vers le code.
- Les blocs `text` représentent des flux ou des structures conceptuelles.
- Les blocs TypeScript, HTML et SCSS proviennent du projet, sauf lorsqu'ils sont explicitement
  présentés comme pseudo-code.
- Les diagrammes montrent les relations principales. Ils ne remplacent pas le code.
- Les termes importants sont expliqués lors de leur première utilisation.

## Baseline

DOC-B a été rédigé à partir du commit :

```text
92383045d52cf71df846c68273228837f77d012d
fix(admin): hide out-of-stock order products
```

La documentation décrit le code tel qu'il existe à cette baseline. Si l'application évolue,
les extraits et les liens devront être revérifiés.
