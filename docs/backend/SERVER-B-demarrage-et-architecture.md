# SERVER-B — Démarrage, composition et architecture du serveur

## Objectifs du chapitre

À la fin de ce document, vous saurez expliquer :

- ce que fait le backend Go par rapport à Angular ;
- le rôle du module Go, des commandes et des packages `internal` ;
- les grandes phases de [`main.go`](../../api/cmd/server/main.go) ;
- comment la configuration, PostgreSQL et les migrations sont initialisés ;
- comment FoodShop assemble repositories, services et handlers sans framework d'injection ;
- comment le stockage, le router, le worker et le serveur HTTP sont reliés ;
- comment les signaux déclenchent un arrêt propre ;
- comment retrouver un domaine ou une dépendance dans le dépôt.

Ce chapitre donne une carte générale. Les prochains cours suivront une requête HTTP complète,
la sécurité, PostgreSQL et les tests avec davantage de détails.

## 1. Le backend dans FoodShop

Angular s'exécute dans le navigateur. Il affiche l'interface et envoie des requêtes HTTP. Le
backend Go reçoit ces requêtes, applique les contrôles et les règles métier, parle aux autres
ressources du système, puis construit les réponses.

```text
Browser / Angular
       │ HTTP
       ▼
FoodShop Go Server
       │ SQL
       ▼
   PostgreSQL
```

Le serveur utilise aussi un stockage privé pour les images et les PDF, un serveur SMTP pour
les emails, et un worker pour supprimer des fichiers en arrière-plan :

```mermaid
flowchart LR
    B[Navigateur / Angular] -->|HTTP| G[Serveur Go FoodShop]
    G -->|SQL| P[(PostgreSQL)]
    G -->|fichiers| S[(Storage privé)]
    G -->|emails| M[Serveur SMTP]
    P -->|outbox| W[Worker file deletion]
    W -->|suppression| S
```

Un programme backend reste un programme ordinaire : le système d'exploitation démarre un
processus, le runtime Go appelle `main()`, puis ce processus reste actif pour accepter des
connexions. Il ne devient un serveur qu'après avoir réservé une adresse réseau et appelé
`Serve`.

## 2. Le module Go

Le fichier [`api/go.mod`](../../api/go.mod) décrit le module :

```go
module foodshop/api

go 1.25.1
```

Le **module** donne une identité aux packages du backend. Un import tel que
`foodshop/api/internal/config` désigne donc un package de ce module. La directive `go` indique
la version minimale déclarée par le projet. Les blocs `require` fixent les modules externes
et leurs versions.

Les dépendances principales visibles à cette baseline sont :

| Dépendance | Rôle dans FoodShop |
|---|---|
| `github.com/jackc/pgx/v5` | pilote PostgreSQL, connexions, pool et transactions |
| `golang.org/x/crypto` | implémentation Argon2id utilisée pour les mots de passe |
| `github.com/wneessen/go-mail` | envoi SMTP |
| `github.com/signintech/gopdf` | génération des factures PDF |
| `github.com/joho/godotenv` | chargement d'un fichier `.env` au démarrage des commandes |

`go.mod` ne décrit pas l'architecture métier. Il déclare le cadre du module et ses dépendances.

## 3. Arborescence simplifiée

```text
api/
├── cmd/                 programmes exécutables
│   ├── server/
│   ├── migration-check/
│   ├── dev-seed-users/
│   ├── dev-seed-catalog/
│   └── dev-seed-catalog-volume/
├── internal/            packages internes du backend
├── migrations/          évolution versionnée du schéma PostgreSQL
├── backfill/            données contrôlées de backfill
├── go.mod               identité et dépendances du module
└── go.sum               empreintes des modules téléchargés
```

### `cmd/`

Chaque sous-dossier de `cmd` contient un `package main` et une fonction `main`. Il produit une
commande exécutable indépendante. Démarrer `cmd/server` ne lance donc pas les commandes de
seed, et lancer un seed ne démarre pas le serveur HTTP.

### `internal/`

`internal` a un sens défini par Go : ses packages ne peuvent être importés que depuis l'arbre
parent autorisé. FoodShop l'utilise aussi pour regrouper ses domaines et son infrastructure.
Ce n'est pas une promesse que chaque package possède la même structure interne.

### `migrations/`

Les fichiers SQL décrivent les évolutions successives du schéma. Le runner les trie, détecte
les versions déjà appliquées et exécute chaque migration manquante dans une transaction.

## 4. Les cinq commandes

| Commande | Rôle réel | Usage |
|---|---|---|
| `cmd/server` | initialise toute l'application puis sert HTTP et le worker | runtime principal, développement et production |
| `cmd/migration-check` | charge la configuration et exécute le même runner de migrations hors serveur | contrôle/application séparée des migrations |
| `cmd/dev-seed-users` | crée ou vérifie les comptes locaux d'exercice | développement uniquement, opt-in explicite |
| `cmd/dev-seed-catalog` | crée ou vérifie un petit catalogue de développement | développement uniquement, opt-in explicite |
| `cmd/dev-seed-catalog-volume` | prépare 1 200 produits fictifs pour pagination et performance | développement/benchmark local, opt-in explicite |

