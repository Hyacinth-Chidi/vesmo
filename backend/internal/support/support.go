// Package support stores help-and-support conversations between customers
// and Vesmo, answered from the admin panel, and emails each side when the
// other writes.
package support

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vesmo/internal/db"
	"vesmo/internal/mail"
)

const (
	MaxBody       = 4000 // characters per message
	MaxOpen       = 5    // conversations not yet closed, per customer
	MaxPerHour    = 20   // customer messages per hour (new conversations included)
	maxNoteBytes  = 1000 // order problem note, as orders.ReportProblem keeps it
	previewLength = 140
)

var (
	ErrNotFound    = errors.New("support: not found")
	ErrInvalid     = errors.New("support: invalid message")
	ErrTooManyOpen = errors.New("support: too many open conversations")
	ErrRateLimited = errors.New("support: too many messages")
)

// Topics customers can pick, with the words used in emails.
var Topics = map[string]string{
	"number":  "a number or code",
	"payment": "payment or vCredits",
	"account": "their account",
	"other":   "something else",
}

type OrderRef struct {
	ID      uuid.UUID `json:"id"`
	Service string    `json:"service"`
	Country string    `json:"country"`
	Status  string    `json:"status"`
}

type Message struct {
	ID     int64     `json:"id"`
	Author string    `json:"author"`
	Body   string    `json:"body"`
	At     time.Time `json:"at"`
}

type Thread struct {
	ID          uuid.UUID `json:"id"`
	Topic       string    `json:"topic"`
	Status      string    `json:"status"`
	Order       *OrderRef `json:"order"`
	Unread      bool      `json:"unread"`
	LastMessage *Message  `json:"last_message,omitempty"`
	Messages    []Message `json:"messages,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Store reads and writes conversations. Mail may be nil (no emails).
type Store struct {
	DB   *pgxpool.Pool
	Mail mail.Mailer
	Log  *slog.Logger
}

func (s *Store) log() *slog.Logger {
	if s.Log == nil {
		return slog.Default()
	}
	return s.Log
}

func cleanBody(b string) (string, error) {
	b = strings.TrimSpace(b)
	if b == "" || utf8.RuneCountInString(b) > MaxBody {
		return "", ErrInvalid
	}
	return b, nil
}

func preview(b string) string {
	b = strings.Join(strings.Fields(b), " ")
	if utf8.RuneCountInString(b) <= previewLength {
		return b
	}
	r := []rune(b)
	return string(r[:previewLength-1]) + "…"
}

func truncateBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

const threadCols = `t.id, t.public_id, t.topic, t.status, t.customer_unread, t.created_at, t.updated_at,
	o.public_id, o.product, o.country, o.status`

func scanThread(row pgx.Row) (int64, Thread, error) {
	var (
		id                  int64
		t                   Thread
		oid                 *uuid.UUID
		svc, country, ostat *string
	)
	err := row.Scan(&id, &t.ID, &t.Topic, &t.Status, &t.Unread, &t.CreatedAt, &t.UpdatedAt, &oid, &svc, &country, &ostat)
	if err != nil {
		return 0, t, err
	}
	if oid != nil {
		t.Order = &OrderRef{ID: *oid, Service: *svc, Country: *country, Status: *ostat}
	}
	return id, t, nil
}

func (s *Store) messages(ctx context.Context, q db.Querier, threadID int64) ([]Message, error) {
	rows, err := q.Query(ctx, `SELECT id, author, body, created_at FROM support_messages WHERE thread_id=$1 ORDER BY id`, threadID)
	if err != nil {
		return nil, fmt.Errorf("support: messages: %w", err)
	}
	defer rows.Close()
	out := []Message{}
	for rows.Next() {
		var m Message
		if err := rows.Scan(&m.ID, &m.Author, &m.Body, &m.At); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) checkRate(ctx context.Context, q db.Querier, userID int64) error {
	var n int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM support_messages m JOIN support_threads t ON t.id=m.thread_id
		WHERE t.user_id=$1 AND m.author='customer' AND m.created_at > now() - interval '1 hour'`, userID).Scan(&n); err != nil {
		return fmt.Errorf("support: rate: %w", err)
	}
	if n >= MaxPerHour {
		return ErrRateLimited
	}
	return nil
}

