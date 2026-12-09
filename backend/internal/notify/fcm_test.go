package notify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"vesmo/internal/dbtest"
	"vesmo/internal/secrets"
)

const fcmCreds = `{"type":"service_account","project_id":"vesmo-test","client_email":"x@vesmo-test.iam.gserviceaccount.com","private_key":"k"}`

type fcmHit struct {
	path string
	msg  map[string]any
}

type fcmFake struct {
	mu    sync.Mutex
	hits  []fcmHit
	srv   *httptest.Server
	unreg map[string]bool // tokens answered with 404 UNREGISTERED
}

func newFCMFake(t *testing.T) *fcmFake {
	f := &fcmFake{unreg: map[string]bool{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Message map[string]any `json:"message"`
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &req)
		f.mu.Lock()
		f.hits = append(f.hits, fcmHit{r.URL.Path, req.Message})
		tok, _ := req.Message["token"].(string)
		bad := f.unreg[tok]
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if bad {
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"error":{"code":404,"message":"Requested entity was not found.","status":"NOT_FOUND","details":[{"errorCode":"UNREGISTERED"}]}}`))
			return
		}
		_, _ = w.Write([]byte(`{"name":"projects/vesmo-test/messages/1"}`))
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func fcmSetup(t *testing.T, creds string) (*FCMNotifier, *fcmFake, *pgxpool.Pool, int64) {
	t.Helper()
	pool := dbtest.New(t)
	ctx := context.Background()
	var uid int64
	if err := pool.QueryRow(ctx, `INSERT INTO users (email) VALUES ('a@x.com') RETURNING id`).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO push_tokens (token, user_id) VALUES ('tokA', $1), ('tokB', $1)`, uid); err != nil {
		t.Fatal(err)
	}
	f := newFCMFake(t)
	n := &FCMNotifier{DB: pool, Endpoint: f.srv.URL + "/", Creds: func(context.Context) (string, error) {
		if creds == "" {
			return "", secrets.ErrNotSet
		}
		return creds, nil
	}}
	return n, f, pool, uid
}

func TestFCMSendsToEachToken(t *testing.T) {
	n, f, _, uid := fcmSetup(t, fcmCreds)
	order := uuid.New()
	if err := n.Send(context.Background(), uid, order, "123456", "Your code is 123456"); err != nil {
		t.Fatal(err)
	}
	if len(f.hits) != 2 {
		t.Fatalf("hits = %d", len(f.hits))
	}
	h := f.hits[0]
	notif, _ := h.msg["notification"].(map[string]any)
	data, _ := h.msg["data"].(map[string]any)
	android, _ := h.msg["android"].(map[string]any)
	an, _ := android["notification"].(map[string]any)
	if h.path != "/v1/projects/vesmo-test/messages:send" || notif["title"] != "Your code: 123456" ||
		data["order_id"] != order.String() || data["type"] != "sms" || android["priority"] != "high" || an["channelId"] != "codes" {
		t.Fatalf("hit = %+v", h)
	}
}

func TestFCMNoCodeUsesText(t *testing.T) {
	n, f, _, uid := fcmSetup(t, fcmCreds)
	text := strings.Repeat("é", 150)
	if err := n.Send(context.Background(), uid, uuid.New(), "", text); err != nil {
		t.Fatal(err)
	}
	notif, _ := f.hits[0].msg["notification"].(map[string]any)
	body, _ := notif["body"].(string)
	if notif["title"] != "SMS received" || utf8.RuneCountInString(body) != 100 {
		t.Fatalf("notification = %v (body runes %d)", notif, utf8.RuneCountInString(body))
	}
}

func TestFCMDeletesUnregisteredToken(t *testing.T) {
	n, f, pool, uid := fcmSetup(t, fcmCreds)
	f.unreg["tokA"] = true
	_ = n.Send(context.Background(), uid, uuid.New(), "1", "t")
	var toks []string
	rows, _ := pool.Query(context.Background(), `SELECT token FROM push_tokens ORDER BY token`)
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		toks = append(toks, s)
	}
	rows.Close()
	if len(toks) != 1 || toks[0] != "tokB" {
		t.Fatalf("tokens = %v", toks)
	}
}

func TestFCMNotConfiguredIsNoop(t *testing.T) {
	n, f, _, uid := fcmSetup(t, "")
	if err := n.Send(context.Background(), uid, uuid.New(), "1", "t"); err != nil {
		t.Fatal(err)
	}
	if len(f.hits) != 0 {
		t.Fatal("sent without credentials")
	}
}

func TestFCMCodeReceivedIsAsync(t *testing.T) {
	n, f, _, uid := fcmSetup(t, fcmCreds)
	if err := n.CodeReceived(context.Background(), uid, uuid.New(), "1", "t"); err != nil {
		t.Fatal(err)
	}
	n.Wait()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.hits) != 2 {
		t.Fatalf("hits = %d", len(f.hits))
	}
}