Les trois seeds vérifient `FOODSHOP_ALLOW_DEV_SEED=1`. Le seed utilisateurs exige en plus le
secret de développement attendu par son code. Ils sont séparés du serveur principal afin que
le démarrage normal ne crée jamais de données de démonstration.

Malgré son nom, `migration-check` applique les migrations manquantes : il ne fait pas qu'une
lecture. Il réutilise [`migrations.Runner`](../../api/internal/migrations/runner.go), ce qui évite
d'avoir deux implémentations de l'ordre et de l'atomicité des migrations.

## 5. `main()` et `run()`

Le point d'entrée réel se trouve dans [`api/cmd/server/main.go`](../../api/cmd/server/main.go) :

```go
func main() {
    if err := run(); err != nil {
        log.Fatal(err)
    }
}
```

`main()` délègue à `run()`. Ce choix est utile : `run()` peut retourner une erreur et, avant ce
retour, ses appels `defer` sont exécutés. `main()` ne fait appel à `log.Fatal` qu'après le retour
de `run()`, donc après ces nettoyages.

La fonction `run()` se lit en grandes phases :

1. charger l'environnement et valider les configurations spécialisées ;
2. construire le mailer et les handlers qui n'attendent pas encore PostgreSQL ;
3. créer le contexte annulé par `SIGINT` ou `SIGTERM` ;
4. ouvrir la connexion dédiée aux migrations et exécuter celles-ci ;
5. ouvrir et tester le pool PostgreSQL destiné au trafic ;
6. assembler repositories, services, handlers et stockages ;
7. construire le router et l'envelopper avec les métriques ;
8. construire `http.Server` et réserver l'adresse avec `net.Listen` ;
9. démarrer le worker et `Serve` dans leurs goroutines ;
10. attendre une erreur serveur ou un signal ;
11. arrêter HTTP, le worker, le pool et la connexion de migrations dans l'ordre prévu.

`main.go` est long parce qu'il est le **composition root** de l'application : il assemble les
objets. Il ne contient pas les calculs de prix, les transitions de commandes ou les décisions
de réclamation.

## 6. Flux complet du démarrage

```mermaid
flowchart TD
    A[Process starts] --> B[godotenv.Load]
    B --> C[Config HTTP / proxy / cookie / SMTP]
    C --> D[SMTP client et premiers handlers]
    D --> E[Contexte SIGINT / SIGTERM]
    E --> F[Connexion PostgreSQL migrations]
    F --> G[Migration Runner]
    G --> H[pgxpool + Ping]
    H --> I[Repositories / services / handlers]
    I --> J[Storage images + documents]
    J --> K[Router]
    K --> L[Metrics middleware]
    L --> M[net.Listen]
    M --> N[Worker goroutine]
    N --> O[http.Server.Serve goroutine]
    O --> P{Erreur Serve ou signal ?}
    P --> Q[Graceful shutdown]
```

Une conséquence essentielle apparaît dans ce diagramme : aucun trafic HTTP n'est accepté si
la configuration, le mailer, la connexion de migrations, les migrations, le pool, le stockage,
la composition, le router ou le listener échouent auparavant.

## 7. Configuration et environnement

[`api/internal/config/config.go`](../../api/internal/config/config.go) lit les variables du
processus avec `os.Getenv` ou `os.LookupEnv`. Les valeurs sensibles ne doivent jamais être
écrites dans les logs ou dans la documentation.

### Le rôle exact de `godotenv`

`godotenv.Load()` lit un fichier `.env` depuis le dossier de travail et ajoute ses valeurs à
l'environnement du processus sans remplacer les variables déjà définies par défaut. La
configuration reste ensuite lue via l'environnement standard.

Dans le serveur actuel, une erreur de `godotenv.Load()` fait échouer le démarrage. Cela impose
qu'un fichier chargeable existe pour cette commande, mais ne transforme pas `.env` en source
exclusive : une plateforme de production peut injecter les vraies variables dans le processus,
et le fichier ne doit jamais contenir de valeur publiée dans Git. `api/.env` est ignoré par
`.gitignore`.

### Groupes de configuration

| Groupe | Variables | Rôle | Sensible ? |
|---|---|---|---|
| PostgreSQL | `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`, `DB_SSLMODE` | construire la connexion | mot de passe : oui |
| Pool | `DB_MAX_CONNS` | remplacer facultativement la capacité maximale de `pgxpool` | non |
| Runtime | `FOODSHOP_ENV`, `HTTP_ADDR`, `STORAGE_ROOT` | environnement, écoute HTTP, racine privée des fichiers | chemin : à ne pas exposer inutilement |
| Cookie / proxy | `COOKIE_SECURE`, `TRUSTED_PROXY_CIDRS` | sécurité du cookie et proxies autorisés | non, mais configuration de sécurité |
| SMTP | `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM_ADDRESS`, `SMTP_FROM_NAME`, `SMTP_STARTTLS`, `SMTP_AUTH` | transport et identité d'envoi | username/password : oui |
| URLs / email | `APP_PUBLIC_URL`, `CONTACT_RECIPIENT_EMAIL` | liens publics et destinataire du contact | adresse : donnée de configuration |

`DB_MAX_CONNS` est facultatif. S'il est absent, `pgxpool` conserve son comportement par défaut.
S'il est présent, FoodShop exige un entier décimal strictement positif dans la plage `int32`.
Le dimensionnement dépend du serveur et de PostgreSQL ; le code ne recommande pas une valeur
universelle.

