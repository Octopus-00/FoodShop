# SERVER-F — Users, Companies, Employees et Profile

## Objectif

Ce chapitre explique le modèle d'identité métier de FoodShop. Il relie les comptes qui peuvent
s'authentifier, les entreprises clientes, leurs employés et le profil individuel.

La distinction centrale est la suivante :

```text
User       = compte d'accès et personne identifiée
Company    = entité commerciale
Identity   = faits d'authentification portés par la session
Profile    = coordonnées actuelles d'un particulier
Permission = association d'un Employee à une Company
```

Le code et les migrations restent l'autorité. Les liens de ce chapitre permettent de vérifier
chaque affirmation dans HEAD.

## 1. Inventaire du domaine

Le comptage porte sur les fichiers `.go` directement présents dans chaque package.

| Package | Production | Tests | Handlers | Repositories | Endpoints du domaine |
|---|---:|---:|---:|---:|---:|
| `users` | 13 | 16 | 4 | 4 | 8, dont 2 Password Tokens |
| `companies` | 18 | 20 | 6 | 6 | 11, dont 1 self-service Employee |
| `profile` | 4 | 4 | 1 | 1 | 1 |
| **Total** | **35** | **40** | **11** | **11** | **20** |

Les services sont parfois nommés `admin_create.go`, `admin_detail.go` ou
`admin_employees.go` plutôt que `service.go`. Le nombre de fichiers n'est donc pas un nombre de
cas d'usage.

Sources principales :

- [`api/internal/users`](../../api/internal/users)
- [`api/internal/companies`](../../api/internal/companies)
- [`api/internal/profile`](../../api/internal/profile)
- [`api/internal/sessions/repository.go`](../../api/internal/sessions/repository.go)
- [`api/internal/orders/customer_repository.go`](../../api/internal/orders/customer_repository.go)
- [`api/internal/orders/shop_access.go`](../../api/internal/orders/shop_access.go)
- [`api/internal/http/router.go`](../../api/internal/http/router.go)

## 2. Carte conceptuelle

```text
User
├── role USER
│   ├── customer_type INDIVIDUAL → particulier
│   └── customer_type COMPANY    → compte principal d'une Company
├── role EMPLOYEE
│   └── customer_type INDIVIDUAL
│       └── company_employee_permissions → une ou plusieurs Companies
└── role ADMIN
    └── customer_type INDIVIDUAL
```

`Role` décrit la fonction d'accès. `CustomerType` décrit la nature commerciale utilisée par le
compte. Ce sont deux axes différents, même si PostgreSQL interdit certaines combinaisons.

## 3. User, Role et CustomerType

La table `users` vient des migrations
[`003_users.sql`](../../api/migrations/003_users.sql) et
[`055_enforce_user_identity_invariants.sql`](../../api/migrations/055_enforce_user_identity_invariants.sql).
Ses données conceptuellement importantes sont : identifiant, numéro client optionnel, email
canonique, état du mot de passe, prénom, nom, téléphone, type client, rôle, adresse, état actif et
timestamps.

Les enums réels sont :

```text
user_role:     USER | EMPLOYEE | ADMIN
customer_type: INDIVIDUAL | COMPANY
```

La matrice autorisée est :

| Role | `INDIVIDUAL` | `COMPANY` | Interprétation |
|---|---:|---:|---|
| `USER` | oui | oui | particulier ou compte principal Company |
| `EMPLOYEE` | oui | non | employé pouvant recevoir des associations |
| `ADMIN` | oui | non | administrateur FoodShop |

`customer_type` n'est jamais `NULL` dans le schéma actuel. La contrainte
`chk_users_role_customer_type` dit que tout rôle différent de `USER` doit être `INDIVIDUAL`.
Le service de création Admin est plus strict encore : `POST /admin/users` crée toujours un
`INDIVIDUAL`, quel que soit le rôle demandé. Un compte `USER + COMPANY` est créé par le workflow
Company, avec sa Company, dans une transaction.

### Particulier

Un particulier est une ligne `users` avec `role=USER` et `customer_type=INDIVIDUAL`. Pour une
création Admin, adresse, code postal, localité et pays sont obligatoires pour ce cas. Le numéro
client et le téléphone restent optionnels. Ces coordonnées sont les données actuelles du compte ;
elles ne remplacent pas les snapshots déjà enregistrés dans des commandes.

### Mot de passe et invitation

