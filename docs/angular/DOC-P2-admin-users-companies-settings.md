# DOC-P2 — Admin Users, Companies, Settings et services transverses

## Pourquoi ce complément

DOC-I enseigne l'architecture Admin; DOC-J/K/L détaillent Orders, Claims, Products, Taxonomy,
Stock, Promotions et Import. Ce complément couvre les domaines opérationnels qui n'étaient que
cartographiés : Dashboard, Users, Companies, emballages, Settings et Invoice Admin.

## 1. Pattern commun

```text
route enfant Admin → page container → ApiService → DTO/mapper/modèle
                    → signaux/formulaire → template → tests
```

`adminGuard` protège le parent. Chaque page doit encore afficher loading, erreur, vide ou résultat
et bloquer les doubles mutations. Les services utilisent des URLs relatives; les mappers valident
les frontières lorsque le contrat l'exige. Le backend reste l'autorité des permissions.

## 2. Dashboard

`AdminHomePage` appelle `AdminDashboardApiService.get()` (`GET /admin/dashboard`).
`mapAdminDashboard()` valide et transforme métriques, statuts de commandes et stock critique.
Le template relie les cartes aux pages Admin correspondantes. Les modèles définissent la liste
fermée des statuts. Les specs couvrent mapping, HTTP, chargement, erreur, métriques et navigation.

## 3. Users

### Liste

`AdminUsersPage` synchronise page, recherche, rôle, type client et état actif avec les query
parameters. `AdminUsersApiService.list()` sérialise les filtres et mappe la page. Le template rend
la pagination et les liens vers création/détail.

### Création

`AdminUserCreatePage` utilise un Reactive Form. Les champs et validateurs varient selon rôle/type
client; la requête n'invente pas une identité. La réponse peut contenir des données d'invitation à
afficher une seule fois. Les tests couvrent combinaisons, erreurs, double submit et navigation.

### Détail et édition

`AdminUserDetailPage` charge l'ID de route, sépare lecture et édition, construit
`AdminUpdateUserRequest`, puis recharge le modèle autoritaire. Les actions d'activation,
d'invitation et de réinitialisation appellent leurs endpoints dédiés et possèdent leurs états
pending/erreur. Le mapper Users est significatif : IDs strings, total bigint, dates, enveloppes de
création/détail et nullabilité sont validés avant exposition.

User Detail propose aussi le renvoi d'invitation pour un `ADMIN` actif dont le mot de passe n'est pas
encore défini. Il continue de masquer le reset assisté dès que le mot de passe de cet `ADMIN` existe.

Après une modification réelle de l'e-mail, la réponse autoritaire du PUT reflète immédiatement la
révocation des anciens liens Password. Une invitation antérieure apparaît `Expirée`; Angular ne
déclenche aucun envoi automatique et laisse l'Admin choisir explicitement « Renvoyer l'invitation »
pour un compte actif sans mot de passe. Les sessions existantes restent rattachées au même User.

## 4. Companies

### Liste et création

`AdminCompaniesPage` gère recherche/pagination et navigue vers détail ou création.
`AdminCompanyCreatePage` valide identité de l'entreprise et compte principal, appelle le service,
puis navigue vers la Company créée. DTO, modèle et mapper conservent les IDs sous forme de strings.

### Détail composite

`AdminCompanyDetailPage` est l'un des containers les plus complexes. Il orchestre :

- données principales et compte principal ;
- édition des informations ;
- association/dissociation d'Employees ;
- permissions Employee ;
- solde d'emballages et mouvements ;
- dialogues, pending, erreurs et rechargements ciblés.

Les sources restent séparées : `AdminCompaniesApiService` pour Company/Employees/permissions,
`AdminCompanyPackagingApiService` pour soldes/mouvements et
`AdminPackagingTypesApiService` pour les types actifs. Le template n'effectue pas ces règles; il
rend les signaux et déclenche les méthodes.

### Emballages

