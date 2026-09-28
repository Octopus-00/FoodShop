# SERVER-I — Money, Quantity, Pricing, TVA et arrondis

## Objectif

Ce chapitre explique les primitives numériques et le calcul financier réellement exécuté par
FoodShop au commit `d34aafd7f24034ca0514182a436daed197d452f3`. Le fil conducteur est le suivant :

```text
Quantity × prix unitaire HT
  → base HT exacte de chaque ligne
  → somme HT exacte et groupes par taux
  → HT de commande arrondi au CHF 0.05
  → TVA de chaque groupe arrondie au centime
  → TTC brut
  → TTC final arrondi au CHF 0.05
```

Les sources principales sont [`money.go`](../../api/internal/orders/money.go),
[`quantity.go`](../../api/internal/orders/quantity.go),
[`checkout_pricing.go`](../../api/internal/orders/checkout_pricing.go) et leurs tests. Les noms
« arrondi au centime » et « arrondi au CHF 0.05 » décrivent ici les opérations prouvées par le
code. Pour toutes les valeurs métier, qui sont non négatives, l'implémentation ajoute la moitié
du pas puis effectue une division entière : une valeur exactement à mi-chemin monte.

## 1. Pourquoi éviter `float64` ?

Un nombre binaire flottant ne représente pas exactement la plupart des fractions décimales.
Ainsi, `0.1 + 0.2` peut produire une approximation voisine de `0.30000000000000004`. Ce défaut
n'est pas grave pour beaucoup de mesures, mais il devient dangereux lorsqu'un centime, une
contrainte SQL ou un résultat fiscal doit être reproductible.

FoodShop emploie donc quatre techniques complémentaires :

- des entiers pour les prix unitaires en centimes ;
- des entiers mis à l'échelle pour Quantity et VATRate ;
- `big.Int` encapsulé pour les montants pouvant dépasser `int64` ;
- des colonnes PostgreSQL `NUMERIC`, décimales et exactes.

Aucune règle métier ne repose sur `float32` ou `float64`.

## 2. Les granularités monétaires

Le mot « montant » recouvre plusieurs précisions :

| Niveau | Exemple | Usage |
|---|---:|---|
| francs suisses | CHF 105.00 | affichage humain |
| centimes | `10500` | prix unitaire et montants finaux |
| millièmes de centime | `10500.000` | calcul HT exact intermédiaire |

Un prix unitaire de `3500` signifie CHF 35.00 HT. Une base exacte de `1.499` signifie 1,499
centime, pas CHF 1.499. Le suffixe du champ et le type Go empêchent de confondre ces échelles.

## 3. Inventaire des types centraux

| Type Go | Signification | Unité interne | Type PostgreSQL principal | Exemple |
|---|---|---|---|---|
| `Quantity` | quantité exacte | milli-unité | `NUMERIC(12,3)` | `1.500` |
| `UnitPriceCents` | prix unitaire HT | centime | `INTEGER` | `3500` |
| `VATRate` | taux de TVA | centième de pourcentage | `NUMERIC(5,2)` | `8.10` ↔ `810` |
| `ExactAmount` | base HT non arrondie | millième de centime | `NUMERIC(22,3)` ou `NUMERIC(24,3)` | `24.875` |
| `Cents` | montant final non négatif | centime | `NUMERIC(21,0)` | `10500` |
| `CashRoundingCents` | écart signé du TTC | centime | `SMALLINT` | `-2` à `2` |
| `TTCRoundingPolicy` | règle historique du TTC | texte | `TEXT` | `CENT`, `CASH_0_05` |
| `LinePricingModel` | version de formule d'une ligne | enum | `line_pricing_model` | `LEGACY`, `PACKAGE_V2` |

`ExactAmount` utilise une capacité de 22 chiffres pour une ligne et 24 chiffres pour une somme.
Les trois décimales sont comprises dans cette précision. `Cents` accepte au maximum 21
chiffres. Les limites Go reproduisent les capacités des colonnes SQL.

## 4. `UnitPriceCents`

`UnitPriceCents` est un alias de `int32`. `NewUnitPriceCents` refuse zéro et les valeurs
négatives avec `ErrInvalidUnitPrice`. La borne positive maximale est donc `math.MaxInt32`.
Le type est envoyé à PostgreSQL comme `INTEGER` et sérialisé dans les API sous forme de nombre
ou de chaîne selon le DTO concerné. Sa signification reste toujours « prix unitaire HT en
centimes ».

Il n'existe pas de parseur décimal de francs pour ce type : les entrées concernées fournissent
un entier de centimes, puis le handler en contrôle la plage avant d'appeler le constructeur.

La création via le constructeur est importante : convertir directement un entier en
`UnitPriceCents` contournerait la validation. Les repositories relisent également les données
persistées de manière défensive.

## 5. `Cents`

`Cents` encapsule un `big.Int` privé. Son domaine est `[0, 10^21 - 1]`, identique à
`NUMERIC(21,0)` non négatif. `ParseCents` accepte uniquement la représentation entière
canonique renvoyée par PostgreSQL :