### Valider tôt

FoodShop vérifie plusieurs invariants avant de servir HTTP. Un serveur mal configuré est plus
difficile à diagnostiquer et peut être dangereux ; il vaut mieux refuser son démarrage.

Exemples confirmés par le code :

- `FOODSHOP_ENV` doit valoir `development` ou `production` dans la configuration mailer ;
- le port SMTP doit être compris entre 1 et 65535 ;
- les booléens SMTP acceptent exactement `true` ou `false` ;
- `APP_PUBLIC_URL` doit être une origine valide, sans query ni fragment ;
- les CIDR des proxies de confiance doivent être syntaxiquement valides ;
- une valeur explicite de `DB_MAX_CONNS` doit être valide ;
- `STORAGE_ROOT` doit conduire à un répertoire utilisable lors de la construction des stores.

### Différences liées à `FOODSHOP_ENV`

En production :

- l'adresse HTTP par défaut est `127.0.0.1:8080` ; une adresse explicite doit être loopback ;
- `COOKIE_SECURE=false` est refusé ;
- le mailer exige username, password, STARTTLS et authentification ;
- l'hôte SMTP ne peut pas être loopback ni Mailpit ;
- `APP_PUBLIC_URL` doit utiliser HTTPS.

En développement, l'adresse HTTP par défaut est `:8080`, une URL publique HTTP locale est
acceptée, et le SMTP local peut fonctionner sans authentification ni STARTTLS. Ces assouplissements
ne s'appliquent pas automatiquement à la production.

## 8. PostgreSQL avant HTTP

### Connexion dédiée aux migrations

[`database.Connect`](../../api/internal/database/postgres.go) construit un DSN PostgreSQL et
ouvre une seule `*pgx.Conn`. Cette connexion est fournie au runner, puis reste ouverte jusqu'à
la fin de `run()`.

```text
Config
  ↓
database.Connect
  ↓
*pgx.Conn
  ↓
migrations.Runner
```

Le DSN contient des informations sensibles et n'est pas journalisé.

### Le runner

[`migrations.Runner`](../../api/internal/migrations/runner.go) :

1. amorce la table `schema_migrations` si nécessaire ;
2. liste les fichiers `.sql` ;
3. les trie selon leur version ;
4. ignore les versions déjà enregistrées ;
5. exécute chaque fichier manquant dans sa propre transaction ;
6. enregistre la version dans cette même transaction ;
7. valide la transaction, ou l'annule si une étape échoue.

Le serveur n'ouvre son pool de trafic qu'après le succès complet de `runner.Run()` :

```text
Start
  ↓
Migration connection
  ↓
Migrations
  ↓
HTTP pool
  ↓
Dependencies
  ↓
HTTP listener
```

Le code serveur et le schéma doivent être compatibles. Servir des requêtes avant la fin des
migrations exposerait les handlers à des tables ou colonnes manquantes.

### Pool du trafic

[`database.ConnectPool`](../../api/internal/database/pool.go) construit un `*pgxpool.Pool`.
Un pool gère plusieurs connexions réutilisables et peut être partagé entre les goroutines des
requêtes. `ConnectPool` effectue explicitement un `Ping` sous un contexte de dix secondes avant
que la composition continue.

La distinction est donc :

| Ressource | Usage |
|---|---|
| `*pgx.Conn` dédiée | runner de migrations, travail séquentiel de démarrage |
| `*pgxpool.Pool` | accès PostgreSQL concurrent des repositories et handlers |

## 9. Injection de dépendances manuelle

FoodShop n'utilise pas de framework d'injection. `main.go` appelle les constructeurs et passe
explicitement chaque dépendance :

```go
categoryRepository := categories.NewRepository(pool)
categoryService := categories.NewService(categoryRepository)
categoryHandler := categories.NewHandler(categoryService)
```

Le terme **injection de dépendances** signifie ici qu'un objet reçoit ce dont il a besoin au
lieu de le créer en secret. Go n'impose pas cette architecture ; c'est un choix du projet.

Les bénéfices visibles sont :

- les dépendances apparaissent dans les signatures des constructeurs ;
- une couche n'a pas besoin de connaître toute l'application ;
- les tests peuvent fournir un double qui satisfait la même interface ;
- le pool et les stockages sont construits une fois puis réutilisés ;
- le point de composition permet de voir le graphe général.

### Handler, service et repository

```text
HTTP request
     ↓
  Handler       protocole HTTP, parsing, statut, JSON
     ↓
  Service       validation et orchestration métier
     ↓
 Repository     requêtes PostgreSQL et persistance
     ↓
 PostgreSQL
```

| Couche | Responsabilité | Exemple FoodShop |
|---|---|---|
| Handler | traduire HTTP vers des appels applicatifs et écrire la réponse | `categories.Handler` |
| Service | porter les règles et l'orchestration du cas d'usage | `categories.Service` |
| Repository | charger et modifier les données persistées | `categories.Repository` |
| Model/domain | représenter les données et concepts métier | `categories.Category`, `orders.Order` |
| Infrastructure | fournir DB, stockage, mail, router, métriques | `database`, `storage`, `mailer`, `observability` |

