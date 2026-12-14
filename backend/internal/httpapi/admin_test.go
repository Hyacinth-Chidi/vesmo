package httpapi_test

import (
	"context"
	"encoding/base32"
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
	if err := svc.Create(context.Background(), "owner@x.io", adminPW); err != nil {
		t.Fatal(err)
	}
	return &adminEnv{env: e, svc: svc, sec: sec}
}

// turnOn switches two-step sign-in on for owner@x.io (the confirming code
// uses this step, so the next sign-in needs the next one).
func (e *adminEnv) turnOn(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	var id int64
	if err := e.pool.QueryRow(ctx, `SELECT id FROM admins WHERE email='owner@x.io'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	key, _, err := e.svc.SetUpTwoStep(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	e.useKey(t, key)
	if err := e.svc.EnableTwoStep(ctx, id, e.code(0)); err != nil {
		t.Fatal(err)
	}
}

func (e *adminEnv) useKey(t *testing.T, key string) {
	t.Helper()
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(key)
	if err != nil {
		t.Fatal(err)
	}
	e.raw = raw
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
	e.turnOn(t)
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
	e.turnOn(t)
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

func TestAdminLoginWithoutCode(t *testing.T) {
	e := setupAdmin(t)
	r := e.do(t, "POST", "/admin/v1/login", "", map[string]string{"email": "owner@x.io", "password": adminPW})
	if r.status != 200 || r.body["token"] == "" {
		t.Fatalf("password-only sign-in: %d %v", r.status, r.body)
	}
	r = e.do(t, "POST", "/admin/v1/login", "", map[string]string{"email": "owner@x.io", "password": "wrong password!"})
	if r.status != 401 || errCode(r) != "bad_login" {
		t.Fatalf("wrong password: %d %v", r.status, r.body)
	}
}

func TestAdminLoginCodeRequired(t *testing.T) {
	e := setupAdmin(t)
	e.turnOn(t)
	r := e.do(t, "POST", "/admin/v1/login", "", map[string]string{"email": "owner@x.io", "password": adminPW})
	if r.status != 401 || errCode(r) != "code_required" {
		t.Fatalf("no code: %d %v", r.status, r.body)
	}
	if e.login(t) == "" {
		t.Fatal("sign-in with code failed")
	}
}

func TestAdminTwoStepFlow(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	me := e.do(t, "GET", "/admin/v1/me", tok, nil)
	if me.status != 200 || me.body["two_step"] != false || me.body["email"] != "owner@x.io" {
		t.Fatalf("me: %d %v", me.status, me.body)
	}
	if r := e.do(t, "POST", "/admin/v1/me/two-step/enable", tok, map[string]string{"code": "123456"}); r.status != 409 || errCode(r) != "no_setup" {
		t.Fatalf("enable before setup: %d %v", r.status, r.body)
	}
	set := e.do(t, "POST", "/admin/v1/me/two-step/setup", tok, nil)
	key, _ := set.body["key"].(string)
	uri, _ := set.body["uri"].(string)
	if set.status != 200 || key == "" || uri != "otpauth://totp/Vesmo:owner@x.io?secret="+key+"&issuer=Vesmo&digits=6&period=30" {
		t.Fatalf("setup: %d %v", set.status, set.body)
	}
	e.useKey(t, key)
	// A wrong code is a 400: a 401 would sign the panel out.
	if r := e.do(t, "POST", "/admin/v1/me/two-step/enable", tok, map[string]string{"code": "000000"}); r.status != 400 || errCode(r) != "bad_code" {
		t.Fatalf("wrong code: %d %v", r.status, r.body)
	}
	if r := e.do(t, "POST", "/admin/v1/me/two-step/enable", tok, map[string]string{"code": e.code(0)}); r.status != 200 {
		t.Fatalf("enable: %d %v", r.status, r.body)
	}
	if r := e.do(t, "GET", "/admin/v1/me", tok, nil); r.body["two_step"] != true {
		t.Fatalf("me after enable: %v", r.body)
	}
	if r := e.do(t, "POST", "/admin/v1/me/two-step/setup", tok, nil); r.status != 409 || errCode(r) != "two_step_on" {
		t.Fatalf("setup while on: %d %v", r.status, r.body)
	}
	if r := e.do(t, "POST", "/admin/v1/me/two-step/disable", tok, map[string]string{"code": "000000"}); r.status != 400 || errCode(r) != "bad_code" {
		t.Fatalf("disable, wrong code: %d %v", r.status, r.body)
	}
	if r := e.do(t, "POST", "/admin/v1/me/two-step/disable", tok, map[string]string{"code": e.code(1)}); r.status != 200 {
		t.Fatalf("disable: %d %v", r.status, r.body)
	}
	if r := e.do(t, "POST", "/admin/v1/me/two-step/disable", tok, map[string]string{"code": e.code(1)}); r.status != 409 || errCode(r) != "two_step_off" {
		t.Fatalf("disable twice: %d %v", r.status, r.body)
	}
	if e.auditCount(t, "admin.two_step.on") != 1 || e.auditCount(t, "admin.two_step.off") != 1 {
		t.Fatal("two-step changes not audited")
	}
	if r := e.do(t, "POST", "/admin/v1/me/two-step/setup", "", nil); r.status != 401 {
		t.Fatalf("setup without a session: %d", r.status)
	}
}
