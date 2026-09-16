// Package sessions fournit la persistance des sessions authentifiées.
// Le repository exécute SQL ; le futur service préparera tokens, hashes et dates.
// Aucun HTTP, cookie ou calcul cryptographique n'appartient à cette couche.
package sessions

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DBTX demande Exec pour INSERT/UPDATE et QueryRow pour lire une seule ligne.
// *pgx.Conn, une transaction pgx et le futur *pgxpool.Pool peuvent la satisfaire.
// context.Context propage délai et annulation ; arguments ...any porte les valeurs
// séparément du SQL. CommandTag décrit notamment le nombre de lignes affectées.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	// QueryRow retourne une pgx.Row ; Scan lit ses colonnes et signale les erreurs.
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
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

// Identity regroupe les informations utilisateur utiles à l'authentification.
// Elle ne contient ni mot de passe, ni hash, ni token, ni état active.
type Identity struct {
	UserID       int64
	Email        string
	Role         string
	CustomerType string
}

// SessionRecord compose la ligne sessions et les informations issues de users.
// Session reste la représentation de la table ; UserActive est lu séparément.
// Le futur service décidera si ce compte actif ou inactif peut être authentifié.
type SessionRecord struct {
	Session    Session
	Identity   Identity
	UserActive bool
}

// ErrSessionNotFound est une erreur sentinelle : errors.Is permet de reconnaître
// l'absence de ligne sans comparer un message ni dépendre directement de pgx.
var ErrSessionNotFound = errors.New("session not found")

// Repository reçoit sa dépendance SQL par injection et ne possède pas sa durée
// de vie : l'appelant fournit une dépendance utilisable et reste chargé de la fermer.
type Repository struct{ db DBTX }

// & construit un pointeur vers la structure, sans ouvrir de connexion.
func NewRepository(db DBTX) *Repository { return &Repository{db: db} }

// Les colonnes explicites fixent l'ordre de Scan et excluent password_hash.
// s et u sont des alias SQL ; JOIN relie chaque session à son utilisateur par id.
// $1 reçoit le hash déjà calculé, jamais le token original ni du SQL concaténé.
// Aucun filtre de validité : révocation, expiration et active seront interprétés
// par le service. Une session d'un compte inactif doit donc aussi être retournée.
const findByTokenHashSQL = `SELECT
    s.token_hash,
    s.user_id,
    s.csrf_token_hash,
    s.created_at,
    s.last_seen_at,
    s.expires_at,
    s.revoked_at,
    u.email,
    u.role,
    u.customer_type,
    u.active
FROM sessions AS s
JOIN users AS u
    ON u.id = s.user_id
WHERE s.token_hash = $1;`

// FindByTokenHash reçoit un contexte et un hash, puis retourne un résultat et
// une erreur éventuelle. Aucun décodage, calcul de hash ou contrôle métier ici.
func (r *Repository) FindByTokenHash(ctx context.Context, tokenHash []byte) (SessionRecord, error) {
	var record SessionRecord
	// & fournit l'adresse de chaque destination, dans l'ordre du SELECT.
	// &RevokedAt est un **time.Time : pgx peut laisser le pointeur nil pour NULL
	// ou lui affecter l'adresse d'une date pour une session révoquée.
	err := r.db.QueryRow(ctx, findByTokenHashSQL, tokenHash).Scan(
		&record.Session.TokenHash,
		&record.Session.UserID,
		&record.Session.CSRFTokenHash,
		&record.Session.CreatedAt,
		&record.Session.LastSeenAt,
		&record.Session.ExpiresAt,
		&record.Session.RevokedAt,
		&record.Identity.Email,
		&record.Identity.Role,
		&record.Identity.CustomerType,
		&record.UserActive,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return SessionRecord{}, ErrSessionNotFound
	}
	if err != nil {
		// Scan peut avoir rempli une partie des champs : on les abandonne tous.
		// L'enveloppe masque le message SQL et conserve sa cause pour errors.Is/As.
		return SessionRecord{}, repositoryError("find by token hash", err)
	}
	// La jointure garantit le même id ; inutile de sélectionner u.id à nouveau.
	record.Identity.UserID = record.Session.UserID
	return record, nil
}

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

// L'UPDATE recontrôle l'état après le SELECT : une autre requête peut avoir
// révoqué la session ou changé son activité entre lecture et écriture.
// GREATEST garde la date la plus récente : si B écrit 12:00:06 avant A (12:00:05),
// A ne ramène pas last_seen_at à 12:00:05. expires_at reste inchangé.
// > exclut exactement la limite d'inactivité ; >= created_at protège un now ancien.
// <= $4 réserve une seule écriture par fenêtre de touch, y compris entre instances.
// EXISTS exige un utilisateur actif visible par cette instruction SQL.
const touchIfValidSQL = `UPDATE sessions AS s
SET last_seen_at = GREATEST(s.last_seen_at, $2)
WHERE s.token_hash = $1
  AND s.revoked_at IS NULL
  AND $2 >= s.created_at
  AND $2 < s.expires_at
  AND s.last_seen_at > $3
  AND s.last_seen_at <= $4
  AND EXISTS (
      SELECT 1
      FROM users AS u
      WHERE u.id = s.user_id
        AND u.active = TRUE
  );`

// TouchIfValid reçoit le hash, l'instant de validation, la limite d'inactivité
// et la limite de fréquence. Zéro ligne est un résultat concurrent possible ;
// le service doit alors relire avant de conclure.
// Exec suffit : RowsAffected vaut 0 si aucune session ne satisfait les contrôles,
// et 1 si son activité a été conservée/actualisée. Plus d'une ligne contredirait
// l'unicité de token_hash : c'est une erreur interne, jamais un succès.
func (r *Repository) TouchIfValid(ctx context.Context, tokenHash []byte, now, idleCutoff, touchCutoff time.Time) (bool, error) {
	tag, err := r.db.Exec(ctx, touchIfValidSQL, tokenHash, now, idleCutoff, touchCutoff)
	if err != nil {
		return false, repositoryError("touch", err)
	}
	switch tag.RowsAffected() {
	case 0:
		return false, nil
	case 1:
		return true, nil
	default:
		return false, repositoryError("touch", errors.New("unexpected affected row count"))
	}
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
