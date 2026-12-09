package mail

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
)

const defaultSMTPPort = 587

// SettingsMailer reads the SMTP login from admin-managed settings on every
// send, so the owner can change it without a restart. Settings: smtp_host
// ("host" or "host:port"), smtp_user, smtp_pass, smtp_from. While smtp_host is
// not set, mail goes to Fallback (the dev LogMailer).
type SettingsMailer struct {
	Get      func(ctx context.Context, name string) (string, error)
	IsNotSet func(error) bool
	Fallback Mailer
}

func (m SettingsMailer) Send(ctx context.Context, to, subject, body string) error {
	smtp, ok, err := smtpFromSettings(ctx, m.Get, m.IsNotSet)
	if err != nil {
		return err
	}
	if !ok {
		return m.Fallback.Send(ctx, to, subject, body)
	}
	return smtp.Send(ctx, to, subject, body)
}

// smtpFromSettings builds the SMTP mailer; ok is false when no server is set.
func smtpFromSettings(ctx context.Context, get func(context.Context, string) (string, error),
	isNotSet func(error) bool) (SMTPMailer, bool, error) {
	read := func(name string) (string, error) {
		v, err := get(ctx, name)
		if err != nil && isNotSet(err) {
			return "", nil
		}
		if err != nil {
			return "", fmt.Errorf("mail: reading %s: %w", name, err)
		}
		return v, nil
	}
	hostport, err := read("smtp_host")
	if err != nil || hostport == "" {
		return SMTPMailer{}, false, err
	}
	m := SMTPMailer{Host: hostport, Port: defaultSMTPPort}
	if h, p, splitErr := net.SplitHostPort(hostport); splitErr == nil {
		port, convErr := strconv.Atoi(p)
		if convErr != nil || port <= 0 || port > 65535 {
			return SMTPMailer{}, false, fmt.Errorf("mail: invalid smtp_host port %q", p)
		}
		m.Host, m.Port = h, port
	}
	if m.User, err = read("smtp_user"); err != nil {
		return SMTPMailer{}, false, err
	}
	if m.Pass, err = read("smtp_pass"); err != nil {
		return SMTPMailer{}, false, err
	}
	if m.From, err = read("smtp_from"); err != nil {
		return SMTPMailer{}, false, err
	}
	if m.From == "" {
		return SMTPMailer{}, false, errors.New("mail: smtp_from is not set")
	}
	return m, true, nil
}
