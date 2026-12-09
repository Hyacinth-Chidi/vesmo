package mail

import (
	"context"
	"errors"
	"testing"
)

var errNotSet = errors.New("not set")

func getter(m map[string]string) func(context.Context, string) (string, error) {
	return func(_ context.Context, name string) (string, error) {
		if v, ok := m[name]; ok {
			return v, nil
		}
		return "", errNotSet
	}
}

type recMailer struct{ to string }

func (r *recMailer) Send(_ context.Context, to, _, _ string) error { r.to = to; return nil }

func TestSettingsMailerFallsBackWhenNoServer(t *testing.T) {
	fb := &recMailer{}
	m := SettingsMailer{Get: getter(nil), IsNotSet: func(err error) bool { return errors.Is(err, errNotSet) }, Fallback: fb}
	if err := m.Send(context.Background(), "a@x.com", "s", "b"); err != nil {
		t.Fatal(err)
	}
	if fb.to != "a@x.com" {
		t.Fatal("fallback not used")
	}
}

func TestSMTPFromSettings(t *testing.T) {
	isNotSet := func(err error) bool { return errors.Is(err, errNotSet) }
	cases := []struct {
		name     string
		settings map[string]string
		want     SMTPMailer
		wantErr  bool
	}{
		{"host and port", map[string]string{"smtp_host": "smtp.example.com:465", "smtp_user": "u@example.com",
			"smtp_pass": "secretpass", "smtp_from": "Vesmo <no-reply@example.com>"},
			SMTPMailer{Host: "smtp.example.com", Port: 465, User: "u@example.com", Pass: "secretpass", From: "Vesmo <no-reply@example.com>"}, false},
		{"default port 587", map[string]string{"smtp_host": "smtp.example.com", "smtp_from": "no-reply@example.com"},
			SMTPMailer{Host: "smtp.example.com", Port: 587, From: "no-reply@example.com"}, false},
		{"bad port", map[string]string{"smtp_host": "smtp.example.com:abc", "smtp_from": "x@example.com"}, SMTPMailer{}, true},
		{"missing from", map[string]string{"smtp_host": "smtp.example.com:587"}, SMTPMailer{}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok, err := smtpFromSettings(context.Background(), getter(c.settings), isNotSet)
			if c.wantErr {
				if err == nil {
					t.Fatalf("want error, got %+v", got)
				}
				return
			}
			if err != nil || !ok || got != c.want {
				t.Fatalf("got %+v ok=%v err=%v", got, ok, err)
			}
		})
	}
}
