// Le service auth applique les règles métier ; le repository lit les données,
// et le futur handler adaptera le résultat à HTTP. Aucun SQL ni HTTP ici.
package auth

import (
	"context"
	"errors"
	"fmt"

	"foodshop/api/internal/users"
)

// UserFinder exprime uniquement le besoin du service. *users.Repository,
// défini dans internal/users/repository.go, satisfait cette interface implicitement.
// Le contexte transporte notamment le délai et l'annulation de l'appelant.
type UserFinder interface {
	FindByEmail(ctx context.Context, email string) (users.User, error)
}

// PasswordVerifier est un type fonction : une seule opération ne nécessite
// pas d'objet adaptateur. En utilisation réelle, injecter VerifyPassword,
// définie dans internal/auth/password.go ; les tests peuvent injecter un double.
type PasswordVerifier func(password, encodedHash string) (bool, error)

// AuthenticatedUser est une projection publique explicite, sans empreinte,
// coordonnées privées ou référence vers le modèle interne du repository.
type AuthenticatedUser struct {
	ID           int64
	Email        string
	FirstName    string
	LastName     string
	Role         string
	CustomerType string
}

// Cette erreur sentinelle représente les trois refus sans révéler leur cause.
// Le futur handler pourra la reconnaître avec errors.Is.
var ErrInvalidCredentials = errors.New("invalid credentials")

// Service conserve ses dépendances et son empreinte factice dans des champs privés.
// Il ne conserve ni mot de passe reçu, ni état de session.
type Service struct {
	finder    UserFinder
	verifier  PasswordVerifier
	dummyHash string
}

// NewService injecte les dépendances. En production : NewService(repository, VerifyPassword).
// HashPassword construit une empreinte du profil officiel une fois par instance,
// jamais par requête. La chaîne fictive n'est associée à aucun compte.
// Le constructeur retourne une erreur si cette préparation échoue.
// & retourne un pointeur vers le service, qui doit être réutilisé par l'appelant.
func NewService(finder UserFinder, verifier PasswordVerifier) (*Service, error) {
	if finder == nil || verifier == nil {
		return nil, errors.New("auth: missing service dependency")
	}
	dummyHash, err := HashPassword("FoodShop fictitious timing-only password")
	if err != nil {
		return nil, serviceError("initialize service", err)
	}
	return &Service{finder: finder, verifier: verifier, dummyHash: dummyHash}, nil
}

// Authenticate reçoit normalement un email déjà validé et canonique. Il
// réapplique néanmoins la primitive commune comme défense en profondeur.
// Un succès vérifie les identifiants mais ne crée pas encore de session.
func (s *Service) Authenticate(ctx context.Context, email, password string) (AuthenticatedUser, error) {
	canonicalEmail, canonicalErr := users.CanonicalizeEmail(email)
	var user users.User
	var err error
	if canonicalErr == nil {
		user, err = s.finder.FindByEmail(ctx, canonicalEmail)
	} else {
		err = users.ErrUserNotFound
	}
	// errors.Is reconnaît également une erreur encapsulée avec %w.
	missing := errors.Is(err, users.ErrUserNotFound)
	if err != nil && !missing {
		return AuthenticatedUser{}, serviceError("find user", err)
	}
	hash := user.PasswordHash
	passwordUnset := hash == ""
	if missing || passwordUnset {
		hash = s.dummyHash
	}
	// Même un utilisateur absent déclenche la vérification : cela réduit les
	// différences évidentes de coût, sans garantir un temps total constant.
	matches, err := s.verifier(password, hash)
	if err != nil {
		// Une empreinte corrompue est une erreur technique, même pour un compte inactif.
		return AuthenticatedUser{}, serviceError("verify password", err)
	}
	// active est considéré seulement après la vérification. Même si le secret
	// factice correspond, missing interdit absolument de renvoyer un succès.
	if missing || passwordUnset || !matches || !user.Active {
		return AuthenticatedUser{}, ErrInvalidCredentials
	}
	return AuthenticatedUser{
		ID: user.ID, Email: user.Email, FirstName: user.FirstName,
		LastName: user.LastName, Role: user.Role, CustomerType: user.CustomerType,
	}, nil
}

// Le texte d'une dépendance pourrait contenir des données sensibles : on masque
// ce texte mais conserve la cause pour errors.Is/As. Ne pas publier la cause déroulée.
type serviceCause struct{ cause error }

func (e serviceCause) Error() string { return "internal failure" }
func (e serviceCause) Unwrap() error { return e.cause }

// %w encapsule l'erreur ; operation est toujours un libellé fixe du service.
func serviceError(operation string, cause error) error {
	return fmt.Errorf("auth: %s: %w", operation, serviceCause{cause: cause})
}
