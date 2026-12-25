package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"vesmo/internal/admin"
	"vesmo/internal/httpapi"
	"vesmo/internal/secrets"
)

// edgeDeps is enough for the admin routes to answer 401 without a database.
func edgeDeps(adminHost string) httpapi.Deps {
	return httpapi.Deps{Admin: &admin.Service{}, Secrets: &secrets.Store{}, AdminHost: adminHost}
}

// ask sends a request with the given Host and returns the status and headers.
func ask(h http.Handler, method, host, path string) *http.Response {
	r := httptest.NewRequest(method, "http://"+host+path, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Result()
}

func TestAdminAPIOnlyOnItsOwnHost(t *testing.T) {
	h := httpapi.New(edgeDeps("admin.example.com"))
	for _, c := range []struct {
		host, path string
		want       int
	}{
		{"api.example.com", "/admin/v1/me", 404},
		{"api.example.com", "/admin/", 404},
		{"admin.example.com", "/admin/v1/me", 401},
		{"ADMIN.example.com:443", "/admin/v1/me", 401},
		{"api.example.com", "/healthz", 200},
	} {
		if got := ask(h, "GET", c.host, c.path).StatusCode; got != c.want {
			t.Errorf("%s%s = %d, want %d", c.host, c.path, got, c.want)
		}
	}
	// Without the setting (development, or behind nginx) every host may use it.
	if got := ask(httpapi.New(edgeDeps("")), "GET", "127.0.0.1:8080", "/admin/v1/me").StatusCode; got != 401 {
		t.Errorf("no AdminHost: %d, want 401", got)
	}
}

func TestSecurityHeadersOnEveryAnswer(t *testing.T) {
	h := httpapi.New(edgeDeps("admin.example.com"))
	for _, path := range []string{"/healthz", "/nope", "/admin/v1/me"} {
		res := ask(h, "GET", "api.example.com", path)
		for k, want := range map[string]string{
			"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY", "Referrer-Policy": "no-referrer",
		} {
			if got := res.Header.Get(k); got != want {
				t.Errorf("%s: %s = %q, want %q", path, k, got, want)
			}
		}
	}
}
