package settings

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrSellerSettingsNotFound = errors.New("seller settings not found")
	ErrStaleSellerSettings    = errors.New("stale seller settings")
)

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

const sellerColumns = `legal_name,address,postal_code,locality,country,uid,vat_number,email,phone,logo_path,logo_sha256,updated_at`

func (repository *Repository) GetSellerSettings(ctx context.Context) (SellerSettings, error) {
	return scanSeller(repository.pool.QueryRow(ctx, `SELECT `+sellerColumns+` FROM seller_settings WHERE id=1`))
}

func (repository *Repository) UpdateSellerSettings(ctx context.Context, input UpdateSellerSettingsInput) (SellerSettings, error) {
	// Le singleton id=1 est mis à jour seulement si sa version correspond à celle
	// vue par l'Admin. Les Invoices déjà émises gardent leur Seller Snapshot.
	row := repository.pool.QueryRow(ctx, `UPDATE seller_settings SET
legal_name=$1,address=$2,postal_code=$3,locality=$4,country=$5,uid=$6,vat_number=$7,email=$8,phone=$9,
updated_at=GREATEST(NOW(),updated_at+INTERVAL '1 microsecond')
WHERE id=1 AND updated_at=$10 RETURNING `+sellerColumns,
		input.LegalName, input.Address, input.PostalCode, input.Locality, input.Country,
		input.UID, input.VATNumber, input.Email, input.Phone, input.ExpectedUpdatedAt)
	settings, err := scanSeller(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return SellerSettings{}, ErrStaleSellerSettings
	}
	if err != nil {
		return SellerSettings{}, repositoryError("update", err)
	}
	return settings, nil
}

func (repository *Repository) ReplaceLogo(ctx context.Context, key string, hash [32]byte) (SellerSettings, error) {
	return repository.changeLogo(ctx, &key, &hash)
}

func (repository *Repository) RemoveLogo(ctx context.Context) (SellerSettings, error) {
	return repository.changeLogo(ctx, nil, nil)
}

func (repository *Repository) changeLogo(ctx context.Context, key *string, hash *[32]byte) (SellerSettings, error) {
	tx, err := repository.pool.Begin(ctx)
	if err != nil {
		return SellerSettings{}, repositoryError("logo begin", err)
	}
	defer tx.Rollback(ctx)
	// Le verrou sérialise remplacement et suppression du logo. La nouvelle
	// référence et l'éventuelle entrée d'outbox pour l'ancienne clé sont validées
	// ensemble ; une clé encore snapshotée par une Invoice reste conservée.
	var oldKey *string
	if err = tx.QueryRow(ctx, `SELECT logo_path FROM seller_settings WHERE id=1 FOR UPDATE`).Scan(&oldKey); errors.Is(err, pgx.ErrNoRows) {
		return SellerSettings{}, ErrSellerSettingsNotFound
	} else if err != nil {
		return SellerSettings{}, repositoryError("logo lock", err)
	}
	row := tx.QueryRow(ctx, `UPDATE seller_settings SET logo_path=$1,logo_sha256=$2,
updated_at=GREATEST(NOW(),updated_at+INTERVAL '1 microsecond') WHERE id=1 RETURNING `+sellerColumns, key, hashBytes(hash))
	updated, err := scanSeller(row)
	if err != nil {
		return SellerSettings{}, repositoryError("logo update", err)
	}
	if oldKey != nil && (key == nil || *oldKey != *key) {
		// Une clé déjà snapshotée par une Invoice devient un document historique
		// et ne doit jamais entrer dans la file de suppression.
		_, err = tx.Exec(ctx, `INSERT INTO file_deletion_outbox(storage_key)
SELECT $1 WHERE NOT EXISTS (SELECT 1 FROM invoices WHERE seller_logo_path=$1)`, *oldKey)
		if err != nil {
			return SellerSettings{}, repositoryError("logo outbox", err)
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return SellerSettings{}, repositoryError("logo commit", err)
	}
	return updated, nil
}

func hashBytes(hash *[32]byte) []byte {
	if hash == nil {
		return nil
	}
	return hash[:]
}

type rowScanner interface{ Scan(...any) error }

func scanSeller(row rowScanner) (SellerSettings, error) {
	var result SellerSettings
	var hash []byte
	err := row.Scan(&result.LegalName, &result.Address, &result.PostalCode, &result.Locality,
		&result.Country, &result.UID, &result.VATNumber, &result.Email, &result.Phone,
		&result.LogoPath, &hash, &result.UpdatedAt)
	if err != nil {
		return SellerSettings{}, err
	}
	if hash != nil {
		if len(hash) != 32 {
			return SellerSettings{}, errors.New("invalid seller logo hash")
		}
		var copied [32]byte
		copy(copied[:], hash)
		result.LogoSHA256 = &copied
	}
	return result, nil
}

type repositoryFailure struct {
	operation string
	cause     error
}

func (failure repositoryFailure) Error() string {
	return fmt.Sprintf("seller settings repository: %s failed", failure.operation)
}
func (failure repositoryFailure) Unwrap() error           { return failure.cause }
func repositoryError(operation string, cause error) error { return repositoryFailure{operation, cause} }
