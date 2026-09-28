package passwordtokens

import (
	"context"
	"errors"
	"fmt"

	"foodshop/api/internal/auth"
)

const roleAdmin = "ADMIN"

type PasswordHasher func(string) (string, error)
type SecretGenerator func() (string, []byte, error)

type Service struct {
	store          Store
	hashPassword   PasswordHasher
	generateSecret SecretGenerator
}

func NewService(store Store, hashPassword PasswordHasher) *Service {
	return &Service{store: store, hashPassword: hashPassword, generateSecret: GenerateSecret}
}

func (s *Service) IssueInvitation(ctx context.Context, actor Actor, targetUserID int64) (IssuedToken, error) {
	if actor.UserID <= 0 || actor.Role != roleAdmin || targetUserID <= 0 {
		return IssuedToken{}, ErrIssueForbidden
	}
	return s.issue(ctx, IssueParams{UserID: targetUserID, Purpose: PurposeInvitation,
		Lifetime: InvitationLifetime, InitiatedByUserID: &actor.UserID, EventType: EventInvitationCreated})
}

// IssueReset accepte un acteur nil pour la demande publique générique. Quand
// un acteur est fourni, seul un Admin peut déclencher l'assistance.
func (s *Service) IssueReset(ctx context.Context, actor *Actor, targetUserID int64) (IssuedToken, error) {
	if targetUserID <= 0 {
		return IssuedToken{}, ErrIssueForbidden
	}
	event := EventResetRequested
	var actorID *int64
	if actor != nil {
		if actor.UserID <= 0 || actor.Role != roleAdmin {
			return IssuedToken{}, ErrIssueForbidden
		}
		actorID = &actor.UserID
		event = EventAdminReset
	}
	return s.issue(ctx, IssueParams{UserID: targetUserID, Purpose: PurposeReset,
		Lifetime: ResetLifetime, InitiatedByUserID: actorID, EventType: event})
}

// IssueTerminalReset prépare un lien d'urgence à afficher une seule fois par
// une commande locale. Aucun acteur applicatif n'est fabriqué pour cette action.
func (s *Service) IssueTerminalReset(ctx context.Context, targetUserID int64) (IssuedToken, error) {
	if targetUserID <= 0 {
		return IssuedToken{}, ErrIssueForbidden
	}
	return s.issue(ctx, IssueParams{UserID: targetUserID, Purpose: PurposeReset,
		Lifetime: TerminalLifetime, EventType: EventTerminalReset})
}

func (s *Service) issue(ctx context.Context, params IssueParams) (IssuedToken, error) {
	if s.store == nil || s.generateSecret == nil {
		return IssuedToken{}, errors.New("passwordtokens: issue dependencies unavailable")
	}
	raw, hash, err := s.generateSecret()
	if err != nil {
		return IssuedToken{}, errors.New("passwordtokens: generate secret failed")
	}
	params.TokenHash = hash
	// Le secret brut ne franchit jamais l'interface Store. Il n'est réuni avec
	// les métadonnées persistées qu'après le succès transactionnel de Issue.
	token, err := s.store.Issue(ctx, params)
	if err != nil {
		if isPublicDomainError(err) {
			return IssuedToken{}, err
		}
		return IssuedToken{}, serviceError("issue", err)
	}
	return IssuedToken{RawToken: raw, Token: token}, nil
}

func (s *Service) SetInvitedPassword(ctx context.Context, rawToken, password string) error {
	return s.consume(ctx, PurposeInvitation, EventInvitationConsumed, rawToken, password)
}

func (s *Service) ResetPassword(ctx context.Context, rawToken, password string) error {
	return s.consume(ctx, PurposeReset, EventResetCompleted, rawToken, password)
}

func (s *Service) RevokeIssued(ctx context.Context, tokenID int64) error {
	if s.store == nil {
		return errors.New("passwordtokens: revoke dependency unavailable")
	}
	if err := s.store.Revoke(ctx, tokenID); err != nil {
		return serviceError("revoke", err)
	}
	return nil
}

func (s *Service) consume(ctx context.Context, purpose Purpose, event EventType, rawToken, password string) error {
	if err := auth.ValidatePassword(password); err != nil {
		return err
	}
	if s.store == nil || s.hashPassword == nil {
		return errors.New("passwordtokens: consume dependencies unavailable")
	}
	tokenHash, err := HashSecret(rawToken)
	if err != nil {
		return ErrInvalidToken
	}
	// Argon2id est volontairement calculé avant l'ouverture de la transaction :
	// son coût ne prolonge pas le verrou qui garantit la consommation unique.
	passwordHash, err := s.hashPassword(password)
	if err != nil {
		return errors.New("passwordtokens: hash password failed")
	}
	err = s.store.Consume(ctx, ConsumeParams{Purpose: purpose, TokenHash: tokenHash,
		PasswordHash: passwordHash, EventType: event})
	if err != nil {
		if errors.Is(err, ErrInvalidToken) {
			return ErrInvalidToken
		}
		return serviceError("consume", err)
	}
	return nil
}

func isPublicDomainError(err error) bool {
	return errors.Is(err, ErrTargetNotFound) || errors.Is(err, ErrTargetInactive) ||
		errors.Is(err, ErrTargetForbidden) || errors.Is(err, ErrPasswordAlreadySet) ||
		errors.Is(err, ErrPasswordNotSet) || errors.Is(err, ErrIssueForbidden)
}

type serviceCause struct{ cause error }

func (e serviceCause) Error() string { return "internal failure" }
func (e serviceCause) Unwrap() error { return e.cause }

func serviceError(operation string, cause error) error {
	return fmt.Errorf("passwordtokens: %s: %w", operation, serviceCause{cause: cause})
}