Depuis la migration 065, `password_hash` peut être nul pendant une invitation. Le check autorise
cet état tant que `password_set_at` ne prétend pas qu'un mot de passe a été défini. Une création
moderne génère un token d'invitation, puis écrit atomiquement le User, le token et les événements de
sécurité. L'envoi SMTP vient après le commit : s'il échoue, le service tente de révoquer le token et
renvoie `DELIVERY_FAILED`; il ne supprime pas le User créé.

## 4. Company et compte principal

Une `Company` est une entité commerciale avec un identifiant, un nom, des coordonnées, un état
actif, des timestamps et `main_account_user_id`. Elle n'est pas une session et ne possède pas de
mot de passe.

```mermaid
flowchart LR
  C[Company] -->|main_account_user_id unique| U[User]
  U --> R[role USER]
  U --> T[customer_type COMPANY]
```

Le compte principal sert réellement à :

- ouvrir une session comme User ;
- retrouver la Company du catalogue Company et du checkout ;
- être propriétaire commercial des commandes de la Company ;
- accéder aux commandes et factures Company ;
- fournir l'identité de compte distincte des coordonnées de la Company.

### Invariants PostgreSQL

Les migrations 043 et 044 imposent :

- une Company possède obligatoirement un `main_account_user_id` ;
- la FK vise un User existant et `ON DELETE RESTRICT` protège le compte référencé ;
- `UNIQUE(main_account_user_id)` empêche un même User d'être compte principal de deux Companies ;
- lors d'une nouvelle affectation, un trigger exige un User actif, de rôle `USER` et de type
  `COMPANY` ;
- un trigger réciproque interdit ensuite de changer son rôle ou son type vers une combinaison
  incompatible.

Le trigger réciproque ne porte volontairement pas sur `active`. Un compte principal peut donc être
désactivé tout en restant lié. La relation reste valide, mais les accès Shop exigent de nouveau que
ce compte soit actif.

### Numéro Company

HEAD ne contient pas de colonne ni de générateur de « numéro Company ». Le champ
`customer_number` optionnel appartient au User compte principal. Il est fourni par la requête,
validé comme texte non vide s'il est présent, puis protégé par l'unicité `users_customer_number_key`.
Il ne faut donc pas le présenter comme un identifiant propre à `companies`.

## 5. Création atomique d'une Company

Le workflow prioritaire se trouve dans
[`admin_create.go`](../../api/internal/companies/admin_create.go) et
[`admin_create_repository.go`](../../api/internal/companies/admin_create_repository.go).

```mermaid
sequenceDiagram
  participant A as Admin HTTP
  participant S as CreateService
  participant R as Repository
  participant DB as PostgreSQL
  A->>S: main_account + company
  S->>S: valider et canoniser
  S->>S: générer token d'invitation
  S->>R: CreateCompanyWithMainAccount
  R->>DB: BEGIN
  R->>DB: INSERT users (USER, COMPANY)
  R->>DB: INSERT companies (main_account_user_id)
  R->>DB: INSERT invitation + security_events
  R->>DB: COMMIT
  S-->>A: envoyer l'invitation après commit
```

La transaction crée le compte principal, la Company et, dans le flux configuré actuel, le token
d'invitation et deux événements de sécurité. Elle ne crée pas d'Employee ni de permission
Employee. Une erreur avant le commit annule toutes ces lignes.

La Company et le compte sont créés actifs. Le compte porte exactement `USER + COMPANY`. Ses
champs d'adresse restent nuls : les coordonnées commerciales résident sur la Company.

## 6. Employee et permission Company

Un Employee est un User avec `role=EMPLOYEE` et `customer_type=INDIVIDUAL`. Il ne s'agit ni d'une
ligne Company, ni d'un rôle stocké dans la table de permissions.

`company_employee_permissions` relie :

```text
company_id + employee_user_id + active + created_at + updated_at
```

Il n'existe pas de permission granulaire comme `CAN_ORDER` ou `CAN_VIEW_INVOICES`. Dans HEAD, la
« permission Employee » est l'appartenance active/inactive à une Company.

```mermaid
flowchart LR
  E[User EMPLOYEE + INDIVIDUAL]
  E --> PA[Permission active → Company A]
  E --> PB[Permission active → Company B]
```

La contrainte unique `(company_id, employee_user_id)` interdit les doublons mais autorise le même
Employee dans plusieurs Companies. L'Employee choisit donc explicitement un contexte Company ; la
session seule ne suffit pas à le déduire.

### Créer ou associer un Employee

Il n'existe pas de route « créer un Employee sous une Company ». Le parcours réel est en deux
étapes :

