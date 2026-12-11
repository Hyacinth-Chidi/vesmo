package httpapi_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"vesmo/internal/httpapi"
	"vesmo/internal/ratelimit"
)

func (e *env) userID(t *testing.T, email string) int64 {
	t.Helper()
	var id int64
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM users WHERE email=$1`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *env) insertOrder(t *testing.T, userID int64, status string) int64 {
	t.Helper()
	var id int64
	if err := e.pool.QueryRow(context.Background(), `INSERT INTO orders (user_id, product, country, credits, max_cost_usd4, fx_kobo_per_usd, credit_value_kobo, status, idempotency_key, problem_note)
		VALUES ($1, 'whatsapp', 'usa', 302, 7000, 150000, 550, $2, gen_random_uuid()::text, 'not my code') RETURNING id`, userID, status).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *env) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestDeleteAccountWrongPasswordChangesNothing(t *testing.T) {
	e := setup(t)
	tok := e.register(t, "del1@x.com", 500)
	r := e.do(t, "POST", "/v1/me/delete", tok, map[string]string{"password": "not-my-password"})
	if r.status != 403 || errCode(r) != "wrong_password" {
		t.Fatalf("wrong password = %d %v", r.status, r.body)
	}
	if n := e.count(t, `SELECT count(*) FROM users WHERE email='del1@x.com' AND balance=500 AND deleted_at IS NULL`); n != 1 {
		t.Fatal("account changed after a wrong password")
	}
}

func TestDeleteAccountBlockedByActiveNumber(t *testing.T) {
	e := setup(t)
	tok := e.register(t, "del2@x.com", 500)
	e.insertOrder(t, e.userID(t, "del2@x.com"), "ACTIVE")
	r := e.do(t, "POST", "/v1/me/delete", tok, map[string]string{"password": "password123"})
	if r.status != 409 || errCode(r) != "active_orders" {
		t.Fatalf("active number = %d %v", r.status, r.body)
	}
}

func TestDeleteAccountErasesAndForfeits(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.register(t, "del3@x.com", 500)
	login := e.do(t, "POST", "/v1/auth/login", "", map[string]string{"email": "del3@x.com", "password": "password123"})
	tok, _ := login.body["access_token"].(string)
	refresh, _ := login.body["refresh_token"].(string)
	id := e.userID(t, "del3@x.com")
	order := e.insertOrder(t, id, "COMPLETED")
	if _, err := e.pool.Exec(ctx, `INSERT INTO order_sms (order_id, sender, text, code, received_at) VALUES ($1, 'WhatsApp', 'Your code is 123-456', '123456', now())`, order); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO push_tokens (token, user_id) VALUES ('fcm-token-1', $1)`, id); err != nil {
		t.Fatal(err)
	}

	r := e.do(t, "POST", "/v1/me/delete", tok, map[string]string{"password": "password123"})
	if r.status != 200 || r.body["deleted"] != true {
		t.Fatalf("delete = %d %v", r.status, r.body)
	}

	var email, name string
	var hasPassword, verified bool
	var balance int64
	var deletedAt *time.Time
	if err := e.pool.QueryRow(ctx, `SELECT email, name, password_hash IS NOT NULL, email_verified_at IS NOT NULL, balance, deleted_at FROM users WHERE id=$1`, id).
		Scan(&email, &name, &hasPassword, &verified, &balance, &deletedAt); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(email, "deleted-") || !strings.HasSuffix(email, "@deleted.invalid") || name != "" || hasPassword || verified || balance != 0 || deletedAt == nil {
		t.Fatalf("user not anonymised: %q %q pw=%v verified=%v bal=%d deleted=%v", email, name, hasPassword, verified, balance, deletedAt)
	}
	if n := e.count(t, `SELECT count(*) FROM ledger_entries WHERE user_id=$1 AND kind='forfeit' AND amount=-500 AND reason='account deleted'`, id); n != 1 {
		t.Fatalf("forfeit entries = %d", n)
	}
	for table, q := range map[string]string{
		"refresh_tokens": `SELECT count(*) FROM refresh_tokens WHERE user_id=$1`,
		"email_codes":    `SELECT count(*) FROM email_codes WHERE user_id=$1`,
		"push_tokens":    `SELECT count(*) FROM push_tokens WHERE user_id=$1`,
		"order_sms":      `SELECT count(*) FROM order_sms s JOIN orders o ON o.id=s.order_id WHERE o.user_id=$1`,
		"problem notes":  `SELECT count(*) FROM orders WHERE user_id=$1 AND problem_note IS NOT NULL`,
	} {
		if n := e.count(t, q, id); n != 0 {
			t.Errorf("%s left: %d", table, n)
		}
	}
	if r := e.do(t, "POST", "/v1/auth/refresh", "", map[string]string{"refresh_token": refresh}); r.status != 401 {
		t.Fatalf("old refresh token = %d", r.status)
	}
	if r := e.do(t, "POST", "/v1/auth/login", "", map[string]string{"email": "del3@x.com", "password": "password123"}); r.status != 401 {
		t.Fatalf("old login = %d", r.status)
	}
	if r := e.do(t, "POST", "/v1/auth/register", "", map[string]string{"email": "del3@x.com", "password": "password123", "name": "Again"}); r.status != 201 && r.status != 200 {
		t.Fatalf("re-register = %d %v", r.status, r.body)
	}
	if r := e.do(t, "POST", "/v1/me/delete", tok, map[string]string{"password": "password123"}); r.status == 200 || r.status == 500 {
		t.Fatalf("second delete with the old access token = %d", r.status)
	}
}

func TestDeleteAccountWithNegativeBalanceHasNoForfeit(t *testing.T) {
	e := setup(t)
	tok := e.register(t, "del4@x.com", 0)
	id := e.userID(t, "del4@x.com")
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET balance=-100 WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	if r := e.do(t, "POST", "/v1/me/delete", tok, map[string]string{"password": "password123"}); r.status != 200 {
		t.Fatalf("delete = %d %v", r.status, r.body)
	}
	if n := e.count(t, `SELECT count(*) FROM ledger_entries WHERE user_id=$1 AND kind='forfeit'`, id); n != 0 {
		t.Fatalf("forfeit on a negative balance: %d", n)
	}
}

func TestDeleteAccountWithoutPasswordConfirmsWithEmail(t *testing.T) {
	e := setup(t)
	tok := e.register(t, "del5@x.com", 0)
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET password_hash=NULL, google_sub='g-123' WHERE email='del5@x.com'`); err != nil {
		t.Fatal(err)
	}
	if r := e.do(t, "POST", "/v1/me/delete", tok, map[string]string{"email": "someone@else.com"}); r.status != 403 {
		t.Fatalf("wrong email = %d", r.status)
	}
	if r := e.do(t, "POST", "/v1/me/delete", tok, map[string]string{"email": "DEL5@x.com"}); r.status != 200 {
		t.Fatalf("delete by email = %d %v", r.status, r.body)
	}
}

func TestDeleteAccountRateLimited(t *testing.T) {
	e := setup(t, func(d *httpapi.Deps) { d.AuthLimiter = ratelimit.New(time.Hour, 3) })
	tok := e.register(t, "del6@x.com", 0) // 1st call on the limiter
	for i := 0; i < 2; i++ {
		e.do(t, "POST", "/v1/me/delete", tok, map[string]string{"password": "wrong-password"})
	}
	if r := e.do(t, "POST", "/v1/me/delete", tok, map[string]string{"password": "wrong-password"}); r.status != 429 {
		t.Fatalf("4th attempt = %d", r.status)
	}
}