```text
acceptés : 0, 1, 790, 999999999999999999999
refusés  : +1, -1, 01, 1.0, 1e2, " 1"
```

`PostgreSQLString` rend l'entier décimal exact. `Subtract` ne mute aucun opérande ; un résultat
négatif devient `ErrCentsOutOfRange`. L'addition interne et la soustraction repassent toutes
deux par le même contrôle de capacité.

## 6. `ExactAmount` et `big.Int`

`ExactAmount` encapsule des millièmes de centime dans un `big.Int`. Par exemple :

```text
0.125 unité × 199 centimes = 24.875 centimes exacts
```

Le champ est privé. Les constructeurs copient le `big.Int`, et chaque addition crée un nouvel
entier. Cette discipline est indispensable parce que les méthodes de `big.Int` mutent leur
receveur. Elle évite qu'un calcul sur une copie modifie silencieusement un montant déjà stocké
dans une autre structure.

`newExactAmount` refuse une valeur négative ou hors capacité. Une ligne est limitée à
`10^22 - 1` millièmes de centime ; un total à `10^24 - 1`. Les tests couvrent le dernier total
acceptable et le premier overflow : 465 lignes maximales tiennent, 466 échouent.

## 7. Parsing et formats réseau/SQL

Le parsing n'effectue jamais d'arrondi. Une précision excessive est une erreur :

- Quantity : au plus trois décimales ;
- VATRate : au plus deux décimales ;
- Cents : aucune décimale.

Les chaînes canoniques SQL rendent toujours l'échelle attendue : Quantity `2.000`, VATRate
`8.10`, ExactAmount `10500.000`, Cents `10500`. Les DTO HTTP exposent les grands montants et
les valeurs exactes comme chaînes afin que JavaScript ne perde pas de précision. Les IDs sont
également des chaînes dans les surfaces concernées.

## 8. `Quantity` et les milli-unités

`Quantity` contient un `int64` privé nommé `milliUnits`. Une unité vaut 1000 milli-unités :

| Texte | Valeur interne |
|---:|---:|
| `1` ou `1.000` | 1000 |
| `1.5` | 1500 |
| `0.125` | 125 |

`ParseQuantity` refuse les espaces, signes positifs, exposants, virgules, fractions de plus de
trois chiffres, zéro et nombres négatifs. Le maximum est `999999999.999`, soit neuf chiffres
entiers et trois décimales. `PostgreSQLString` émet toujours trois décimales.

Le package ne publie aucun getter de la représentation interne. Les additions cumulatives qui
doivent préserver cette abstraction sont réalisées par PostgreSQL puis reparsées.

## 9. LEGACY et PACKAGE_V2

Les deux modèles coexistent pour empêcher le recalcul de l'historique avec une nouvelle
sémantique.

| Modèle | Unités | Quantité | Formule HT exacte |
|---|---|---|---|
| `LEGACY` | `PIECE`, `BOUTEILLE`, `COLIS`, `KG`, `G`, `L`, `ML` | décimale pour masse/volume, entière pour unités discrètes | quantité × prix |
| `PACKAGE_V2` | `PIECE`, `COLIS`, `BOUTEILLE`, `KG` | nombre entier de conditionnements | voir ci-dessous |

Pour PACKAGE_V2, `ValidatePackageV2Count` exige un multiple de 1000 milli-unités. Une quantité
`1.5` est donc refusée même pour KG. Les formules sont :

```text
PIECE, COLIS, BOUTEILLE : quantity × prix unitaire HT
KG                     : quantity × poids_kg du conditionnement × prix HT/kg
```

Pour KG, `package_weight_kg` doit être présent, positif et parsable comme Quantity. Pour une
autre unité PACKAGE_V2, il ne participe pas au calcul.

Exemples vérifiés par les tests :

| Unité | Données | HT exact |
|---|---|---:|
| PIECE | 3 × 400 | `1200.000` |
| COLIS | 2 × 2500 | `5000.000` |
| BOUTEILLE | 6 × 350 | `2100.000` |
| KG | 2 × 1.500 kg × 3500 | `10500.000` |

`LinePricingModel` et `package_weight_kg` sont snapshotés sur OrderItem puis InvoiceItem. Une
ancienne ligne KG LEGACY à `1.500` conserve donc son sens historique ; elle ne devient jamais
1,5 conditionnement PACKAGE_V2.

## 10. De la ligne au HT exact

`ExactLineAmount` multiplie directement les milli-unités par le prix en centimes. Le produit
est déjà en millièmes de centime : aucune division ni aucun arrondi n'intervient.

`ExactPackageV2LineAmount` commence par valider le Product et la quantité. Pour les unités hors
KG, il délègue à `ExactLineAmount`. Pour KG, il multiplie le nombre entier de conditionnements,
les millièmes de kg et le prix par kg.

La promotion est sélectionnée avant cette étape. Le prix choisi devient un
`UnitPriceCents`, puis la formule de ligne s'applique exactement de la même manière.

