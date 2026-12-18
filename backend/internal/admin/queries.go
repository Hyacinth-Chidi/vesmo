package admin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"vesmo/internal/db"
	"vesmo/internal/ledger"
	"vesmo/internal/money"
)

// ErrBadRequest carries a message the admin can act on.
var ErrBadRequest = errors.New("admin: bad request")

func clamp(limit int) int {
	if limit < 1 || limit > 100 {
		return 50
	}
	return limit
}

func like(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(strings.TrimSpace(q)) + "%"
}

// OrderRow is one line of the admin order list.
type OrderRow struct {
	ID          int64     `json:"id"`
	PublicID    uuid.UUID `json:"public_id"`
	UserID      int64     `json:"user_id"`
	Email       string    `json:"email"`
	Product     string    `json:"product"`
	Country     string    `json:"country"`
	Status      string    `json:"status"`
	Credits     int64     `json:"credits"`
	CostUSD4    *int64    `json:"cost_usd4"`
	Phone       *string   `json:"phone"`
	NeedsReview bool      `json:"needs_review"`
	CreatedAt   time.Time `json:"created_at"`
}

// OrderFilter narrows ListOrders. Query matches the order id, phone, service
// or the customer's email.
type OrderFilter struct {
	Query, Status string
	Review        bool
	UserID        int64
	BeforeID      int64
	Limit         int
}

// OrderCreditValueUSD6 is an order's vCredit value in millionths of a dollar.
// Orders the previous release made carry only the naira snapshot.
const OrderCreditValueUSD6 = `COALESCE(o.credit_value_usd6, CASE WHEN o.fx_kobo_per_usd > 0
	THEN round(o.credit_value_kobo::numeric * 1000000 / o.fx_kobo_per_usd) ELSE 0 END)::bigint`

const orderRowCols = `o.id, o.public_id, o.user_id, u.email, o.product, o.country, o.status, o.credits, o.cost_usd4,
	o.phone, o.needs_review, o.created_at`

