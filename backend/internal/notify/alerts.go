package notify

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"vesmo/internal/db"
	"vesmo/internal/mail"
)

// DBAlerter stores owner alerts (shown in the admin dashboard) and emails the
// owner at most once per key per EmailEvery, open or recently resolved.
type DBAlerter struct {
	DB         *pgxpool.Pool
	Mail       mail.Mailer
	OwnerEmail func(context.Context) (string, error)
	Now        func() time.Time // optional
	Log        *slog.Logger     // optional
}

var _ Alerter = (*DBAlerter)(nil)

func (a *DBAlerter) now() time.Time {
	if a.Now == nil {
		return time.Now()
	}
	return a.Now()
}

// Alert implements Alerter. Storage or email failures are logged, never
// returned: an alert must not break the caller.
func (a *DBAlerter) Alert(ctx context.Context, key, message string) error {
	log := logger(a.Log)
	log.ErrorContext(ctx, "ALERT", "key", key, "message", message)
	now := a.now()
	var id int64
	err := a.DB.QueryRow(ctx, `
		INSERT INTO alerts (key, message, first_at, last_at) VALUES ($1, $2, $3, $3)
		ON CONFLICT (key) WHERE resolved_at IS NULL
		DO UPDATE SET count = alerts.count + 1, last_at = EXCLUDED.last_at, message = EXCLUDED.message
		RETURNING id`, key, message, now).Scan(&id)
	if err != nil {
		log.ErrorContext(ctx, "notify: store alert", "key", key, "err", err)
		return nil
	}
	// Claim the email slot so concurrent alerts send one message, and skip it
	// when this key (this alert, or one resolved since) emailed within a day.
	var prev *time.Time
	err = a.DB.QueryRow(ctx, `
		WITH old AS (SELECT emailed_at FROM alerts WHERE id = $1 FOR UPDATE),
		     prior AS (SELECT max(emailed_at) AS at FROM alerts WHERE key = $4 AND id <> $1)
		UPDATE alerts SET emailed_at = $2 FROM old, prior
		 WHERE alerts.id = $1 AND (old.emailed_at IS NULL OR old.emailed_at <= $3)
		   AND (prior.at IS NULL OR prior.at <= $3)
		RETURNING old.emailed_at`, id, now, now.Add(-EmailEvery), key).Scan(&prev)
	if err != nil { // no row: emailed recently
		return nil
	}
	to := ""
	if a.OwnerEmail != nil {
		if to, err = a.OwnerEmail(ctx); err != nil {
			log.ErrorContext(ctx, "notify: owner email setting", "err", err)
		}
	}
	if to == "" || a.Mail == nil {
		log.WarnContext(ctx, "notify: no owner alert email set; alert stored only", "key", key)
		a.unclaim(ctx, id, prev)
		return nil
	}
	body := fmt.Sprintf("%s\n\nAlert: %s\nTime: %s\n\nOpen the Vesmo admin dashboard to review and resolve it.",
		message, key, now.UTC().Format(time.RFC1123))
	if err := a.Mail.Send(ctx, to, "Vesmo alert: "+key, body); err != nil {
		log.ErrorContext(ctx, "notify: email alert", "key", key, "err", err)
		a.unclaim(ctx, id, prev)
	}
	return nil
}

// unclaim restores emailed_at so the next alert tries the email again.
func (a *DBAlerter) unclaim(ctx context.Context, id int64, prev *time.Time) {
	if _, err := a.DB.Exec(ctx, `UPDATE alerts SET emailed_at = $2 WHERE id = $1`, id, prev); err != nil {
		logger(a.Log).ErrorContext(ctx, "notify: unclaim alert email", "err", err)
	}
}

// ResolveKey closes the open alert with key, if any: the fault is gone (the
// 5SIM balance was topped up, say).
func ResolveKey(ctx context.Context, q db.Querier, key string) error {
	if _, err := q.Exec(ctx, `UPDATE alerts SET resolved_at = now() WHERE key = $1 AND resolved_at IS NULL`, key); err != nil {
		return fmt.Errorf("notify: resolve %s: %w", key, err)
	}
	return nil
}

// ResolveAlert closes an open alert; the same key later opens a new one.
func ResolveAlert(ctx context.Context, q db.Querier, id int64) error {
	if _, err := q.Exec(ctx, `UPDATE alerts SET resolved_at = now() WHERE id = $1 AND resolved_at IS NULL`, id); err != nil {
		return fmt.Errorf("notify: resolve alert: %w", err)
	}
	return nil
}
