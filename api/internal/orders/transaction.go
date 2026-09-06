package orders

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Transactor définit la seule frontière transactionnelle dont le futur Service
// Orders dépendra. Le callback ne reçoit jamais directement un pgx.Tx.
type Transactor interface {
	WithinTransaction(context.Context, func(*TransactionStore) error) error
}

// transactionExecutor contient les primitives SQL que les prochaines étapes
// utiliseront pour ajouter progressivement des méthodes à TransactionStore.
// Il reste privé : le Service ne peut donc pas exécuter lui-même du SQL.
type transactionExecutor interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type transaction interface {
	transactionExecutor
	Commit(context.Context) error
	Rollback(context.Context) error
}

// TransactionStore est toujours lié à la transaction ouverte. Il ne contient
// aucun pool de secours et n'expose encore aucune opération métier factice.
type TransactionStore struct {
	db transactionExecutor
}

// transactionBeginner correspond notamment à *pgxpool.Pool et *pgxpool.Conn.
// Le type concret pgx.Tx est confiné dans l'adaptateur PostgreSQL.
type transactionBeginner interface {
	Begin(context.Context) (pgx.Tx, error)
}

type beginTransaction func(context.Context) (transaction, error)

// PostgreSQLTransactor implémente Transactor avec une source de transactions pgx.
type PostgreSQLTransactor struct {
	begin beginTransaction
}

func NewTransactor(db transactionBeginner) *PostgreSQLTransactor {
	return newTransactor(func(ctx context.Context) (transaction, error) {
		return db.Begin(ctx)
	})
}

// newTransactor évite d'imposer l'interface pgx.Tx complète aux doubles unitaires.
func newTransactor(begin beginTransaction) *PostgreSQLTransactor {
	return &PostgreSQLTransactor{begin: begin}
}

// WithinTransaction utilise le contexte exact de l'appelant pour Begin,
// Rollback et Commit. Le Rollback différé libère la transaction sur erreur ou
// panic ; après un Commit réussi, pgx le traite comme une opération sans effet.
func (transactor *PostgreSQLTransactor) WithinTransaction(
	ctx context.Context,
	fn func(*TransactionStore) error,
) error {
	tx, err := transactor.begin(ctx)
	if err != nil {
		return newTransactionFailure("begin", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	store := &TransactionStore{db: tx}
	if err := fn(store); err != nil {
		// Le defer tente le rollback. L'erreur du callback reste prioritaire et
		// demeure donc directement reconnaissable avec errors.Is.
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return newTransactionFailure("commit", err)
	}
	return nil
}

// transactionFailure garde une cause inspectable sans incorporer son texte,
// potentiellement technique ou sensible, au message public de l'erreur.
type transactionFailure struct {
	operation string
	cause     error
}

func (failure transactionFailure) Error() string {
	return fmt.Sprintf("orders transaction: %s failed", failure.operation)
}

func (failure transactionFailure) Unwrap() error { return failure.cause }

func newTransactionFailure(operation string, cause error) error {
	return transactionFailure{operation: operation, cause: cause}
}
