// Package auth regroupe les primitives d'authentification de FoodShop.
// Ce fichier est autonome : il ne lit ni PostgreSQL, ni HTTP, ni configuration.
// Argon2id rend les essais de mots de passe coûteux en mémoire et en calcul,
// contrairement à un hash rapide comme SHA-256 utilisé seul.
package auth

import (
	// Bibliothèque standard : hasard sûr, comparaison, encodage et parsing.
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"foodshop/api/internal/auth/passwordpolicy"

	// Bibliothèque externe : IDKey implémente la dérivation Argon2id.
	"golang.org/x/crypto/argon2"
)

// const fixe le profil officiel : mémoire en KiB (19 MiB), nombre de passes,
// parallélisme, puis tailles en octets. Ces valeurs ne viennent jamais du client.
// Les types correspondent aux paramètres de argon2.IDKey.
const (
	passwordMemory      uint32 = 19456
	passwordIterations  uint32 = 2
	passwordParallelism uint8  = 1
	passwordSaltLength         = 16
	passwordKeyLength   uint32 = 32

	// Borne la chaîne avant Split et le décodage : une entrée corrompue ne peut
	// pas provoquer d'allocation proportionnelle à une empreinte gigantesque.
	maxEncodedPasswordLength = 256
)

const (
	MinimumPasswordRunes = passwordpolicy.MinimumRunes
	MaximumPasswordBytes = passwordpolicy.MaximumBytes
)

var ErrInvalidPassword = passwordpolicy.ErrInvalid

// ValidatePassword applique l'unique politique de mot de passe FoodShop.
// Elle ne normalise pas la valeur : espaces et caractères Unicode sont conservés.
func ValidatePassword(password string) error {
	return passwordpolicy.Validate(password)
}

// Ces erreurs sentinelles permettent au futur service d'utiliser errors.Is.
// Aucun message ne contient le mot de passe, le sel ou l'empreinte reçue.
var (
	ErrInvalidHashFormat     = errors.New("auth: invalid password hash format")
	ErrUnsupportedAlgorithm  = errors.New("auth: unsupported password hash algorithm")
	ErrUnsupportedVersion    = errors.New("auth: unsupported Argon2 version")
	ErrInvalidHashParameters = errors.New("auth: invalid or unsupported Argon2 parameters")
	ErrInvalidHashEncoding   = errors.New("auth: invalid password hash base64")
	ErrInvalidSaltLength     = errors.New("auth: invalid password salt length")
	ErrInvalidKeyLength      = errors.New("auth: invalid password hash length")
)

// HashPassword reçoit un mot de passe et retourne son empreinte auto-descriptive.
// Le sel n'est retourné que dans cette chaîne ; il n'est pas un secret à cacher.
// Le mot de passe vide est accepté : la politique métier appartient au service.
// Aucun espace, caractère Unicode ou octet du mot de passe n'est transformé.
func HashPassword(password string) (string, error) {
	// make crée une slice d'octets ; rand.Read la remplit avec un hasard
	// cryptographique. Un nouveau sel rend deux hachages indépendants.
	// := déclare les variables ; _ ignore le nombre d'octets lus.
	salt := make([]byte, passwordSaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("auth: generate password salt: %w", err)
	}

	// []byte convertit le texte en octets. IDKey reçoit, dans cet ordre :
	// mot de passe, sel, passes, mémoire, parallélisme et longueur du résultat.
	key := argon2.IDKey([]byte(password), salt, passwordIterations,
		passwordMemory, passwordParallelism, passwordKeyLength)

	// RawStdEncoding est la base64 standard sans remplissage '='.
	// Les '$' séparent algorithme, version, paramètres, sel et empreinte.
	// Version vaut 19 ; Sprintf remplace %d par un entier et %s par du texte.
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, passwordMemory, passwordIterations, passwordParallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key)), nil
}

