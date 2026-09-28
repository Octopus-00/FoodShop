// Configuration PostgreSQL partagée par les deux exécutables de FoodShop.
// Le package config regroupe des déclarations accessibles via config.Nom.
package config

// import référence les packages utilisés : os appartient à la bibliothèque standard.
// Il donne ici accès aux variables d’environnement du processus.
import (
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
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
	// DBMaxConns distingue une variable absente (nil), qui conserve le
	// comportement par défaut de pgxpool, d'une valeur explicitement fournie.
	// La validation numérique appartient à la frontière database.
	DBMaxConns *string
	// StorageRoot est un chemin propre à l'hébergement. Seules des clés portables,
	// jamais cette racine, seront conservées dans PostgreSQL.
	StorageRoot string
}

type MailerConfig struct {
	Environment, Host, Username, Password, FromAddress, FromName, PublicURL, ContactRecipientEmail string
	Port                                                                                           int
	StartTLS, Auth                                                                                 bool
}

// LoadMailer valide d'un bloc la frontière SMTP et l'URL publique avant que le
// serveur ouvre PostgreSQL ou son listener. Les exigences supplémentaires de
// production empêchent un démarrage avec transport non chiffré, authentification
// absente, hôte local ou URL publique non HTTPS.
func LoadMailer() (MailerConfig, error) {
	c := MailerConfig{Environment: os.Getenv("FOODSHOP_ENV"), Host: os.Getenv("SMTP_HOST"), Username: os.Getenv("SMTP_USERNAME"), Password: os.Getenv("SMTP_PASSWORD"), FromAddress: os.Getenv("SMTP_FROM_ADDRESS"), FromName: os.Getenv("SMTP_FROM_NAME"), PublicURL: os.Getenv("APP_PUBLIC_URL"), ContactRecipientEmail: os.Getenv("CONTACT_RECIPIENT_EMAIL")}
	var err error
	if c.Port, err = strconv.Atoi(os.Getenv("SMTP_PORT")); err != nil || c.Port < 1 || c.Port > 65535 {
		return MailerConfig{}, errors.New("SMTP_PORT invalide")
	}
	if c.StartTLS, err = strictBool("SMTP_STARTTLS"); err != nil {
		return MailerConfig{}, err
	}
	if c.Auth, err = strictBool("SMTP_AUTH"); err != nil {
		return MailerConfig{}, err
	}
	u, err := url.Parse(c.PublicURL)
	if err != nil || u.Host == "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return MailerConfig{}, errors.New("APP_PUBLIC_URL invalide")
	}
	if c.Environment != "development" && c.Environment != "production" {
		return MailerConfig{}, errors.New("FOODSHOP_ENV doit valoir development ou production")
	}
	contactRecipient, contactErr := mail.ParseAddress(c.ContactRecipientEmail)
	if c.Host == "" || c.FromAddress == "" {
		return MailerConfig{}, errors.New("configuration SMTP incomplète")
	}
	if contactErr != nil || contactRecipient.Address != c.ContactRecipientEmail || len(c.ContactRecipientEmail) > 254 {
		return MailerConfig{}, errors.New("CONTACT_RECIPIENT_EMAIL invalide")
	}
	if c.Environment == "production" {
		if c.Username == "" || c.Password == "" || !c.StartTLS || !c.Auth || u.Scheme != "https" || isLoopbackHost(c.Host) {
			return MailerConfig{}, errors.New("configuration SMTP production non sûre")
		}
	} else if u.Scheme != "http" && u.Scheme != "https" {
		return MailerConfig{}, errors.New("APP_PUBLIC_URL invalide")
	}
	return c, nil
}

func strictBool(name string) (bool, error) {
	switch os.Getenv(name) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("%s doit valoir true ou false", name)
	}
}

func isLoopbackHost(host string) bool {
	h := strings.Trim(strings.ToLower(host), "[]")
	if h == "localhost" || strings.Contains(h, "mailpit") {
		return true
	}
	return net.ParseIP(h) != nil && net.ParseIP(h).IsLoopback()
}

// Load est appelée depuis api/cmd/server/main.go et api/cmd/migration-check/main.go.
// func déclare une fonction ; () signifie aucun paramètre ; Config est son retour.
// Elle ne charge pas elle-même .env : les exécutables appellent godotenv.Load avant elle.
// Aucune validation ni erreur n’est retournée ici.
func Load() Config {
	dbMaxConns, dbMaxConnsPresent := os.LookupEnv("DB_MAX_CONNS")
	var optionalDBMaxConns *string
	if dbMaxConnsPresent {
		optionalDBMaxConns = &dbMaxConns
	}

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
		DBMaxConns:  optionalDBMaxConns,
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
	var secure bool
	switch value {
	case "true":
		secure = true
	case "false":
		secure = false
	default:
		return false, errors.New("COOKIE_SECURE doit valoir exactement true ou false")
	}
	if os.Getenv("FOODSHOP_ENV") == "production" && !secure {
		return false, errors.New("COOKIE_SECURE doit valoir true en production")
	}
	return secure, nil
}

// LoadTrustedProxyCIDRs rend explicite la liste des seuls pairs autorisés à
// fournir l'adresse cliente relayée. Une liste absente laisse RemoteAddr faire
// autorité ; chaque réseau configuré est parsé puis normalisé au démarrage.
func LoadTrustedProxyCIDRs() ([]netip.Prefix, error) {
	value := os.Getenv("TRUSTED_PROXY_CIDRS")
	if value == "" {
		return nil, nil
	}
	parts := strings.Split(value, ",")
	prefixes := make([]netip.Prefix, 0, len(parts))
	for _, part := range parts {
		if part == "" || part != strings.TrimSpace(part) {
			return nil, errors.New("TRUSTED_PROXY_CIDRS invalide")
		}
		prefix, err := netip.ParsePrefix(part)
		if err != nil {
			return nil, errors.New("TRUSTED_PROXY_CIDRS invalide")
		}
		prefixes = append(prefixes, prefix.Masked())
	}
	return prefixes, nil
}

// LoadHTTPAddress conserve l'écoute pratique sur toutes les interfaces en
// développement. En production, l'adresse par défaut et toute surcharge admise
// restent loopback : le reverse proxy demeure la frontière réseau publique.
func LoadHTTPAddress() (string, error) {
	environment := os.Getenv("FOODSHOP_ENV")
	address := os.Getenv("HTTP_ADDR")
	if address == "" {
		if environment == "production" {
			return "127.0.0.1:8080", nil
		}
		return ":8080", nil
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil || port == "" {
		return "", errors.New("HTTP_ADDR invalide")
	}
	portNumber, err := strconv.ParseUint(port, 10, 16)
	if err != nil || portNumber == 0 {
		return "", errors.New("HTTP_ADDR invalide")
	}
	if environment == "production" {
		ip, err := netip.ParseAddr(host)
		if err != nil || !ip.Unmap().IsLoopback() {
			return "", errors.New("HTTP_ADDR doit utiliser une adresse loopback en production")
		}
	}
	return address, nil
}
