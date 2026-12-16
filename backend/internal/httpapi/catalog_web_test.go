package httpapi_test

import (
	"context"
	"net/http"
	"testing"
)

func TestCatalogExportEndpoint(t *testing.T) {
	e := setup(t)
	res, err := http.Get(e.srv.URL + "/v1/catalog/export")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	if cc := res.Header.Get("Cache-Control"); cc != "public, max-age=300" {
		t.Errorf("Cache-Control = %q", cc)
	}
	r := e.do(t, "GET", "/v1/catalog/export", "", nil)
	for _, k := range []string{"generated_at", "services", "countries", "listings"} {
		if _, ok := r.body[k]; !ok {
			t.Errorf("export lacks %q: %v", k, r.body)
		}
	}
	if ls, _ := r.body["listings"].([]any); len(ls) == 0 {
		t.Errorf("no listings exported: %v", r.body)
	}
}

func TestCountryServicesEndpoint(t *testing.T) {
	e := setup(t)
	r := e.do(t, "GET", "/v1/catalog/countries/usa/services", "", nil)
	if r.status != 200 {
		t.Fatalf("status %d %v", r.status, r.body)
	}
	list, _ := r.body["services"].([]any)
	if len(list) == 0 {
		t.Fatalf("no services for usa: %v", r.body)
	}
	first, _ := list[0].(map[string]any)
	for _, k := range []string{"slug", "name", "credits", "in_stock", "success_rate"} {
		if _, ok := first[k]; !ok {
			t.Errorf("service lacks %q: %v", k, first)
		}
	}
	if first["slug"] != "whatsapp" {
		t.Errorf("first = %v", first)
	}
	r = e.do(t, "GET", "/v1/catalog/countries/nowhere/services", "", nil)
	if l, ok := r.body["services"].([]any); r.status != 200 || !ok || len(l) != 0 {
		t.Fatalf("unknown country: %d %v", r.status, r.body)
	}
}

func TestWebConfig(t *testing.T) {
	e := setup(t)
	res, err := http.Get(e.srv.URL + "/v1/web-config")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if cc := res.Header.Get("Cache-Control"); cc != "public, max-age=300" {
		t.Errorf("Cache-Control = %q", cc)
	}
	r := e.do(t, "GET", "/v1/web-config", "", nil)
	if v, ok := r.body["google_client_id"]; r.status != 200 || !ok || v != nil {
		t.Fatalf("unset: %d %v", r.status, r.body)
	}
	const id = "123-abc.apps.googleusercontent.com"
	if _, err := e.pool.Exec(context.Background(), `UPDATE settings SET google_web_client_id=$1`, id); err != nil {
		t.Fatal(err)
	}
	r = e.do(t, "GET", "/v1/web-config", "", nil)
	if r.body["google_client_id"] != id {
		t.Fatalf("set: %v", r.body)
	}
}
