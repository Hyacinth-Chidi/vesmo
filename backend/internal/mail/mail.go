// Package mail sends transactional email.
package mail

import (
	"context"
	"crypto/tls"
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
	Timeout    time.Duration // whole conversation; defaultSMTPTimeout when 0
}

// defaultSMTPTimeout bounds one send so a stuck mail server cannot hang a
// sign-up or password-reset request.
const defaultSMTPTimeout = 20 * time.Second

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
	timeout := m.Timeout
	if timeout <= 0 {
		timeout = defaultSMTPTimeout
	}
	deadline := time.Now().Add(timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	addr := net.JoinHostPort(m.Host, strconv.Itoa(m.Port))
	conn, err := (&net.Dialer{Deadline: deadline}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("mail: dial %s: %w", addr, err)
	}
	defer conn.Close()
	// One deadline for the whole conversation: net/smtp has no timeouts of its own.
	if err := conn.SetDeadline(deadline); err != nil {
		return fmt.Errorf("mail: deadline: %w", err)
	}
	c, err := smtp.NewClient(conn, m.Host)
	if err != nil {
		return fmt.Errorf("mail: greeting: %w", err)
	}
	defer c.Close()
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: m.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("mail: starttls: %w", err)
		}
	}
	if m.User != "" {
		if err := c.Auth(smtp.PlainAuth("", m.User, m.Pass, m.Host)); err != nil {
			return fmt.Errorf("mail: auth: %w", err)
		}
	}
	if err := c.Mail(envelopeAddr(m.From)); err != nil {
		return fmt.Errorf("mail: from: %w", err)
	}
	if err := c.Rcpt(envelopeAddr(to)); err != nil {
		return fmt.Errorf("mail: rcpt: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("mail: data: %w", err)
	}
	if _, err := w.Write(msg); err != nil {
		return fmt.Errorf("mail: write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mail: send: %w", err)
	}
	return c.Quit()
}

// envelopeAddr extracts the bare address from "Name <addr>" for SMTP commands.
func envelopeAddr(s string) string {
	if i, j := strings.LastIndex(s, "<"), strings.LastIndex(s, ">"); i >= 0 && j > i {
		return s[i+1 : j]
	}
	return strings.TrimSpace(s)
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
