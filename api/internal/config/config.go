// Configuration PostgreSQL partagée par les deux exécutables de FoodShop.
// Le package config regroupe des déclarations accessibles via config.Nom.
package config

// import référence les packages utilisés : os appartient à la bibliothèque standard.
// Il donne ici accès aux variables d’environnement du processus.
import (
	"errors"
	"os"
)

// Config est un type exporté (majuscule initiale).
// type nomme un type ; struct regroupe plusieurs champs nommés.
// Tous les champs sont des string, y compris le port, car ils viennent de l’environnement.
type Config struct {
	// Hôte, port, utilisateur et mot de passe nécessaires à la connexion.
	// Ces noms de champs ne contiennent aucune valeur secrète.
	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	// Nom de la base et mode de connexion SSL transmis au pilote PostgreSQL.
	DBName    string
	DBSSLMode string
	// StorageRoot est un chemin propre à l'hébergement. Seules des clés portables,
	// jamais cette racine, seront conservées dans PostgreSQL.
	StorageRoot string
}

// Load est appelée depuis api/cmd/server/main.go et api/cmd/migration-check/main.go.
// func déclare une fonction ; () signifie aucun paramètre ; Config est son retour.
// Elle ne charge pas elle-même .env : les exécutables appellent godotenv.Load avant elle.
// Aucune validation ni erreur n’est retournée ici.
func Load() Config {
	// return renvoie une structure construite avec des paires Champ: valeur.
	// os.Getenv reçoit le nom d’une variable et retourne son texte, ou "" si elle manque.
	// Le point sélectionne Getenv dans os ; les virgules séparent les champs du littéral.
	return Config{
		DBHost:      os.Getenv("DB_HOST"),
		DBPort:      os.Getenv("DB_PORT"),
		DBUser:      os.Getenv("DB_USER"),
		DBPassword:  os.Getenv("DB_PASSWORD"),
		DBName:      os.Getenv("DB_NAME"),
		DBSSLMode:   os.Getenv("DB_SSLMODE"),
		StorageRoot: os.Getenv("STORAGE_ROOT"),
	}
}

// LoadCookieSecure concerne uniquement le serveur HTTP, pas le Runner.
// LookupEnv distingue absence et valeur vide. La valeur par défaut est sûre ;
// false doit être explicitement fourni pour le développement HTTP local.
func LoadCookieSecure() (bool, error) {
	value, present := os.LookupEnv("COOKIE_SECURE")
	if !present {
		return true, nil
	}
	switch value {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, errors.New("COOKIE_SECURE doit valoir exactement true ou false")
	}
}