## 11. `line_total_cents`

Chaque ligne conserve deux snapshots distincts :

- `line_ht_exact_cents` : la base exacte, avec trois décimales ;
- `line_total_cents` : cette base arrondie au centime par `RoundToCents`.

L'arrondi de ligne sert à l'affichage et à l'historique. Le total de commande ne somme pas ces
lignes déjà arrondies : il somme les bases exactes. Deux lignes de `0.001` centime ont chacune
un `line_total_cents` de `0`, mais leur total exact est bien `0.002`.

## 12. Arrondi au centime

Pour un montant exact positif exprimé en millièmes de centime, `RoundToCents` exécute :

```text
(milliCents + 500) / 1000, division entière
```

Les tests verrouillent notamment :

| Exact | Centimes |
|---:|---:|
| `0.499` | `0` |
| `0.500` | `1` |
| `24.499` | `24` |
| `24.500` | `25` |

La valeur exactement à mi-chemin monte. Cette preuve permet de qualifier la règle, pour ce
domaine non négatif, d'arrondi au plus proche avec égalité vers le haut.

## 13. Somme HT exacte

`CalculateExactTotals` additionne d'abord toutes les bases exactes. Cette règle est souvent
résumée par « ROUND(SUM), pas SUM(ROUND) » :

```text
lignes exactes → somme exacte → arrondi du total
```

Elle préserve les fractions qui se compensent ou s'accumulent. Le même parcours construit en
parallèle une somme exacte par taux de TVA. L'ordre d'entrée ne change pas le résultat ; les
groupes rendus sont triés par taux.

## 14. `VATRate` et les groupes TVA

`VATRate` stocke des centièmes de pourcentage dans un `int32`. `8.10` devient `810` et `2.6`
devient `260`. Le parser accepte une notation décimale non signée sans espace, complète la
fraction à deux chiffres sans l'arrondir et borne la valeur à `999.99`, capacité de
`NUMERIC(5,2)`. Zéro est autorisé.

Les lignes de même taux sont regroupées avant calcul :

```text
8.10 % : somme de toutes les bases exactes à 8.10
2.60 % : somme de toutes les bases exactes à 2.60
0.00 % : somme de toutes les bases exactes à 0.00
```

Pour chaque groupe, FoodShop conserve la base exacte et une base d'affichage arrondie au
centime. La TVA est toutefois calculée depuis la base exacte, jamais depuis la base affichée.
Le taux vient de la Tax Category liée au Product : les repositories de catalogue et de pricing
joignent `products.tax_category_id` à `tax_categories`, puis parsèrent son `rate`. L'OrderItem
snapshotte ensuite le taux lui-même ; une simple lecture historique ne rejoint plus la Tax
Category courante.

## 15. Calcul et arrondi de la TVA

Soit `B` la base en millièmes de centime et `R` le taux en centièmes de pourcentage. La TVA en
centimes est :

```text
TVA = (B × R + 5 000 000) / 10 000 000
```

La division est entière. Le dénominateur combine les 1000 millièmes de centime et les 10000
unités du pourcentage mis à l'échelle. L'ajout de la moitié du dénominateur applique le même
arrondi au plus proche, égalité vers le haut, sur les valeurs non négatives.

L'arrondi intervient une seule fois par taux. Calculer et arrondir la TVA ligne par ligne
produirait un autre résultat et ne correspond pas à HEAD.

## 16. HT de commande au CHF 0.05

Le HT exact global passe par `RoundToFiveCents` :

```text
((milliCents + 2500) / 5000) × 5
```

Il est donc arrondi au multiple de cinq centimes le plus proche, avec égalité vers le haut.

| Fin du montant en centimes | Résultat relatif |
|---|---|
| 0, 1, 2 | 0 |
| 3, 4, 5, 6, 7 | 5 |
| 8, 9 | 10 |

Par exemple, `17372.000` devient `17370`, tandis que `17374.000` devient `17375`. La politique
HT fut introduite par la migration 063. Les anciennes lignes gardent `CENT`; les nouvelles
commandes calculées par le runtime courant utilisent la politique à cinq centimes.

## 17. TTC brut, cash rounding et TTC final

Après le calcul du HT arrondi et de la TVA totale :

```text
TTC brut = total_ht_cents + total_vat_cents
TTC final = TTC brut arrondi au CHF 0.05
cash_rounding_cents = TTC final - TTC brut
```

L'écart appartient forcément à `[-2, 2]`. La migration 064 stocke la politique TTC et cet
écart sur Orders et Invoices. Les contraintes SQL vérifient que l'écart explique exactement la
différence.

| Dernier chiffre du TTC brut | TTC final relatif | Écart |
|---:|---:|---:|
| 0 | 0 | 0 |
| 1 | 0 | -1 |
| 2 | 0 | -2 |
| 3 | 5 | +2 |
| 4 | 5 | +1 |
| 5 | 5 | 0 |
| 6 | 5 | -1 |
| 7 | 5 | -2 |
| 8 | 10 | +2 |
| 9 | 10 | +1 |

