// Package sessions fournit la persistance des sessions authentifiées.
// Le repository exécute SQL ; le futur service préparera tokens, hashes et dates.
// Aucun HTTP, cookie ou calcul cryptographique n'appartient à cette couche.
package sessions

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// DBTX demande uniquement Exec, utilisé par INSERT et UPDATE sans RETURNING.
// *pgx.Conn, une transaction pgx et le futur *pgxpool.Pool peuvent la satisfaire.
// context.Context propage délai et annulation ; arguments ...any porte les valeurs
// séparément du SQL. CommandTag décrit notamment le nombre de lignes affectées.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

// Session correspond aux sept colonnes de migrations/034_create_sessions.sql.
// []byte représente les octets BYTEA, jamais un token original ni son texte hex.
// time.Time représente un instant ; *time.Time permet nil pour revoked_at NULL.
// Le futur service fournit toutes les dates : aucune lecture de l'horloge ici.
// Les tags json excluent les hashes d'une sérialisation accidentelle ; ne pas
// journaliser cette structure interne, qui n'est pas un DTO HTTP.
type Session struct {
	TokenHash     []byte `json:"-"`
	UserID        int64
	CSRFTokenHash []byte `json:"-"`
	CreatedAt     time.Time
	LastSeenAt    time.Time
	ExpiresAt     time.Time
	RevokedAt     *time.Time
}

// Repository reçoit sa dépendance SQL par injection et ne possède pas sa durée
// de vie : l'appelant fournit une dépendance utilisable et reste chargé de la fermer.
type Repository struct{ db DBTX }

// & construit un pointeur vers la structure, sans ouvrir de connexion.
func NewRepository(db DBTX) *Repository { return &Repository{db: db} }

// Les backticks conservent les sauts de ligne. Chaque $n désigne un argument,
// jamais du texte interpolé. Les DEFAULT SQL ne sont pas utilisés : le service
// pourra calculer création et expiration à partir d'un même instant de référence.
const createSQL = `INSERT INTO sessions (
    token_hash,
    user_id,
    csrf_token_hash,
    created_at,
    last_seen_at,
    expires_at,
    revoked_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7);`

// Create insère les valeurs préparées, sans générer de token ni calculer de hash.
// Les CHECK PostgreSQL restent la source de validation des longueurs et dates ;
// les reproduire ici dupliquerait les règles déjà testées en 38A.
func (r *Repository) Create(ctx context.Context, session Session) error {
	_, err := r.db.Exec(ctx, createSQL, session.TokenHash, session.UserID,
		session.CSRFTokenHash, session.CreatedAt, session.LastSeenAt,
		session.ExpiresAt, session.RevokedAt)
	if err != nil {
		return repositoryError("create", err)
	}
	return nil
}

// IS NULL empêche d'écraser la première date de révocation.
const revokeSQL = `UPDATE sessions
SET revoked_at = $2
WHERE token_hash = $1
  AND revoked_at IS NULL;`

// RevokeByTokenHash marque une session révoquée sans la supprimer.
// L'opération est idempotente : zéro ligne (absente ou déjà révoquée) est un succès.
// On ignore donc volontairement CommandTag ; une erreur SQL reste une erreur.
// revokedAt vient du service, et peut être postérieur à l'expiration.
func (r *Repository) RevokeByTokenHash(ctx context.Context, tokenHash []byte, revokedAt time.Time) error {
	_, err := r.db.Exec(ctx, revokeSQL, tokenHash, revokedAt)
	if err != nil {
		return repositoryError("revoke", err)
	}
	return nil
}

// Le message du pilote peut contenir des données sensibles. Error le masque,
// Unwrap conserve la cause pour errors.Is/As, notamment *pgconn.PgError et son code.
// Ne pas exposer ou journaliser la cause déroulée sans contrôle.
type databaseCause struct{ cause error }

func (e databaseCause) Error() string { return "database operation failed" }
func (e databaseCause) Unwrap() error { return e.cause }

// %w encapsule une cause ; operation est un libellé fixe, jamais une valeur SQL.
func repositoryError(operation string, cause error) error {
	return fmt.Errorf("sessions: %s: %w", operation, databaseCause{cause: cause})
}
