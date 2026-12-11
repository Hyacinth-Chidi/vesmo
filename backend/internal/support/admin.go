package support

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"vesmo/internal/db"
)

// AdminRow is one conversation in the admin inbox.
type AdminRow struct {
	ID            uuid.UUID `json:"id"`
	Topic         string    `json:"topic"`
	Status        string    `json:"status"`
	UserID        int64     `json:"user_id"`
	Email         string    `json:"email"`
	Preview       string    `json:"preview"`
	LastAuthor    string    `json:"last_author"`
	LastMessageAt time.Time `json:"last_message_at"`
	CreatedAt     time.Time `json:"created_at"`
}

// AdminMessage is a message as the admin panel sees it.
type AdminMessage struct {
	Message
	AdminID *int64 `json:"admin_id"`
}

// AdminDetail is one conversation with its customer and number.
type AdminDetail struct {
	ID        uuid.UUID      `json:"id"`
	Topic     string         `json:"topic"`
	Status    string         `json:"status"`
	CreatedAt time.Time      `json:"created_at"`
	Messages  []AdminMessage `json:"messages"`
	Customer  struct {
		ID      int64  `json:"id"`
		Email   string `json:"email"`
		Name    string `json:"name"`
		Balance int64  `json:"balance"`
	} `json:"customer"`
	Order *struct {
		ID       int64     `json:"id"`
		PublicID uuid.UUID `json:"public_id"`
		Service  string    `json:"service"`
		Country  string    `json:"country"`
		Status   string    `json:"status"`
		Credits  int64     `json:"credits"`
		Phone    string    `json:"phone"`
	} `json:"order"`
}

var statuses = map[string]bool{"open": true, "answered": true, "closed": true}

