package notify_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"vesmo/internal/notify"
)

func TestLogAlerterDedupesWithin30Min(t *testing.T) {
	var buf bytes.Buffer
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	a := &notify.LogAlerter{Log: slog.New(slog.NewTextHandler(&buf, nil)), Now: func() time.Time { return now }}
	ctx := context.Background()

	count := func() int { return strings.Count(buf.String(), "key=fivesim-balance") }

	if err := a.Alert(ctx, "fivesim-balance", "empty"); err != nil {
		t.Fatal(err)
	}
	now = now.Add(29 * time.Minute)
	_ = a.Alert(ctx, "fivesim-balance", "still empty")
	if count() != 1 {
		t.Fatalf("alerts logged = %d, want 1 (deduped)\n%s", count(), buf.String())
	}
	// a different key is not deduped
	_ = a.Alert(ctx, "fivesim-key", "bad key")
	if !strings.Contains(buf.String(), "key=fivesim-key") {
		t.Fatalf("other key suppressed:\n%s", buf.String())
	}
	// 30 minutes after the last logged alert, it fires again
	now = now.Add(1 * time.Minute)
	_ = a.Alert(ctx, "fivesim-balance", "empty again")
	if count() != 2 {
		t.Fatalf("alerts logged = %d, want 2\n%s", count(), buf.String())
	}
}

func TestLogAlerterZeroValueUsable(t *testing.T) {
	var a notify.LogAlerter
	if err := a.Alert(context.Background(), "k", "m"); err != nil {
		t.Fatal(err)
	}
}

func TestLogNotifierDoesNotLogCode(t *testing.T) {
	var buf bytes.Buffer
	n := notify.LogNotifier{Log: slog.New(slog.NewTextHandler(&buf, nil))}
	if err := n.CodeReceived(context.Background(), 7, uuid.New(), "093631", "Your code is 093631"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "093631") {
		t.Fatalf("code leaked into logs: %s", buf.String())
	}
	if !strings.Contains(buf.String(), "user=7") {
		t.Fatalf("missing user: %s", buf.String())
	}
}
