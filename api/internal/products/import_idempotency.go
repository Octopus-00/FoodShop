package products

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const maxProductImportIdempotencyKeyRunes = 128

var (
	errInvalidProductImportExecution = errors.New("invalid product import execution")
	errProductImportExecutionExists  = errors.New("product import execution already exists")
)

type productImportExecution struct {
	ID             int64
	AdminUserID    int64
	IdempotencyKey string
	RequestSHA256  [sha256.Size]byte
	SchemaVersion  int
	ResultJSON     json.RawMessage
	CreatedAt      time.Time
}

type productImportExecutionDecision uint8

const (
	productImportExecutionAbsent productImportExecutionDecision = iota
	productImportExecutionReplay
	productImportExecutionConflict
)

type productImportExecutionLookup struct {
	Decision  productImportExecutionDecision
	Execution productImportExecution
}

// lockProductImportExecution sérialise l'espace (Admin, clé) pendant la
// transaction de l'appelant. La valeur 64 bits ne sert qu'au verrou ; le lookup
// et la comparaison SHA-256 complète restent les autorités d'identité.
func lockProductImportExecution(ctx context.Context, db productDBTX, adminUserID int64, key string) error {
	if err := validateProductImportExecutionIdentity(adminUserID, key); err != nil {
		return err
	}
	lockKey := productImportExecutionAdvisoryKey(adminUserID, key)
	if _, err := db.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, lockKey); err != nil {
		return repositoryError("import idempotency lock", err)
	}
	return nil
}

func productImportExecutionAdvisoryKey(adminUserID int64, key string) int64 {
	identity := "foodshop:product-import:" + strconv.FormatInt(adminUserID, 10) + "\x00" + key
	digest := sha256.Sum256([]byte(identity))
	return int64(binary.BigEndian.Uint64(digest[:8]))
}

const getProductImportExecutionSQL = `SELECT
    id,admin_user_id,idempotency_key,request_sha256,schema_version,result_json,created_at
FROM product_import_executions
WHERE admin_user_id=$1 AND idempotency_key=$2`

// getProductImportExecution distingue absence, replay et conflit en comparant
// toujours les 32 octets de l'empreinte persistée.
func getProductImportExecution(ctx context.Context, db productDBTX, adminUserID int64, key string, requestSHA256 [sha256.Size]byte) (productImportExecutionLookup, error) {
	if err := validateProductImportExecutionIdentity(adminUserID, key); err != nil {
		return productImportExecutionLookup{}, err
	}
	var execution productImportExecution
	var storedHash []byte
	if err := db.QueryRow(ctx, getProductImportExecutionSQL, adminUserID, key).Scan(
		&execution.ID, &execution.AdminUserID, &execution.IdempotencyKey, &storedHash,
		&execution.SchemaVersion, &execution.ResultJSON, &execution.CreatedAt,
	); errors.Is(err, pgx.ErrNoRows) {
		return productImportExecutionLookup{Decision: productImportExecutionAbsent}, nil
	} else if err != nil {
		return productImportExecutionLookup{}, repositoryError("import idempotency lookup", err)
	}
	if len(storedHash) != sha256.Size || !jsonObject(execution.ResultJSON) {
		return productImportExecutionLookup{}, repositoryError("import idempotency consistency", errInvalidProductImportExecution)
	}
	copy(execution.RequestSHA256[:], storedHash)
	decision := productImportExecutionConflict
	if bytes.Equal(execution.RequestSHA256[:], requestSHA256[:]) {
		decision = productImportExecutionReplay
	}
	return productImportExecutionLookup{Decision: decision, Execution: execution}, nil
}

const insertProductImportExecutionSQL = `INSERT INTO product_import_executions
    (admin_user_id,idempotency_key,request_sha256,schema_version,result_json)
VALUES ($1,$2,$3,$4,$5::jsonb)
RETURNING id,created_at`

// insertProductImportExecution écrit uniquement un résultat final. Son DBTX est
// fourni par l'orchestrateur afin que résultat et futures mutations Products
// soient commités ou rollbackés ensemble.
func insertProductImportExecution(ctx context.Context, db productDBTX, execution productImportExecution) (productImportExecution, error) {
	if err := validateProductImportExecutionIdentity(execution.AdminUserID, execution.IdempotencyKey); err != nil || execution.SchemaVersion <= 0 || !jsonObject(execution.ResultJSON) {
		return productImportExecution{}, errInvalidProductImportExecution
	}
	result := execution
	result.ResultJSON = append(json.RawMessage(nil), execution.ResultJSON...)
	err := db.QueryRow(ctx, insertProductImportExecutionSQL, execution.AdminUserID, execution.IdempotencyKey,
		execution.RequestSHA256[:], execution.SchemaVersion, string(execution.ResultJSON)).Scan(&result.ID, &result.CreatedAt)
	if isConstraint(err, "23505", "uq_product_import_execution_admin_key") {
		return productImportExecution{}, semanticError("import idempotency insert", errProductImportExecutionExists, err)
	}
	if err != nil {
		return productImportExecution{}, repositoryError("import idempotency insert", err)
	}
	return result, nil
}

func validateProductImportExecutionIdentity(adminUserID int64, key string) error {
	if adminUserID <= 0 || key == "" || !utf8.ValidString(key) || utf8.RuneCountInString(key) > maxProductImportIdempotencyKeyRunes || strings.TrimSpace(key) != key {
		return errInvalidProductImportExecution
	}
	for _, value := range []byte(key) {
		if value < '!' || value > '~' {
			return errInvalidProductImportExecution
		}
	}
	return nil
}

func jsonObject(value json.RawMessage) bool {
	if !json.Valid(value) {
		return false
	}
	var object map[string]json.RawMessage
	return json.Unmarshal(value, &object) == nil && object != nil
}

// Compile-time proof that pgx.Tx supplies the caller-owned boundary expected by
// the primitives without exposing Begin, Commit or Rollback.
var _ productDBTX = (pgx.Tx)(nil)
