package sessions

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"time"
)

// SessionRepository isole les besoins métier du SQL défini dans repository.go.
// L'interface est satisfaite implicitement par *Repository et les doubles de test.
type SessionRepository interface {
	Create(context.Context, Session) error
	RevokeByTokenHash(context.Context, []byte, time.Time) error
}

// Clock permet une date fixe en test, sans modifier l'horloge globale.
type Clock func() time.Time

// CreatedSession contient des SECRETS réservés au futur composant HTTP.
// Aucun tag JSON ne définit de contrat public. Attention : les champs exportés
// restent sérialisables par défaut en Go ; ne jamais sérialiser ni journaliser
// cette structure. Le futur cookie utilisera Token ; CSRFToken reste interne ici.
type CreatedSession struct {
	Token     string
	CSRFToken string
	ExpiresAt time.Time
}

var ErrInvalidSessionToken = errors.New("invalid session token")

const tokenBytes = 32
const absoluteLifetime = 8 * time.Hour

// Service prépare les secrets et dates ; seul le repository exécute SQL.
// Une source injectée doit être sûre et adaptée aux appels concurrents en production.
type Service struct {
	repo   SessionRepository
	clock  Clock
	random io.Reader
}

// NewService utilise time.Now et crypto/rand.Reader lorsque clock/random sont nil.
// En production : NewService(repo, nil, nil). Le repository doit être utilisable.
// Les tests injectent un lecteur déterministe : ne jamais le faire en production.
func NewService(repo SessionRepository, clock Clock, random io.Reader) *Service {
	if clock == nil {
		clock = time.Now
	}
	if random == nil {
		random = rand.Reader
	}
	return &Service{repo: repo, clock: clock, random: random}
}

// Create prend un seul instant de référence, puis deux secrets indépendants.
// 32 octets aléatoires offrent 256 bits d'entropie. SHA-256 convient à ces secrets
// imprévisibles ; les mots de passe humains nécessitent Argon2id (package auth).
func (s *Service) Create(ctx context.Context, userID int64) (CreatedSession, error) {
	now := s.clock()
	var token, csrf [tokenBytes]byte
	// ReadFull exige tous les octets, même si le lecteur répond en plusieurs fois.
	if _, err := io.ReadFull(s.random, token[:]); err != nil {
		return CreatedSession{}, sessionServiceError("generate session token", err)
	}
	if _, err := io.ReadFull(s.random, csrf[:]); err != nil {
		return CreatedSession{}, sessionServiceError("generate CSRF token", err)
	}
	// Convention canonique : SHA-256 des octets BRUTS, jamais du texte base64.
	tokenHash, csrfHash := sha256.Sum256(token[:]), sha256.Sum256(csrf[:])
	expires := now.Add(absoluteLifetime)
	session := Session{TokenHash: tokenHash[:], UserID: userID, CSRFTokenHash: csrfHash[:],
		CreatedAt: now, LastSeenAt: now, ExpiresAt: expires, RevokedAt: nil}
	// Le repository ne reçoit que les digests de 32 octets. L'inactivité de 30 min
	// sera vérifiée à la lecture dans une étape future ; last_seen_at n'est pas mis à jour ici.
	if err := s.repo.Create(ctx, session); err != nil {
		return CreatedSession{}, sessionServiceError("create", err)
	}
	// Base64URL sans '=' convient au futur cookie. Les deux secrets ont des usages
	// différents : connaître le secret CSRF ne doit pas révéler celui de session.
	return CreatedSession{Token: base64.RawURLEncoding.EncodeToString(token[:]),
		CSRFToken: base64.RawURLEncoding.EncodeToString(csrf[:]), ExpiresAt: expires}, nil
}

// Revoke reçoit la future valeur du cookie et reconstruit le même digest.
// Une entrée invalide n'atteint ni l'horloge ni le repository.
func (s *Service) Revoke(ctx context.Context, token string) error {
	// 32 octets donnent exactement 43 caractères sans padding ; borne avant décodage.
	if len(token) != base64.RawURLEncoding.EncodedLen(tokenBytes) {
		return ErrInvalidSessionToken
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	// Strict contrôle les bits inutilisés. Le réencodage impose une représentation
	// canonique et exclut notamment les retours à la ligne ignorés par le décodeur.
	if err != nil || len(raw) != tokenBytes || base64.RawURLEncoding.EncodeToString(raw) != token {
		return ErrInvalidSessionToken
	}
	hash := sha256.Sum256(raw)
	if err := s.repo.RevokeByTokenHash(ctx, hash[:], s.clock()); err != nil {
		return sessionServiceError("revoke", err)
	}
	return nil
}

// Masquer le texte des dépendances évite de recopier des secrets dans Error().
// Unwrap préserve errors.Is/As ; la cause déroulée ne doit pas être publiée.
type serviceCause struct{ cause error }

func (e serviceCause) Error() string { return "internal failure" }
func (e serviceCause) Unwrap() error { return e.cause }
func sessionServiceError(operation string, cause error) error {
	return fmt.Errorf("sessions service: %s: %w", operation, serviceCause{cause: cause})
}