Tous les domaines ne possèdent pas exactement trois couches. `packaging.Handler` reçoit aussi
directement son repository pour certains usages. `orders` possède plusieurs services spécialisés,
un transactor et des readers. L'architecture s'adapte à la complexité réelle.

### Interfaces et tests

Le service Categories reçoit une interface `CategoryRepository`, et son handler reçoit une
interface `CategoryService`. En production, `main.go` fournit les implémentations réelles. Dans
les tests, un fake peut fournir les mêmes méthodes sans PostgreSQL ni serveur réseau.

```text
Production : Service → PostgreSQL Repository
Test       : Service → Fake Repository
```

L'interface décrit la capacité requise par le consommateur. Elle ne rend pas automatiquement
le code meilleur ; ici elle matérialise une frontière effectivement utilisée par les tests.

## 10. Carte de la composition

La construction complète est longue. Cette carte regroupe les objets sans reproduire chaque
ligne de `main.go` :

| Groupe | Packages et responsabilités principales |
|---|---|
| Infrastructure | `config`, `database`, `migrations`, `storage`, `filedeletion`, `clientip`, `observability`, `http` |
| Auth | `auth`, `sessions`, `passwordtokens`, `ratelimit` |
| Customer | `users`, `profile`, `companies`, `packaging` |
| Catalog | `catalog`, `categories`, `subcategories`, `products`, `promotions`, `stock`, `catalogaudience` |
| Commerce | `orders`, `invoices`, `claims` |
| Settings | `settings`, `schedule`, `deliverydays`, `deliveryexceptions`, `shopexceptions` |
| Communication | `mailer`, `contact` |

Les packages sont principalement organisés **par domaine**. Les handlers, services et
repositories de `claims` vivent ensemble dans `internal/claims`; il n'existe pas un grand
dossier global `handlers/`, puis un autre `services/`.

Un domaine simple comme Categories suit une chaîne directe. Orders doit coordonner checkout,
lecture client, édition admin, validation, paiement, préparation, livraison, annulation,
facturation et transactions. Cette spécialisation reflète la complexité métier ; elle ne
contredit pas la séparation des responsabilités.

## 11. Stockage privé

FoodShop construit deux stores locaux avec la même `STORAGE_ROOT` :

- [`LocalImageStore`](../../api/internal/storage/image.go) pour les images de produits et le
  logo vendeur ;
- [`LocalDocumentStore`](../../api/internal/storage/document.go) pour les PDF de facture.

`STORAGE_ROOT` est la racine contrôlée du stockage runtime. La documentation ne doit pas fixer
un chemin propre à une machine. Les stores normalisent cette racine, la créent si nécessaire
et refusent une valeur vide ou une cible qui n'est pas un répertoire.

PostgreSQL conserve des **clés portables** telles que des clés sous `products/`, `seller/` ou
`invoices/`, et non la racine absolue ni les octets des fichiers. Les stores résolvent ces clés
sous `STORAGE_ROOT`, empêchent les échappements de chemin et écrivent via un fichier temporaire
puis un renommage.

## 12. Pourquoi une outbox de suppression ?

Une transaction PostgreSQL ne peut pas rendre atomique une suppression sur le filesystem.
Si l'application modifiait la DB puis supprimait immédiatement le fichier, un crash entre les
deux opérations pourrait laisser un état incomplet.

FoodShop enregistre donc une intention de suppression dans `file_deletion_outbox` au cours de
la transaction métier. Le worker traite ensuite cette intention :

```text
DB transaction
  └── file_deletion_outbox
             ↓
      background worker
             ↓
        filesystem
```

[`filedeletion.Worker`](../../api/internal/filedeletion/worker.go) réserve une tâche, tente une
suppression idempotente, marque la tâche traitée ou planifie un nouvel essai. Il traite au plus
100 tâches par cycle et attend 30 secondes entre les cycles. Ces détails décrivent le code
actuel, pas une règle universelle d'outbox.

Le worker est construit avec le pool et le store déjà disponibles. Il démarre après
`net.Listen`, juste avant `Serve`. Son contexte est annulé lors de la sortie de `run()`, et le
programme attend la fin de sa goroutine avant de fermer le pool.

## 13. Router, middleware et serveur HTTP

[`apihttp.NewRouter`](../../api/internal/http/router.go) reçoit les handlers et les middlewares
d'authentification déjà construits. Il crée un `*http.ServeMux`, une table de correspondance :

```text
méthode + chemin
       ↓
     handler
```

Le router ne construit ni connexion PostgreSQL, ni service, ni configuration de cookie. Il
relie des routes aux frontières reçues. SERVER-C étudiera cette table route par route.

Le middleware métrique enveloppe le router entier :

```text
Request → HTTP Metrics → Router → Handler
```

Cela permet de mesurer le trafic indépendamment du domaine sélectionné.

### `net.Listen`

`net.Listen("tcp", server.Addr)` demande au système d'exploitation de réserver l'adresse et le
port. FoodShop ne journalise « serveur démarré » qu'après cette réussite et après le lancement
de `Serve`. Un port déjà occupé provoque donc une erreur de démarrage.

### `http.Server`

Le serveur est construit une seule fois avec les valeurs suivantes :