`CalculateExactTotals` rend toujours `CASH_0_05` dans le runtime actuel.

## 18. Cash, invoice et PaymentMode

Le nom « cash rounding » décrit la règle arithmétique, mais le code ne branche pas sur
`PaymentMode`. Une commande `INVOICE` et une commande `DELIVERY` empruntent le même calcul.
Le mode de paiement ne choisit donc ni l'arrondi HT ni l'arrondi TTC.

`CENT` reste une politique persistée valide pour les commandes et factures historiques. Les
readers et l'Issuer doivent la comprendre afin de ne pas réinterpréter le passé.

## 19. Promotions et seuil de quantité

Le prix effectif est décidé avant le calcul de ligne. Pour PACKAGE_V2,
`EffectivePriceForQuantity` compare le nombre entier de conditionnements au seuil. La
comparaison est inclusive : une quantité égale au minimum active la promotion. En dessous, le
prix normal est conservé.

Une promotion avec seuil n'est pas appliquée au chemin LEGACY, car sa Quantity peut représenter
une masse ou un volume fractionnaire. Une fois le prix normal ou promotionnel choisi, il est
snapshoté dans l'OrderItem ; aucune étape ultérieure ne relit le prix courant du catalogue.

## 20. Checkout autoritaire

[`checkout_pricing.go`](../../api/internal/orders/checkout_pricing.go) suit cet ordre :

```text
requête validée
  → Products/publications verrouillés
  → promotion effective à l'instant logique
  → validation Quantity PACKAGE_V2
  → choix UnitPriceCents
  → calcul exact de chaque ligne
  → stocks verrouillés et contrôlés
  → CalculateExactTotals
  → contrôle du minimum Individual
  → snapshots Order et OrderItems
```

Le navigateur ne fournit ni prix, ni taux de TVA, ni poids autoritaire. Checkout les relit des
Products et publications verrouillés. Les nouvelles lignes sont PACKAGE_V2.

## 21. Minimum de commande

Le minimum Individual est de 4000 centimes HT, soit CHF 40.00. Une Company n'a pas ce minimum.
La comparaison porte sur `TotalHTCents`, donc après l'arrondi global au CHF 0.05.

Les tests KG à CHF 1.00/kg prouvent la frontière :

| HT exact | HT arrondi | Individual |
|---:|---:|---|
| `3997.000` | `3995` | refusé |
| `3998.000` | `4000` | accepté |
| `3999.000` | `4000` | accepté |
| `4000.000` | `4000` | accepté |

Cette règle explique pourquoi il faut identifier précisément le montant comparé avant de lire
une condition `>= 4000`.

## 22. Validation du panier

La validation du panier recalcule l'éligibilité et le prix effectif pour chaque quantité
PACKAGE_V2. Elle projette aussi un prix TTC unitaire informatif avec `GrossUnitPrice` : HT d'une
unité arrondi au centime plus TVA de cette base exacte. Elle ne produit pas les totaux définitifs
de la future commande et n'applique pas l'arrondi au CHF 0.05 à ce prix unitaire.

Checkout reste l'autorité transactionnelle finale. Une validation de panier réussie n'est pas
une réservation de stock ni un gel de prix.

## 23. Repricing Admin

L'édition d'une Order PENDING et sa validation Admin réutilisent les mêmes fonctions de pricing
et `CalculateExactTotals`. Le repricing respecte le `LinePricingModel` de chaque snapshot :

- une ligne LEGACY conserve sa formule historique ;
- une ligne PACKAGE_V2 conserve son poids de conditionnement ;
- une ligne nouvellement ajoutée est PACKAGE_V2 ;
- la validation stricte rejette un Product devenu indisponible.

Le test d'Admin repricing vérifie notamment `2 × 1.500 kg × 3500 = 10500.000` et la différence
entre promotion à seuil PACKAGE_V2 et ligne LEGACY.

## 24. Snapshots Order

Une Order conserve : `total_ht_exact_cents`, `total_ht_cents`, `total_vat_cents`,
`cash_rounding_cents`, `total_ttc_cents` et la politique TTC. Chaque OrderItem conserve la
Quantity, l'unité, le prix HT, le taux, le HT exact, le total de ligne, le modèle de pricing et,
pour KG PACKAGE_V2, le poids.

Ces champs rendent le document historique autonome. Un changement futur de Product, de prix,
de TVA, de poids ou de promotion ne doit pas recalculer l'Order.

## 25. Invoice et allocation des centimes

L'Invoice copie les totaux et snapshots de l'Order. L'Issuer ne recalcule pas le prix de vente.
Il valide la cohérence :

```text
total_ttc = total_ht + total_vat + cash_rounding
```

Pour ses InvoiceItems, [`allocation.go`](../../api/internal/invoices/allocation.go) répartit les
totaux autoritaires :

