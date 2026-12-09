package main

import (
	"bufio"
	"context"
	"encoding/base32"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"vesmo/internal/admin"
)

// startServe runs `vesmo serve` and returns its base URL; the server stops at cleanup.
func startServe(t *testing.T, env map[string]string) string {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, []string{"serve"}, func(k string) string { return env[k] }, strings.NewReader(""), pw)
		pw.Close()
	}()
	line, err := bufio.NewReader(pr).ReadString('\n')
	if err != nil {
		cancel()
		t.Fatalf("no listening line: %v", err)
	}
	go func() { _, _ = io.Copy(io.Discard, pr) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("serve returned %v", err)
			}
		case <-time.After(11 * time.Second):
			t.Error("serve did not stop within 11s")
		}
	})
	return strings.TrimSpace(strings.TrimPrefix(line, "listening on "))
}

func TestServeSmokePaymentsAndAdmin(t *testing.T) {
	env, _ := testEnv(t)
	out := cli(t, env, "a long enough password\n", "admin", "create", "--email", "o@x.io")
	uri := regexp.MustCompile(`otpauth://\S+`).FindString(out)
	u, err := url.Parse(uri)
	if err != nil {
		t.Fatalf("uri %q: %v", uri, err)
	}
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(u.Query().Get("secret"))
	if err != nil {
		t.Fatal(err)
	}
	base := startServe(t, env)

	if st, body := call(t, "GET", base+"/v1/packs", "", nil); st != 200 || body["packs"] == nil {
		t.Fatalf("packs %d %v", st, body)
	}
	st, body := call(t, "POST", base+"/admin/v1/login", "", map[string]string{
		"email": "o@x.io", "password": "a long enough password", "code": admin.TOTPCode(raw, time.Now().Unix()/30)})
	if st != 200 {
		t.Fatalf("admin login %d %v", st, body)
	}
	tok := body["token"].(string)
	if st, body := call(t, "GET", base+"/admin/v1/dashboard", tok, nil); st != 200 || body["cash_in_kobo"] == nil {
		t.Fatalf("dashboard %d %v", st, body)
	}
	if st, body := call(t, "GET", base+"/admin/v1/secrets", tok, nil); st != 200 || body["secrets"] == nil {
		t.Fatalf("secrets %d %v", st, body)
	}
	for _, path := range []string{"/v1/webhooks/korapay", "/v1/webhooks/play"} {
		res, err := http.Post(base+path, "application/json", strings.NewReader(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 401 {
			t.Fatalf("%s unsigned = %d", path, res.StatusCode)
		}
	}
}
