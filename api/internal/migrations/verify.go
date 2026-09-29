package migrations

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
)

var ErrSchemaNotCurrent = errors.New("database schema is not current")

type migrationQueryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

// Verifier compares the repository migration inventory with PostgreSQL without
// creating the registry or applying SQL. It is intentionally separate from
// Runner, whose Run method is mutating.
type Verifier struct {
	db  migrationQueryer
	dir string
}

func NewVerifier(db migrationQueryer, directory string) *Verifier {
	return &Verifier{db: db, dir: directory}
}

func (v *Verifier) Verify(ctx context.Context) error {
	if v == nil || v.db == nil {
		return fmt.Errorf("verify migrations: unavailable dependency")
	}
	files, err := NewRunner(nil, v.dir).ListFiles()
	if err != nil {
		return fmt.Errorf("verify migrations: %w", err)
	}
	expected := make([]string, 0, len(files))
	for _, file := range files {
		expected = append(expected, strings.TrimSuffix(file, filepath.Ext(file)))
	}

	var exists bool
	if err := v.db.QueryRow(ctx, `SELECT to_regclass('public.schema_migrations') IS NOT NULL;`).Scan(&exists); err != nil {
		return fmt.Errorf("verify migrations registry: %w", err)
	}
	if !exists {
		return fmt.Errorf("%w: schema_migrations is absent", ErrSchemaNotCurrent)
	}

	rows, err := v.db.Query(ctx, `SELECT version FROM schema_migrations ORDER BY version;`)
	if err != nil {
		return fmt.Errorf("verify applied migrations: %w", err)
	}
	defer rows.Close()
	applied := make([]string, 0, len(expected))
	for rows.Next() {
		var version string
		if err := rows.Scan(&version); err != nil {
			return fmt.Errorf("verify applied migration: %w", err)
		}
		applied = append(applied, version)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("verify applied migrations: %w", err)
	}
	return compareMigrationVersions(expected, applied)
}

func compareMigrationVersions(expected, applied []string) error {
	want := make(map[string]struct{}, len(expected))
	got := make(map[string]struct{}, len(applied))
	for _, version := range expected {
		want[version] = struct{}{}
	}
	for _, version := range applied {
		got[version] = struct{}{}
	}
	missing := make([]string, 0)
	unexpected := make([]string, 0)
	for version := range want {
		if _, ok := got[version]; !ok {
			missing = append(missing, version)
		}
	}
	for version := range got {
		if _, ok := want[version]; !ok {
			unexpected = append(unexpected, version)
		}
	}
	if len(missing) == 0 && len(unexpected) == 0 && len(expected) == len(applied) {
		return nil
	}
	sort.Strings(missing)
	sort.Strings(unexpected)
	return fmt.Errorf("%w: missing=%v unexpected=%v", ErrSchemaNotCurrent, missing, unexpected)
}
