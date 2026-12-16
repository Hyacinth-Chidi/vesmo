package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"vesmo/internal/db"
)

// ServiceProfit is one row of the dashboard's best services.
type ServiceProfit struct {
	Product      string `json:"product"`
	Orders       int64  `json:"orders"`
	EarningsUSD4 int64  `json:"earnings_usd4"`
}

// AlertRow is an owner alert.
type AlertRow struct {
	ID         int64      `json:"id"`
	Key        string     `json:"key"`
	Message    string     `json:"message"`
	Count      int        `json:"count"`
	FirstAt    time.Time  `json:"first_at"`
	LastAt     time.Time  `json:"last_at"`
	ResolvedAt *time.Time `json:"resolved_at"`
}

// Dashboard is the owner's overview from a start time, in ten-thousandths of
// a dollar (USD4). Earnings are the markup on delivered numbers: their
// vCredits at the order's dollar value less 5SIM's cost. Top-ups are what
// customers paid after fees; it's their money until they spend it, never
// earnings. Spend is what 5SIM charged.
type Dashboard struct {
	FiveSimBalanceUSD4 *int64          `json:"fivesim_balance_usd4"`
	FiveSimError       string          `json:"fivesim_error,omitempty"`
	EarningsUSD4       int64           `json:"earnings_usd4"`
	TopupsUSD4         int64           `json:"topups_usd4"`
	SpendUSD4          int64           `json:"spend_usd4"`
	TopServices        []ServiceProfit `json:"top_services"`
	CreditsHeld        int64           `json:"credits_held"`
	// BalancesUSD4 is CreditsHeld at today's vCredit value: what customers
	// could still spend.
	BalancesUSD4 int64 `json:"balances_usd4"`
	// NGNRateE4 is today's naira rate (kobo per dollar × 10⁴), for the ≈ ₦ figures.
	NGNRateE4        int64      `json:"ngn_rate_e4"`
	NegativeAccounts int64      `json:"negative_accounts"`
	ActiveOrders     int64      `json:"active_orders"`
	SuccessRateBP    int64      `json:"success_rate_bp"`
	ReviewQueue      int64      `json:"review_queue"`
	OpenReconcile    int64      `json:"open_reconcile"`
	OpenAlerts       []AlertRow `json:"open_alerts"`
	// Series and Previous are filled by the caller (MoneySeries, MoneyTotals).
	Series   Series  `json:"series"`
	Previous *Totals `json:"previous"`
}

// paymentRateE4 is a payment's rate; payments the previous release settled
// have none and take their currency's rate today.
const paymentRateE4 = `NULLIF(COALESCE(p.rate_e4,
	(SELECT COALESCE(c.pinned_rate_e4, c.rate_e4) FROM currencies c WHERE c.code = p.currency)), 0)`

// topupUSD4 is a succeeded payment net of fees, in USD4.
const topupUSD4 = `(COALESCE(p.paid_usd4, p.paid_kobo * 100000000 / ` + paymentRateE4 + `, 0) -
	COALESCE(p.fees_usd4, (p.provider_fee_kobo + p.google_fee_kobo) * 100000000 / ` + paymentRateE4 + `, 0))`

// earningsUSD4 is a delivered order's markup in USD4.
const earningsUSD4 = `(o.credits * ` + OrderCreditValueUSD6 + ` / 100 - COALESCE(o.cost_usd4, 0))`

