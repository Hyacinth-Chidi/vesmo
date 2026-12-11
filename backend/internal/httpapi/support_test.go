package httpapi_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"vesmo/internal/httpapi"
)

type sentMail struct{ to, subject, body string }

type captureMailer struct {
	mu   sync.Mutex
	sent []sentMail
}

func (m *captureMailer) Send(_ context.Context, to, subject, body string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, sentMail{to, subject, body})
	return nil
}

func (m *captureMailer) to(addr string) []sentMail {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []sentMail
	for _, s := range m.sent {
		if s.to == addr {
			out = append(out, s)
		}
	}
	return out
}

func withMail(m *captureMailer) func(*httpapi.Deps) { return func(d *httpapi.Deps) { d.Mail = m } }

func (e *env) ownerEmail(t *testing.T, addr string) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), `UPDATE settings SET owner_alert_email=$1`, addr); err != nil {
		t.Fatal(err)
	}
}

func orderPublicID(t *testing.T, e *env, id int64) string {
	t.Helper()
	var p string
	if err := e.pool.QueryRow(context.Background(), `SELECT public_id::text FROM orders WHERE id=$1`, id).Scan(&p); err != nil {
		t.Fatal(err)
	}
	return p
}

func newThread(t *testing.T, e *env, tok string, body map[string]any) resp {
	t.Helper()
	return e.do(t, "POST", "/v1/support/threads", tok, body)
}

func TestSupportCustomerFlow(t *testing.T) {
	mail := &captureMailer{}
	e := setup(t, withMail(mail))
	e.ownerEmail(t, "owner@vesmo.test")
	tok := e.register(t, "s1@x.com", 0)
	order := e.insertOrder(t, e.userID(t, "s1@x.com"), "COMPLETED")
	oid := orderPublicID(t, e, order)

	r := newThread(t, e, tok, map[string]any{"topic": "number", "order_id": oid, "body": "The code was not mine."})
	if r.status != 201 || r.body["topic"] != "number" || r.body["status"] != "open" {
		t.Fatalf("create = %d %v", r.status, r.body)
	}
	if o, _ := r.body["order"].(map[string]any); o == nil || o["id"] != oid || o["service"] != "whatsapp" {
		t.Fatalf("order link = %v", r.body["order"])
	}
	msgs, _ := r.body["messages"].([]any)
	if len(msgs) != 1 || msgs[0].(map[string]any)["author"] != "customer" {
		t.Fatalf("messages = %v", msgs)
	}
	id := r.body["id"].(string)
	if n := e.count(t, `SELECT count(*) FROM orders WHERE id=$1 AND needs_review AND problem_note='The code was not mine.'`, order); n != 1 {
		t.Fatal("completed order not flagged for review")
	}
	if got := mail.to("owner@vesmo.test"); len(got) != 1 || !strings.Contains(got[0].body, "The code was not mine.") || !strings.Contains(got[0].body, "s1@x.com") {
		t.Fatalf("owner mail = %v", got)
	}

	list := e.do(t, "GET", "/v1/support/threads", tok, nil)
	items, _ := list.body["threads"].([]any)
	if list.status != 200 || len(items) != 1 {
		t.Fatalf("list = %d %v", list.status, list.body)
	}
	last := items[0].(map[string]any)["last_message"].(map[string]any)
	if last["author"] != "customer" || last["body"] != "The code was not mine." {
		t.Fatalf("last message = %v", last)
	}

	if r := e.do(t, "POST", "/v1/support/threads/"+id+"/messages", tok, map[string]any{"body": "Any news?"}); r.status != 201 {
		t.Fatalf("reply = %d %v", r.status, r.body)
	}
	if got := mail.to("owner@vesmo.test"); len(got) != 2 {
		t.Fatalf("owner not emailed for the follow-up: %d", len(got))
	}
	if g := e.do(t, "GET", "/v1/support/threads/"+id, tok, nil); len(g.body["messages"].([]any)) != 2 {
		t.Fatalf("thread = %v", g.body)
	}
}

func TestSupportValidationAndLimits(t *testing.T) {
	e := setup(t)
	tok := e.register(t, "s2@x.com", 0)
	other := e.register(t, "s2b@x.com", 0)
	otherOrder := orderPublicID(t, e, e.insertOrder(t, e.userID(t, "s2b@x.com"), "COMPLETED"))
	bad := []map[string]any{
		{"topic": "weather", "body": "hi"},
		{"topic": "other", "body": "   "},
		{"topic": "other", "body": strings.Repeat("a", 4001)},
	}
	for i, b := range bad {
		if r := newThread(t, e, tok, b); r.status != 400 {
			t.Errorf("bad %d = %d %v", i, r.status, r.body)
		}
	}
	if r := newThread(t, e, tok, map[string]any{"topic": "number", "order_id": otherOrder, "body": "x"}); r.status != 404 {
		t.Fatalf("someone else's order = %d", r.status)
	}
	for i := 0; i < 5; i++ {
		if r := newThread(t, e, tok, map[string]any{"topic": "other", "body": "question"}); r.status != 201 {
			t.Fatalf("thread %d = %d %v", i, r.status, r.body)
		}
	}
	if r := newThread(t, e, tok, map[string]any{"topic": "other", "body": "one more"}); r.status != 409 || errCode(r) != "too_many_open" {
		t.Fatalf("6th open thread = %d %v", r.status, r.body)
	}
	mine := e.do(t, "GET", "/v1/support/threads", tok, nil).body["threads"].([]any)[0].(map[string]any)["id"].(string)
	if r := e.do(t, "GET", "/v1/support/threads/"+mine, other, nil); r.status != 404 {
		t.Fatalf("other customer's thread = %d", r.status)
	}
	if r := e.do(t, "POST", "/v1/support/threads/"+mine+"/messages", other, map[string]any{"body": "hi"}); r.status != 404 {
		t.Fatalf("writing into another customer's thread = %d", r.status)
	}
	if r := e.do(t, "GET", "/v1/support/threads", "", nil); r.status != 401 {
		t.Fatalf("guest = %d", r.status)
	}
}