1. chaque HT exact de ligne est d'abord arrondi au centime ;
2. l'écart vers le HT global à cinq centimes est distribué de façon déterministe selon les
   restes, puis l'ID de ligne ;
3. la TVA autoritaire de chaque groupe est distribuée selon les restes du calcul fiscal ;
4. chaque TTC de ligne devient son HT alloué plus sa TVA allouée.

Cette allocation permet aux lignes de sommer exactement aux totaux du document. Elle ne change
pas les bases exactes ni les résumés TVA. À l'émission, `credit_applied_cents` vaut `0` et
`amount_due_cents` vaut le TTC ; le règlement par avoir est une couche séparée.

## 26. Credit Note et calcul marginal

Une Claim acceptée avec outcome CREDIT_NOTE ne reprend pas le cash rounding de la commande.
`LineTTCCentsForPricingModel` calcule, pour une quantité cumulée `q` :

```text
F(q) = arrondi_au_centime(HT exact(q))
     + arrondi_au_centime(TVA sur HT exact(q))
```

Le service charge la quantité cumulée déjà acceptée pour la même OrderItem et matérialise :

```text
montant du nouvel avoir = F(après) - F(avant)
```

Ce calcul marginal évite de perdre ou de créer un centime lorsque plusieurs Claims découpent la
même ligne. Le vecteur de test central est :

```text
F(0.500) = 108
F(1.000) = 215
deuxième tranche = 215 - 108 = 107
108 + 107 = 215
```

Le modèle de pricing et le poids viennent de l'OrderItem historique. Un marginal inférieur à
un centime produit `ErrCreditNoteAmountTooSmall` et fait rollbacker la décision.

## 27. Autorités courantes et historiques

| Donnée | Autorité | Peut être recalculée depuis le Product courant ? |
|---|---|---:|
| HT exact de ligne | snapshot OrderItem | non |
| total de ligne arrondi | snapshot OrderItem | non |
| totaux Order | snapshot Order | non |
| résumé TVA | snapshot Invoice/Order | non |
| prix effectif du panier courant | Product/publication/promotion courants | oui, avant Checkout |
| montant Credit Note | snapshots historiques + quantité cumulée | oui, selon la formule versionnée |

Les valeurs exactes servent aux agrégations et aux preuves. Les valeurs en centimes servent aux
montants payables et à l'affichage. L'une ne remplace pas l'autre.

## 28. Sérialisation

Les DTO Orders et Claims utilisent `PostgreSQLString` pour Quantity, VATRate, ExactAmount et
Cents. Les totaux monétaires susceptibles d'atteindre `NUMERIC(21,0)` sont des chaînes JSON.
Cette décision évite la limite de précision entière de JavaScript.

Les montants sont exprimés en centimes : le frontend est responsable de transformer `10500` en
`CHF 105.00` pour l'affichage, sans refaire les calculs métier. `cash_rounding_cents` est signé ;
les autres montants centraux sont non négatifs.

Conversions de lecture : `1` centime vaut CHF 0.01, `4000` vaut CHF 40.00 et `10500` vaut
CHF 105.00. Ce formatage peut se faire par quotient et reste, sans convertir le calcul métier en
flottant.

## 29. Colonnes financières de référence

| Table | Colonne conceptuelle | Type SQL | Rôle |
|---|---|---|---|
| `orders` | `total_ht_exact_cents` | `NUMERIC(24,3)` | somme HT exacte |
| `orders` | `total_ht_cents`, `total_vat_cents`, `total_ttc_cents` | `NUMERIC(21,0)` | totaux payables |
| `orders` | `cash_rounding_cents` | `SMALLINT` | écart TTC signé |
| `orders` | politiques HT/TTC | texte contraint | interprétation historique |
| `order_items` | `quantity` | `NUMERIC(12,3)` | Quantity snapshotée |
| `order_items` | `unit_price_cents` | `INTEGER` | prix HT snapshoté |
| `order_items` | `vat_rate` | `NUMERIC(5,2)` | taux snapshoté |
| `order_items` | `line_ht_exact_cents` | `NUMERIC(22,3)` | base exacte de ligne |
| `order_items` | `line_total_cents` | `NUMERIC(21,0)` | base arrondie au centime |
| `order_items` | `pricing_model`, `package_weight_kg` | enum, `NUMERIC(12,3)` | version de formule |
| `invoices` | totaux et cash rounding | mêmes domaines que l'Order | copie documentaire |
| `invoice_items` | quantité, prix, taux, base exacte et totaux alloués | `NUMERIC`/`INTEGER` | snapshots de facture |
| `invoice_vat_summaries` | bases exacte/arrondie et TVA | `NUMERIC(24,3)`, `NUMERIC(21,0)` | preuve par taux |

## 30. Exact, persisté et affiché