| Limite | Valeur | Rôle simplifié |
|---|---:|---|
| `ReadHeaderTimeout` | 5 s | borner la lecture des headers |
| `ReadTimeout` | 2 min | borner la lecture de la requête complète, body inclus |
| `WriteTimeout` | 3 min | poser une deadline d'écriture sur la connexion |
| `IdleTimeout` | 60 s | borner l'attente entre deux requêtes keep-alive |
| `MaxHeaderBytes` | 32 KiB | borner la taille des headers |

Ces valeurs protègent le serveur contre des connexions qui consommeraient des ressources trop
longtemps. Elles ont été choisies pour FoodShop et ne sont pas des constantes universelles.
`WriteTimeout` est une deadline de connexion, pas un compteur renouvelé à chaque appel à
`Write`.

### `Serve` bloque

`server.Serve(listener)` sert normalement pendant toute la vie du processus. Puisqu'il bloque,
FoodShop l'exécute dans une goroutine et envoie son résultat dans un canal `done` :

```go
done := make(chan error, 1)
go func() { done <- server.Serve(listener) }()
```

Une **goroutine** est une fonction planifiée concurremment par le runtime Go. Ce n'est pas une
promesse d'avoir un thread système dédié. Une seconde goroutine exécute le worker. Le flux
principal peut ainsi attendre soit le retour de `Serve`, soit l'annulation par signal.

## 14. Signaux et arrêt propre

`signal.NotifyContext` annule un contexte lors de `os.Interrupt` (`Ctrl+C`) ou `SIGTERM` (arrêt
d'un service ou d'un conteneur). Le `select` de `run()` observe ce contexte et le canal `done`.

Sur signal, FoodShop crée un contexte de shutdown limité à dix secondes et appelle
`server.Shutdown`. Cette méthode ferme les listeners et laisse aux connexions actives le temps
de terminer. Si elle échoue ou dépasse son délai, le code appelle `server.Close` puis retourne
une erreur.

L'ordre effectif est :

```mermaid
flowchart TD
    S[SIGINT / SIGTERM] --> H[server.Shutdown, délai 10 s]
    H --> R[attendre le retour de Serve]
    R --> W[retour de run : annuler et attendre le worker]
    W --> P[fermer pgxpool]
    P --> M[fermer la connexion migrations]
```

Les `defer` s'exécutent dans l'ordre inverse de leur enregistrement. La fermeture de la
connexion migrations est enregistrée avant celle du pool, et l'arrêt du worker après les deux :
le worker s'arrête donc d'abord, puis le pool, puis la connexion dédiée.

`defer` enregistre un appel à exécuter quand la fonction englobante se termine. Par exemple,
`defer pool.Close()` ne ferme pas le pool immédiatement. La fonction anonyme différée du worker
annule son contexte puis attend `<-workerDone`, ce qui empêche de fermer le pool pendant qu'il
peut encore être utilisé.

`context.Context` transporte ici une annulation ou une deadline : signal du processus, délai
de connexion au pool, délai du shutdown, arrêt du worker. Un contexte n'est pas une goroutine
et ne ferme aucune ressource tout seul ; le code doit observer `Done()` ou passer le contexte à
une opération qui le respecte.

## 15. Ressources de longue durée

| Ressource | Création | Durée de vie | Fermeture |
|---|---|---|---|
| mailer SMTP | avant PostgreSQL | partagé par les services d'email | pas de méthode `Close` dans cette composition |
| connexion migrations | avant le runner | tout le reste de `run()` | `defer conn.Close` en dernier |
| `pgxpool` | après les migrations et un `Ping` | trafic HTTP et worker | `defer pool.Close`, après le worker |
| image store | pendant la composition | requêtes images, logo, PDF et worker | objet sans handle global à fermer |
| document store | pendant la composition | PDF de facture | objet sans handle global à fermer |
| listener / `http.Server` | après router et métriques | phase de service HTTP | `Shutdown`, ou `Close` en repli |
| worker | juste avant `Serve` | phase de service | annulation du contexte puis attente de `workerDone` |

## 16. Erreurs critiques et logs de démarrage

Une erreur critique remonte depuis `run()`, les `defer` déjà enregistrés s'exécutent, puis
`main()` appelle `log.Fatal`. Cas confirmés :

| Situation | Conséquence observée |
|---|---|
| `.env` non chargeable | `run()` retourne avant toute infrastructure |
| configuration HTTP, proxy, cookie ou mail invalide | démarrage refusé |
| initialisation SMTP impossible | démarrage refusé |
| connexion migrations impossible | erreur neutre, aucun pool HTTP |
| migration échouée | erreur contextualisée, aucun pool HTTP |
| pool invalide ou PostgreSQL non joignable au `Ping` | pool fermé, démarrage refusé |
| storage invalide | composition interrompue avant le listener |
| port occupé | `net.Listen` échoue, worker et `Serve` ne démarrent pas |
| `Serve` retourne une erreur inattendue | `run()` retourne cette erreur et les ressources sont nettoyées |

Les logs réussis importants indiquent la connexion migrations, le runner, le pool, le mode du
cookie, le démarrage HTTP et l'arrêt HTTP. Ils ne doivent pas imprimer le DSN, le mot de passe
DB, le mot de passe SMTP ou un secret applicatif.

