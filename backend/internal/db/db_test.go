package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"vesmo/internal/db"
	"vesmo/internal/dbtest"
)

func count(t *testing.T, q db.Querier) int {
	t.Helper()
	var n int
	if err := q.QueryRow(context.Background(), `SELECT count(*) FROM service_markups`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestWithTxCommit(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	err := db.WithTx(ctx, pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO service_markups (product, markup_bp) VALUES ('k', 1)`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool); n != 1 {
		t.Fatalf("rows = %d", n)
	}
}

func TestWithTxRollbackOnError(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	boom := errors.New("boom")
	err := db.WithTx(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO service_markups (product, markup_bp) VALUES ('k', 1)`); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if n := count(t, pool); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
}

func TestWithTxRollbackOnPanic(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	func() {
		defer func() {
			if r := recover(); r != "kaboom" {
				t.Fatalf("recovered %v", r)
			}
		}()
		_ = db.WithTx(ctx, pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `INSERT INTO service_markups (product, markup_bp) VALUES ('k', 1)`); err != nil {
				return err
			}
			panic("kaboom")
		})
		t.Fatal("did not panic")
	}()
	if n := count(t, pool); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
}

func TestPlan1BSchema(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	for _, tbl := range []string{"packs", "payments", "webhook_events", "admins", "admin_sessions", "audit_log", "alerts", "fx_history"} {
		var ok bool
		if err := pool.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, tbl).Scan(&ok); err != nil || !ok {
			t.Errorf("table %s missing (%v)", tbl, err)
		}
	}
	var fee int
	if err := pool.QueryRow(ctx, `SELECT korapay_fee_bp FROM settings`).Scan(&fee); err != nil || fee != 200 {
		t.Fatalf("korapay_fee_bp = %d, %v", fee, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO packs (name, credits, korapay_kobo) VALUES ('x', 10, 15050)`); err == nil {
		t.Fatal("non-whole-naira pack accepted")
	}
	// Since 00018 a Play pack needs only its product ID: the price is set in Play Console.
	if _, err := pool.Exec(ctx, `INSERT INTO packs (name, credits, korapay_kobo, play_product_id) VALUES ('x', 10, 15000, 'p')`); err != nil {
		t.Fatalf("play product without play price refused: %v", err)
	}
}
