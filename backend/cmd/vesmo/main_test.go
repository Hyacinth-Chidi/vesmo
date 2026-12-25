package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"vesmo/internal/dbtest"
	"vesmo/internal/fivesim"
	"vesmo/internal/fivesim/fivesimtest"
	"vesmo/internal/secrets"
)

const sample = "../../internal/fivesim/testdata/prices_sample.json"

// testEnv gives the CLI its own migrated schema and a fake 5SIM.
func testEnv(t *testing.T) (map[string]string, *fivesimtest.Server) {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	pool := dbtest.New(t) // skips when TEST_DATABASE_URL is unset
	schema := pool.Config().ConnConfig.RuntimeParams["search_path"]
	sep := "?"
	if strings.Contains(base, "?") {
		sep = "&"
	}
	fake := fivesimtest.NewServer(t)
	fake.ServePricesFile(sample)
	fake.SetCountries([]fivesim.Country{
		{Slug: "nigeria", Name: "Nigeria", ISO: "ng", Prefix: "+234"},
		{Slug: "usa", Name: "USA", ISO: "us", Prefix: "+1"},
		{Slug: "england", Name: "England", ISO: "gb", Prefix: "+44"},
	})
	return map[string]string{
		"DATABASE_URL":            base + sep + "search_path=" + schema,
		"HTTP_ADDR":               "127.0.0.1:0",
		"FIVESIM_BASE_URL":        fake.URL,
		"JWT_SECRET":              strings.Repeat("j", 32),
		"SETTINGS_ENCRYPTION_KEY": "a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2U=",
		"POLL_INTERVAL":           "50ms",
	}, fake
}

func cli(t *testing.T, env map[string]string, stdin string, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	err := run(context.Background(), args, func(k string) string { return env[k] }, strings.NewReader(stdin), &out)
	if err != nil {
		t.Fatalf("vesmo %s: %v\n%s", strings.Join(args, " "), err, out.String())
	}
	return out.String()
}

func call(t *testing.T, method, url, token string, body any) (int, map[string]any) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, url, r)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func TestServeSmoke(t *testing.T) {
	env, fake := testEnv(t)
	now := time.Now().UTC()
	fake.OnBuy(func(country, _, product, _ string) (int, string) {
		o := fivesim.Order{ID: 5001, Phone: "+15550005001", Operator: "virtual8", Product: product, Country: country,
			Status: "PENDING", Price: 6000, CreatedAt: now, Expires: now.Add(15 * time.Minute)}
		got := o
		got.Status = "RECEIVED"
		got.SMS = []fivesim.SMS{{CreatedAt: now.Add(time.Second), Sender: "WhatsApp", Text: "Your code is 271828", Code: "271828"}}
		fake.SetOrder(got) // the SMS is waiting for the poller's first check
		return 200, fivesimtest.OrderJSON(o)
	})

	cli(t, env, "", "settings", "set", "--credit-value-usd", "0.003667")
	cli(t, env, "test-key\n", "secrets", "set", "fivesim-api-key")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, []string{"serve"}, func(k string) string { return env[k] }, strings.NewReader(""), pw)
		pw.Close()
	}()
	line, err := bufio.NewReader(pr).ReadString('\n')
	if err != nil {
		t.Fatalf("no listening line: %v", err)
	}
	go func() { _, _ = io.Copy(io.Discard, pr) }()
	base := strings.TrimSpace(strings.TrimPrefix(line, "listening on "))
	if !strings.HasPrefix(base, "http://127.0.0.1:") {
		t.Fatalf("listening line %q", line)
	}

	st, tokens := call(t, "POST", base+"/v1/auth/register", "", map[string]string{"email": "a@x.com", "password": "password123"})
	if st != 201 {
		t.Fatalf("register %d %v", st, tokens)
	}
	tok := tokens["access_token"].(string)
	cli(t, env, "", "credits", "grant", "--email", "a@x.com", "--credits", "1000", "--reason", "smoke test")

	deadline := time.Now().Add(10 * time.Second)
	for {
		_, body := call(t, "GET", base+"/v1/catalog/services/whatsapp/countries", "", nil)
		list, _ := body["countries"].([]any)
		if len(list) > 0 && list[0].(map[string]any)["slug"] == "usa" && list[0].(map[string]any)["credits"] == float64(302) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("usa/whatsapp never listed at 302: %v", body)
		}
		time.Sleep(50 * time.Millisecond)
	}

	st, order := call(t, "POST", base+"/v1/orders", tok,
		map[string]any{"service": "whatsapp", "country": "usa", "credits": 302, "idempotency_key": "smoke-1"})
	if st != 201 {
		t.Fatalf("buy %d %v", st, order)
	}
	if _, h := fake.LastRequest("/user/buy/"); h.Get("Authorization") != "Bearer test-key" {
		t.Fatalf("5SIM saw Authorization %q", h.Get("Authorization"))
	}
	id := order["id"].(string)
	deadline = time.Now().Add(3 * time.Second)
	for {
		_, o := call(t, "GET", base+"/v1/orders/"+id, tok, nil)
		if sms, _ := o["sms"].([]any); o["status"] == "COMPLETED" && len(sms) == 1 &&
			sms[0].(map[string]any)["code"] == "271828" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("code never arrived: %v", o)
		}
		time.Sleep(25 * time.Millisecond)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve returned %v", err)
		}
	case <-time.After(11 * time.Second):
		t.Fatal("serve did not stop within 11s")
	}
}

