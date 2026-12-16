package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

const site = "https://vesmo.techfamz.com"

// doWeb sends a request the way the website does: the web client header,
// plus the Origin and Cookie headers when given.
func doWeb(t *testing.T, e *env, method, path string, body any, cookie, origin string) (*http.Response, map[string]any) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-Vesmo-Client", "web")
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	raw, _ := io.ReadAll(res.Body)
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("%s %s: non-JSON body %q", method, path, raw)
		}
	}
	return res, out
}

// refreshSetCookie returns the raw vesmo_refresh Set-Cookie header, or "".
func refreshSetCookie(res *http.Response) string {
	for _, h := range res.Header.Values("Set-Cookie") {
		if strings.HasPrefix(h, "vesmo_refresh=") {
			return h
		}
	}
	return ""
}

// cookiePair turns a Set-Cookie header into the "name=value" a browser sends back.
func cookiePair(setCookie string) string {
	return strings.SplitN(setCookie, ";", 2)[0]
}

func webLogin(t *testing.T, e *env, email string) string {
	t.Helper()
	e.register(t, email, 0)
	res, body := doWeb(t, e, "POST", "/v1/auth/login", map[string]string{"email": email, "password": "password123"}, "", site)
	if res.StatusCode != 200 {
		t.Fatalf("web login: %d %v", res.StatusCode, body)
	}
	sc := refreshSetCookie(res)
	if sc == "" {
		t.Fatalf("web login set no refresh cookie: %v", res.Header.Values("Set-Cookie"))
	}
	return cookiePair(sc)
}

func TestWebLoginSetsCookieNotBody(t *testing.T) {
	e := setup(t)
	e.register(t, "web1@example.com", 0)
	res, body := doWeb(t, e, "POST", "/v1/auth/login", map[string]string{"email": "web1@example.com", "password": "password123"}, "", site)
	if res.StatusCode != 200 {
		t.Fatalf("status %d %v", res.StatusCode, body)
	}
	sc := refreshSetCookie(res)
	for _, want := range []string{"vesmo_refresh=", "HttpOnly", "Secure", "SameSite=Strict", "Path=/v1/auth/", "Max-Age=2592000"} {
		if !strings.Contains(sc, want) {
			t.Errorf("Set-Cookie %q lacks %q", sc, want)
		}
	}
	if body["access_token"] == nil || body["me"] == nil {
		t.Errorf("body lacks access_token or me: %v", body)
	}
	if _, ok := body["refresh_token"]; ok {
		t.Errorf("web body must not carry refresh_token: %v", body)
	}
}

func TestWebRegisterSetsCookie(t *testing.T) {
	e := setup(t)
	res, body := doWeb(t, e, "POST", "/v1/auth/register", map[string]string{"email": "web2@example.com", "password": "password123", "name": "W"}, "", site)
	if res.StatusCode != 201 {
		t.Fatalf("status %d %v", res.StatusCode, body)
	}
	if refreshSetCookie(res) == "" {
		t.Fatal("register set no refresh cookie")
	}
	if _, ok := body["refresh_token"]; ok {
		t.Errorf("web body must not carry refresh_token: %v", body)
	}
}

func TestAppLoginUnchanged(t *testing.T) {
	e := setup(t)
	e.register(t, "app1@example.com", 0)
	r := e.do(t, "POST", "/v1/auth/login", "", map[string]string{"email": "app1@example.com", "password": "password123"})
	if r.status != 200 || r.body["refresh_token"] == nil {
		t.Fatalf("app login: %d %v", r.status, r.body)
	}
	req, _ := http.NewRequest("POST", e.srv.URL+"/v1/auth/login", strings.NewReader(`{"email":"app1@example.com","password":"password123"}`))
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if sc := res.Header.Values("Set-Cookie"); len(sc) != 0 {
		t.Errorf("app login set cookies: %v", sc)
	}
}

func TestWebRefreshFromCookie(t *testing.T) {
	e := setup(t)
	cookie := webLogin(t, e, "web3@example.com")
	res, body := doWeb(t, e, "POST", "/v1/auth/refresh", map[string]any{}, cookie, site)
	if res.StatusCode != 200 {
		t.Fatalf("status %d %v", res.StatusCode, body)
	}
	next := refreshSetCookie(res)
	if next == "" || cookiePair(next) == cookie {
		t.Errorf("refresh must set a new cookie: old %q new %q", cookie, next)
	}
	if body["access_token"] == nil {
		t.Errorf("no access_token: %v", body)
	}
	if _, ok := body["refresh_token"]; ok {
		t.Errorf("web body must not carry refresh_token: %v", body)
	}
}

func TestWebRefreshRefusesOtherOrigins(t *testing.T) {
	e := setup(t)
	cookie := webLogin(t, e, "web4@example.com")
	for _, origin := range []string{"https://evil.example", ""} {
		res, body := doWeb(t, e, "POST", "/v1/auth/refresh", map[string]any{}, cookie, origin)
		if res.StatusCode != 403 {
			t.Fatalf("origin %q: status %d %v", origin, res.StatusCode, body)
		}
		if code := errCode(resp{status: res.StatusCode, body: body}); code != "bad_origin" {
			t.Errorf("origin %q: code %q", origin, code)
		}
	}
	res, body := doWeb(t, e, "POST", "/v1/auth/refresh", map[string]any{}, cookie, site)
	if res.StatusCode != 200 {
		t.Fatalf("refused origins must not rotate the token: %d %v", res.StatusCode, body)
	}
}

func TestWebRefreshBadCookieClearsIt(t *testing.T) {
	e := setup(t)
	res, body := doWeb(t, e, "POST", "/v1/auth/refresh", map[string]any{}, "vesmo_refresh=nope", site)
	if res.StatusCode != 401 {
		t.Fatalf("status %d %v", res.StatusCode, body)
	}
	sc := refreshSetCookie(res)
	if !strings.Contains(sc, "Max-Age=0") {
		t.Errorf("bad cookie must be cleared, got %q", sc)
	}
}

func TestWebLogoutRevokesAndClears(t *testing.T) {
	e := setup(t)
	cookie := webLogin(t, e, "web5@example.com")
	res, _ := doWeb(t, e, "POST", "/v1/auth/logout", map[string]any{}, cookie, site)
	if res.StatusCode != 204 {
		t.Fatalf("logout status %d", res.StatusCode)
	}
	if sc := refreshSetCookie(res); !strings.Contains(sc, "Max-Age=0") {
		t.Errorf("logout must clear the cookie, got %q", sc)
	}
	res, body := doWeb(t, e, "POST", "/v1/auth/refresh", map[string]any{}, cookie, site)
	if res.StatusCode != 401 {
		t.Fatalf("refresh after logout: %d %v", res.StatusCode, body)
	}
}

func TestWebOriginFollowsWebsiteSetting(t *testing.T) {
	e := setup(t)
	cookie := webLogin(t, e, "web6@example.com")
	if _, err := e.pool.Exec(context.Background(), `UPDATE settings SET website_url='http://localhost:3100'`); err != nil {
		t.Fatal(err)
	}
	res, body := doWeb(t, e, "POST", "/v1/auth/refresh", map[string]any{}, cookie, site)
	if res.StatusCode != 403 {
		t.Fatalf("old site origin: %d %v", res.StatusCode, body)
	}
	res, body = doWeb(t, e, "POST", "/v1/auth/refresh", map[string]any{}, cookie, "http://localhost:3100")
	if res.StatusCode != 200 {
		t.Fatalf("new site origin: %d %v", res.StatusCode, body)
	}
}
