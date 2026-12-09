package httpapi_test

import (
	"context"
	"encoding/base32"
	"net/url"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"vesmo/internal/admin"
	"vesmo/internal/httpapi"
	"vesmo/internal/ratelimit"
	"vesmo/internal/secrets"
)

const encKey = "a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2U="

type adminEnv struct {
	*env
	svc *admin.Service
	sec *secrets.Store
	raw []byte
}

const adminPW = "correct horse battery"

// setupAdmin wires the admin service and creates owner@x.io.
func setupAdmin(t *testing.T, mutate ...func(*httpapi.Deps)) *adminEnv {
	t.Helper()
	var svc *admin.Service
	var sec *secrets.Store
	all := append([]func(*httpapi.Deps){func(d *httpapi.Deps) {
		var err error
		if sec, err = secrets.New(d.DB, encKey); err != nil {
			t.Fatal(err)
		}
		svc = &admin.Service{DB: d.DB, Secrets: sec, Now: time.Now, BcryptCost: bcrypt.MinCost}
		d.Admin = svc
		d.Secrets = sec
		d.AdminLimiter = ratelimit.New(time.Millisecond, 1000)
	}}, mutate...)
	e := setup(t, all...)
	uri, err := svc.Create(context.Background(), "owner@x.io", adminPW)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(uri)
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(u.Query().Get("secret"))
	if err != nil {
		t.Fatal(err)
	}
	return &adminEnv{env: e, svc: svc, sec: sec, raw: raw}
}

func (e *adminEnv) code(offset int64) string {
	return admin.TOTPCode(e.raw, time.Now().Unix()/30+offset)
}

// login signs owner@x.io in and returns the bearer token.
func (e *adminEnv) login(t *testing.T) string {
	t.Helper()
	// A code is accepted once per step; fall back to the next step if this
	// one was already used by an earlier login in the same test.
	for _, off := range []int64{0, 1, -1} {
		r := e.do(t, "POST", "/admin/v1/login", "", map[string]string{"email": "owner@x.io", "password": adminPW, "code": e.code(off)})
		if r.status == 200 {
			return r.body["token"].(string)
		}
	}
	t.Fatal("admin login failed")
	return ""
}

func (e *adminEnv) auditCount(t *testing.T, action string) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE action=$1`, action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAdminLoginRoute(t *testing.T) {
	e := setupAdmin(t)
	r := e.do(t, "POST", "/admin/v1/login", "", map[string]string{"email": "owner@x.io", "password": adminPW, "code": "000000"})
	if r.status != 401 || errCode(r) != "bad_login" {
		t.Fatalf("bad code: %d %v", r.status, r.body)
	}
	if r := e.do(t, "GET", "/admin/v1/dashboard", "", nil); r.status != 401 {
		t.Fatalf("dashboard without token: %d", r.status)
	}
	tok := e.login(t)
	if r := e.do(t, "GET", "/admin/v1/dashboard", tok, nil); r.status != 200 {
		t.Fatalf("dashboard: %d %v", r.status, r.body)
	}
	if e.auditCount(t, "admin.login") != 1 {
		t.Fatal("login not audited")
	}
	// A customer token is not an admin token.
	cust := e.register(t, "c@x.com", 0)
	if r := e.do(t, "GET", "/admin/v1/dashboard", cust, nil); r.status != 401 {
		t.Fatalf("customer token on admin API: %d", r.status)
	}
	if r := e.do(t, "POST", "/admin/v1/logout", tok, nil); r.status != 200 {
		t.Fatalf("logout: %d", r.status)
	}
	if r := e.do(t, "GET", "/admin/v1/dashboard", tok, nil); r.status != 401 {
		t.Fatalf("after logout: %d", r.status)
	}
	if e.auditCount(t, "admin.logout") != 1 {
		t.Fatal("logout not audited")
	}
}

func TestAdminLoginLockedAndRateLimited(t *testing.T) {
	e := setupAdmin(t)
	for i := 0; i < 5; i++ {
		e.do(t, "POST", "/admin/v1/login", "", map[string]string{"email": "owner@x.io", "password": adminPW, "code": "000000"})
	}
	r := e.do(t, "POST", "/admin/v1/login", "", map[string]string{"email": "owner@x.io", "password": adminPW, "code": e.code(0)})
	if r.status != 423 || errCode(r) != "locked" {
		t.Fatalf("locked: %d %v", r.status, r.body)
	}
	e2 := setupAdmin(t, func(d *httpapi.Deps) { d.AdminLimiter = ratelimit.New(time.Hour, 1) })
	e2.do(t, "POST", "/admin/v1/login", "", map[string]string{"email": "x@x.io", "password": "x", "code": "1"})
	if r := e2.do(t, "POST", "/admin/v1/login", "", map[string]string{"email": "x@x.io", "password": "x", "code": "1"}); r.status != 429 {
		t.Fatalf("rate limit: %d", r.status)
	}
}
