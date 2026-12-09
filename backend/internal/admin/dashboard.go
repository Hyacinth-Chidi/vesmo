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
	Product       string `json:"product"`
	Orders        int64  `json:"orders"`
	EstProfitKobo int64  `json:"est_profit_kobo"`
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

// Dashboard is the owner's overview from a start time. Cash figures are exact
// (payments received after fees; dollars paid to 5SIM at each order's rate);
// profit is an estimate valuing credits at the credit value for pricing.
type Dashboard struct {
	FiveSimBalanceUSD4 *int64          `json:"fivesim_balance_usd4"`
	FiveSimError       string          `json:"fivesim_error,omitempty"`
	CashInKobo         int64           `json:"cash_in_kobo"`
	CashOutKobo        int64           `json:"cash_out_kobo"`
	EstProfitKobo      int64           `json:"est_profit_kobo"`
	TopServices        []ServiceProfit `json:"top_services"`
	CreditsHeld        int64           `json:"credits_held"`
	NegativeAccounts   int64           `json:"negative_accounts"`
	ActiveOrders       int64           `json:"active_orders"`
	SuccessRateBP      int64           `json:"success_rate_bp"`
	ReviewQueue        int64           `json:"review_queue"`
	OpenReconcile      int64           `json:"open_reconcile"`
	OpenAlerts         []AlertRow      `json:"open_alerts"`
}

// GetDashboard computes everything except the live 5SIM balance.
func GetDashboard(ctx context.Context, q db.Querier, from time.Time) (Dashboard, error) {
	var d Dashboard
	err := q.QueryRow(ctx, `
		SELECT
		  (SELECT COALESCE(sum(paid_kobo - provider_fee_kobo - google_fee_kobo), 0)::bigint FROM payments
		    WHERE status = 'succeeded' AND settled_at >= $1),
		  (SELECT COALESCE(sum(COALESCE(cost_usd4, 0) * fx_kobo_per_usd / 10000), 0)::bigint FROM orders
		    WHERE status = 'COMPLETED' AND created_at >= $1),
		  (SELECT COALESCE(sum(credits * credit_value_kobo - COALESCE(cost_usd4, 0) * fx_kobo_per_usd / 10000), 0)::bigint FROM orders
		    WHERE status = 'COMPLETED' AND created_at >= $1),
		  (SELECT COALESCE(sum(balance) FILTER (WHERE balance > 0), 0)::bigint FROM users),
		  (SELECT count(*) FROM users WHERE balance < 0),
		  (SELECT count(*) FROM orders WHERE status IN ('CREATED', 'ACTIVE')),
		  (SELECT CASE WHEN count(*) = 0 THEN 0 ELSE (10000 * count(*) FILTER (WHERE status = 'COMPLETED') / count(*)) END
		     FROM orders WHERE status IN ('COMPLETED', 'REFUNDED') AND created_at >= $1),
		  (SELECT count(*) FROM orders WHERE needs_review),
		  (SELECT count(*) FROM reconcile_items WHERE resolved_at IS NULL)`, from).
		Scan(&d.CashInKobo, &d.CashOutKobo, &d.EstProfitKobo, &d.CreditsHeld, &d.NegativeAccounts, &d.ActiveOrders,
			&d.SuccessRateBP, &d.ReviewQueue, &d.OpenReconcile)
	if err != nil {
		return d, fmt.Errorf("admin: dashboard: %w", err)
	}
	rows, err := q.Query(ctx, `SELECT product, count(*),
		  sum(credits * credit_value_kobo - COALESCE(cost_usd4, 0) * fx_kobo_per_usd / 10000)::bigint AS profit
		FROM orders WHERE status = 'COMPLETED' AND created_at >= $1
		GROUP BY product ORDER BY profit DESC, product LIMIT 10`, from)
	if err != nil {
		return d, fmt.Errorf("admin: top services: %w", err)
	}
	d.TopServices = []ServiceProfit{}
	for rows.Next() {
		var s ServiceProfit
		if err := rows.Scan(&s.Product, &s.Orders, &s.EstProfitKobo); err != nil {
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