| Valeur | Exacte/intermédiaire | Persistée | Affichée | Pourquoi |
|---|---:|---:|---:|---|
| `line_ht_exact_cents` | oui | oui | diagnostic/détail | agréger sans perte |
| `line_total_cents` | non, centime | oui | oui | lecture d'une ligne |
| `total_ht_exact_cents` | oui | oui | parfois | preuve du total |
| `total_ht_cents` | non, pas de 5 | oui | oui | total HT autoritaire |
| base TVA exacte | oui | oui sur Invoice | parfois | calcul fiscal |
| base TVA arrondie | non, centime | oui sur Invoice | oui | résumé lisible |
| `total_vat_cents` | non, centime | oui | oui | total fiscal |
| `cash_rounding_cents` | non, centime signé | oui | si non nul | expliquer le TTC |
| `total_ttc_cents` | non, pas de 5 courant | oui | oui | montant final |

## 31. Erreurs et bornes

| Erreur | Cause typique |
|---|---|
| `ErrInvalidUnitPrice` | prix nul ou négatif |
| `ErrInvalidQuantitySyntax` | espace, exposant, virgule ou texte mal formé |
| `ErrNonPositiveQuantity` | zéro ou valeur négative |
| `ErrQuantityPrecision` | plus de trois décimales |
| `ErrQuantityOutOfRange` | dépassement de `NUMERIC(12,3)` |
| `ErrFractionalQuantity` | quantité fractionnaire pour un compte entier |
| `ErrInvalidPackageWeight` | poids KG absent, nul ou invalide |
| `ErrInvalidVATRateSyntax` | notation TVA mal formée |
| `ErrNegativeVATRate` | taux négatif |
| `ErrVATRatePrecision` | plus de deux décimales |
| `ErrVATRateOutOfRange` | dépassement de `NUMERIC(5,2)` |
| `ErrExactAmountOutOfRange` | base exacte trop grande |
| `ErrInvalidCentsSyntax` | Cents non canonique |
| `ErrCentsOutOfRange` | montant négatif ou trop grand |
| `ErrEmptyPricedLines` | agrégation sans ligne |
| `ErrInvalidCashRounding` | écart hors de `[-2,2]` ou incohérence persistée |

Les handlers traduisent les erreurs métier prévues en réponses publiques neutres. Les erreurs de
capacité et les incohérences persistées restent des erreurs techniques ; aucun détail SQL ne
doit traverser l'API.

## 32. Migrations financières structurantes

| Migration | Apport |
|---|---|
| `046_preserve_exact_order_invoice_money.sql` | bases exactes, totaux élargis, TVA exacte |
| `049_align_order_item_line_total.sql` | `line_total_cents` en `NUMERIC(21,0)` et contrainte d'arrondi |
| `063_round_order_totals_to_five_cents.sql` | politique d'arrondi HT `CENT`/`CASH_0_05` |
| `064_add_ttc_cash_rounding.sql` | politique TTC et écart signé sur Orders/Invoices |
| `067_materialize_claim_credit_notes.sql` | montants d'avoir exacts en centimes |
| `068_add_credit_note_settlement.sql` | avoir appliqué et montant dû sur Invoice |
| `071_add_quantity_v2_foundation.sql` | formule versionnée LEGACY/PACKAGE_V2 et poids KG snapshoté |
| `072_add_promotion_minimum_quantity.sql` | seuil entier facultatif sur les promotions |

La migration 046 a reconstruit les champs exacts historiques uniquement à partir de ce qui était
alors connaissable et a laissé certaines contraintes `NOT VALID` pour ne pas prétendre prouver
un passé incomplet. Les migrations 063 et 064 ont initialisé l'historique en `CENT`, puis défini
`CASH_0_05` pour les nouvelles données. La migration 071 protège les deux formules par des
contraintes SQL.

## 33. Tableau des unités

| Unité | LEGACY | PACKAGE_V2 | Poids requis en V2 | Signification V2 |
|---|---:|---:|---:|---|
| PIECE | oui, entière | oui, entière | non | nombre de pièces |
| COLIS | oui, entière | oui, entière | non | nombre de colis |
| BOUTEILLE | oui, entière | oui, entière | non | nombre de bouteilles |
| KG | oui, décimale | oui, entière | oui | nombre de conditionnements pondérés |
| G | oui, décimale | non | — | historique uniquement |
| L | oui, décimale | non | — | historique uniquement |
| ML | oui, décimale | non | — | historique uniquement |

## 34. Tableau des arrondis

| Étape | Entrée | Pas | Fonction |
|---|---|---:|---|
| affichage d'une ligne HT | HT exact de ligne | 1 centime | `RoundToCents` |
| base affichée d'un groupe TVA | somme exacte du groupe | 1 centime | `RoundToCents` |
| TVA d'un groupe | base exacte × taux | 1 centime | `calculateVAT` |
| total HT courant | somme HT exacte | 5 centimes | `RoundToFiveCents` |
| total TTC courant | HT arrondi + TVA | 5 centimes | `roundTTCToFiveCents` |
| Credit Note | HT exact et TVA séparément | 1 centime chacun | `LineTTCCentsForPricingModel` |

## 35. Tableau TVA

