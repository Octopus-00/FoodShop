// Le package database ouvre la connexion PostgreSQL de FoodShop.
// Connect est utilisée par les deux exécutables sous api/cmd.
package database

// Packages standards : context fournit un contexte ; fmt formate le texte.
import (
	"context"
	"fmt"

	// Package interne : le type Config est défini dans api/internal/config/config.go.
	"foodshop/api/internal/config"

	// Bibliothèque externe pgx : pilote PostgreSQL déclaré dans api/go.mod.
	"github.com/jackc/pgx/v5"
)

// Connect reçoit cfg, une valeur config.Config.
// Ses deux retours sont un *pgx.Conn (pointeur vers la connexion) et une error.
// Le pointeur partage la connexion sans copier son état ; l’appelant devra la fermer.
// error est une interface Go ; nil signifie ici aucune erreur signalée.
func Connect(cfg config.Config) (*pgx.Conn, error) {
	// dsn est la chaîne de connexion ; := déclare la variable et déduit son type string.
	// Sprintf retourne une chaîne sans l’afficher : chaque %s reçoit un argument dans l’ordre.
	// cfg.DBHost, par exemple, sélectionne un champ de la structure cfg.
	// Cette chaîne contient les identifiants : elle ne doit pas être journalisée.
	// La construction actuelle n’échappe pas les caractères spéciaux des composants URL.
	dsn := fmt.Sprintf(
		"postgres://%s:%s@%s:%s/%s?sslmode=%s",
		cfg.DBUser,
		cfg.DBPassword,
		cfg.DBHost,
		cfg.DBPort,
		cfg.DBName,
		cfg.DBSSLMode,
	)

	// pgx.Connect reçoit le contexte et la chaîne, puis retourne connexion et erreur.
	// Background retourne un context.Context sans délai ni annulation ; il ne crée pas de tâche.
	// Les deux variables à gauche reçoivent les deux résultats, dans le même ordre.
	conn, err := pgx.Connect(context.Background(), dsn)
	// if exécute ce bloc si err est différente (!=) de nil.
	// En cas d’échec, return nil, err renvoie aucun pointeur utilisable et l’erreur d’origine.
	if err != nil {
		return nil, err
	}

	// En cas de succès, retourner la connexion et l’absence d’erreur.
	// Aucun serveur HTTP ni migration n’est démarré dans cette fonction.
	return conn, nil
}