1. l'Admin crée un User `EMPLOYEE + INDIVIDUAL` via `POST /admin/users` ;
2. l'Admin associe cet User existant via `POST /admin/companies/{companyId}/employees`.

L'association ouvre une transaction, verrouille la Company avec `FOR KEY SHARE`, verrouille le User
avec `FOR UPDATE`, relit `active`, `role` et `customer_type`, exige `EMPLOYEE + INDIVIDUAL`, puis
insère la permission active. Le code n'exige pas que l'Employee soit actif pour créer
l'association : son état est renvoyé séparément et les accès opérationnels exigeront qu'il soit
actif.

Il n'existe ni `DELETE` ni détachement physique dans l'API actuelle. L'Admin active ou désactive
l'association, en conservant l'historique et ses timestamps.

### Concurrence sur une permission

La transition active/inactive :

1. verrouille la ligne avec `FOR UPDATE` ;
2. compare `updated_at` avec `expected_updated_at` ;
3. distingue déjà actif, déjà inactif et version périmée ;
4. exécute un `UPDATE ... WHERE updated_at=$4 AND active<>$3` ;
5. exige exactement une ligne affectée.

La version est contrôlée avant l'état. Une requête ancienne reçoit donc toujours
`stale_employee_permission`, même si son état demandé correspond maintenant à l'état courant.

### Où cette permission est-elle consommée ?

| Capacité | Lecture ou mutation | Vérification actuelle |
|---|---|---|
| lister les Companies accessibles | lecture | Employee, permission, Company et compte principal actifs et correctement classés |
| ouvrir le catalogue d'une Company | lecture | même chaîne relue par `CompanyShopAccessService` |
| créer une commande Company | mutation | mêmes faits rechargés et verrouillés dans la transaction |
| consulter ses commandes créées | lecture historique | ownership par `created_by_user_id`, sans réactiver la permission courante |

Il s'agit toujours de la même appartenance active, pas de quatre permissions distinctes.

## 7. Identity, Profile et contexte Company

La `sessions.Identity` contient seulement `UserID`, `Email`, `Role` et `CustomerType`. Le repository
de sessions les relit depuis `users` avec la session, ainsi que `UserActive` séparément. L'Identity
ne contient ni adresse, ni Company sélectionnée, ni permission durable.

`Profile` est une projection métier en lecture seule de neuf colonnes `users` : numéro client,
prénom, nom, email, téléphone, adresse, code postal, localité et pays.

| Objet | Question à laquelle il répond |
|---|---|
| Identity | Qui est authentifié et avec quel rôle/type ? |
| Profile | Quelles sont les coordonnées actuelles de ce particulier ? |
| Company context | Pour quelle Company cet Employee veut-il agir ? |
| Permission | Cet Employee peut-il actuellement agir pour cette Company ? |

La seule route Profile est `GET /profile`. Le service refuse toute identité autre que
`USER + INDIVIDUAL` avant d'interroger PostgreSQL. Il n'existe pas de mise à jour Profile dans HEAD.

```text
Session validée
  → Identity extraite du contexte
  → Profile Handler
  → Service exige USER + INDIVIDUAL
  → Repository SELECT users WHERE id=$1
  → Profile JSON
```

## 8. Revalidation PostgreSQL des opérations sensibles

Une Identity valide décrit ce qui a été lu lors de la validation de session. Elle ne donne pas une
autorisation durable pour agir au nom d'une Company.

Le catalogue Company recharge en base :

```text
Identity de session
  → Company cible explicite pour un EMPLOYEE
  → JOIN permission + Company + Employee + compte principal
  → Employee: EMPLOYEE + INDIVIDUAL + actif
  → permission active
  → Company active
  → main account: USER + COMPANY + actif
  → accès accordé
```

Le checkout va plus loin dans sa transaction : il verrouille la Company, les Users dans l'ordre
croissant des IDs, puis la permission. Il relit ainsi l'état de l'Employee, de la Company, de la
permission et du compte principal au moment de la mutation.

Une sélection frontend de Company n'est qu'une intention. Elle ne remplace jamais ce contrôle.

## 9. États indépendants et effets réels

Quatre états peuvent diverger :

| User | Company | Permission | Main account | Résultat Company Shop |
|---|---|---|---|---|
| Employee actif | active | active | actif | accès Employee possible |
| Employee inactif | active | active | actif | accès refusé |
| Employee actif | inactive | active | actif | accès refusé |
| Employee actif | active | inactive | actif | accès refusé |
| Employee actif | active | active | inactif | accès refusé |

### Désactivation d'un User