| Représentation du taux | Base | Calcul | Arrondi | Résultat stocké |
|---|---|---|---|---|
| centièmes de %, ex. `810` | somme exacte des lignes à 8.10 % | `B × 810 / 10 000 000` avec B en milli-centimes | une fois au centime, égalité vers le haut | base exacte, base au centime, TVA en centimes |
| `260` | somme exacte des lignes à 2.60 % | même formule | même règle | groupe 2.60 séparé |
| `0` | somme exacte des lignes à 0 % | résultat nul | aucun effet | groupe 0.00 conservable |

## 36. Tableau des consommateurs

| Consommateur | Prix courant | Snapshot historique | Totalise |
|---|---:|---:|---:|
| Catalogue | oui | non | prix unitaire informatif |
| validation panier | oui | non | non |
| Checkout | oui, sous verrous | crée les snapshots | oui |
| édition/validation Admin | selon opération | respecte le modèle des lignes | oui |
| Invoice | non | copie Order | alloue les totaux aux lignes |
| Claim Credit Note | non | OrderItem | calcule un marginal cumulatif |

## 37. Exemple complet simple

Prenons une ligne PACKAGE_V2 KG : deux conditionnements de 1.500 kg à CHF 35.00/kg, TVA
8.10 %.

```text
HT exact       = 2 × 1.500 × 3500 = 10500.000 centimes
HT ligne       = 10500 centimes
HT commande    = 10500 centimes, déjà multiple de 5
TVA du groupe  = arrondi(10500.000 × 8.10 %) = 851 centimes
TTC brut       = 10500 + 851 = 11351 centimes
TTC final      = arrondi de 11351 au multiple de 5 = 11350 centimes
cash rounding  = -1 centime
```

Le montant final est CHF 113.50.

## 38. Exemple multi-TVA vérifié

Les tests combinent `10000.000` centimes à 8.10 %, `10000.000` à 2.60 % et `100.000` à
0 %. Le résultat est :

```text
HT exact et HT = 20100
TVA 8.10 %     = 810
TVA 2.60 %     = 260
TVA 0 %        = 0
TVA totale     = 1070
TTC final      = 21170
```

Les groupes sont rendus dans l'ordre `0.00`, `2.60`, `8.10`, indépendamment de l'ordre des
lignes.

## 39. Exemple de cash rounding vérifié

Dix unités à 355 centimes et dix unités à 1155 centimes, toutes à 2.60 %, donnent :

```text
HT exact       = 15100.000
HT arrondi     = 15100
TVA            = 393
TTC brut       = 15493
TTC final      = 15495
cash rounding  = +2
```

L'écart ne modifie ni le HT exact ni la TVA ; il est conservé séparément.

## 40. Exemple promotion

Supposons une PIECE PACKAGE_V2 à 400 centimes, promotion à 350 dès trois unités :

```text
quantity = 2 → seuil non atteint → 2 × 400 = 800.000
quantity = 3 → seuil atteint     → 3 × 350 = 1050.000
```

Le prix promotionnel s'applique à toute la ligne lorsqu'elle atteint le seuil. FoodShop ne
calcule pas deux unités au prix normal puis une unité au prix promotionnel.

## 41. Tests qui font foi

| Zone | Fichiers principaux | Ce qu'ils verrouillent |
|---|---|---|
| Money et TVA | [`money_test.go`](../../api/internal/orders/money_test.go) | parsing, arrondis, groupes, limites, PACKAGE_V2 |
| Quantity | [`quantity_test.go`](../../api/internal/orders/quantity_test.go) | syntaxe, précision, unités et seuils |
| Checkout | [`checkout_pricing_test.go`](../../api/internal/orders/checkout_pricing_test.go) | promotions, minimum, exactitude et déterminisme |
| Admin repricing | [`admin_order_repricing_test.go`](../../api/internal/orders/admin_order_repricing_test.go) | modèles historiques et seuils |
| PostgreSQL Orders | [`order_repository_integration_test.go`](../../api/internal/orders/order_repository_integration_test.go) | round-trip des snapshots |
| TTC cash | [`ttc_cash_rounding_integration_test.go`](../../api/internal/orders/ttc_cash_rounding_integration_test.go) | contraintes 064 |
| Invoice | [`allocation_test.go`](../../api/internal/invoices/allocation_test.go) | allocation déterministe des centimes |
| Credit Note | [`service_test.go`](../../api/internal/claims/service_test.go) | calcul marginal et rollback |

Les tests aux frontières sont plus instructifs qu'un exemple rond : `0.499/0.500`, les fins
`2/3` et `7/8` pour le pas de cinq, plusieurs petites lignes, plusieurs taux, capacité maximale
et seconde Claim.

## 42. Grand diagramme