Le mapper Packaging valide les tableaux reçus comme `unknown`, les IDs, quantités, types de
mouvement et timestamps. Une création de mouvement renvoie la ligne créée. Les valeurs affichées
ne remplacent pas les contraintes backend sur les soldes.

## 5. Seller Settings

`AdminSellerSettingsPage` charge l'identité vendeur, alimente un formulaire, puis appelle PUT.
Le logo suit des opérations dédiées upload/delete; la page contrôle fichier et états UI, tandis
que le backend contrôle contenu et stockage. `AdminSellerSettingsApiService` contient le mapping
mécanique DTO → modèle. Les tests couvrent lecture, sauvegarde, logo, erreurs et payload.

## 6. Calendriers et accès Shop Company

Quatre pages distinctes évitent de confondre les règles :

| Page | Endpoint racine | Rôle |
|---|---|---|
| Delivery Days | `/admin/settings/delivery-days` | jours hebdomadaires de livraison |
| Delivery Exceptions | `/admin/settings/delivery-exceptions` | ouverture/fermeture à une date |
| Company Shop Schedule | `/admin/settings/company-shop-schedule` | horaires récurrents d'accès Company |
| Company Shop Date Exceptions | `/admin/settings/company-shop-date-exceptions` | exception d'accès à une date |

`AdminDeliveryDaysPage` édite la collection hebdomadaire et le cutoff selon le contrat du
service. Les deux pages Exceptions font list/create/update/delete avec confirmation et
`expected_updated_at` pour éviter d'écraser une modification concurrente. La page Schedule charge
et remplace la configuration récurrente. Dates civiles et instants ne doivent pas être confondus.

Les fichiers `*.models.ts` définissent unions fermées, DTO et requests. Plusieurs petits mappers
sont locaux aux services : leur rôle est de refuser les formes inconnues avant de nourrir la page.
Les specs vérifient sérialisation HTTP, mapping, formulaires, ordre, erreurs et concurrence.

## 7. Invoice Admin

La route `orders/:id/invoice` rend `AdminInvoicePage`. `AdminInvoicesApiService` lit
`GET /admin/orders/{id}/invoice` et demande la génération PDF par POST. Le modèle porte snapshots,
totaux historiques, TVA, pricing `LEGACY` ou `PACKAGE_V2`, crédit appliqué et montant dû.

`formatAdminInvoiceQuantity()` rend une quantité conformément au modèle de pricing historique.
Le frontend ne recalcule pas les totaux et ne génère pas le PDF. Les specs vérifient route, HTTP,
formatage, dates civiles, affichage financier et action PDF.

## 8. Helpers Admin transverses

| Helper | Responsabilité |
|---|---|
| `admin-formatters.ts` | labels d'états/types et montants affichés |
| `product-quantity-display.ts` | quantité lisible selon unité, sans altérer la valeur source |
| `catalog-audience.ts` | conversion sûre du type de catalogue dans query params/formulaires |

Chaque helper a des specs de table. Un template doit réutiliser ces fonctions plutôt que copier
des branches. Les règles financières ou de stock restent backend.

## 9. Tests à lire

- ApiService : `expectOne`, méthode, URL/params/body, `flush`, erreurs ;
- mapper : valeurs limites, IDs hors plage JS, nullabilité et objets invalides ;
- page liste : query params, pagination, loading/empty/error ;
- formulaire : valeurs conditionnelles, validation, payload, double submit ;
- détail composite : sources indépendantes, dialogues, mutation, recharge et rollback UI.

DOC-M explique ces patterns. Les nombreuses specs mécaniques deviennent lisibles par famille;
les workflows complexes ci-dessus sont décrits explicitement ici.

## 10. Ordre de lecture conseillé

Dashboard : page → service → mapper/models → template → specs. Users : liste → service/models →
create → detail → mapper → specs. Companies : list/create → service → detail → packaging services
→ template → specs. Settings : route → page → models/service → spec. Invoice : route → page →
service/model → template → tests.