func TestSupportAdminInboxReplyCloseReopen(t *testing.T) {
	mail := &captureMailer{}
	e := setupAdmin(t, withMail(mail))
	admin := e.login(t)
	tok := e.register(t, "s3@x.com", 250)
	id := newThread(t, e.env, tok, map[string]any{"topic": "payment", "body": "I paid but no vCredits came"}).body["id"].(string)

	counts := e.do(t, "GET", "/admin/v1/support/counts", admin, nil)
	if counts.status != 200 || counts.body["open"] != float64(1) {
		t.Fatalf("counts = %d %v", counts.status, counts.body)
	}
	inbox := e.do(t, "GET", "/admin/v1/support?status=open", admin, nil)
	rows, _ := inbox.body["threads"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["email"] != "s3@x.com" || rows[0].(map[string]any)["preview"] != "I paid but no vCredits came" {
		t.Fatalf("inbox = %v", inbox.body)
	}
	detail := e.do(t, "GET", "/admin/v1/support/"+id, admin, nil)
	cust, _ := detail.body["customer"].(map[string]any)
	if detail.status != 200 || cust["email"] != "s3@x.com" || cust["balance"] != float64(250) {
		t.Fatalf("detail = %d %v", detail.status, detail.body)
	}

	r := e.do(t, "POST", "/admin/v1/support/"+id+"/messages", admin, map[string]any{"body": "Your 500 vCredits are in now."})
	if r.status != 201 {
		t.Fatalf("admin reply = %d %v", r.status, r.body)
	}
	if e.auditCount(t, "support.reply") != 1 {
		t.Fatal("reply not audited")
	}
	if got := mail.to("s3@x.com"); len(got) != 1 || !strings.Contains(got[0].body, "Your 500 vCredits are in now.") {
		t.Fatalf("customer mail = %v", got)
	}
	if me := e.do(t, "GET", "/v1/me", tok, nil); me.body["support_unread"] != float64(1) {
		t.Fatalf("support_unread = %v", me.body["support_unread"])
	}
	list := e.do(t, "GET", "/v1/support/threads", tok, nil).body["threads"].([]any)[0].(map[string]any)
	if list["status"] != "answered" || list["unread"] != true {
		t.Fatalf("customer view after reply = %v", list)
	}
	e.do(t, "GET", "/v1/support/threads/"+id, tok, nil) // seeing it clears the dot
	if me := e.do(t, "GET", "/v1/me", tok, nil); me.body["support_unread"] != float64(0) {
		t.Fatalf("support_unread after reading = %v", me.body["support_unread"])
	}

	if r := e.do(t, "POST", "/admin/v1/support/"+id+"/close", admin, nil); r.status != 200 || e.auditCount(t, "support.close") != 1 {
		t.Fatalf("close = %d", r.status)
	}
	if r := e.do(t, "POST", "/v1/support/threads/"+id+"/messages", tok, map[string]any{"body": "Thanks, one more thing"}); r.status != 201 {
		t.Fatalf("customer writes on closed = %d", r.status)
	}
	if s := e.do(t, "GET", "/v1/support/threads/"+id, tok, nil).body["status"]; s != "open" {
		t.Fatalf("closed thread not reopened by the customer: %v", s)
	}
	e.do(t, "POST", "/admin/v1/support/"+id+"/close", admin, nil)
	if r := e.do(t, "POST", "/admin/v1/support/"+id+"/reopen", admin, nil); r.status != 200 || e.auditCount(t, "support.reopen") != 1 {
		t.Fatalf("reopen = %d", r.status)
	}
	if r := e.do(t, "GET", "/admin/v1/support/"+id, "", nil); r.status != 401 {
		t.Fatalf("admin view without token = %d", r.status)
	}
}

func TestDeletingAccountRemovesSupportMessages(t *testing.T) {
	e := setup(t)
	tok := e.register(t, "s4@x.com", 0)
	newThread(t, e, tok, map[string]any{"topic": "account", "body": "please help"})
	id := e.userID(t, "s4@x.com")
	if r := e.do(t, "POST", "/v1/me/delete", tok, map[string]string{"password": "password123"}); r.status != 200 {
		t.Fatalf("delete = %d %v", r.status, r.body)
	}
	if n := e.count(t, `SELECT count(*) FROM support_messages m JOIN support_threads s ON s.id=m.thread_id WHERE s.user_id=$1`, id); n != 0 {
		t.Fatalf("support messages left: %d", n)
	}
}