La transition User est transactionnelle. Elle verrouille le User, contrôle
`expected_updated_at`, empêche l'auto-désactivation Admin, empêche de désactiver le dernier Admin
actif, met `active=false`, puis révoque toutes ses sessions non révoquées dans la même transaction.

Elle ne désactive pas automatiquement une Company et ne modifie pas les permissions Employee. Un
Employee désactivé conserve donc ses associations historiques, mais les lectures d'accès actuelles
les excluent. Un compte principal désactivé reste lié à sa Company, dont l'état propre ne change pas.

### Désactivation d'une Company

Elle verrouille et met à jour uniquement la Company avec concurrence optimiste. Elle ne désactive
ni le compte principal, ni les Employees, ni les permissions, et ne réécrit aucune ancienne
commande. Les contrôles Shop exigent `company.active=TRUE`, donc les nouveaux accès sont refusés.

### Désactivation d'une permission

Elle conserve le User et la Company. Les anciennes commandes restent lisibles selon leurs règles
d'autorisation propres ; les nouvelles opérations Company qui revalident l'association active sont
refusées. La liste self-service `/shop/employee-companies` masque les associations inactives.

## 10. Admin Users

### Routes

| Méthode et route | But | Concurrence/transaction |
|---|---|---|
| `GET /admin/users` | liste paginée et filtrée | lecture |
| `POST /admin/users` | crée User + invitation | transaction si invitation |
| `GET /admin/users/{id}` | détail | lecture |
| `PUT /admin/users/{id}` | coordonnées | `expected_updated_at` |
| `POST /admin/users/{id}/activate` | active | transaction + verrou |
| `POST /admin/users/{id}/deactivate` | désactive et révoque sessions | transaction + verrou |
| `POST /admin/users/{id}/password-invitation` | nouvelle invitation | domaine Password Tokens |
| `POST /admin/users/{id}/password-reset` | reset Admin | domaine Password Tokens |

Toutes les mutations passent par authentification de mutation, CSRF et `RequireAdmin` au routeur.

### Liste

```text
HTTP query
  → validation page/limit/q/role/customer_type/active
  → Repository count + list
  → LEFT JOIN Company sur main_account_user_id
  → DTO page
```

