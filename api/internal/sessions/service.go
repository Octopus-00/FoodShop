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
	SessionFinder
	Create(context.Context, Session) error
	RevokeByTokenHash(context.Context, []byte, time.Time) error
	TouchIfValid(context.Context, []byte, time.Time, time.Time, time.Time) (bool, error)
}

// SessionFinder exprime uniquement la lecture nécessaire à Validate.
// Son inclusion dans SessionRepository conserve un seul service Create/Revoke/Validate.
type SessionFinder interface {
	FindByTokenHash(context.Context, []byte) (SessionRecord, error)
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

// ErrInvalidSession unifie les invalidités normales sans en révéler la raison.
// Les pannes techniques et incohérences internes restent des erreurs distinctes.
var ErrInvalidSession = errors.New("invalid session")

var errInconsistentSession = errors.New("inconsistent session record")

const idleTimeout = 30 * time.Minute
const sessionTouchInterval = 30 * time.Second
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
	// est vérifiée par Validate ; last_seen_at n'est pas mis à jour ici.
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
	hash, err := hashSessionToken(token)
	if err != nil {
		return err
	}
	if err := s.repo.RevokeByTokenHash(ctx, hash[:], s.clock()); err != nil {
		return sessionServiceError("revoke", err)
	}
	return nil
}

// RevokeWithCSRF prépare le Logout sans réutiliser ValidateWithCSRF :
// expiration, inactivité, révocation antérieure et compte désactivé ne bloquent
// pas une révocation tardive. Aucune identité ni actualisation d'activité (Touch).
func (s *Service) RevokeWithCSRF(ctx context.Context, sessionToken string, csrfToken string) error {
	hash, err := hashSessionToken(sessionToken)
	if err != nil {
		return err
	}
	record, err := s.repo.FindByTokenHash(ctx, hash[:])
	if errors.Is(err, ErrSessionNotFound) {
		// Distinguer l'absence d'un mauvais CSRF permet au futur Logout HTTP
		// de terminer sans session connue, sans introduire HTTP dans ce package.
		return ErrSessionNotFound
	}
	if err != nil {
		return sessionServiceError("find for revoke", err)
	}
	if err := verifyCSRFToken(csrfToken, record.Session.CSRFTokenHash); err != nil {
		if errors.Is(err, ErrInvalidCSRFToken) {
			return ErrInvalidCSRFToken
		}
		return sessionServiceError("revoke CSRF", err)
	}
	// L'horloge ne sert qu'à revokedAt : elle est lue une fois, après CSRF.
	// Le repository conserve la première date si la session est déjà révoquée.
	if err := s.repo.RevokeByTokenHash(ctx, hash[:], s.clock()); err != nil {
		return sessionServiceError("revoke", err)
	}
	return nil
}

