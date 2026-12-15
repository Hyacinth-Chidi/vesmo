// Package notify delivers customer notifications (SMS code arrived) and owner
// alerts. The Log* implementations are stand-ins until push and real alert
// channels exist.
package notify

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Notifier tells a customer that an SMS arrived for their order. code is empty
// when 5SIM extracted none; text is the full SMS.
type Notifier interface {
	CodeReceived(ctx context.Context, userID int64, orderPublicID uuid.UUID, code, text string) error
}

// Alerter sends an urgent message to the owner. Implementations de-dupe the
// same key within AlertWindow so a persistent fault does not flood the owner.
type Alerter interface {
	Alert(ctx context.Context, key, message string) error
}

// AlertWindow is how long LogAlerter suppresses a repeated alert in the logs.
const AlertWindow = 30 * time.Minute

// EmailEvery is how often the owner is emailed about one kind of alert (one
// key) at most: the first time, then a daily reminder while it lasts.
// Resolving an alert that comes straight back does not restart the count.
const EmailEvery = 24 * time.Hour

// LogNotifier logs that a code arrived. It deliberately does not log the code
// or the SMS text: they are the customer's secrets.
type LogNotifier struct{ Log *slog.Logger }

func (n LogNotifier) CodeReceived(ctx context.Context, userID int64, orderPublicID uuid.UUID, code, text string) error {
	logger(n.Log).InfoContext(ctx, "notify: code received (log notifier)",
		"user", userID, "order", orderPublicID.String(), "has_code", code != "", "text_len", len(text))
	return nil
}

// LogAlerter logs owner alerts at error level, de-duping each key within
// AlertWindow. Use it by pointer; the zero value is ready to use.
type LogAlerter struct {
	Log *slog.Logger
	Now func() time.Time // optional; time.Now when nil

	mu   sync.Mutex
	last map[string]time.Time // key → time it was last logged
}

func (a *LogAlerter) Alert(ctx context.Context, key, message string) error {
	now := time.Now()
	if a.Now != nil {
		now = a.Now()
	}
	a.mu.Lock()
	if t, ok := a.last[key]; ok && now.Sub(t) < AlertWindow {
		a.mu.Unlock()
		return nil
	}
	if a.last == nil {
		a.last = map[string]time.Time{}
	}
	a.last[key] = now
	a.mu.Unlock()
	logger(a.Log).ErrorContext(ctx, "ALERT", "key", key, "message", message)
	return nil
}

func logger(l *slog.Logger) *slog.Logger {
	if l == nil {
		return slog.Default()
	}
	return l
}