// Create opens a conversation. An order, if given, must be the customer's;
// a completed one is also flagged for review with the message as its note.
func (s *Store) Create(ctx context.Context, userID int64, topic string, orderID *uuid.UUID, body string) (Thread, error) {
	if _, ok := Topics[topic]; !ok {
		return Thread{}, ErrInvalid
	}
	body, err := cleanBody(body)
	if err != nil {
		return Thread{}, err
	}
	var threadID int64
	err = db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		if err := s.checkRate(ctx, tx, userID); err != nil {
			return err
		}
		var open int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM support_threads WHERE user_id=$1 AND status <> 'closed'`, userID).Scan(&open); err != nil {
			return fmt.Errorf("support: count open: %w", err)
		}
		if open >= MaxOpen {
			return ErrTooManyOpen
		}
		var order *int64
		if orderID != nil {
			var (
				id     int64
				status string
			)
			err := tx.QueryRow(ctx, `SELECT id, status FROM orders WHERE public_id=$1 AND user_id=$2`, *orderID, userID).Scan(&id, &status)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return fmt.Errorf("support: order: %w", err)
			}
			order = &id
			if status == "COMPLETED" {
				if _, err := tx.Exec(ctx, `UPDATE orders SET needs_review = true, problem_note = $2, updated_at = now() WHERE id = $1`,
					id, truncateBytes(body, maxNoteBytes)); err != nil {
					return fmt.Errorf("support: flag order: %w", err)
				}
			}
		}
		if err := tx.QueryRow(ctx, `INSERT INTO support_threads (user_id, topic, order_id) VALUES ($1, $2, $3) RETURNING id`,
			userID, topic, order).Scan(&threadID); err != nil {
			return fmt.Errorf("support: insert thread: %w", err)
		}
		_, err := tx.Exec(ctx, `INSERT INTO support_messages (thread_id, author, body) VALUES ($1, 'customer', $2)`, threadID, body)
		return err
	})
	if err != nil {
		return Thread{}, err
	}
	t, err := s.byID(ctx, threadID)
	if err != nil {
		return Thread{}, err
	}
	s.emailOwner(ctx, userID, topic, body, true)
	return t, nil
}

func (s *Store) byID(ctx context.Context, threadID int64) (Thread, error) {
	_, t, err := scanThread(s.DB.QueryRow(ctx, `SELECT `+threadCols+` FROM support_threads t LEFT JOIN orders o ON o.id=t.order_id WHERE t.id=$1`, threadID))
	if err != nil {
		return Thread{}, fmt.Errorf("support: load thread: %w", err)
	}
	if t.Messages, err = s.messages(ctx, s.DB, threadID); err != nil {
		return Thread{}, err
	}
	return t, nil
}

// List returns the customer's conversations, most recent first, each with its last message.
func (s *Store) List(ctx context.Context, userID int64) ([]Thread, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+threadCols+`, m.id, m.author, m.body, m.created_at
		FROM support_threads t LEFT JOIN orders o ON o.id=t.order_id
		LEFT JOIN LATERAL (SELECT id, author, body, created_at FROM support_messages WHERE thread_id=t.id ORDER BY id DESC LIMIT 1) m ON true
		WHERE t.user_id=$1 ORDER BY t.updated_at DESC LIMIT 100`, userID)
	if err != nil {
		return nil, fmt.Errorf("support: list: %w", err)
	}
	defer rows.Close()
	out := []Thread{}
	for rows.Next() {
		var (
			t                   Thread
			tid                 int64
			oid                 *uuid.UUID
			svc, country, ostat *string
			mid                 *int64
			author, body        *string
			at                  *time.Time
		)
		if err := rows.Scan(&tid, &t.ID, &t.Topic, &t.Status, &t.Unread, &t.CreatedAt, &t.UpdatedAt, &oid, &svc, &country, &ostat,
			&mid, &author, &body, &at); err != nil {
			return nil, err
		}
		if oid != nil {
			t.Order = &OrderRef{ID: *oid, Service: *svc, Country: *country, Status: *ostat}
		}
		if mid != nil {
			t.LastMessage = &Message{ID: *mid, Author: *author, Body: preview(*body), At: *at}
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) ownThread(ctx context.Context, q db.Querier, userID int64, id uuid.UUID) (int64, error) {
	var tid int64
	err := q.QueryRow(ctx, `SELECT id FROM support_threads WHERE public_id=$1 AND user_id=$2`, id, userID).Scan(&tid)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	return tid, err
}

// Get returns one of the customer's conversations and marks replies as seen.
func (s *Store) Get(ctx context.Context, userID int64, id uuid.UUID) (Thread, error) {
	tid, err := s.ownThread(ctx, s.DB, userID, id)
	if err != nil {
		return Thread{}, err
	}
	if _, err := s.DB.Exec(ctx, `UPDATE support_threads SET customer_unread=false WHERE id=$1 AND customer_unread`, tid); err != nil {
		return Thread{}, fmt.Errorf("support: mark seen: %w", err)
	}
	return s.byID(ctx, tid)
}

// Reply adds a customer message; it (re)opens the conversation for support.
func (s *Store) Reply(ctx context.Context, userID int64, id uuid.UUID, body string) (Message, error) {
	body, err := cleanBody(body)
	if err != nil {
		return Message{}, err
	}
	var (
		m     = Message{Author: "customer", Body: body}
		topic string
	)
	err = db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		tid, err := s.ownThread(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if err := s.checkRate(ctx, tx, userID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `UPDATE support_threads SET status='open', customer_unread=false, updated_at=now() WHERE id=$1 RETURNING topic`, tid).Scan(&topic); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO support_messages (thread_id, author, body) VALUES ($1, 'customer', $2) RETURNING id, created_at`,
			tid, body).Scan(&m.ID, &m.At)
	})
	if err != nil {
		return Message{}, err
	}
	s.emailOwner(ctx, userID, topic, body, false)
	return m, nil
}

// Unread counts the customer's conversations with a reply they haven't seen.
func (s *Store) Unread(ctx context.Context, userID int64) (int, error) {
	var n int
	err := s.DB.QueryRow(ctx, `SELECT count(*) FROM support_threads WHERE user_id=$1 AND customer_unread`, userID).Scan(&n)
	return n, err
}

func (s *Store) send(ctx context.Context, to, subject, body string) {
	if s.Mail == nil || to == "" {
		return
	}
	mctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	if err := s.Mail.Send(mctx, to, subject, body); err != nil {
		s.log().WarnContext(ctx, "support: email failed", "err", err)
	}
}

func (s *Store) emailOwner(ctx context.Context, userID int64, topic, body string, isNew bool) {
	var owner, customer string
	if err := s.DB.QueryRow(ctx, `SELECT (SELECT owner_alert_email FROM settings WHERE id=1), email FROM users WHERE id=$1`, userID).
		Scan(&owner, &customer); err != nil {
		s.log().WarnContext(ctx, "support: owner email lookup", "err", err)
		return
	}
	subject := "Support: " + customer + " wrote again"
	if isNew {
		subject = "Support: new message about " + Topics[topic]
	}
	s.send(ctx, owner, subject, fmt.Sprintf("%s wrote about %s:\n\n%s\n\nAnswer it in the admin panel under Support.", customer, Topics[topic], body))
}
