package database

import (
	"context"
	"errors"
	"foodshop/api/internal/config"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ConnectPool fournit des connexions aux handlers concurrents. Contrairement à
// *pgx.Conn, le pool est partageable entre goroutines. La connexion migrations
// reste séparée et continue d'utiliser Connect dans postgres.go.
func ConnectPool(ctx context.Context, cfg config.Config) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, connectionString(cfg))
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
