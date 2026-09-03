// Ce fichier organise le démarrage de FoodShop : configuration, connexion
// PostgreSQL, migrations, puis serveur HTTP. Cet ordre prépare la base avant
// d'accepter les requêtes.
// package main désigne un programme exécutable dont l'entrée est func main().
package main

// import rend accessibles les packages utilisés dans ce fichier.
// Les chemins entre guillemets identifient des packages, pas des fichiers Go.
import (
	// Bibliothèque standard : packages fournis avec Go.
	// context fournit un contexte aux opérations ; fmt affiche du texte ;
	// log écrit les journaux ; net/http fournit le serveur HTTP.
	"context"
	"fmt"
	"log"
	"net/http"

	// Bibliothèque externe : dépendance déclarée dans api/go.mod.
	"github.com/joho/godotenv"

	// Packages internes : code de FoodShop situé sous api/internal.
	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	// Le package interne s'appelle aussi http : l'alias local apihttp
	// le distingue de net/http, qui reste accessible sous le nom http.
	apihttp "foodshop/api/internal/http"
	"foodshop/api/internal/migrations"
)

// main est appelée au démarrage de cet exécutable par le runtime Go.
// func déclare une fonction ; () indique ici l'absence de paramètres.
// Aucun type de retour n'est déclaré : main ne retourne aucune valeur.
// Les accolades délimitent son corps, lu dans l'ordre des instructions.
func main() {
	// Load charge .env depuis le dossier de travail (api si lancé depuis api).
	// Cette fonction de godotenv retourne une erreur éventuelle de type error.
	// err est un nom conventionnel de variable, pas un mot-clé.
	// := déclare une variable et lui affecte le résultat ; Go déduit son type.
	// À l'inverse, = affecte une valeur à une variable déjà déclarée.
	err := godotenv.Load()
	// if exécute le bloc si la condition est vraie ; != signifie « différent ».
	// nil signifie ici qu'aucune erreur n'est signalée.
	if err != nil {
		// Fatalf écrit un message formaté (%v représente la valeur de err),
		// puis termine le processus avec le code 1, sans exécuter les defer.
		log.Fatalf("Erreur lors du chargement du fichier .env : %v", err)
	}

	// Charge la configuration de FoodShop.
	// config.Load est définie dans api/internal/config/config.go.
	// Elle lit l'environnement et retourne une valeur config.Config, sans erreur.
	// cfg est la variable locale créée par := pour recevoir cette configuration.
	// Le point sélectionne ici la fonction Load du package config.
	cfg := config.Load()

	// Ouvre PostgreSQL avec cfg ; Connect est définie dans
	// api/internal/database/postgres.go et retourne deux valeurs, dans cet ordre :
	// conn (*pgx.Conn), un pointeur vers la connexion, puis err (error).
	// Le pointeur permet de partager la même connexion avec le Runner.
	// conn est nouvelle ; err existe déjà dans ce bloc et est réaffectée.
	// := reste permis car au moins une des variables est nouvelle.
	conn, err := database.Connect(cfg)
	if err != nil {
		log.Fatalf("Erreur de connexion PostgreSQL : %v", err)
	}
	// Prépare la fermeture de la connexion au retour normal de main.
	// Close est une méthode de *pgx.Conn (bibliothèque externe pgx).
	// context.Background() retourne un contexte de base sans délai ni annulation ;
	// il ne lance pas de tâche en arrière-plan.
	// Le contexte est évalué maintenant, mais defer reporte l'appel à Close.
	// L'erreur éventuellement retournée par Close n'est pas récupérée ici.
	// Attention : une sortie par log.Fatalf saute cette fermeture différée.
	defer conn.Close(context.Background())

	// NewRunner, définie dans api/internal/migrations/runner.go, reçoit conn
	// et le chemin relatif "migrations" (api/migrations si lancé depuis api).
	// Elle retourne un *migrations.Runner, stocké dans la variable runner.
	// Cette création conserve les paramètres sans exécuter encore de migration.
	runner := migrations.NewRunner(conn, "migrations")

	// Run est une méthode du Runner, définie dans api/internal/migrations/runner.go.
	// Sans argument explicite, elle utilise la connexion et le dossier conservés.
	// Elle trie les fichiers SQL, consulte schema_migrations et applique ceux
	// qui manquent ; elle retourne nil en cas de réussite, sinon une erreur.
	// Avant le ;, on exécute Run ; après, on teste son résultat.
	// Cet err est local au if et masque temporairement celui déclaré plus haut.
	if err := runner.Run(); err != nil {
		log.Fatalf("Erreur lors des migrations : %v", err)
	}

	// Println écrit dans la sortie standard et ajoute un saut de ligne.
	// Ses retours (nombre d'octets écrits et erreur) sont ignorés ici.
	// Ces messages sont atteints après la réussite de la connexion et du Runner.
	fmt.Println("FoodShop API")
	fmt.Println("Connexion PostgreSQL : OK")

	// Println écrit ici dans le journal sans arrêter le programme.
	// Ce message annonce la tentative d'écoute ; le port n'est pas encore ouvert.
	log.Println("Serveur HTTP sur :8080")
	// NewRouter, définie dans api/internal/http/router.go, est évaluée d'abord.
	// Elle retourne un *http.ServeMux associant GET /health à HealthHandler,
	// défini dans api/internal/http/health.go. Le handler attendra une requête.
	// ListenAndServe (net/http) reçoit l'adresse et ce routeur, qui satisfait
	// l'interface http.Handler : il sait traiter les requêtes via ServeHTTP.
	// ":8080" désigne le port 8080 sans limiter l'écoute à localhost.
	// L'appel est bloquant : main reste ici pendant que le serveur fonctionne.
	// S'il retourne, il retourne une erreur, par exemple si le port est occupé.
	if err := http.ListenAndServe(":8080", apihttp.NewRouter()); err != nil {
		// Signale l'échec du serveur et arrête le processus ; le defer est sauté.
		log.Fatalf("Erreur du serveur HTTP : %v", err)
	}
}
