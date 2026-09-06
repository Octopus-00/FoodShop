package orders

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

const findByIdempotencyKeySQL = `
SELECT id, idempotency_request_hash
FROM orders
WHERE customer_user_id = $1
  AND idempotency_key = $2
  AND idempotency_key IS NOT NULL;`

// FindByIdempotencyKey utilise le propriétaire commercial final de la clé.
// IdempotencyMatch contient ici l'identifiant de l'Order ; son détail sera chargé
// par la future API de lecture, sans alourdir cette décision transactionnelle.
func (store *TransactionStore) FindByIdempotencyKey(
	ctx context.Context,
	customerUserID int64,
	key string,
	requestHash [32]byte,
) (IdempotencyResult, error) {
	var orderID int64
	var storedHash []byte
	err := store.db.QueryRow(ctx, findByIdempotencyKeySQL, customerUserID, key).Scan(&orderID, &storedHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return IdempotencyAbsent{}, nil
	}
	if err != nil {
		return nil, newIdempotencyRepositoryFailure("find key", err)
	}
	if len(storedHash) != sha256Size {
		return nil, newIdempotencyRepositoryFailure("read hash", errInvalidStoredIdempotencyHash)
	}
	if bytes.Equal(storedHash, requestHash[:]) {
		return IdempotencyMatch{Order: Order{ID: orderID}}, nil
	}
	return IdempotencyMismatch{ExistingOrderID: orderID}, nil
}

const sha256Size = 32

var errInvalidStoredIdempotencyHash = errors.New("invalid stored idempotency hash")

type idempotencyRepositoryFailure struct {
	operation string
	cause     error
}

func (failure idempotencyRepositoryFailure) Error() string {
	return fmt.Sprintf("orders idempotency repository: %s failed", failure.operation)
}

func (failure idempotencyRepositoryFailure) Unwrap() error { return failure.cause }

func newIdempotencyRepositoryFailure(operation string, cause error) error {
	return idempotencyRepositoryFailure{operation: operation, cause: cause}
}
