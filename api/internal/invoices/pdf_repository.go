package invoices

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PDFRepository struct{ pool *pgxpool.Pool }

func NewPDFRepository(pool *pgxpool.Pool) *PDFRepository { return &PDFRepository{pool: pool} }

// AttachIfAbsent verrouille uniquement le temps de choisir l'artefact officiel.
// Il ne remplace jamais un PDF déjà attaché à l'Invoice.
func (repository *PDFRepository) AttachIfAbsent(ctx context.Context, orderID int64, candidate PDFArtifact) (PDFArtifact, bool, error) {
	tx, err := repository.pool.Begin(ctx)
	if err != nil {
		return PDFArtifact{}, false, fmt.Errorf("begin PDF attachment: %w", err)
	}
	defer tx.Rollback(ctx)
	var path, version *string
	var hash []byte
	err = tx.QueryRow(ctx, `SELECT pdf_path,pdf_sha256,pdf_template_version
FROM invoices WHERE order_id=$1 FOR UPDATE`, orderID).Scan(&path, &hash, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return PDFArtifact{}, false, ErrNotFound
	}
	if err != nil {
		return PDFArtifact{}, false, fmt.Errorf("lock invoice PDF: %w", err)
	}
	var current Invoice
	if err = mapPDFArtifact(&current, path, hash, version); err != nil {
		return PDFArtifact{}, false, ErrPDFIntegrity
	}
	if current.PDF != nil {
		if err = tx.Commit(ctx); err != nil {
			return PDFArtifact{}, false, fmt.Errorf("commit existing PDF read: %w", err)
		}
		return *current.PDF, false, nil
	}
	command, err := tx.Exec(ctx, `UPDATE invoices
SET pdf_path=$2,pdf_sha256=$3,pdf_template_version=$4
WHERE order_id=$1 AND pdf_path IS NULL AND pdf_sha256 IS NULL AND pdf_template_version IS NULL`,
		orderID, candidate.Path, candidate.SHA256[:], candidate.TemplateVersion)
	if err != nil {
		return PDFArtifact{}, false, fmt.Errorf("attach invoice PDF: %w", err)
	}
	if command.RowsAffected() != 1 {
		return PDFArtifact{}, false, ErrPDFIntegrity
	}
	if err = tx.Commit(ctx); err != nil {
		return PDFArtifact{}, false, fmt.Errorf("commit invoice PDF: %w", err)
	}
	return candidate, true, nil
}
