// Package users fournit l'accès aux utilisateurs de FoodShop.
// Le repository lit PostgreSQL ; il ne connaît ni HTTP, ni cookies, ni mots
// de passe en clair. Le futur service décidera si un utilisateur peut se connecter.
package users

import (
	// Bibliothèque standard : contexte, identification et encapsulation des erreurs.
	"context"
	"errors"
	"fmt"

	// pgx est le pilote PostgreSQL déjà déclaré dans api/go.mod.
	"github.com/jackc/pgx/v5"
)

// User contient uniquement les colonnes nécessaires à l'authentification.
// Le schéma vient de api/migrations/003_users.sql : BIGSERIAL devient int64,
// les textes et enums deviennent string, BOOLEAN devient bool.
// Ces huit colonnes sont NOT NULL : aucun pointeur pour une valeur absente n'est requis.
// Les valeurs autorisées pour les enums sont définies dans 002_types.sql.
// Ce modèle interne n'est pas un contrat de réponse HTTP.
type User struct {
	ID    int64
	Email string
	// json:"-" interdit à encoding/json de sérialiser l'empreinte.
	// Ce tag ne protège pas des logs : ne jamais journaliser la structure entière.
	PasswordHash string `json:"-"`
	FirstName    string
	LastName     string
	CustomerType string
	Role         string
	Active       bool
}

// ErrUserNotFound est une erreur explicite du repository, indépendante de pgx.
// Le futur service peut la reconnaître avec errors.Is sans importer le pilote.
var ErrUserNotFound = errors.New("user not found")

// QueryRower décrit seulement la méthode nécessaire, pas une connexion concrète.
// context.Context transporte annulation et délai ; args ...any accepte plusieurs
// paramètres de types différents. pgx.Row représente un résultat lisible par Scan.
// *pgx.Conn et le futur *pgxpool.Pool satisfont cette interface implicitement :
// leurs méthodes QueryRow ont exactement cette signature. Aucun pool n'est créé ici.
type QueryRower interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Repository garde la dépendance SQL dans un champ privé (minuscule).
type Repository struct {
	db QueryRower
}

// NewRepository injecte la dépendance : vraie connexion/pool ou double de test.
// L'appelant fournit un QueryRower utilisable et reste responsable de sa fermeture.
// & prend l'adresse de la structure ; *Repository est le type du pointeur retourné.
func NewRepository(db QueryRower) *Repository {
	return &Repository{db: db}
}

// Les backticks délimitent une chaîne Go multi-ligne conservant ses sauts de ligne.
// Les colonnes sont explicites et leur ordre doit correspondre aux destinations Scan.
// $1 désigne le premier argument SQL : l'email n'est jamais concaténé à la requête.
// email est UNIQUE dans 003_users.sql : au plus un utilisateur correspond.
const findByEmailSQL = `SELECT
    id,
    email,
		COALESCE(password_hash, ''),
    first_name,
    last_name,
    customer_type,
    role,
    active
FROM users
WHERE email = $1;`

// FindByEmail est une méthode : r est le pointeur vers le repository qui la reçoit.
// La frontière appelante fournit déjà la forme canonique ; la répétition de la
// primitive commune constitue une défense en profondeur avant la requête exacte.
// Le contexte reçu est transmis tel quel, sans le remplacer par Background.
func (r *Repository) FindByEmail(ctx context.Context, email string) (User, error) {
	canonicalEmail, err := CanonicalizeEmail(email)
	if err != nil {
		return User{}, ErrUserNotFound
	}
	var user User
	// QueryRow prépare la lecture d'une ligne ; les erreurs sont rendues par Scan.
	// & donne à Scan l'adresse des champs qu'il doit remplir, dans l'ordre du SELECT.
	err = r.db.QueryRow(ctx, findByEmailSQL, canonicalEmail).Scan(
		&user.ID, &user.Email, &user.PasswordHash, &user.FirstName,
		&user.LastName, &user.CustomerType, &user.Role, &user.Active,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrUserNotFound
	}
	if err != nil {
		// %w conserve une chaîne d'erreurs inspectable avec errors.Is/errors.As.
		// Le texte du pilote peut contenir des données : technicalError le masque
		// tout en conservant sa cause. On ne retourne pas de User partiellement rempli.
		return User{}, fmt.Errorf("users: find by email: %w", technicalError{cause: err})
	}
	return user, nil
}

// technicalError sépare le message neutre de la cause technique originale.
// Error satisfait l'interface error ; Unwrap permet à errors.Is/As de remonter
// jusqu'à la cause. Cette cause doit elle aussi rester hors des réponses publiques.
type technicalError struct {
	cause error
}

func (e technicalError) Error() string { return "database query failed" }
func (e technicalError) Unwrap() error { return e.cause }
