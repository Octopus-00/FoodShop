// Exécutable de migration FoodShop : malgré son nom, il applique les migrations manquantes.
// package main et func main définissent un programme distinct du serveur HTTP.
package main

// Bibliothèque standard : context pour la connexion, fmt pour l’affichage, log pour les erreurs.
import (
	"context"
	"fmt"
	"log"

	// Packages internes de FoodShop : leurs appels sont détaillés ci-dessous.
	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/migrations"
)

const (
	migrationCheckConfigFailure     = "migration-check: configuration .env invalide ou illisible"
	migrationCheckConnectionFailure = "migration-check: connexion PostgreSQL impossible"
	migrationCheckMigrationFailure  = "migration-check: application des migrations impossible"
)

func loadRuntimeEnvironment() error { return config.LoadDotEnvOptional() }

// main est appelée par le runtime Go, sans paramètre ni valeur de retour.
// L’ordre est essentiel : environnement, configuration, connexion, puis migrations.
func main() {
	// Cette commande autonome reprend volontairement la même séquence de
	// configuration et le même Runner que le serveur, sans construire le pool,
	// le routeur ni aucun handler HTTP.
	// Le fichier .env est une source optionnelle de valeurs par défaut ; les
	// variables du processus restent prioritaires.
	// := déclare err et lui affecte l’erreur retournée ; nil signale l’absence d’erreur.
	// = seul réaffecterait une variable déjà déclarée.
	err := loadRuntimeEnvironment()
	// if teste la condition ; != signifie « différent de ».
	// Le message reste volontairement neutre pour ne jamais recopier le contenu du fichier.
	if err != nil {
		log.Fatal(migrationCheckConfigFailure)
	}

	// Load, dans api/internal/config/config.go, lit l’environnement et retourne config.Config.
	// cfg est la variable locale qui conserve cette structure.
	cfg := config.Load()

	// Connect, dans api/internal/database/postgres.go, reçoit cfg et retourne *pgx.Conn et error.
	// conn est un pointeur vers la connexion ; err est réutilisée, conn étant nouvelle dans ce bloc.
	conn, err := database.Connect(cfg)
	if err != nil {
		log.Fatal(migrationCheckConnectionFailure)
	}
	// Close est une méthode pgx qui ferme la connexion ; son erreur est ignorée ici.
	// defer reporte l’appel au retour de main, mais Background est évaluée maintenant.
	// Ce context.Context ne porte ni délai ni annulation et ne crée pas de tâche.
	// Si log.Fatal est appelé plus loin, cette fermeture différée n’est pas exécutée.
	defer conn.Close(context.Background())

	// NewRunner, dans api/internal/migrations/runner.go, conserve la connexion et le dossier.
	// Son retour *migrations.Runner est stocké dans runner ; aucune migration n’est encore exécutée.
	// Le chemin est relatif au dossier de lancement : depuis api, il désigne api/migrations.
	runner := migrations.NewRunner(conn, "migrations")

	// Run, méthode du même fichier runner.go, applique les migrations manquantes.
	// Le ; sépare l’appel de son test ; cet err est local au if et masque le précédent.
	// L'erreur détaillée n'est pas imprimée : une erreur PostgreSQL pourrait
	// contenir des informations de connexion propres à l'hébergement.
	if err := runner.Run(); err != nil {
		log.Fatal(migrationCheckMigrationFailure)
	}

	// Println écrit le message avec un saut de ligne ; ses retours (octets, erreur) sont ignorés.
	// main se termine normalement ici : le defer ferme alors la connexion.
	fmt.Println("Migration check completed.")
}