// GetDashboard computes everything except the live 5SIM balance.
func GetDashboard(ctx context.Context, q db.Querier, from time.Time) (Dashboard, error) {
	var d Dashboard
	var creditValueUSD6 int64
	err := q.QueryRow(ctx, `
		SELECT
		  (SELECT COALESCE(sum(`+earningsUSD4+`), 0)::bigint FROM orders o
		    WHERE o.status = 'COMPLETED' AND o.created_at >= $1),
		  (SELECT COALESCE(sum(`+topupUSD4+`), 0)::bigint FROM payments p
		    WHERE p.status = 'succeeded' AND p.settled_at >= $1),
		  (SELECT COALESCE(sum(COALESCE(o.cost_usd4, 0)), 0)::bigint FROM orders o
		    WHERE o.status = 'COMPLETED' AND o.created_at >= $1),
		  (SELECT COALESCE(sum(balance) FILTER (WHERE balance > 0), 0)::bigint FROM users),
		  (SELECT credit_value_usd6 FROM settings WHERE id = 1),
		  COALESCE((SELECT COALESCE(pinned_rate_e4, rate_e4) FROM currencies WHERE code = 'NGN'), 0),
		  (SELECT count(*) FROM users WHERE balance < 0),
		  (SELECT count(*) FROM orders WHERE status IN ('CREATED', 'ACTIVE')),
		  (SELECT CASE WHEN count(*) = 0 THEN 0 ELSE (10000 * count(*) FILTER (WHERE status = 'COMPLETED') / count(*)) END
		     FROM orders WHERE status IN ('COMPLETED', 'REFUNDED') AND created_at >= $1),
		  (SELECT count(*) FROM orders WHERE needs_review),
		  (SELECT count(*) FROM reconcile_items WHERE resolved_at IS NULL)`, from).
		Scan(&d.EarningsUSD4, &d.TopupsUSD4, &d.SpendUSD4, &d.CreditsHeld, &creditValueUSD6, &d.NGNRateE4,
			&d.NegativeAccounts, &d.ActiveOrders, &d.SuccessRateBP, &d.ReviewQueue, &d.OpenReconcile)
	if err != nil {
		return d, fmt.Errorf("admin: dashboard: %w", err)
	}
	d.BalancesUSD4 = d.CreditsHeld * creditValueUSD6 / 100
	rows, err := q.Query(ctx, `SELECT o.product, count(*), sum(`+earningsUSD4+`)::bigint AS earned
		FROM orders o WHERE o.status = 'COMPLETED' AND o.created_at >= $1
		GROUP BY o.product ORDER BY earned DESC, o.product LIMIT 10`, from)
	if err != nil {
		return d, fmt.Errorf("admin: top services: %w", err)
	}
	d.TopServices = []ServiceProfit{}
	for rows.Next() {
		var s ServiceProfit
		if err := rows.Scan(&s.Product, &s.Orders, &s.EarningsUSD4); err != nil {
			rows.Close()
			return d, err
		}
		d.TopServices = append(d.TopServices, s)
	}
	rows.Close()
	if d.OpenAlerts, err = ListAlerts(ctx, q, true, 20); err != nil {
		return d, err
	}
	return d, nil
}

// WAT is West Africa Time (Lagos: UTC+1, no daylight saving). Dashboard
// buckets and "today" follow it.
var WAT = time.FixedZone("WAT", 3600)

// Totals are the dashboard's three money figures for a window, in USD4, with
// the same definitions as GetDashboard: earnings and spend are completed
// orders by created_at; top-ups are succeeded payments by settled_at after fees.
type Totals struct {
	EarningsUSD4 int64 `json:"earnings_usd4"`
	TopupsUSD4   int64 `json:"topups_usd4"`
	SpendUSD4    int64 `json:"spend_usd4"`
}

// SeriesPoint is one bucket of the dashboard chart, starting at At (Lagos).
type SeriesPoint struct {
	At time.Time `json:"at"`
	Totals
}

// Series is the dashboard chart: one point per bucket, empty buckets as zeros.
type Series struct {
	Bucket string        `json:"bucket"`
	Points []SeriesPoint `json:"points"`
}

var bucketStep = map[string]string{"hour": "1 hour", "day": "1 day", "week": "1 week", "month": "1 month"}

