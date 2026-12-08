// Package mail sends transactional email.
package mail

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// Mailer sends a plain-text message.
type Mailer interface {
	Send(ctx context.Context, to, subject, body string) error
}

// LogMailer logs the subject and body instead of sending. DEVELOPMENT ONLY:
// bodies contain one-time codes, so never use it in production.
type LogMailer struct{ Log *slog.Logger }

// Send logs the message.
func (m LogMailer) Send(ctx context.Context, to, subject, body string) error {
	log := m.Log
	if log == nil {
		log = slog.Default()
	}
	log.InfoContext(ctx, "mail (dev log mailer)", "to", to, "subject", subject, "body", body)
	return nil
}

// SMTPMailer sends through an SMTP server using PlainAuth; STARTTLS is used when offered.
type SMTPMailer struct {
	Host       string
	Port       int
	User, Pass string
	From       string
}

var errHeaderInjection = errors.New("mail: CR/LF not allowed in header fields")

// Send delivers the message.
func (m SMTPMailer) Send(ctx context.Context, to, subject, body string) error {
	msg, err := buildMessage(m.From, to, subject, body, time.Now())
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	addr := net.JoinHostPort(m.Host, strconv.Itoa(m.Port))
	var auth smtp.Auth
	if m.User != "" {
		auth = smtp.PlainAuth("", m.User, m.Pass, m.Host)
	}
	return smtp.SendMail(addr, auth, m.From, []string{to}, msg)
}

// buildMessage renders an RFC 5322 message with CRLF line endings.
func buildMessage(from, to, subject, body string, now time.Time) ([]byte, error) {
	for _, f := range []string{from, to, subject} {
		if strings.ContainsAny(f, "\r\n") {
			return nil, errHeaderInjection
		}
	}
	body = strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\n", "\r\n")
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\n", from)
	fmt.Fprintf(&b, "To: %s\r\n", to)
	fmt.Fprintf(&b, "Subject: %s\r\n", subject)
	fmt.Fprintf(&b, "Date: %s\r\n", now.Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n")
	b.WriteString("\r\n")
	b.WriteString(body)
	b.WriteString("\r\n")
	return []byte(b.String()), nil
}
