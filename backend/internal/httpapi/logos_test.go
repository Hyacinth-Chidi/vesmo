package httpapi_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type rawResp struct {
	status int
	ct     string
	cache  string
	body   []byte
}

func (e *env) doRaw(t *testing.T, method, path, token, ct string, body []byte) rawResp {
	t.Helper()
	req, _ := http.NewRequest(method, e.srv.URL+path, bytes.NewReader(body))
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return rawResp{res.StatusCode, res.Header.Get("Content-Type"), res.Header.Get("Cache-Control"), b}
}

var testPNG = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 32)...)

func TestLogoFromBundledSet(t *testing.T) {
	e := setup(t)
	r := e.doRaw(t, "GET", "/v1/logos/whatsapp", "", "", nil)
	if r.status != 200 || r.ct != "image/svg+xml" || !strings.Contains(string(r.body), `fill="#25D366"`) {
		t.Fatalf("whatsapp logo = %d %s %.120s", r.status, r.ct, r.body)
	}
	if !strings.Contains(r.cache, "max-age=") {
		t.Fatalf("no caching: %q", r.cache)
	}
}

func TestLogoMissing(t *testing.T) {
	e := setup(t)
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO services(slug,name) VALUES('zzzapp','Zzzapp')`); err != nil {
		t.Fatal(err)
	}
	for _, slug := range []string{"zzzapp", "not-a-service"} {
		r := e.do(t, "GET", "/v1/logos/"+slug, "", nil)
		if r.status != 404 || errCode(r) != "no_logo" {
			t.Errorf("%s: %d %v", slug, r.status, r.body)
		}
	}
}

func TestAdminLogoUploadOverridesThenRemoveRestores(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	up := e.doRaw(t, "PUT", "/admin/v1/services/whatsapp/logo", tok, "image/png", testPNG)
	if up.status != 200 || !strings.Contains(string(up.body), `"logo_source":"upload"`) {
		t.Fatalf("upload = %d %s", up.status, up.body)
	}
	if e.auditCount(t, "service.logo.upload") != 1 {
		t.Fatal("upload not audited")
	}
	got := e.doRaw(t, "GET", "/v1/logos/whatsapp", "", "", nil)
	if got.status != 200 || got.ct != "image/png" || !bytes.Equal(got.body, testPNG) {
		t.Fatalf("after upload = %d %s", got.status, got.ct)
	}
	list := e.do(t, "GET", "/admin/v1/services?q=whats", tok, nil)
	svcs, _ := list.body["services"].([]any)
	if len(svcs) == 0 || svcs[0].(map[string]any)["logo_source"] != "upload" {
		t.Fatalf("admin list = %v", list.body)
	}
	tg := e.do(t, "GET", "/admin/v1/services?q=telegram", tok, nil)
	if s, _ := tg.body["services"].([]any); len(s) == 0 || s[0].(map[string]any)["logo_source"] != "bundled" {
		t.Fatalf("telegram source = %v", tg.body)
	}
	del := e.do(t, "DELETE", "/admin/v1/services/whatsapp/logo", tok, nil)
	if del.status != 200 || del.body["logo_source"] != "bundled" || e.auditCount(t, "service.logo.remove") != 1 {
		t.Fatalf("remove = %d %v", del.status, del.body)
	}
	if again := e.doRaw(t, "GET", "/v1/logos/whatsapp", "", "", nil); again.ct != "image/svg+xml" {
		t.Fatalf("bundled not restored: %s", again.ct)
	}
	if r := e.do(t, "DELETE", "/admin/v1/services/whatsapp/logo", tok, nil); r.status != 404 {
		t.Fatalf("second remove = %d", r.status)
	}
}

func TestAdminLogoRejectsBadUploads(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	cases := []struct {
		path, ct string
		body     []byte
		status   int
	}{
		{"/admin/v1/services/whatsapp/logo", "image/svg+xml", testPNG, 400},
		{"/admin/v1/services/whatsapp/logo", "image/gif", []byte("GIF89a"), 400},
		{"/admin/v1/services/whatsapp/logo", "image/png", append(append([]byte{}, testPNG...), make([]byte, 300<<10)...), 400},
		{"/admin/v1/services/nope/logo", "image/png", testPNG, 404},
	}
	for i, c := range cases {
		if r := e.doRaw(t, "PUT", c.path, tok, c.ct, c.body); r.status != c.status {
			t.Errorf("case %d: %d %s", i, r.status, r.body)
		}
	}
	if r := e.doRaw(t, "PUT", "/admin/v1/services/whatsapp/logo", "", "image/png", testPNG); r.status != 401 {
		t.Fatalf("unauthenticated upload = %d", r.status)
	}
}

func TestAdminCanPreviewLogoWithToken(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	if r := e.doRaw(t, "GET", "/admin/v1/services/whatsapp/logo", tok, "", nil); r.status != 200 || r.ct != "image/svg+xml" {
		t.Fatalf("admin preview = %d %s", r.status, r.ct)
	}
	if r := e.doRaw(t, "GET", "/admin/v1/services/whatsapp/logo", "", "", nil); r.status != 401 {
		t.Fatalf("preview without token = %d", r.status)
	}
}

func TestAdminLogoUploadAcceptsRealSizedFile(t *testing.T) {
	e := setupAdmin(t)
	tok := e.login(t)
	big := append(append([]byte{}, testPNG...), make([]byte, 100<<10)...)
	if r := e.doRaw(t, "PUT", "/admin/v1/services/whatsapp/logo", tok, "image/png", big); r.status != 200 {
		t.Fatalf("100 KB logo = %d %s", r.status, r.body)
	}
}
