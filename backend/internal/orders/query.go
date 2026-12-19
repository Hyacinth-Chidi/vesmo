package orders

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"vesmo/internal/db"
)

const (
	defaultListLimit = 20
	maxListLimit     = 100
)

// countryISOCol is the order's two-letter country code from the catalogue
// ("" when its country isn't listed there). It reads the orders row by table
// name, so it works in SELECT … FROM orders and in INSERT … RETURNING.
const countryISOCol = `COALESCE((SELECT c.iso FROM countries c WHERE c.slug = orders.country), '')`

const orderCols = `id, public_id, user_id, product, country, status, credits, COALESCE(phone, ''),
	expires_at, needs_review, created_at, ` + countryISOCol

func scanOrder(row pgx.Row) (Order, error) {
	var o Order
	err := row.Scan(&o.ID, &o.PublicID, &o.UserID, &o.Product, &o.Country, &o.Status, &o.Credits, &o.Phone,
		&o.ExpiresAt, &o.NeedsReview, &o.CreatedAt, &o.CountryISO)
	o.SMS = []SMS{}
	return o, err
}

// getOrder loads one order matching where (a constant SQL predicate) with its
// SMS. It returns ErrNotFound when there is none.
func getOrder(ctx context.Context, q db.Querier, where string, args ...any) (Order, error) {
	o, err := scanOrder(q.QueryRow(ctx, `SELECT `+orderCols+` FROM orders WHERE `+where, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrNotFound
	}
	if err != nil {
		return Order{}, fmt.Errorf("orders: get: %w", err)
	}
	list := []Order{o}
	if err := loadSMS(ctx, q, list); err != nil {
		return Order{}, err
	}
	return list[0], nil
}

// loadSMS fills the SMS of each order, oldest first.
func loadSMS(ctx context.Context, q db.Querier, list []Order) error {
	if len(list) == 0 {
		return nil
	}
	idx := make(map[int64]int, len(list))
	ids := make([]int64, len(list))
	for i, o := range list {
		idx[o.ID], ids[i] = i, o.ID
	}
	rows, err := q.Query(ctx, `
		SELECT order_id, COALESCE(sender, ''), text, COALESCE(code, ''), received_at
		  FROM order_sms WHERE order_id = ANY($1) ORDER BY received_at, id`, ids)
	if err != nil {
		return fmt.Errorf("orders: sms: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var m SMS
		if err := rows.Scan(&id, &m.Sender, &m.Text, &m.Code, &m.ReceivedAt); err != nil {
			return fmt.Errorf("orders: sms scan: %w", err)
		}
		i := idx[id]
		list[i].SMS = append(list[i].SMS, m)
	}
	return rows.Err()
}

// Get returns the customer's order by public id, or ErrNotFound (also when the
// order belongs to someone else).
func (s *Service) Get(ctx context.Context, userID int64, publicID uuid.UUID) (Order, error) {
	return getOrder(ctx, s.DB, `user_id = $1 AND public_id = $2`, userID, publicID)
}

// List returns the customer's orders newest first. activeOnly keeps CREATED
// and ACTIVE orders; beforeID > 0 pages to orders older than that id; limit is
// clamped to 1..100 (default 20).
func (s *Service) List(ctx context.Context, userID int64, activeOnly bool, beforeID int64, limit int) ([]Order, error) {
	if limit <= 0 {
		limit = defaultListLimit
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}
	rows, err := s.DB.Query(ctx, `SELECT `+orderCols+` FROM orders
		WHERE user_id = $1
		  AND (NOT $2::boolean OR status IN ('CREATED','ACTIVE'))
		  AND ($3::bigint = 0 OR id < $3::bigint)
		ORDER BY id DESC LIMIT $4`, userID, activeOnly, beforeID, limit)
	if err != nil {
		return nil, fmt.Errorf("orders: list: %w", err)
	}
	defer rows.Close()
	out := []Order{}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, fmt.Errorf("orders: list scan: %w", err)
		}
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("orders: list: %w", err)
	}
	rows.Close()
	if err := loadSMS(ctx, s.DB, out); err != nil {
		return nil, err
	}
	return out, nil
}
