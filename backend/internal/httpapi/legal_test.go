package httpapi_test

import (
	"strings"
	"testing"
	"time"
)

func TestLegalDefaultsServed(t *testing.T) {
	e := setup(t)
	for doc, title := range map[string]string{"terms": "Terms of use", "privacy": "Privacy policy", "delete-account": "Delete your account"} {
		r := e.do(t, "GET", "/v1/legal/"+doc, "", nil)
		if r.status != 200 || r.body["doc"] != doc || r.body["title"] != title {
			t.Fatalf("%s = %d %v", doc, r.status, r.body)
		}
		if body, _ := r.body["body"].(string); !strings.Contains(body, "support@techfamz.com") {
			t.Fatalf("%s body: %.80s", doc, body)
		}
		if _, err := time.Parse(time.RFC3339, r.body["updated_at"].(string)); err != nil {
			t.Fatalf("%s updated_at: %v", doc, r.body["updated_at"])
		}
	}
	if r := e.do(t, "GET", "/v1/legal/cookies", "", nil); r.status != 404 {
		t.Fatalf("unknown doc = %d", r.status)
	}
}

func TestAdminSavesLegalDoc(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	before := e.do(t, "GET", "/v1/legal/privacy", "", nil).body["updated_at"].(string)
	r := e.do(t, "PUT", "/admin/v1/legal/privacy", tok, map[string]any{"title": "Privacy policy", "body": "## Data\n\nWe keep very little."})
	if r.status != 200 || r.body["body"] != "## Data\n\nWe keep very little." {
		t.Fatalf("save = %d %v", r.status, r.body)
	}
	got := e.do(t, "GET", "/v1/legal/privacy", "", nil)
	if got.body["body"] != "## Data\n\nWe keep very little." || got.body["updated_at"].(string) <= before {
		t.Fatalf("public after save = %v (before %s)", got.body, before)
	}
	if e.auditCount(t, "legal.update") != 1 {
		t.Fatal("not audited")
	}
	list := e.do(t, "GET", "/admin/v1/legal", tok, nil)
	if docs, _ := list.body["docs"].([]any); list.status != 200 || len(docs) != 3 {
		t.Fatalf("admin list = %d %v", list.status, list.body)
	}
}

func TestAdminLegalValidation(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	bad := []map[string]any{
		{"title": "", "body": "text"},
		{"title": "Terms", "body": "   "},
		{"title": "Terms", "body": strings.Repeat("a", 100*1024+1)},
	}
	for i, b := range bad {
		if r := e.do(t, "PUT", "/admin/v1/legal/terms", tok, b); r.status != 400 {
			t.Errorf("case %d = %d %v", i, r.status, r.body)
		}
	}
	if r := e.do(t, "PUT", "/admin/v1/legal/cookies", tok, map[string]any{"title": "x", "body": "y"}); r.status != 404 {
		t.Fatalf("unknown doc = %d", r.status)
	}
	if r := e.do(t, "PUT", "/admin/v1/legal/terms", "", map[string]any{"title": "x", "body": "y"}); r.status != 401 {
		t.Fatalf("no token = %d", r.status)
	}
}

func TestAdminSavesLongLegalDoc(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	body := strings.Repeat("Long policy text. ", 5000) // ~88 KB
	if r := e.do(t, "PUT", "/admin/v1/legal/terms", tok, map[string]any{"title": "Terms of use", "body": body}); r.status != 200 {
		t.Fatalf("long page = %d %v", r.status, r.body)
	}
}