## 17. Caddy et le same-origin en production

La configuration de production place Caddy devant le processus Go :

```text
Internet
   │ HTTPS
   ▼
 Caddy
   │ HTTP loopback
   ├──────────────► FoodShop Go API
   └──────────────► fichiers Angular construits
```

Le fichier [`deploy/Caddyfile`](../../deploy/Caddyfile) réserve les routes API au backend et
sert le frontend pour les autres chemins. Le navigateur voit ainsi une seule origine HTTPS,
même si Caddy distribue ensuite les requêtes entre assets Angular et serveur Go. SERVER-D
expliquera les conséquences pour cookies et CSRF.

[`deploy/production.env.example`](../../deploy/production.env.example) inventorie la forme de
la configuration de production avec des placeholders. [`deploy/caddy_config_test.py`](../../deploy/caddy_config_test.py)
vérifie des propriétés structurelles du Caddyfile. Ces fichiers ne contiennent pas les secrets
réels de l'hébergement.

## 18. Scripts d'exploitation

Le dossier [`scripts/`](../../scripts) contient des outils séparés du processus HTTP :

- sauvegarde PostgreSQL et stockage ;
- restauration contrôlée et tests de restauration ;
- contrôle et monitoring des backups ;
- backfill historique contrôlé.

Ils partagent certaines ressources du système, mais ne sont ni importés ni démarrés par
`cmd/server`. Leur fonctionnement détaillé relève de la documentation d'exploitation.

## 19. Que se passe-t-il si…

### PostgreSQL est indisponible au démarrage ?

La connexion migrations échoue, ou le `Ping` du pool échoue. `run()` retourne une erreur et
aucun listener HTTP n'est créé.

### Une migration échoue ?

La transaction de cette migration est annulée. Le runner retourne une erreur. Les migrations
précédentes, déjà validées chacune dans leur transaction, restent appliquées. Le pool et le
serveur ne démarrent pas.

### Le port est occupé ?

`net.Listen` retourne une erreur. Le worker n'est pas lancé et `Serve` n'est pas appelé. Les
ressources déjà créées sont fermées par les `defer`.

### `SIGTERM` est reçu ?

Le contexte de signal est annulé. Le serveur dispose de dix secondes pour terminer proprement
les requêtes. Le programme attend le retour de `Serve`, puis arrête le worker et ferme les
connexions DB.

### Le worker rencontre une erreur DB ?

Il journalise un message neutre et abandonne seulement le cycle courant. Le ticker déclenche
un nouvel essai au cycle suivant, sauf si son contexte est annulé.

### Le worker est en attente lors de l'arrêt ?

L'annulation de son contexte réveille son `select`. Sa goroutine retourne, ferme `workerDone`,
et le nettoyage peut poursuivre vers la fermeture du pool.

## 20. Comment lire `main.go` sans se perdre

1. Repérez d'abord `main()`, `run()` et `newHTTPServer()`.
2. Ignorez temporairement le détail de chaque constructeur.
3. Marquez les frontières : config, migrations, pool, composition, router, listener, service,
   shutdown.
4. Choisissez un domaine, par exemple Categories.
5. Suivez `NewRepository` → `NewService` → `NewHandler`.
6. Retrouvez le handler transmis à `NewRouter`.
7. Revenez enfin aux ressources partagées : pool, storage, mailer et middlewares.

Pour comprendre Claims :

```text
api/internal/claims/
  ├── model.go
  ├── errors.go
  ├── repository.go
  ├── service.go
  ├── admin_http.go
  └── *_test.go
```

Le nom `admin_http.go`, plutôt que `handler.go`, illustre qu'un domaine peut adapter ses noms à
son besoin sans perdre ses frontières.

Pour retrouver une dépendance :

1. partez du constructeur du consommateur ;
2. lisez le type ou l'interface du paramètre ;
3. recherchez le constructeur `New...` de l'implémentation ;
4. revenez à `main.go` pour voir quelle valeur concrète est injectée ;
5. ouvrez les tests pour voir les doubles qui satisfont l'interface.

## 21. Pièges fréquents pour un débutant

- **Croire que `main.go` contient le métier** : il assemble surtout les objets et leur cycle de vie.
- **Confondre connexion et pool** : la première sert aux migrations ; le second sert le trafic concurrent.
- **Confondre handler et service** : le handler traduit HTTP ; le service orchestre le cas d'usage.
- **Imposer trois couches partout** : les domaines n'ont pas tous la même complexité.
- **Oublier les migrations** : elles précèdent le pool et le trafic.
- **Croire que `Serve` rend immédiatement** : il bloque pendant la vie normale du serveur.
- **Lire `defer` comme un appel immédiat** : il enregistre une action de sortie.
- **Assimiler goroutine et thread système** : le runtime Go planifie les goroutines.
- **Fermer le pool trop tôt** : le worker doit avoir terminé avant `pool.Close()`.
- **Copier un secret dans un rapport** : documenter le nom et le rôle suffit.
- **Supposer que `.env` est toute la configuration de production** : les valeurs sont lues depuis l'environnement du processus.
- **Ignorer le graceful shutdown** : un arrêt brutal peut interrompre les requêtes en cours.
- **Confondre router et serveur** : le router choisit un handler ; `http.Server` gère les connexions.
- **Croire que `context.Context` lance du travail** : il transporte annulation et deadlines.
- **Supposer qu'une migration réussie est rejouée** : son nom enregistré la fait ignorer ensuite.

