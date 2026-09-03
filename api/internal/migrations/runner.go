package migrations

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

type Runner struct {
	conn *pgx.Conn
	dir  string
}

func NewRunner(conn *pgx.Conn, dir string) *Runner {
	return &Runner{
		conn: conn,
		dir:  dir,
	}
}

func (r *Runner) ListFiles() ([]string, error) {
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		return nil, fmt.Errorf("read migrations directory: %w", err)
	}

	files := make([]string, 0)

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		if filepath.Ext(entry.Name()) != ".sql" {
			continue
		}

		files = append(files, entry.Name())
	}

	sort.Slice(files, func(i, j int) bool {
		return migrationOrder(files[i]) < migrationOrder(files[j])
	})

	return files, nil
}
func (r *Runner) IsApplied(version string) (bool, error) {
	var exists bool

	err := r.conn.QueryRow(
		context.Background(),
		`SELECT EXISTS (
			SELECT 1
			FROM schema_migrations
			WHERE version = $1
		)`,
		version,
	).Scan(&exists)

	if err != nil {
		return false, fmt.Errorf("check migration %s: %w", version, err)
	}

	return exists, nil
}
func (r *Runner) MarkApplied(version string) error {
	_, err := r.conn.Exec(
		context.Background(),
		`INSERT INTO schema_migrations (version)
		 VALUES ($1)`,
		version,
	)

	if err != nil {
		return fmt.Errorf("mark migration %s as applied: %w", version, err)
	}

	return nil
}
func (r *Runner) ExecuteSQL(sql string) error {
	_, err := r.conn.Exec(context.Background(), sql)
	if err != nil {
		return fmt.Errorf("execute migration SQL: %w", err)
	}

	return nil
}

func (r *Runner) ReadFile(filename string) (string, error) {
	path := filepath.Join(r.dir, filename)

	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read migration file %s: %w", filename, err)
	}

	return string(data), nil
}
func (r *Runner) Run() error {
	files, err := r.ListFiles()
	if err != nil {
		return err
	}

	for _, filename := range files {
		version := strings.TrimSuffix(filename, filepath.Ext(filename))

		applied, err := r.IsApplied(version)
		if err != nil {
			return err
		}

		if applied {
			continue
		}

		sql, err := r.ReadFile(filename)
		if err != nil {
			return err
		}

		tx, err := r.conn.Begin(context.Background())
		if err != nil {
			return fmt.Errorf("begin migration %s: %w", version, err)
		}

		_, err = tx.Exec(context.Background(), sql)
		if err != nil {
			_ = tx.Rollback(context.Background())
			return fmt.Errorf("execute migration %s: %w", version, err)
		}

		_, err = tx.Exec(
			context.Background(),
			`INSERT INTO schema_migrations (version)
             VALUES ($1)`,
			version,
		)
		if err != nil {
			_ = tx.Rollback(context.Background())
			return fmt.Errorf("record migration %s: %w", version, err)
		}

		if err := tx.Commit(context.Background()); err != nil {
			return fmt.Errorf("commit migration %s: %w", version, err)
		}

		fmt.Printf("Migration applied: %s\n", filename)
	}

	return nil
}
func migrationOrder(filename string) string {
	base := strings.TrimSuffix(filename, filepath.Ext(filename))

	parts := strings.Split(base, "_")

	number := 0
	if len(parts) > 0 {
		parsed, err := strconv.Atoi(parts[0])
		if err == nil {
			number = parsed
		}
	}

	suffix := ""
	if len(parts) > 1 {
		suffix = strings.Join(parts[1:], "_")
	}

	subNumber := 0
	if suffix != "" {
		subParts := strings.SplitN(suffix, "_", 2)
		parsed, err := strconv.Atoi(subParts[0])
		if err == nil {
			subNumber = parsed
			if len(subParts) > 1 {
				suffix = subParts[1]
			} else {
				suffix = ""
			}
		}
	}

	return fmt.Sprintf("%010d_%010d_%s", number, subNumber, suffix)
}
