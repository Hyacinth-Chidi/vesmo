// Package dbtest gives tests an isolated, migrated schema in a real Postgres.
package dbtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vesmo/internal/db"
)

// New returns a pool whose search_path is a fresh migrated schema, dropped on cleanup.
func New(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := open(t)
	if err := db.Migrate(context.Background(), pool); err != nil {
		t.Fatalf("dbtest: migrate: %v", err)
	}
	return pool
}

// NewAt is New migrated only up to version, so a test can seed data the way
// an older release left it. Call the returned func to apply the rest.
func NewAt(t *testing.T, version int64) (*pgxpool.Pool, func()) {
	t.Helper()
	pool := open(t)
	if err := db.MigrateTo(context.Background(), pool, version); err != nil {
		t.Fatalf("dbtest: migrate to %d: %v", version, err)
	}
	return pool, func() {
		t.Helper()
		if err := db.Migrate(context.Background(), pool); err != nil {
			t.Fatalf("dbtest: migrate the rest: %v", err)
		}
	}
}

func open(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()

	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	schema := "t_" + hex.EncodeToString(b)

	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("dbtest: connect: %v", err)
	}
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		conn.Close(ctx)
		t.Fatalf("dbtest: create schema: %v", err)
	}
	conn.Close(ctx)

	var pool *pgxpool.Pool
	t.Cleanup(func() {
		if pool != nil {
			pool.Close()
		}
		c, err := pgx.Connect(context.Background(), url)
		if err != nil {
			t.Errorf("dbtest: cleanup connect: %v", err)
			return
		}
		defer c.Close(context.Background())
		if _, err := c.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("dbtest: drop schema: %v", err)
		}
	})

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("dbtest: parse config: %v", err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	// The smallest pool production gets (pgxpool's default on a 4-CPU
	// machine), whatever this machine has: code that asks the pool for a
	// second connection while holding a transaction deadlocks here too.
	cfg.MaxConns = 4
	pool, err = pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("dbtest: pool: %v", err)
	}
	return pool
}