```text
Product/publication sous verrou
├── unité et poids KG autoritaires
├── taux TVA
├── prix normal
└── promotion effective pour Quantity
             │
             ▼
        UnitPriceCents
             │
Quantity ────┴── pricing model
             │
             ▼
      LineHTExact (× N lignes)
        │                 │
        │                 └── RoundToCents → line_total_cents
        │
        ├── somme globale ── RoundToFiveCents → total_ht_cents
        │
        └── groupes VATRate
             ├── base exacte
             ├── base affichée au centime
             └── TVA du groupe au centime
                         │
                         ▼
                   total_vat_cents
                         │
total_ht_cents ──────────┴── somme → TTC brut
                                      │
                                      ▼
                              RoundToFiveCents
                                      │
                     ┌────────────────┴───────────────┐
                     ▼                                ▼
              total_ttc_cents              cash_rounding_cents
```

## 43. Exercices guidés

### Exercice 1 — retrouver les unités internes

Sans exécuter le code, donnez les représentations internes de Quantity `2`, `1.500` et `0.001`,
puis vérifiez avec `ParseQuantity` et `PostgreSQLString`.

### Exercice 2 — distinguer les modèles

Calculez le HT exact de `2.000 KG` à 3500 centimes selon LEGACY, puis de deux conditionnements
de 1.500 kg selon PACKAGE_V2. Expliquez pourquoi le même texte Quantity ne suffit pas à
interpréter une ligne historique.

### Exercice 3 — ROUND(SUM)

Construisez deux lignes dont la base exacte est `0.500` centime. Comparez la somme des lignes
arrondies au résultat obtenu en sommant les bases exactes avant arrondi.

### Exercice 4 — TVA groupée

Prenez deux lignes au même taux dont chacune produit une fraction de centime de TVA. Calculez
d'abord ligne par ligne, puis sur le groupe exact. Identifiez le résultat utilisé par FoodShop.

### Exercice 5 — cash rounding

Pour des TTC bruts finissant de 0 à 9 centimes, retrouvez le TTC final et l'écart signé sans
consulter le tableau, puis vérifiez dans `money_test.go`.

### Exercice 6 — tracer une facture

Partez d'un OrderItem PACKAGE_V2 KG et suivez ses champs dans le repository Order, la Source
Invoice, l'Issuer et le reader. Notez à chaque étape ce qui est copié et ce qui est alloué.

## 44. Quiz

1. Pourquoi `line_total_cents` n'est-il pas la source du total HT ?
2. Quelle est la différence entre `ExactAmount` et `Cents` ?
3. Pourquoi un `big.Int` est-il copié avant une opération ?
4. À quel moment une promotion à seuil choisit-elle le prix ?
5. La TVA est-elle calculée sur le HT de groupe affiché ?
6. Le mode `INVOICE` désactive-t-il l'arrondi au CHF 0.05 ?
7. Pourquoi une ligne historique mémorise-t-elle son `pricing_model` ?
8. Quel montant est comparé au minimum Individual ?
9. Pourquoi une Invoice alloue-t-elle les centimes aux lignes ?
10. Pourquoi une seconde Credit Note utilise-t-elle `F(après) - F(avant)` ?

Réponses : 1) les bases exactes doivent être agrégées avant arrondi ; 2) millièmes de centime
intermédiaires contre centimes finaux ; 3) les opérations `big.Int` sont mutables ; 4) avant le
calcul exact de ligne ; 5) non, sur la base exacte ; 6) non ; 7) pour préserver la formule
historique ; 8) le HT global après arrondi au CHF 0.05 ; 9) pour que les lignes somment aux
totaux autoritaires ; 10) pour préserver le total malgré les arrondis de tranches.

## 45. Travaux pratiques

### TP 1 — ajouter un vecteur financier

Ajoutez mentalement, puis dans un test local jetable, une ligne KG PACKAGE_V2 de trois
conditionnements de `0.750` kg à 1299 centimes et 2.60 %. Prédisez le HT exact, le HT de ligne,
le groupe TVA et le TTC final avant d'exécuter le test.

### TP 2 — provoquer chaque garde

Préparez une table de valeurs qui provoquent les erreurs de Quantity, VATRate, UnitPrice,
ExactAmount et Cents. Reliez chaque erreur à la capacité PostgreSQL qu'elle protège.

### TP 3 — relire une migration

Comparez les contraintes des migrations 046, 063, 064 et 071 avec les fonctions Go. Relevez
les invariants dupliqués volontairement entre domaine et base, et ceux qui restent uniquement
dans le service.

## À retenir

- FoodShop ne calcule pas l'argent avec des flottants.
- Quantity, VATRate et ExactAmount sont des entiers mis à l'échelle.
- Les bases de ligne restent exactes jusqu'à l'agrégation.
- La TVA est calculée une fois par taux depuis la base exacte.
- Le runtime courant arrondit le HT global et le TTC final au CHF 0.05.
- `cash_rounding_cents` explique explicitement l'écart du TTC.
- PaymentMode ne sélectionne pas la politique d'arrondi.
- LEGACY et PACKAGE_V2 protègent la signification des snapshots historiques.
- Orders et Invoices conservent des preuves financières ; le catalogue courant ne les réécrit
  pas.
- Les Credit Notes utilisent un calcul cumulatif marginal au centime, distinct du cash rounding
  de la commande.
