package currency

import (
	"context"
	"testing"

	"vesmo/internal/dbtest"
)

// The switch-over carries today's naira setup across unchanged: prices,
// the vCredit value and old payments all get their dollar equivalents.
func TestSwitchOverBackfill(t *testing.T) {
	pool, migrateRest := dbtest.NewAt(t, 14)
	ctx := context.Background()

	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`UPDATE settings SET fx_kobo_per_usd = 155000, credit_value_kobo = 550`)
	exec(`INSERT INTO users (id, email) VALUES (1, 'a@x.com')`)
	exec(`INSERT INTO packs (id, name, credits, korapay_kobo) VALUES (1, 'Starter', 1000, 500000)`)
	exec(`INSERT INTO payments (id, reference, user_id, provider, pack_id, pack_credits, expected_kobo,
		std_credits, std_kobo, status, paid_kobo, provider_fee_kobo, settled_at)
		VALUES (1, 'r1', 1, 'korapay', 1, 1000, 500000, 1000, 500000, 'succeeded', 500000, 10000, now())`)
	exec(`INSERT INTO payments (id, reference, user_id, provider, pack_id, pack_credits, expected_kobo,
		std_credits, std_kobo, status)
		VALUES (2, 'r2', 1, 'korapay', 1, 1000, 500000, 1000, 500000, 'pending')`)
	exec(`INSERT INTO orders (id, user_id, product, country, credits, max_cost_usd4, fx_kobo_per_usd,
		credit_value_kobo, status, idempotency_key)
		VALUES (1, 1, 'telegram', 'england', 30, 5000, 155000, 550, 'COMPLETED', 'k1')`)
	for _, table := range []string{"packs", "payments", "orders"} {
		exec(`SELECT setval(pg_get_serial_sequence($1, 'id'), 10)`, table)
	}

	migrateRest()

	var cv6, extFee int64
	if err := pool.QueryRow(ctx, `SELECT credit_value_usd6, google_external_fee_bp FROM settings`).Scan(&cv6, &extFee); err != nil {
		t.Fatal(err)
	}
	if cv6 != 3548 || extFee != 0 {
		t.Errorf("settings: credit_value_usd6 %d, google_external_fee_bp %d; want 3548, 0", cv6, extFee)
	}

	var pinned *int64
	var enabled bool
	if err := pool.QueryRow(ctx, `SELECT pinned_rate_e4, enabled FROM currencies WHERE code = 'NGN'`).Scan(&pinned, &enabled); err != nil {
		t.Fatal(err)
	}
	if pinned == nil || *pinned != 1_550_000_000 || !enabled {
		t.Errorf("NGN: pinned %v, enabled %v; want 1550000000, true", pinned, enabled)
	}

	var on []string
	rows, err := pool.Query(ctx, `SELECT code FROM currencies WHERE enabled ORDER BY code`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			t.Fatal(err)
		}
		on = append(on, c)
	}
	if len(on) != 2 || on[0] != "NGN" || on[1] != "USD" {
		t.Errorf("enabled currencies %v; want [NGN USD]", on)
	}

	var usdCents, fixed int64
	if err := pool.QueryRow(ctx, `SELECT p.usd_cents, pp.fixed_minor FROM packs p
		JOIN pack_prices pp ON pp.pack_id = p.id AND pp.currency = 'NGN' WHERE p.id = 1`).Scan(&usdCents, &fixed); err != nil {
		t.Fatal(err)
	}
	if usdCents != 323 || fixed != 500000 {
		t.Errorf("pack: usd_cents %d, fixed NGN %d; want 323, 500000", usdCents, fixed)
	}

	var cur string
	var rate, paid, fees *int64
	if err := pool.QueryRow(ctx, `SELECT currency, rate_e4, paid_usd4, fees_usd4 FROM payments WHERE id = 1`).Scan(&cur, &rate, &paid, &fees); err != nil {
		t.Fatal(err)
	}
	if cur != "NGN" || rate == nil || *rate != 1_550_000_000 || paid == nil || *paid != 32258 || fees == nil || *fees != 645 {
		t.Errorf("payment 1: %s rate %v paid %v fees %v; want NGN 1550000000 32258 645", cur, rate, paid, fees)
	}
	if err := pool.QueryRow(ctx, `SELECT currency, rate_e4, paid_usd4 FROM payments WHERE id = 2`).Scan(&cur, &rate, &paid); err != nil {
		t.Fatal(err)
	}
	if cur != "NGN" || rate == nil || *rate != 1_550_000_000 || paid != nil {
		t.Errorf("pending payment: %s rate %v paid %v; want NGN 1550000000 <nil>", cur, rate, paid)
	}

	var ocv6 *int64
	if err := pool.QueryRow(ctx, `SELECT credit_value_usd6 FROM orders WHERE id = 1`).Scan(&ocv6); err != nil {
		t.Fatal(err)
	}
	if ocv6 == nil || *ocv6 != 3548 {
		t.Errorf("order credit_value_usd6 %v; want 3548", ocv6)
	}

	// The previous release still runs on the new schema: it inserts orders
	// and packs without the new columns.
	exec(`INSERT INTO orders (user_id, product, country, credits, max_cost_usd4, fx_kobo_per_usd,
		credit_value_kobo, status, idempotency_key) VALUES (1, 'telegram', 'england', 30, 5000, 155000, 550, 'CREATED', 'k2')`)
	exec(`INSERT INTO packs (name, credits, korapay_kobo) VALUES ('Old', 100, 50000)`)
	exec(`INSERT INTO payments (reference, user_id, provider, pack_id, pack_credits, expected_kobo,
		std_credits, std_kobo, status) VALUES ('r3', 1, 'korapay', 1, 1000, 500000, 1000, 500000, 'pending')`)
	// …and the new release inserts orders without the old ones.
	exec(`INSERT INTO orders (user_id, product, country, credits, max_cost_usd4, credit_value_usd6,
		status, idempotency_key) VALUES (1, 'telegram', 'england', 30, 5000, 3548, 'CREATED', 'k3')`)
}