// AdminList returns conversations with the given status ("" for all), most
// recently active first.
func (s *Store) AdminList(ctx context.Context, status string, limit int) ([]AdminRow, error) {
	if status != "" && !statuses[status] {
		return nil, ErrInvalid
	}
	rows, err := s.DB.Query(ctx, `SELECT t.public_id, t.topic, t.status, t.user_id, u.email, m.body, m.author, m.created_at, t.created_at
		FROM support_threads t JOIN users u ON u.id=t.user_id
		JOIN LATERAL (SELECT body, author, created_at FROM support_messages WHERE thread_id=t.id ORDER BY id DESC LIMIT 1) m ON true
		WHERE ($1 = '' OR t.status = $1) ORDER BY t.updated_at DESC LIMIT $2`, status, limit)
	if err != nil {
		return nil, fmt.Errorf("support: admin list: %w", err)
	}
	defer rows.Close()
	out := []AdminRow{}
	for rows.Next() {
		var r AdminRow
		if err := rows.Scan(&r.ID, &r.Topic, &r.Status, &r.UserID, &r.Email, &r.Preview, &r.LastAuthor, &r.LastMessageAt, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.Preview = preview(r.Preview)
		out = append(out, r)
	}
	return out, rows.Err()
}

// Counts returns how many conversations are in each status.
func (s *Store) Counts(ctx context.Context) (map[string]int, error) {
	out := map[string]int{"open": 0, "answered": 0, "closed": 0}
	rows, err := s.DB.Query(ctx, `SELECT status, count(*) FROM support_threads GROUP BY status`)
	if err != nil {
		return nil, fmt.Errorf("support: counts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		out[st] = n
	}
	return out, rows.Err()
}

func (s *Store) threadID(ctx context.Context, q db.Querier, id uuid.UUID) (int64, error) {
	var tid int64
	err := q.QueryRow(ctx, `SELECT id FROM support_threads WHERE public_id=$1`, id).Scan(&tid)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	return tid, err
}

// AdminGet returns a conversation with its messages, customer and number.
func (s *Store) AdminGet(ctx context.Context, id uuid.UUID) (AdminDetail, error) {
	var d AdminDetail
	var (
		tid                 int64
		oid                 *int64
		opub                *uuid.UUID
		svc, country, ostat *string
		credits             *int64
		phone               *string
	)
	err := s.DB.QueryRow(ctx, `SELECT t.id, t.public_id, t.topic, t.status, t.created_at, u.id, u.email, u.name, u.balance,
			o.id, o.public_id, o.product, o.country, o.status, o.credits, o.phone
		FROM support_threads t JOIN users u ON u.id=t.user_id LEFT JOIN orders o ON o.id=t.order_id WHERE t.public_id=$1`, id).
		Scan(&tid, &d.ID, &d.Topic, &d.Status, &d.CreatedAt, &d.Customer.ID, &d.Customer.Email, &d.Customer.Name, &d.Customer.Balance,
			&oid, &opub, &svc, &country, &ostat, &credits, &phone)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, ErrNotFound
	}
	if err != nil {
		return d, fmt.Errorf("support: admin get: %w", err)
	}
	if oid != nil {
		d.Order = &struct {
			ID       int64     `json:"id"`
			PublicID uuid.UUID `json:"public_id"`
			Service  string    `json:"service"`
			Country  string    `json:"country"`
			Status   string    `json:"status"`
			Credits  int64     `json:"credits"`
			Phone    string    `json:"phone"`
		}{ID: *oid, PublicID: *opub, Service: *svc, Country: *country, Status: *ostat, Credits: *credits}
		if phone != nil {
			d.Order.Phone = *phone
		}
	}
	rows, err := s.DB.Query(ctx, `SELECT id, author, body, created_at, admin_id FROM support_messages WHERE thread_id=$1 ORDER BY id`, tid)
	if err != nil {
		return d, fmt.Errorf("support: admin messages: %w", err)
	}
	defer rows.Close()
	d.Messages = []AdminMessage{}
	for rows.Next() {
		var m AdminMessage
		if err := rows.Scan(&m.ID, &m.Author, &m.Body, &m.At, &m.AdminID); err != nil {
			return d, err
		}
		d.Messages = append(d.Messages, m)
	}
	return d, rows.Err()
}

// AdminReply adds a support message, marks the conversation answered and
// unread for the customer, and emails the customer.
func (s *Store) AdminReply(ctx context.Context, adminID int64, id uuid.UUID, body string) (Message, error) {
	body, err := cleanBody(body)
	if err != nil {
		return Message{}, err
	}
	var (
		m           = Message{Author: "support", Body: body}
		email, name string
		deleted     bool
	)
	err = db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		tid, err := s.threadID(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `UPDATE support_threads t SET status='answered', customer_unread=true, updated_at=now()
			FROM users u WHERE t.id=$1 AND u.id=t.user_id RETURNING u.email, u.name, u.deleted_at IS NOT NULL`, tid).
			Scan(&email, &name, &deleted); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO support_messages (thread_id, author, admin_id, body) VALUES ($1, 'support', $2, $3) RETURNING id, created_at`,
			tid, adminID, body).Scan(&m.ID, &m.At)
	})
	if err != nil {
		return Message{}, err
	}
	if !deleted {
		hello := "Hi,"
		if n := strings.TrimSpace(name); n != "" {
			hello = "Hi " + n + ","
		}
		s.send(ctx, email, "Vesmo support replied",
			fmt.Sprintf("%s\n\nVesmo support replied to your message:\n\n%s\n\nTo answer, open Vesmo, then Account, then Help and support.", hello, body))
	}
	return m, nil
}

// SetStatus closes ("closed") or reopens ("open") a conversation.
func (s *Store) SetStatus(ctx context.Context, id uuid.UUID, status string) error {
	if status != "closed" && status != "open" {
		return ErrInvalid
	}
	tag, err := s.DB.Exec(ctx, `UPDATE support_threads SET status=$2, updated_at=now() WHERE public_id=$1`, id, status)
	if err != nil {
		return fmt.Errorf("support: set status: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