const moneySums = `
	pay AS (SELECT %[1]s AS at, sum(` + topupUSD4 + `) AS topups FROM payments p
	        WHERE p.status = 'succeeded' AND p.settled_at >= $1 AND p.settled_at < $2 GROUP BY 1),
	ord AS (SELECT %[2]s AS at, sum(COALESCE(o.cost_usd4, 0)) AS spend, sum(` + earningsUSD4 + `) AS earnings
	        FROM orders o WHERE o.status = 'COMPLETED' AND o.created_at >= $1 AND o.created_at < $2 GROUP BY 1)`

// MoneyTotals sums the money figures for [from, to).
func MoneyTotals(ctx context.Context, q db.Querier, from, to time.Time) (Totals, error) {
	var t Totals
	err := q.QueryRow(ctx, `WITH`+fmt.Sprintf(moneySums, "0", "0")+`
		SELECT COALESCE((SELECT sum(earnings) FROM ord), 0)::bigint,
		       COALESCE((SELECT sum(topups) FROM pay), 0)::bigint,
		       COALESCE((SELECT sum(spend) FROM ord), 0)::bigint`, from, to).
		Scan(&t.EarningsUSD4, &t.TopupsUSD4, &t.SpendUSD4)
	if err != nil {
		return t, fmt.Errorf("admin: money totals: %w", err)
	}
	return t, nil
}

// MoneySeries buckets the money figures from the bucket starting at start to
// the one starting at end, inclusive. Both must be bucket starts in Lagos time.
func MoneySeries(ctx context.Context, q db.Querier, start, end time.Time, bucket string) (Series, error) {
	step, ok := bucketStep[bucket]
	if !ok {
		return Series{}, fmt.Errorf("admin: unknown bucket %q", bucket)
	}
	trunc := func(col string) string { return fmt.Sprintf("date_trunc('%s', %s, 'Africa/Lagos')", bucket, col) }
	rows, err := q.Query(ctx, `WITH b AS (
		  SELECT g AS at FROM generate_series($1::timestamptz, $3::timestamptz, $4::interval, 'Africa/Lagos') g),`+
		fmt.Sprintf(moneySums, trunc("p.settled_at"), trunc("o.created_at"))+`
		SELECT b.at, COALESCE(ord.earnings, 0)::bigint, COALESCE(pay.topups, 0)::bigint, COALESCE(ord.spend, 0)::bigint
		FROM b LEFT JOIN pay ON pay.at = b.at LEFT JOIN ord ON ord.at = b.at ORDER BY b.at`,
		start, endOfBucket(end, bucket), end, step)
	if err != nil {
		return Series{}, fmt.Errorf("admin: money series: %w", err)
	}
	defer rows.Close()
	s := Series{Bucket: bucket, Points: []SeriesPoint{}}
	for rows.Next() {
		var p SeriesPoint
		if err := rows.Scan(&p.At, &p.EarningsUSD4, &p.TopupsUSD4, &p.SpendUSD4); err != nil {
			return Series{}, err
		}
		p.At = p.At.In(WAT)
		s.Points = append(s.Points, p)
	}
	return s, rows.Err()
}

// endOfBucket is the start of the bucket after the one starting at t.
func endOfBucket(t time.Time, bucket string) time.Time {
	t = t.In(WAT)
	switch bucket {
	case "hour":
		return t.Add(time.Hour)
	case "week":
		return t.AddDate(0, 0, 7)
	case "month":
		return t.AddDate(0, 1, 0)
	}
	return t.AddDate(0, 0, 1)
}

// FirstMoneyActivity is when money first moved: the earliest succeeded
// payment or completed order. ok is false when there is none yet.
func FirstMoneyActivity(ctx context.Context, q db.Querier) (time.Time, bool, error) {
	var t *time.Time
	err := q.QueryRow(ctx, `SELECT least(
		(SELECT min(settled_at) FROM payments WHERE status = 'succeeded'),
		(SELECT min(created_at) FROM orders WHERE status = 'COMPLETED'))`).Scan(&t)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("admin: first activity: %w", err)
	}
	if t == nil {
		return time.Time{}, false, nil
	}
	return *t, true, nil
}