Valeurs par défaut : page 1, limite 40 ; limite maximale 100. La recherche couvre email, prénom,
nom et nom de Company. Les caractères `%`, `_` et `\` sont échappés. Les filtres rôle, type et actif
sont optionnels. L'ordre est `created_at DESC, id DESC` et la pagination est par offset.

### Création

Le JSON est strict. Le service exige un Admin, canonise l'email, impose
`customer_type=INDIVIDUAL`, valide le rôle et les textes, puis prépare une invitation. Dans le flux
d'invitation, la transaction écrit User, token et événements. PostgreSQL tranche les conflits
d'email et de numéro client.

### Détail et modification

Le détail ajoute aux coordonnées l'état du mot de passe et celui de l'invitation (`PENDING`,
`EXPIRED` ou `NONE`). Il est donc plus riche que l'Identity de session.

Un compte actif sans mot de passe, y compris avec le rôle `ADMIN`, peut recevoir une nouvelle
invitation. Le reset assisté d'un `ADMIN` dont le mot de passe est déjà défini reste interdit.

`PUT` ne change ni rôle, ni customer type, ni état actif, ni mot de passe. Il verrouille d'abord le
User : une ligne absente donne 404, tandis qu'une version différente de `expected_updated_at` donne
le conflit 409 `stale_user`. L'update conserve aussi ce prédicat de version avant de modifier les
coordonnées.

Le changement réel de l'e-mail canonique constitue une transaction unique : le repository
verrouille d'abord le User, vérifie la version, met à jour ses coordonnées, puis révoque tous ses
tokens Password ouverts avant de relire le détail. Cet ordre User puis tokens est partagé avec
l'émission des liens. Les sessions ne sont pas révoquées, aucun lien n'est envoyé automatiquement et
le renvoi éventuel reste une action Admin explicite. Une invitation liée à l'ancienne adresse ne peut
pas être projetée `PENDING`; son historique conduit à `EXPIRED` lorsque le mot de passe reste absent.

### Activation et advisory lock

Toutes les transitions User prennent d'abord le même `pg_advisory_xact_lock(49002003)`, puis un
`FOR UPDATE` sur le User. Le verrou consultatif sérialise particulièrement les désactivations
d'Admins : deux requêtes ne peuvent pas conclure simultanément qu'un autre Admin actif subsiste.

## 11. Admin Companies et Employees

### Routes

| Méthode et route | But |
|---|---|
| `GET /admin/companies` | liste Companies |
| `POST /admin/companies` | crée Company + compte principal |
| `GET /admin/companies/{id}` | détail Company et compte principal |
| `PUT /admin/companies/{id}` | modifie les coordonnées Company |
| `POST /admin/companies/{id}/activate` | active la Company |
| `POST /admin/companies/{id}/deactivate` | désactive la Company |
| `GET /admin/companies/{companyId}/employees` | liste les associations |
| `POST /admin/companies/{companyId}/employees` | associe un Employee existant |
| `POST .../{employeeUserId}/activate` | active l'association |
| `POST .../{employeeUserId}/deactivate` | désactive l'association |

La route self-service `GET /shop/employee-companies` retourne uniquement les Companies actuellement
accessibles par l'Employee authentifié.

### Liste et détail

La liste accepte page, limite, recherche et état actif. Elle joint le compte principal et compte
toutes les associations Employee, actives ou non, car le sous-select n'a pas de filtre `active`.
Le détail Company retourne la Company et son compte principal. Il n'imbrique ni liste Employees, ni
packaging, ni calendrier : ces ressources ont leurs endpoints séparés.

Le packaging lié à une Company utilise des routes de solde et de mouvements distinctes. SERVER-H
l'approfondira ; ici, il suffit de retenir que la Company fournit le propriétaire du ledger.

### Modification et activation

`PUT` modifie seulement les coordonnées Company et utilise `expected_updated_at`. Il ne change pas
le compte principal. Aucune route ne permet de remplacer `main_account_user_id` dans HEAD.

L'activation Company est transactionnelle : `FOR UPDATE`, comparaison de version, contrôle de
l'état courant, update conditionnel, commit. Elle ne cascade vers aucune autre table.

## 12. Repositories et transactions

| Package/fichier | Responsabilité | Lecture/écriture | Transaction |
|---|---|---|---|
| `users/repository.go` | User d'auth par email | lecture | non |
| `users/admin.go` | liste Admin | lecture | non |
| `users/admin_create_repository.go` | création et invitation | écriture | oui avec invitation |
| `users/admin_detail_repository.go` | détail/update | les deux | update SQL atomique |
| `users/admin_activation_repository.go` | état + sessions | écriture | oui |
| `companies/repository.go` | liste | lecture | non |
| `companies/admin_create_repository.go` | Company + compte principal | écriture | oui |
| `companies/admin_detail_repository.go` | détail/update | les deux | update SQL atomique |
| `companies/admin_activation_repository.go` | état Company | écriture | oui |
| `companies/admin_employees_repository.go` | associations | les deux | oui pour mutation |
| `companies/employee_companies_repository.go` | Companies accessibles | lecture | non |
| `profile/repository.go` | profil courant | lecture | non |

### Verrous du domaine

| Opération | Verrou |
|---|---|
| activation User | advisory transactionnel, puis User `FOR UPDATE` |
| activation Company | Company `FOR UPDATE` |
| association Employee | Company `FOR KEY SHARE`, puis Employee `FOR UPDATE` |
| transition permission | association `FOR UPDATE` |
| checkout Employee | Company, Users `FOR UPDATE`, puis permission `FOR UPDATE` |
| affectation d'un compte principal | trigger : User `FOR UPDATE` |

## 13. Contraintes et unicités

| Invariant | Validation Go | Protection PostgreSQL | Pourquoi |
|---|---|---|---|
| email de login User | `CanonicalizeEmail` | check lowercase/trim + index unique `LOWER(email)` | résiste aux courses et variantes de casse |
| numéro client | texte optionnel | unique sur `users.customer_number` | aucun doublon non nul |
| rôle/type | validation service | enum + `chk_users_role_customer_type` | combinaison valide même hors HTTP |
| compte principal présent | workflow Company | `NOT NULL` + FK | toute Company a un compte |
| compte principal compatible | service fixe les valeurs | triggers `USER + COMPANY` | interdit une relation incohérente |
| compte principal unique | non dupliqué par le workflow | `UNIQUE(main_account_user_id)` | au plus une Company par compte |
| association Employee compatible | repository relit rôle/type | FK + unique du couple ; rôle contrôlé par Go | relation existante et sans doublon |

La FK de permission ne sait pas vérifier le rôle Employee. Le repository le relit avant insertion.
Le schéma protège l'existence et l'unicité, mais une insertion SQL directe avec un User non Employee
resterait techniquement possible à cette baseline. C'est une limite réelle du schéma.

L'email de contact optionnel de `companies` est différent de l'email de connexion du compte
principal. Il n'est pas soumis à l'index unique des Users.

## 14. Carte des erreurs HTTP importantes

| Situation métier | Code public typique | HTTP |
|---|---|---:|
| JSON ou données invalides | `invalid_request` | 400 |
| acteur non autorisé | `forbidden` | 403 |
| User/Company/association absent | `not_found` | 404 |
| email déjà utilisé | `email_already_exists` | 409 |
| numéro client déjà utilisé | `customer_number_already_exists` | 409 |
| version User périmée | `stale_user` | 409 |
| version Company périmée | `stale_company` | 409 |
| version permission périmée | `stale_employee_permission` | 409 |
| association déjà créée | `association_already_exists` | 409 |
| état déjà actif/inactif | `already_active` / `already_inactive` | 409 |
| auto-désactivation Admin | `cannot_deactivate_self` | 409 |
| dernier Admin actif | `last_active_admin` | 409 |
| erreur technique inattendue | `internal_error` | 500 |

Les messages PostgreSQL et noms de contraintes ne sont pas exposés au client.

## 15. Profile actuel et snapshots historiques

Modifier les données actuelles d'un User ou d'une Company ne doit pas recalculer le passé.

```text
Profile / Company actuelle
  └── sert aux opérations futures

