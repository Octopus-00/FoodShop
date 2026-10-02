// module donne l’identité du module : les imports internes commencent par foodshop/api.
// Ce fichier est situé à la racine du module Go, dans api.
module foodshop/api

// Version minimale de Go déclarée ; ce n’est pas une commande à exécuter.
go 1.25.1

// require regroupe les modules requis et leurs versions (majeure.mineure.corrective).
// Les versions participent à la sélection des modules, pas à une installation par ce texte seul.
// // indirect marque normalement une dépendance non importée directement par FoodShop.
// Les outils Go entretiennent ces déclarations ; aucune version n’est changée ici.
require (
	// Lecture des fichiers de mots de passe PostgreSQL par la chaîne de dépendances.
	github.com/jackc/pgpassfile v1.0.0 // indirect
	// Configuration des services PostgreSQL ; pseudo-version : base, date UTC, identifiant de commit.
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	// Pilote PostgreSQL ; /v5 distingue cette version majeure du module.
	// Le code FoodShop l’importe directement, malgré l’annotation indirect actuelle, conservée.
	github.com/jackc/pgx/v5 v5.10.0
	// Charge .env ; import direct dans les deux main.go, annotation indirect conservée ici aussi.
	github.com/joho/godotenv v1.5.1
	// Traitement de texte utilisé indirectement ; bibliothèque extérieure au module FoodShop.
	golang.org/x/text v0.40.0 // indirect
)

require (
	// Dépendance directe : Argon2id pour le hachage des mots de passe.
	golang.org/x/crypto v0.54.0
	// Redimensionnement haute qualité des miniatures d'images produit.
	golang.org/x/image v0.44.0
	// Dépendance transitive de x/crypto pour les capacités du système.
	golang.org/x/sys v0.47.0 // indirect
)

require (
	github.com/jackc/puddle/v2 v2.2.2 // indirect
	github.com/phpdave11/gofpdi v1.0.14-0.20211212211723-1f10f9844311 // indirect
	github.com/pkg/errors v0.8.1 // indirect
	github.com/signintech/gopdf v0.38.0
	golang.org/x/sync v0.22.0 // indirect
)

require github.com/wneessen/go-mail v0.8.1