// ListAlerts returns alerts, newest activity first.
func ListAlerts(ctx context.Context, q db.Querier, openOnly bool, limit int) ([]AlertRow, error) {
	rows, err := q.Query(ctx, `SELECT id, key, message, count, first_at, last_at, resolved_at FROM alerts
		WHERE NOT $1 OR resolved_at IS NULL ORDER BY last_at DESC, id DESC LIMIT $2`, openOnly, limit)
	if err != nil {
		return nil, fmt.Errorf("admin: alerts: %w", err)
	}
	defer rows.Close()
	out := []AlertRow{}
	for rows.Next() {
		var a AlertRow
		if err := rows.Scan(&a.ID, &a.Key, &a.Message, &a.Count, &a.FirstAt, &a.LastAt, &a.ResolvedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ReconcileItem is something the reconcilers could not settle by themselves.
type ReconcileItem struct {
	ID         int64      `json:"id"`
	Kind       string     `json:"kind"`
	Ref        string     `json:"ref"`
	Detail     string     `json:"detail"`
	CreatedAt  time.Time  `json:"created_at"`
	ResolvedAt *time.Time `json:"resolved_at"`
}

// ListReconcile returns reconciliation items, newest first.
func ListReconcile(ctx context.Context, q db.Querier, openOnly bool) ([]ReconcileItem, error) {
	rows, err := q.Query(ctx, `SELECT id, kind, ref, detail, created_at, resolved_at FROM reconcile_items
		WHERE NOT $1 OR resolved_at IS NULL ORDER BY id DESC LIMIT 200`, openOnly)
	if err != nil {
		return nil, fmt.Errorf("admin: reconcile: %w", err)
	}
	defer rows.Close()
	out := []ReconcileItem{}
	for rows.Next() {
		var it ReconcileItem
		if err := rows.Scan(&it.ID, &it.Kind, &it.Ref, &it.Detail, &it.CreatedAt, &it.ResolvedAt); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// ResolveReconcile marks an item handled.
func ResolveReconcile(ctx context.Context, q db.Querier, id int64) error {
	tag, err := q.Exec(ctx, `UPDATE reconcile_items SET resolved_at = COALESCE(resolved_at, now()) WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("admin: resolve reconcile: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// AuditEntry is one audit-log row.
type AuditEntry struct {
	ID         int64           `json:"id"`
	AdminID    *int64          `json:"admin_id"`
	AdminEmail *string         `json:"admin_email"`
	Action     string          `json:"action"`
	Target     string          `json:"target"`
	Detail     json.RawMessage `json:"detail"`
	IP         string          `json:"ip"`
	At         time.Time       `json:"at"`
}

// ListAudit returns audit entries newest first, before an id (0 = latest).
func ListAudit(ctx context.Context, q db.Querier, beforeID int64, limit int) ([]AuditEntry, error) {
	rows, err := q.Query(ctx, `SELECT l.id, l.admin_id, a.email, l.action, l.target, l.detail, l.ip, l.at
		FROM audit_log l LEFT JOIN admins a ON a.id = l.admin_id
		WHERE $1::bigint = 0 OR l.id < $1 ORDER BY l.id DESC LIMIT $2`, beforeID, clamp(limit))
	if err != nil {
		return nil, fmt.Errorf("admin: audit list: %w", err)
	}
	defer rows.Close()
	out := []AuditEntry{}
	for rows.Next() {
		var e AuditEntry
		var detail []byte
		if err := rows.Scan(&e.ID, &e.AdminID, &e.AdminEmail, &e.Action, &e.Target, &detail, &e.IP, &e.At); err != nil {
			return nil, err
		}
		e.Detail = json.RawMessage(detail)
		out = append(out, e)
	}
	return out, rows.Err()
}
