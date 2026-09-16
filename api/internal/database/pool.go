package database

import (
	"context"
	"errors"
	"foodshop/api/internal/config"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ConnectPool fournit des connexions aux handlers concurrents. Contrairement à
// *pgx.Conn, le pool est partageable entre goroutines. La connexion migrations
// reste séparée et continue d'utiliser Connect dans postgres.go.
func ConnectPool(ctx context.Context, cfg config.Config) (*pgxpool.Pool, error) {
	poolConfig, err := newPoolConfig(cfg)
	if err != nil {
		return nil, errors.New("configuration du pool PostgreSQL invalide")
	}
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, errors.New("configuration du pool PostgreSQL invalide")
	}
	// New ne garantit pas une connexion effective : Ping la vérifie avant HTTP.
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		// Ne pas recopier le DSN potentiellement présent dans une erreur du pilote.
		return nil, errors.New("connexion au pool PostgreSQL impossible")
	}
	return pool, nil
}

func newPoolConfig(cfg config.Config) (*pgxpool.Config, error) {
	poolConfig, err := pgxpool.ParseConfig(connectionString(cfg))
	if err != nil {
		return nil, err
	}
	if cfg.DBMaxConns == nil {
		return poolConfig, nil
	}

	maxConns, err := parseMaxConns(*cfg.DBMaxConns)
	if err != nil {
		return nil, err
	}
	poolConfig.MaxConns = maxConns
	return poolConfig, nil
}

func parseMaxConns(value string) (int32, error) {
	if value == "" {
		return 0, errors.New("DB_MAX_CONNS vide")
	}
	for _, character := range value {
		if character < '0' || character > '9' {
			return 0, errors.New("DB_MAX_CONNS doit être un entier décimal strict")
		}
	}
	parsed, err := strconv.ParseInt(value, 10, 32)
	if err != nil || parsed < 1 {
		return 0, errors.New("DB_MAX_CONNS doit être compris dans la plage int32 positive")
	}
	return int32(parsed), nil
}
