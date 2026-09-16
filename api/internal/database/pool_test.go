package database

import (
	"context"
	"foodshop/api/internal/config"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestNewPoolConfigPreservesPGXDefaultWhenMaxConnsIsAbsent(t *testing.T) {
	cfg := poolTestConfig(nil)
	got, err := newPoolConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	want, err := pgxpool.ParseConfig(connectionString(cfg))
	if err != nil {
		t.Fatal(err)
	}
	if got.MaxConns != want.MaxConns {
		t.Fatalf("MaxConns = %d, want pgx default %d", got.MaxConns, want.MaxConns)
	}

	pool, err := pgxpool.NewWithConfig(context.Background(), got)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if pool.Stat().MaxConns() != want.MaxConns {
		t.Fatalf("pool MaxConns = %d, want pgx default %d", pool.Stat().MaxConns(), want.MaxConns)
	}
}

func TestNewPoolConfigOverridesMaxConns(t *testing.T) {
	for _, value := range []string{"10", "15", "20", "30"} {
		t.Run(value, func(t *testing.T) {
			got, err := newPoolConfig(poolTestConfig(&value))
			if err != nil {
				t.Fatal(err)
			}
			pool, err := pgxpool.NewWithConfig(context.Background(), got)
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			if pool.Stat().MaxConns() != got.MaxConns || pool.Stat().MaxConns() != mustParseMaxConns(t, value) {
				t.Fatalf("pool MaxConns = %d", pool.Stat().MaxConns())
			}
		})
	}
}

func TestNewPoolConfigRejectsInvalidMaxConns(t *testing.T) {
	for _, value := range []string{"", "0", "-1", "abc", " 15", "15 ", "+15", "2147483648"} {
		t.Run(value, func(t *testing.T) {
			if _, err := newPoolConfig(poolTestConfig(&value)); err == nil {
				t.Fatalf("newPoolConfig accepted %q", value)
			}
		})
	}
}

func poolTestConfig(maxConns *string) config.Config {
	return config.Config{
		DBHost:     "127.0.0.1",
		DBPort:     "1",
		DBUser:     "unused",
		DBPassword: "unused",
		DBName:     "unused",
		DBSSLMode:  "disable",
		DBMaxConns: maxConns,
	}
}

func mustParseMaxConns(t *testing.T, value string) int32 {
	t.Helper()
	got, err := parseMaxConns(value)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