// VerifyPassword vérifie un secret contre une empreinte stockée, sans la modifier.
// Retours : true, nil si le secret correspond ; false, nil s'il est incorrect ;
// false, error si l'empreinte n'est pas exploitable. Aucune donnée n'est journalisée.
func VerifyPassword(password, encodedHash string) (bool, error) {
	// parsePasswordHash, définie plus bas dans ce fichier, contrôle tout le format
	// avant d'appeler Argon2id. Les paramètres acceptés sont exactement le profil
	// FoodShop : ni allocation excessive, ni profil plus faible accepté en silence.
	salt, expectedKey, err := parsePasswordHash(encodedHash)
	if err != nil {
		return false, err
	}

	actualKey := argon2.IDKey([]byte(password), salt, passwordIterations,
		passwordMemory, passwordParallelism, passwordKeyLength)

	// On recalcule avec le sel stocké, pas avec un nouveau sel aléatoire.
	// ConstantTimeCompare compare les octets sans arrêt au premier écart.
	// Les deux tailles sont connues et égales ; 1 signifie égalité, 0 différence.
	// Cela protège la comparaison, pas le temps total de toute l'authentification.
	return subtle.ConstantTimeCompare(actualKey, expectedKey) == 1, nil
}

// parsePasswordHash est privée (minuscule). Elle retourne sel, empreinte et erreur.
// Aucun paramètre numérique provenant de la chaîne n'est transmis à Argon2id.
func parsePasswordHash(encodedHash string) ([]byte, []byte, error) {
	if len(encodedHash) > maxEncodedPasswordLength {
		return nil, nil, ErrInvalidHashFormat
	}

	// Le '$' initial crée une première partie vide : il faut donc six parties.
	parts := strings.Split(encodedHash, "$")
	if len(parts) != 6 || parts[0] != "" {
		return nil, nil, ErrInvalidHashFormat
	}
	if parts[1] != "argon2id" {
		return nil, nil, ErrUnsupportedAlgorithm
	}

	// CutPrefix sépare le préfixe attendu sans accepter d'autres clés.
	versionText, ok := strings.CutPrefix(parts[2], "v=")
	if !ok {
		return nil, nil, ErrInvalidHashFormat
	}
	version, err := parseHashNumber(versionText, 8)
	if err != nil || version != argon2.Version {
		return nil, nil, ErrUnsupportedVersion
	}

	// Ordre et nombre stricts : m=...,t=...,p=... ; pas de doublon ni clé inconnue.
	parameters := strings.Split(parts[3], ",")
	if len(parameters) != 3 {
		return nil, nil, ErrInvalidHashParameters
	}
	prefixes := [...]string{"m=", "t=", "p="}
	expected := [...]uint64{uint64(passwordMemory), uint64(passwordIterations), uint64(passwordParallelism)}
	for i, prefix := range prefixes {
		value, ok := strings.CutPrefix(parameters[i], prefix)
		if !ok {
			return nil, nil, ErrInvalidHashParameters
		}
		parsed, err := parseHashNumber(value, 32)
		if err != nil || parsed != expected[i] {
			return nil, nil, ErrInvalidHashParameters
		}
	}

	// Les entrées base64 sont déjà bornées par la longueur totale de la chaîne.
	salt, err := decodeHashPart(parts[4])
	if err != nil {
		return nil, nil, err
	}
	if len(salt) != passwordSaltLength {
		return nil, nil, ErrInvalidSaltLength
	}
	key, err := decodeHashPart(parts[5])
	if err != nil {
		return nil, nil, err
	}
	if len(key) != int(passwordKeyLength) {
		return nil, nil, ErrInvalidKeyLength
	}
	return salt, key, nil
}

// parseHashNumber utilise strconv pour convertir un entier décimal non signé.
// bitSize borne la valeur ; le réencodage refuse signes, espaces et zéros initiaux.
// L'erreur d'origine peut contenir l'entrée : on la remplace par une erreur neutre.
func parseHashNumber(value string, bitSize int) (uint64, error) {
	number, err := strconv.ParseUint(value, 10, bitSize)
	if err != nil || strconv.FormatUint(number, 10) != value {
		return 0, ErrInvalidHashParameters
	}
	return number, nil
}

// decodeHashPart exige une base64 canonique, sans '=' ni retours à la ligne.
// Strict vérifie les bits inutilisés ; réencoder détecte aussi CR/LF que le
// décodeur standard ignore normalement. Une erreur ne révèle jamais l'entrée.
func decodeHashPart(value string) ([]byte, error) {
	decoded, err := base64.RawStdEncoding.Strict().DecodeString(value)
	if err != nil || base64.RawStdEncoding.EncodeToString(decoded) != value {
		return nil, ErrInvalidHashEncoding
	}
	return decoded, nil
}