func TestSettingsSetRejectsUnsafeValues(t *testing.T) {
	env, _ := testEnv(t)
	for _, args := range [][]string{
		{"settings", "set", "--markup-percent", "-100"},
		{"settings", "set", "--min-credits", "0"},
		{"settings", "set", "--credit-value-usd", "0"},
		{"settings", "set", "--credit-value-usd", "0.0036671"},
		{"settings", "set", "--fx-ngn", "1500"},
	} {
		err := run(context.Background(), args, func(k string) string { return env[k] }, strings.NewReader(""), io.Discard)
		if err == nil {
			t.Fatalf("%v accepted", args)
		}
	}
}

func TestSecretsShowIsMasked(t *testing.T) {
	env, _ := testEnv(t)
	cli(t, env, "abcd-efgh-1234\n", "secrets", "set", "fivesim-api-key")
	out := cli(t, env, "", "secrets", "show")
	if strings.Contains(out, "abcd-efgh") || !strings.Contains(out, "1234") {
		t.Fatalf("show output %q", out)
	}
}

func TestSecretsKeygen(t *testing.T) {
	out := cli(t, map[string]string{}, "", "secrets", "keygen")
	if len(strings.TrimSpace(out)) != 44 {
		t.Fatalf("keygen %q", out)
	}
}

func TestCLISecretNamesFromPackage(t *testing.T) {
	if secrets.Names["korapay-secret-key"] != "korapay_secret_key" {
		t.Fatal("korapay-secret-key missing from secrets.Names")
	}
}

func TestCLIAdminCreate(t *testing.T) {
	env, _ := testEnv(t)
	out := cli(t, env, "8chars!!\n", "admin", "create", "--email", "o@x.io")
	if !strings.Contains(out, "admin o@x.io created") || strings.Contains(out, "otpauth") || !strings.Contains(out, "Settings") {
		t.Fatalf("create output %q", out)
	}
	out = cli(t, env, "", "admin", "reset-totp", "--email", "o@x.io")
	if !strings.Contains(out, "two-step sign-in turned off") || strings.Contains(out, "otpauth") {
		t.Fatalf("reset output %q", out)
	}
	if out = cli(t, env, "", "admin", "disable", "--email", "o@x.io"); !strings.Contains(out, "disabled") {
		t.Fatalf("disable output %q", out)
	}
	var b bytes.Buffer
	err := run(context.Background(), []string{"admin", "create", "--email", "p@x.io"}, func(k string) string { return env[k] }, strings.NewReader("7chars!\n"), &b)
	if err == nil {
		t.Fatal("weak password accepted")
	}
}

func TestHealthcheck(t *testing.T) {
	check := func(status int, body, addr string) error {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/healthz" {
				status = 404
			}
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
		}))
		defer srv.Close()
		_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
		// No DATABASE_URL: the check asks the running server only.
		env := map[string]string{"HTTP_ADDR": addr + ":" + port}
		return run(context.Background(), []string{"healthcheck"}, func(k string) string { return env[k] }, strings.NewReader(""), io.Discard)
	}
	for _, addr := range []string{"127.0.0.1", "0.0.0.0", ""} {
		if err := check(200, `{"ok":true}`, addr); err != nil {
			t.Errorf("healthy on %q: %v", addr, err)
		}
	}
	if check(500, `{"ok":true}`, "0.0.0.0") == nil {
		t.Error("a 500 counted as healthy")
	}
	if check(200, `<html>login</html>`, "0.0.0.0") == nil {
		t.Error("another program's page counted as healthy")
	}
	env := map[string]string{"HTTP_ADDR": "127.0.0.1:1"}
	if run(context.Background(), []string{"healthcheck"}, func(k string) string { return env[k] }, strings.NewReader(""), io.Discard) == nil {
		t.Error("nothing listening counted as healthy")
	}
}