## 22. Exercices corrigés

### Exercice 1 — Trouver le point d'entrée

**Question.** Quel fichier démarre l'API ?

**Correction.** [`api/cmd/server/main.go`](../../api/cmd/server/main.go), dans le `package main`,
avec la fonction `main()`.

### Exercice 2 — Identifier le module

**Question.** Pourquoi les imports commencent-ils par `foodshop/api` ?

**Correction.** C'est la valeur de la directive `module` dans [`api/go.mod`](../../api/go.mod).

### Exercice 3 — Distinguer les deux accès DB

**Question.** Quel objet exécute les migrations et quel objet sert les repositories ?

**Correction.** Une `*pgx.Conn` dédiée exécute les migrations ; un `*pgxpool.Pool` partagé sert
les accès concurrents du runtime.

### Exercice 4 — Justifier l'ordre des migrations

**Question.** Pourquoi `runner.Run()` précède-t-il `ConnectPool` et `net.Listen` ?

**Correction.** Le schéma doit être compatible avant toute composition dépendante et avant que
le serveur puisse accepter une requête.

### Exercice 5 — Suivre Categories

**Question.** Retrouvez les trois constructeurs Categories.

**Correction.** `categories.NewRepository(pool)`, puis `categories.NewService(repository)`, puis
`categories.NewHandler(service)` dans `main.go`.

### Exercice 6 — Trouver le router

**Question.** Quel type `NewRouter` retourne-t-il ?

**Correction.** Un `*http.ServeMux`, qui satisfait `http.Handler` grâce à `ServeHTTP`.

### Exercice 7 — Situer les métriques

**Question.** Les métriques entourent-elles un seul handler ou le router ?

**Correction.** `httpMetrics.Middleware(router)` enveloppe le router entier avant son injection
dans `http.Server`.

### Exercice 8 — Trouver le worker

**Question.** Quelles deux dépendances métier du worker sont construites dans `main.go` ?

**Correction.** Un `filedeletion.Repository` basé sur le pool et le `LocalImageStore` utilisé
comme `ImageRemover`.

### Exercice 9 — Lire les timeouts

**Question.** Quel délai borne les headers et quel délai borne la requête complète ?

**Correction.** `ReadHeaderTimeout` vaut 5 secondes et `ReadTimeout` vaut 2 minutes.

### Exercice 10 — Comprendre `Serve`

**Question.** Pourquoi `Serve` est-il lancé dans une goroutine ?

**Correction.** Parce qu'il bloque normalement ; le flux principal doit aussi pouvoir attendre
un signal et lancer le shutdown.

### Exercice 11 — Comprendre le signal

**Question.** Quels signaux sont explicitement observés ?

**Correction.** `os.Interrupt` et `syscall.SIGTERM` via `signal.NotifyContext`.

### Exercice 12 — Ordonner le nettoyage

**Question.** Pourquoi le worker s'arrête-t-il avant le pool ?

**Correction.** Il utilise son repository basé sur ce pool. La fonction différée du worker a été
enregistrée après `defer pool.Close()`, donc elle s'exécute avant lui.

### Exercice 13 — Retrouver le storage

**Question.** Quels sous-espaces de clés le code montre-t-il ?

**Correction.** `products/<id>/...` pour les images produit, un namespace contrôlé comme
`seller/...` pour les assets, et `invoices/...pdf` pour les documents.

### Exercice 14 — Distinguer développement et production

**Question.** Quelle adresse HTTP est utilisée par défaut en production ?

**Correction.** `127.0.0.1:8080`, afin que le serveur Go reste derrière le frontal local.

### Exercice 15 — Retrouver une interface

**Question.** Pourquoi `categories.Service` ne dépend-il pas directement de `*Repository` ?

**Correction.** Il reçoit l'interface `CategoryRepository`, limitée aux capacités nécessaires ;
la production injecte le repository réel et les tests peuvent injecter un double.

## 23. Quiz expliqué

1. **Go impose-t-il Handler → Service → Repository ?** Non. C'est une organisation choisie et
   adaptée par FoodShop.
2. **`godotenv.Load()` remplace-t-il les variables déjà injectées ?** Pas avec son comportement
   utilisé par défaut ; la configuration est ensuite lue dans l'environnement.
3. **Le runner utilise-t-il le pool HTTP ?** Non, il reçoit la connexion dédiée.
4. **Une migration et son enregistrement sont-ils séparés ?** Non, ils sont validés dans la même
   transaction pour cette migration.
5. **`pgxpool.NewWithConfig` suffit-il à prouver que PostgreSQL répond ?** Non ; FoodShop appelle
   ensuite `Ping`.
6. **`DB_MAX_CONNS` est-il obligatoire ?** Non. Son absence conserve le défaut de `pgxpool`.
7. **Le router construit-il les services ?** Non. Il reçoit les handlers et middlewares déjà
   assemblés.
8. **Le middleware métrique est-il derrière le router ?** Non. Il enveloppe le router.
9. **Le message de démarrage précède-t-il `net.Listen` ?** Non. Le port est réservé d'abord.
10. **Le worker démarre-t-il avant les migrations ?** Non. Il démarre après l'infrastructure,
    la composition et le listener.
