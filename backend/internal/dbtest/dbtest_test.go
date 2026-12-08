package dbtest_test

import (
	"context"
	"testing"

	"vesmo/internal/dbtest"
)

func TestNewRunsMigrations(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()

	var n int
	if err := pool.QueryRow(ctx, "select count(*) from settings").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("settings rows = %d, want 1", n)
	}
	var max int
	if err := pool.QueryRow(ctx, "select max_active_orders from settings").Scan(&max); err != nil {
		t.Fatal(err)
	}
	if max != 3 {
		t.Fatalf("max_active_orders = %d, want 3", max)
	}
}
