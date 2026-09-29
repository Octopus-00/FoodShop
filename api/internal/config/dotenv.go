package config

import (
	"errors"
	"os"

	"github.com/joho/godotenv"
)

var errDotEnvLoad = errors.New("configuration .env invalide ou illisible")

// LoadDotEnvOptional charge .env comme source de valeurs par défaut. Les
// variables déjà présentes dans le processus restent prioritaires, conformément
// au contrat de godotenv.Load. Seule l'absence du fichier est tolérée : une
// erreur de lecture ou de syntaxe empêche le démarrage sans exposer son contenu.
func LoadDotEnvOptional(filenames ...string) error {
	err := godotenv.Load(filenames...)
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return errDotEnvLoad
}