Order et Invoice historiques
  └── conservent leurs snapshots au moment métier prévu
```

Les commandes stockent notamment les identités et adresses nécessaires à leur historique. Une
ancienne commande n'est pas une vue dynamique de `users` ou `companies`. Le même principe vaut
pour les factures.

Orders relie aussi propriétaire et auteur : un particulier est son propre client ; une Company est
le propriétaire commercial ; un Employee peut être l'auteur d'une commande appartenant à la
Company sélectionnée. SERVER-J/K détailleront ces projections.

## 16. Matrice des identités

| Cas | Role | CustomerType | Relation Company | Login | Contexte Company explicite |
|---|---|---|---|---:|---:|
| particulier | `USER` | `INDIVIDUAL` | aucune | oui si actif et mot de passe valide | non |
| compte principal | `USER` | `COMPANY` | `companies.main_account_user_id` | oui si actif | non, Company dérivée du compte |
| Employee | `EMPLOYEE` | `INDIVIDUAL` | 0..n permissions | oui si actif | oui pour agir comme Company |
| Admin | `ADMIN` | `INDIVIDUAL` | aucune requise | oui si actif | non pour l'Admin back-office |

« Peut login » suppose aussi une session non révoquée et les contrôles Auth de SERVER-D.

## 17. Trois diagrammes à mémoriser

### User Individual

```text
users
├── role = USER
├── customer_type = INDIVIDUAL
├── coordonnées actuelles → GET /profile
└── Shop Individual
```

### Company

```text
companies
└── main_account_user_id
    └── users
        ├── role = USER
        └── customer_type = COMPANY
```

### Employee

```text
users EMPLOYEE + INDIVIDUAL
├── company_employee_permissions → Company A
└── company_employee_permissions → Company B
```

## 18. Parcours pédagogiques

### Cas 1 — créer un particulier

`POST /admin/users` valide un `USER + INDIVIDUAL`, crée la ligne `users`, le token d'invitation et
les événements. L'invitation permet ensuite de définir le mot de passe. Aucune Company n'est créée.

### Cas 2 — créer une entreprise

`POST /admin/companies` crée dans une seule transaction le User principal `USER + COMPANY`, la
Company qui le référence, l'invitation et les événements. Le numéro client éventuel appartient au
User principal.

### Cas 3 — ajouter un Employee

L'Admin crée d'abord le User Employee, puis envoie son ID à la route d'association. Le repository
relit son rôle/type sous verrou et crée la permission active.

### Cas 4 — Employee multi-Company

Deux insertions avec deux `company_id` et le même `employee_user_id` sont autorisées. Le sélecteur
self-service retourne les deux seulement si chaque chaîne Employee/permission/Company/compte
principal est actuellement active et cohérente.

### Cas 5 — permission désactivée pendant une session

La session reste une session de l'Employee. À la prochaine opération sensible, le backend relit la
permission ; l'accès à cette Company est refusé. Aucune confiance durable n'est accordée à la liste
chargée plus tôt dans le navigateur.

### Cas 6 — un particulier change d'adresse

HEAD n'expose pas de mutation self-service Profile. Un Admin peut mettre à jour le User avec
`PUT /admin/users/{id}`. La nouvelle adresse devient la donnée actuelle ; les snapshots de commandes
et factures antérieures ne sont pas réécrits.

## 19. Comment lire ces packages

Pour `users` :

```text
admin_*_handler.go
  → admin_create.go / admin_detail.go / admin_activation.go
  → repository spécialisé
  → tests unitaires
  → test *_integration_test.go
  → migrations 003, 055, 065