// hashSessionToken partage les règles strictes de Revoke et Validate.
// Le cookie contient du texte Base64URL ; le secret est constitué des octets
// décodés. SHA-256 porte sur ces octets pour retrouver le digest créé au login.
func hashSessionToken(token string) ([32]byte, error) {
	// 32 octets donnent exactement 43 caractères sans padding ; borne avant décodage.
	if len(token) != base64.RawURLEncoding.EncodedLen(tokenBytes) {
		return [32]byte{}, ErrInvalidSessionToken
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	// Strict contrôle les bits inutilisés. Le réencodage impose une représentation
	// canonique et exclut notamment les retours à la ligne ignorés par le décodeur.
	if err != nil || len(raw) != tokenBytes || base64.RawURLEncoding.EncodeToString(raw) != token {
		return [32]byte{}, ErrInvalidSessionToken
	}
	return sha256.Sum256(raw), nil
}

// Validate lit et contrôle la session, puis actualise son activité sous conditions.
// L'identité n'est retournée qu'après tous les contrôles.
func (s *Service) Validate(ctx context.Context, token string) (Identity, error) {
	// Un seul instant par appel, même en cas d'échec, rend les frontières cohérentes.
	now := s.clock()
	record, hash, err := s.validatedSession(ctx, token, now)
	if err != nil {
		return Identity{}, err
	}
	return s.touchValidatedSession(ctx, hash, now, record)
}

// ValidateWithCSRF conserve les mêmes règles et le même instant logique que
// Validate. La session est contrôlée avant CSRF pour préserver la priorité des
// erreurs ; CSRF précède Touch pour qu'un refus ne prolonge jamais l'activité.
func (s *Service) ValidateWithCSRF(ctx context.Context, sessionToken string, csrfToken string) (Identity, error) {
	now := s.clock()
	record, hash, err := s.validatedSession(ctx, sessionToken, now)
	if err != nil {
		return Identity{}, err
	}
	if err := verifyCSRFToken(csrfToken, record.Session.CSRFTokenHash); err != nil {
		if errors.Is(err, ErrInvalidCSRFToken) {
			return Identity{}, ErrInvalidCSRFToken
		}
		return Identity{}, sessionServiceError("validate CSRF", err)
	}
	return s.touchValidatedSession(ctx, hash, now, record)
}

// validatedSession partage lecture et contrôles sans écriture ni lecture
// d'horloge. Le record reste interne : Identity ne transporte aucun hash CSRF.
func (s *Service) validatedSession(ctx context.Context, token string, now time.Time) (SessionRecord, [32]byte, error) {
	hash, err := hashSessionToken(token)
	if err != nil {
		return SessionRecord{}, [32]byte{}, ErrInvalidSession
	}
	record, err := s.repo.FindByTokenHash(ctx, hash[:])
	if errors.Is(err, ErrSessionNotFound) {
		return SessionRecord{}, [32]byte{}, ErrInvalidSession
	}
	if err != nil {
		// La cause technique reste accessible avec errors.Is/As, son texte est masqué.
		return SessionRecord{}, [32]byte{}, sessionServiceError("validate", err)
	}
	if err := validateSessionRecord(record, now); err != nil {
		if errors.Is(err, errInconsistentSession) {
			return SessionRecord{}, [32]byte{}, sessionServiceError("validate", err)
		}
		return SessionRecord{}, [32]byte{}, err
	}
	return record, hash, nil
}

// validateSessionRecord applique les mêmes contrôles au SELECT initial et à la
// relecture défensive après une course de touch, avec le même instant logique.
func validateSessionRecord(record SessionRecord, now time.Time) error {
	session := record.Session
	// Ces invariants sont normalement garantis par SQL et le mapping repository.
	// Leur violation est une erreur interne, pas une invalidité normale de session.
	if record.Identity.UserID != session.UserID ||
		!session.ExpiresAt.After(session.CreatedAt) ||
		session.LastSeenAt.Before(session.CreatedAt) ||
		!session.LastSeenAt.Before(session.ExpiresAt) {
		return errInconsistentSession
	}
	if session.RevokedAt != nil {
		return ErrInvalidSession
	}
	// La limite absolue reste fixe depuis le login ; l'inactivité se mesure depuis
	// la dernière activité. Before exclut exactement les deux instants limites.
	if now.Before(session.CreatedAt) || !now.Before(session.ExpiresAt) {
		return ErrInvalidSession
	}
	idleDeadline := session.LastSeenAt.Add(idleTimeout)
	if !now.Before(idleDeadline) {
		return ErrInvalidSession
	}
	if !record.UserActive {
		return ErrInvalidSession
	}
	return nil
}

// touchValidatedSession évite toute seconde acquisition durant la fenêtre
// récente. Au seuil, le cutoff SQL arbitre les appels concurrents multi-instance.
func (s *Service) touchValidatedSession(ctx context.Context, hash [32]byte, now time.Time, record SessionRecord) (Identity, error) {
	touchCutoff := now.Add(-sessionTouchInterval)
	if record.Session.LastSeenAt.After(touchCutoff) {
		return record.Identity, nil
	}
	// Le SELECT fournit identité et contrôles lisibles ; l'UPDATE vérifie à nouveau
	// les conditions critiques pour couvrir un changement entre ces deux opérations.
	// Le même now sert aux contrôles et à l'écriture, sans relire l'horloge.
	idleCutoff := now.Add(-idleTimeout)
	ok, err := s.repo.TouchIfValid(ctx, hash[:], now, idleCutoff, touchCutoff)
	if err != nil {
		// Une panne SQL reste technique et conserve sa cause, sans exposer son texte.
		return Identity{}, sessionServiceError("touch", err)
	}
	if ok {
		return record.Identity, nil
	}

	// Zéro ligne peut signifier qu'une requête concurrente a gagné la fenêtre.
	// Une relecture reste obligatoire : révocation, expiration et désactivation ne
	// doivent jamais être converties aveuglément en succès.
	latest, err := s.repo.FindByTokenHash(ctx, hash[:])
	if errors.Is(err, ErrSessionNotFound) {
		return Identity{}, ErrInvalidSession
	}
	if err != nil {
		return Identity{}, sessionServiceError("reread after touch", err)
	}
	if err := validateSessionRecord(latest, now); err != nil {
		if errors.Is(err, errInconsistentSession) {
			return Identity{}, sessionServiceError("reread after touch", err)
		}
		return Identity{}, err
	}
	if !latest.Session.LastSeenAt.After(touchCutoff) {
		return Identity{}, ErrInvalidSession
	}
	return latest.Identity, nil
}

// Masquer le texte des dépendances évite de recopier des secrets dans Error().
// Unwrap préserve errors.Is/As ; la cause déroulée ne doit pas être publiée.
type serviceCause struct{ cause error }

func (e serviceCause) Error() string { return "internal failure" }
func (e serviceCause) Unwrap() error { return e.cause }
func sessionServiceError(operation string, cause error) error {
	return fmt.Errorf("sessions service: %s: %w", operation, serviceCause{cause: cause})
}