func scanOrderRows(rows pgx.Rows) ([]OrderRow, error) {
	defer rows.Close()
	out := []OrderRow{}
	for rows.Next() {
		var o OrderRow
		if err := rows.Scan(&o.ID, &o.PublicID, &o.UserID, &o.Email, &o.Product, &o.Country, &o.Status, &o.Credits,
			&o.CostUSD4, &o.Phone, &o.NeedsReview, &o.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// ListOrders returns orders newest first.
func ListOrders(ctx context.Context, q db.Querier, f OrderFilter) ([]OrderRow, error) {
	rows, err := q.Query(ctx, `SELECT `+orderRowCols+` FROM orders o JOIN users u ON u.id = o.user_id
		WHERE ($1 = '' OR o.public_id::text ILIKE $2 OR o.phone ILIKE $2 OR o.product ILIKE $2 OR u.email ILIKE $2)
		  AND ($3 = '' OR o.status = $3) AND (NOT $4 OR o.needs_review) AND ($5::bigint = 0 OR o.user_id = $5)
		  AND ($6::bigint = 0 OR o.id < $6)
		ORDER BY o.id DESC LIMIT $7`,
		strings.TrimSpace(f.Query), like(f.Query), strings.ToUpper(f.Status), f.Review, f.UserID, f.BeforeID, clamp(f.Limit))
	if err != nil {
		return nil, fmt.Errorf("admin: list orders: %w", err)
	}
	return scanOrderRows(rows)
}

// OrderDetail is everything the admin sees about one order.
type OrderDetail struct {
	OrderRow
	FiveSimID       *int64         `json:"fivesim_id"`
	Operator        *string        `json:"operator"`
	MaxCostUSD4     int64          `json:"max_cost_usd4"`
	FXKoboPerUSD    int64          `json:"fx_kobo_per_usd"`
	CreditValueKobo int64          `json:"credit_value_kobo"`
	CreditValueUSD6 int64          `json:"credit_value_usd6"`
	ExpiresAt       *time.Time     `json:"expires_at"`
	ProblemNote     *string        `json:"problem_note"`
	SMS             []SMSRow       `json:"sms"`
	Events          []EventRow     `json:"events"`
	Ledger          []ledger.Entry `json:"ledger"`
}

type SMSRow struct {
	Sender     *string   `json:"sender"`
	Text       string    `json:"text"`
	Code       *string   `json:"code"`
	ReceivedAt time.Time `json:"received_at"`
}

type EventRow struct {
	From *string   `json:"from"`
	To   string    `json:"to"`
	Note string    `json:"note"`
	At   time.Time `json:"at"`
}

// GetOrder returns the order with its SMS, timeline and ledger rows.
func GetOrder(ctx context.Context, q db.Querier, id int64) (OrderDetail, error) {
	var d OrderDetail
	o := &d.OrderRow
	err := q.QueryRow(ctx, `SELECT `+orderRowCols+`, o.fivesim_id, o.operator, o.max_cost_usd4, o.fx_kobo_per_usd,
		o.credit_value_kobo, `+OrderCreditValueUSD6+`, o.expires_at, o.problem_note FROM orders o JOIN users u ON u.id = o.user_id WHERE o.id = $1`, id).
		Scan(&o.ID, &o.PublicID, &o.UserID, &o.Email, &o.Product, &o.Country, &o.Status, &o.Credits, &o.CostUSD4, &o.Phone,
			&o.NeedsReview, &o.CreatedAt, &d.FiveSimID, &d.Operator, &d.MaxCostUSD4, &d.FXKoboPerUSD, &d.CreditValueKobo, &d.CreditValueUSD6,
			&d.ExpiresAt, &d.ProblemNote)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, ErrNotFound
	}
	if err != nil {
		return d, fmt.Errorf("admin: get order: %w", err)
	}
	d.SMS, d.Events, d.Ledger = []SMSRow{}, []EventRow{}, []ledger.Entry{}
	rows, err := q.Query(ctx, `SELECT sender, text, code, received_at FROM order_sms WHERE order_id = $1 ORDER BY received_at, id`, id)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var s SMSRow
		if err := rows.Scan(&s.Sender, &s.Text, &s.Code, &s.ReceivedAt); err != nil {
			rows.Close()
			return d, err
		}
		d.SMS = append(d.SMS, s)
	}
	rows.Close()
	rows, err = q.Query(ctx, `SELECT from_status, to_status, note, at FROM order_events WHERE order_id = $1 ORDER BY id`, id)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var ev EventRow
		if err := rows.Scan(&ev.From, &ev.To, &ev.Note, &ev.At); err != nil {
			rows.Close()
			return d, err
		}
		d.Events = append(d.Events, ev)
	}
	rows.Close()
	rows, err = q.Query(ctx, `SELECT id, user_id, kind, amount, order_id, payment_id, admin_id, reason, created_at
		FROM ledger_entries WHERE order_id = $1 ORDER BY id`, id)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var e ledger.Entry
		var kind string
		if err := rows.Scan(&e.ID, &e.UserID, &kind, &e.Amount, &e.OrderID, &e.PaymentID, &e.AdminID, &e.Reason, &e.CreatedAt); err != nil {
			return d, err
		}
		e.Kind = ledger.Kind(kind)
		d.Ledger = append(d.Ledger, e)
	}
	return d, rows.Err()
}