11. **Une goroutine est-elle forcément un thread système ?** Non. Elle est planifiée par le
    runtime Go.
12. **`Shutdown` attend-il sans limite ?** Non. FoodShop fournit un contexte de dix secondes.
13. **Le pool est-il fermé avant le worker ?** Non. Le worker est annulé et attendu d'abord.
14. **PostgreSQL contient-il `STORAGE_ROOT` dans chaque clé ?** Non. Les clés sont portables et
    la racine appartient à la configuration runtime.
15. **Les seeds sont-ils lancés avec le serveur ?** Non. Ce sont trois commandes indépendantes
    protégées par un opt-in.

## 24. TP guidés

### TP 1 — Suivre le démarrage jusqu'au premier port ouvert

**But.** Reconstituer le chemin de `main()` à `net.Listen`.

1. Ouvrez [`main.go`](../../api/cmd/server/main.go).
2. Notez ce qui est créé avant la connexion migrations.
3. Repérez `database.Connect`, `migrations.NewRunner` et `runner.Run`.
4. Repérez ensuite `database.ConnectPool` et son contexte de dix secondes.
5. Sautez les détails des domaines et trouvez `apihttp.NewRouter`.
6. Suivez le router dans `httpMetrics.Middleware`, puis `newHTTPServer`.
7. Terminez sur `net.Listen`.

**Résultat attendu.** Votre schéma doit montrer qu'aucune socket d'écoute n'existe avant le
succès des migrations, du pool, des stockages et de la composition.

### TP 2 — Dessiner le graphe Categories

**But.** Comprendre une injection manuelle complète.

1. Recherchez `categoryRepository` dans `main.go`.
2. Ouvrez le constructeur du repository et identifiez l'interface DB qu'il reçoit.
3. Ouvrez le service et listez les méthodes de `CategoryRepository`.
4. Ouvrez le handler et listez les méthodes de `CategoryService`.
5. Revenez au router et trouvez les routes qui emploient ce handler.
6. Ouvrez un test de service et repérez le double de repository.

**Résultat attendu.** Vous devez pouvoir expliquer pourquoi le pool concret n'apparaît pas dans
la logique du service et pourquoi le handler peut être testé sans serveur TCP.

### TP 3 — Vérifier le shutdown par les dépendances

**But.** Lire un cycle de vie concurrent sans exécuter le serveur.

1. Listez les `defer` de `run()` dans leur ordre d'enregistrement.
2. Inversez cette liste pour obtenir l'ordre de sortie.
3. Repérez la création de `workerCtx`, `workerDone` et la goroutine du worker.
4. Repérez le canal `done` du serveur et les deux branches du `select`.
5. Suivez la branche `ctx.Done()` jusqu'à `Shutdown`, puis jusqu'au retour de `run()`.
6. Expliquez ce qui se produit si `Shutdown` échoue.

**Résultat attendu.** Le listener/serveur s'arrête avant le retour ; le worker est ensuite annulé
et attendu ; le pool est fermé ; enfin la connexion migrations est fermée.

## 25. Points à retenir

- `cmd/server/main.go` est le point de composition et de cycle de vie du backend.
- FoodShop valide ses configurations et son schéma avant d'ouvrir le trafic HTTP.
- La connexion migrations et le pool runtime ont des responsabilités différentes.
- Les dépendances sont injectées manuellement et restent explicites.
- L'organisation principale est par domaine, avec des couches adaptées à chaque complexité.
- Le router relie les routes aux handlers ; les métriques l'enveloppent ; `http.Server` gère les
  connexions.
- Le worker réconcilie une outbox PostgreSQL avec le filesystem sans bloquer le serveur HTTP.
- Les signaux, contextes, goroutines, canaux et `defer` coopèrent pour un arrêt ordonné.
- Caddy termine HTTPS et permet une origine publique commune à Angular et à l'API.
- Les secrets appartiennent à l'environnement d'exécution, jamais à cette documentation.

## 26. Sources de vérification de ce chapitre

Les affirmations de ce cours ont été recoupées avec le code de production et les tests ciblés,
notamment :

- [`api/cmd/server/main_test.go`](../../api/cmd/server/main_test.go), qui fige la configuration
  de `http.Server` sans attendre réellement les timeouts ;
- les tests du package [`config`](../../api/internal/config), qui couvrent adresse HTTP,
  proxies, cookie, mailer, storage et `DB_MAX_CONNS` ;
- les tests du package [`database`](../../api/internal/database), qui couvrent la construction
  du DSN et la configuration du pool ;
- les tests du package [`migrations`](../../api/internal/migrations), qui couvrent tri, bootstrap
  et exécution du runner ;
- les tests des packages [`storage`](../../api/internal/storage) et
  [`filedeletion`](../../api/internal/filedeletion), qui couvrent clés, fichiers, retries et arrêt
  du worker ;
- les tests de [`categories`](../../api/internal/categories), qui rendent observable l'usage des
  interfaces entre repository, service et handler.

Cette liste n'est pas un inventaire complet des tests backend. Elle indique les preuves les
plus directement liées au démarrage et à l'architecture expliqués ici.