```

Pour `companies`, ajoutez une étape relationnelle : identifiez si le cas d'usage vise la Company,
le compte principal ou la table de permissions. Ne supposez pas qu'une projection Detail agrège
toutes les ressources liées.

Pour retrouver une permission, partez de `company_employee_permissions`, trouvez son repository,
puis les consommateurs dans Orders/Shop et enfin les tests qui font varier `active`.

## 20. Cartographie des tests

### Users

Les 16 fichiers couvrent validation email, repository d'auth, liste et injection SQL, JSON HTTP,
création, détail/update, activation, unicités concurrentes, invariants rôle/type et protection du
dernier Admin. Quatre fichiers d'intégration utilisent une base isolée `testdb`.

### Companies

Les 20 fichiers couvrent liste et recherche, création atomique, invitation, compte principal,
détail/update concurrent, activation, association Employee, cycle actif/inactif et liste
self-service filtrée. Six fichiers d'intégration utilisent `testdb`.

### Profile

Les quatre fichiers couvrent service, handler, repository unitaire et repository PostgreSQL. Le
test d'intégration utilise `testdb` et vérifie la projection réelle.

Les tests unitaires vérifient validation et traduction des erreurs sans PostgreSQL. Les tests
d'intégration vérifient SQL, contraintes, transactions, courses et verrous sur une base temporaire
isolée. Les suites DB restent opt-in avec `FOODSHOP_RUN_DB_TESTS=1`.

## 21. Pièges fréquents

- Company n'est pas User : seule son compte principal s'authentifie.
- Employee n'est pas Company : il agit par une association.
- Role n'est pas CustomerType.
- Identity n'est pas Profile.
- Identity ne contient pas le contexte Company.
- User actif ne signifie pas permission active.
- Company active ne signifie pas compte principal actif.
- Une sélection frontend ne prouve aucune autorisation backend.
- Le détail Company n'embarque pas automatiquement Employees ou packaging.
- Une permission inactive est conservée, pas supprimée.
- Le numéro client du compte principal n'est pas un numéro propre à Company.
- Les données actuelles ne remplacent pas les snapshots historiques.
- Une prévalidation Go ne remplace pas une contrainte unique PostgreSQL.

## 22. Exercices corrigés

1. **Pourquoi `ADMIN + COMPANY` est-il invalide ?** La contrainte autorise `COMPANY` uniquement
   lorsque le rôle est `USER`.
2. **Où réside le mot de passe d'une Company ?** Nulle part sur `companies`; il appartient au User
   compte principal.
3. **Un Employee peut-il appartenir à deux Companies ?** Oui, l'unicité porte sur le couple.
4. **Comment une Company est-elle choisie par son compte principal ?** Elle est retrouvée par
   `main_account_user_id`; aucun contexte fourni par le client n'est accepté pour ce cas.
5. **Pourquoi `expected_updated_at` figure-t-il dans un PUT ?** Il détecte une modification
   concurrente depuis la dernière lecture.
6. **Que protège l'advisory lock User ?** La transition globale des états User, notamment la règle
   du dernier Admin actif.
7. **Pourquoi l'association verrouille-t-elle l'Employee ?** Pour valider rôle/type sur une ligne
   stable avant l'insertion.
8. **Désactiver une Company révoque-t-il les sessions ?** Non. Seule la désactivation User révoque
   les sessions de ce User.
9. **Désactiver une permission supprime-t-il la ligne ?** Non, `active` change et l'historique reste.
10. **Pourquoi Profile ne contient-il pas le rôle ?** C'est une projection de coordonnées ; le rôle
    appartient à l'Identity.
11. **Pourquoi la liste Users joint-elle Companies ?** Pour montrer la Company éventuelle d'un
    compte principal.
12. **Le nombre d'Employees d'une Company signifie-t-il actifs ?** Non, la requête compte toutes
    les associations.
13. **Peut-on changer le compte principal par l'API actuelle ?** Non, aucune route ni input ne le
    permet.
14. **Que devient une commande ancienne après modification d'adresse ?** Son snapshot reste
    inchangé.
15. **Pourquoi tester sur PostgreSQL réel ?** Pour vérifier contraintes, transactions, verrous et
    courses qu'un mock ne reproduit pas.

## 23. Quiz expliqué

1. **Vrai ou faux : `customer_type` peut être nul pour Admin.** Faux, il vaut `INDIVIDUAL`.
2. **Vrai ou faux : un compte principal peut être celui de deux Companies.** Faux, contrainte
   unique.
3. **Vrai ou faux : la FK permission garantit le rôle EMPLOYEE.** Faux, cette règle est vérifiée
   par le repository.
4. **Vrai ou faux : une Company inactive rend ses permissions inactives en DB.** Faux, les états
   restent séparés.
5. **Vrai ou faux : l'Identity transporte l'adresse.** Faux.
6. **Vrai ou faux : `GET /profile` accepte un Employee.** Faux, seulement `USER + INDIVIDUAL`.
7. **Vrai ou faux : créer une Company est atomique.** Vrai pour le compte, la Company et les
   écritures d'invitation/sécurité prévues.
8. **Vrai ou faux : l'email est unique sans tenir compte de la casse.** Vrai, il est canonique et
   protégé par un index sur `LOWER(email)`.
9. **Vrai ou faux : l'envoi SMTP se déroule dans la transaction DB.** Faux, il suit le commit.
10. **Vrai ou faux : une association inactive disparaît de la liste accessible Employee.** Vrai.
11. **Vrai ou faux : la route d'association crée aussi le User Employee.** Faux.
12. **Vrai ou faux : `PUT /admin/users/{id}` peut changer le rôle.** Faux.
13. **Vrai ou faux : désactiver un User révoque ses sessions actives.** Vrai, atomiquement avec la
    transition.
14. **Vrai ou faux : le compte principal doit être actif lors de sa nouvelle affectation.** Vrai.
15. **Vrai ou faux : le Profile courant est la source des anciennes factures.** Faux, elles
    utilisent leurs snapshots.

## 24. TP guidés

### TP 1 — suivre la création d'un User

1. Ouvrez la route `POST /admin/users` dans `router.go`.
2. Suivez `AdminHandler.Create`, puis `AdminCreateService.Create`.
3. Notez où l'email est canonisé et où le rôle/type est validé.
4. Dans `createAdminUserWithInvitation`, relevez les trois groupes d'écritures transactionnelles.
5. Vérifiez les contraintes 055 et 065.
6. Comparez les tests unitaires avec `admin_create_integration_test.go`.

**Résultat attendu :** vous devez pouvoir expliquer ce qui rollbacke et pourquoi l'email reste
protégé sous deux requêtes concurrentes.

### TP 2 — suivre Company + compte principal

1. Partez de `POST /admin/companies`.
2. Séparez les validations du bloc `main_account` de celles du bloc `company`.
3. Suivez les deux `INSERT ... RETURNING` dans la même transaction.
4. Relisez les triggers des migrations 043/044.
5. Provoquez mentalement un conflit email : identifiez l'erreur métier et le statut HTTP.
6. Vérifiez qu'aucune permission Employee n'est insérée.

**Résultat attendu :** vous devez distinguer clairement l'entité commerciale du compte de login.

### TP 3 — suivre une action Employee

1. Partez de `GET /shop/employee-companies` et listez tous les états filtrés en SQL.
2. Suivez `AuthorizeCatalog` avec une Identity Employee et un `companyID` explicite.
3. Dans le checkout, trouvez `ResolveEmployeeCompany`.
4. Notez l'ordre Company → Users triés → permission.
5. Imaginez la permission désactivée après l'affichage de la liste, avant le checkout.
6. Expliquez pourquoi la mutation est refusée malgré l'ancien écran.

**Résultat attendu :** vous devez pouvoir formuler la différence entre Identity, contexte Company
et autorisation persistante relue en base.

## 25. À retenir

- `USER`, `EMPLOYEE` et `ADMIN` sont des rôles ; `INDIVIDUAL` et `COMPANY` sont des types client.
- Une Company est une entité commerciale liée à un User principal `USER + COMPANY`.
- Un Employee est un User `EMPLOYEE + INDIVIDUAL` associé à 0..n Companies.
- La permission Employee actuelle est une association active/inactive, sans droits granulaires.
- Les états User, Company, compte principal et permission sont indépendants puis combinés lors de
  l'autorisation.
- Les opérations sensibles relisent les faits persistants au lieu de faire confiance au frontend.
- `Identity` sert à l'authentification ; `Profile` expose les coordonnées actuelles du particulier.
- Les snapshots Orders/Invoices préservent le passé indépendamment des données actuelles.