// UserRow is one customer in the admin list.
type UserRow struct {
	ID        int64     `json:"id"`
	PublicID  uuid.UUID `json:"public_id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	Balance   int64     `json:"balance"`
	Verified  bool      `json:"email_verified"`
	Blocked   bool      `json:"blocked"`
	CreatedAt time.Time `json:"created_at"`
}

const userCols = `id, public_id, email, name, balance, email_verified_at IS NOT NULL, blocked_at IS NOT NULL, created_at`

func scanUser(row pgx.Row) (UserRow, error) {
	var u UserRow
	err := row.Scan(&u.ID, &u.PublicID, &u.Email, &u.Name, &u.Balance, &u.Verified, &u.Blocked, &u.CreatedAt)
	return u, err
}

// ListUsers searches customers by email or name, newest first.
func ListUsers(ctx context.Context, q db.Querier, query string, beforeID int64, limit int) ([]UserRow, error) {
	rows, err := q.Query(ctx, `SELECT `+userCols+` FROM users
		WHERE ($1 = '' OR email ILIKE $2 OR name ILIKE $2 OR public_id::text ILIKE $2) AND ($3::bigint = 0 OR id < $3)
		ORDER BY id DESC LIMIT $4`, strings.TrimSpace(query), like(query), beforeID, clamp(limit))
	if err != nil {
		return nil, fmt.Errorf("admin: list users: %w", err)
	}
	defer rows.Close()
	out := []UserRow{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// PaymentRow is one payment in admin lists.
type PaymentRow struct {
	ID              int64     `json:"id"`
	PublicID        uuid.UUID `json:"public_id"`
	Reference       string    `json:"reference"`
	UserID          int64     `json:"user_id"`
	Email           string    `json:"email"`
	Provider        string    `json:"provider"`
	Status          string    `json:"status"`
	PackCredits     int64     `json:"pack_credits"`
	Currency        string    `json:"currency"` // the *_kobo amounts are in its minor unit
	ExpectedKobo    int64     `json:"expected_kobo"`
	PaidKobo        *int64    `json:"paid_kobo"`
	ProviderFeeKobo int64     `json:"provider_fee_kobo"`
	GoogleFeeKobo   int64     `json:"google_fee_kobo"`
	PaidUSD4        *int64    `json:"paid_usd4"` // ten-thousandths of a dollar, once settled
	FeesUSD4        *int64    `json:"fees_usd4"`
	// PlayCurrency and PlayTotalMicros are what a Google Play buyer paid, in
	// their currency, once Google reports the order; null until then.
	PlayCurrency       *string    `json:"play_currency"`
	PlayTotalMicros    *int64     `json:"play_total_micros"`
	CreditsGranted     *int64     `json:"credits_granted"`
	ProviderRef        *string    `json:"provider_ref"`
	HasBillingToken    bool       `json:"has_billing_choice_token"`
	GoogleReportedAt   *time.Time `json:"google_reported_at"`
	GoogleReportError  *string    `json:"google_report_error"`
	GoogleRefundReport *time.Time `json:"google_refund_reported_at"`
	Note               string     `json:"note"`
	CreatedAt          time.Time  `json:"created_at"`
	SettledAt          *time.Time `json:"settled_at"`
}

// PaymentFilter narrows ListPayments. Unreported = succeeded Korapay
// payments with a billing-choice token not yet reported to Google.
type PaymentFilter struct {
	Provider, Status, Query string
	Unreported              bool
	UserID                  int64
	BeforeID                int64
	Limit                   int
}

const paymentRowCols = `p.id, p.public_id, p.reference, p.user_id, u.email, p.provider, p.status, p.pack_credits, p.currency,
	p.expected_kobo, p.paid_kobo, p.provider_fee_kobo, p.google_fee_kobo, p.paid_usd4, p.fees_usd4, p.play_currency, p.play_total_micros,
	p.credits_granted, p.provider_ref,
	COALESCE(p.ext_txn_token, '') <> '', p.google_reported_at, p.google_report_error, p.google_refund_reported_at,
	p.note, p.created_at, p.settled_at`

// ListPayments returns payments newest first.
func ListPayments(ctx context.Context, q db.Querier, f PaymentFilter) ([]PaymentRow, error) {
	rows, err := q.Query(ctx, `SELECT `+paymentRowCols+` FROM payments p JOIN users u ON u.id = p.user_id
		WHERE ($1 = '' OR p.provider = $1) AND ($2 = '' OR p.status = $2)
		  AND ($3 = '' OR p.reference ILIKE $4 OR u.email ILIKE $4 OR p.provider_ref ILIKE $4 OR p.public_id::text ILIKE $4)
		  AND (NOT $5 OR (p.provider = 'korapay' AND p.status = 'succeeded' AND COALESCE(p.ext_txn_token, '') <> ''
		                  AND p.google_reported_at IS NULL))
		  AND ($6::bigint = 0 OR p.user_id = $6) AND ($7::bigint = 0 OR p.id < $7)
		ORDER BY p.id DESC LIMIT $8`,
		f.Provider, f.Status, strings.TrimSpace(f.Query), like(f.Query), f.Unreported, f.UserID, f.BeforeID, clamp(f.Limit))
	if err != nil {
		return nil, fmt.Errorf("admin: list payments: %w", err)
	}
	defer rows.Close()
	out := []PaymentRow{}
	for rows.Next() {
		var p PaymentRow
		if err := rows.Scan(&p.ID, &p.PublicID, &p.Reference, &p.UserID, &p.Email, &p.Provider, &p.Status, &p.PackCredits,
			&p.Currency, &p.ExpectedKobo, &p.PaidKobo, &p.ProviderFeeKobo, &p.GoogleFeeKobo, &p.PaidUSD4, &p.FeesUSD4,
			&p.PlayCurrency, &p.PlayTotalMicros, &p.CreditsGranted, &p.ProviderRef,
			&p.HasBillingToken, &p.GoogleReportedAt, &p.GoogleReportError, &p.GoogleRefundReport, &p.Note,
			&p.CreatedAt, &p.SettledAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetPayment returns one payment row.
func GetPayment(ctx context.Context, q db.Querier, id int64) (PaymentRow, error) {
	list, err := q.Query(ctx, `SELECT `+paymentRowCols+` FROM payments p JOIN users u ON u.id = p.user_id WHERE p.id = $1`, id)
	if err != nil {
		return PaymentRow{}, err
	}
	defer list.Close()
	if !list.Next() {
		if err := list.Err(); err != nil {
			return PaymentRow{}, err
		}
		return PaymentRow{}, ErrNotFound
	}
	var p PaymentRow
	err = list.Scan(&p.ID, &p.PublicID, &p.Reference, &p.UserID, &p.Email, &p.Provider, &p.Status, &p.PackCredits,
		&p.Currency, &p.ExpectedKobo, &p.PaidKobo, &p.ProviderFeeKobo, &p.GoogleFeeKobo, &p.PaidUSD4, &p.FeesUSD4,
		&p.PlayCurrency, &p.PlayTotalMicros, &p.CreditsGranted, &p.ProviderRef,
		&p.HasBillingToken, &p.GoogleReportedAt, &p.GoogleReportError, &p.GoogleRefundReport, &p.Note,
		&p.CreatedAt, &p.SettledAt)
	return p, err
}

// UserDetail is a customer with recent ledger, orders and payments.
type UserDetail struct {
	UserRow
	Ledger   []ledger.Entry `json:"ledger"`
	Orders   []OrderRow     `json:"orders"`
	Payments []PaymentRow   `json:"payments"`
}

// GetUser returns a customer and their recent activity.
func GetUser(ctx context.Context, q db.Querier, id int64) (UserDetail, error) {
	u, err := scanUser(q.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return UserDetail{}, ErrNotFound
	}
	if err != nil {
		return UserDetail{}, fmt.Errorf("admin: get user: %w", err)
	}
	d := UserDetail{UserRow: u}
	if d.Ledger, err = ledger.History(ctx, q, id, 0, 100); err != nil {
		return d, err
	}
	if d.Ledger == nil {
		d.Ledger = []ledger.Entry{}
	}
	if d.Orders, err = ListOrders(ctx, q, OrderFilter{UserID: id, Limit: 20}); err != nil {
		return d, err
	}
	if d.Payments, err = ListPayments(ctx, q, PaymentFilter{UserID: id, Limit: 20}); err != nil {
		return d, err
	}
	return d, nil
}

// Adjust adds (or removes) credits by hand; a reason is required. Removing
// more than the balance gives ledger.ErrInsufficient.
func Adjust(ctx context.Context, tx pgx.Tx, userID, adminID int64, credits money.Credits, reason string) (money.Credits, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" || credits == 0 {
		return 0, fmt.Errorf("%w: credits (not 0) and a reason are required", ErrBadRequest)
	}
	aid := adminID
	bal, err := ledger.Post(ctx, tx, ledger.Entry{UserID: userID, Kind: ledger.KindAdjustment, Amount: credits, AdminID: &aid, Reason: reason})
	if errors.Is(err, ledger.ErrUnknownUser) {
		return 0, ErrNotFound
	}
	return bal, err
}

// SetBlocked blocks or unblocks a customer; blocking also signs them out.
func SetBlocked(ctx context.Context, tx pgx.Tx, userID int64, blocked bool) error {
	tag, err := tx.Exec(ctx, `UPDATE users SET blocked_at = CASE WHEN $2 THEN COALESCE(blocked_at, now()) END WHERE id = $1`, userID, blocked)
	if err != nil {
		return fmt.Errorf("admin: block: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if blocked {
		if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, userID); err != nil {
			return fmt.Errorf("admin: revoke sessions: %w", err)
		}
	}
	return nil
}
