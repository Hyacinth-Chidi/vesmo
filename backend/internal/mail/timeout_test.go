package mail

import (
	"context"
	"net"
	"strconv"
	"testing"
	"time"
)

// An SMTP server that accepts the connection and then says nothing must not
// hang sign-up or password reset.
func TestSMTPSendTimesOutOnSilentServer(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			defer c.Close() // hold the connection open, send no greeting
		}
	}()
	host, port, _ := net.SplitHostPort(ln.Addr().String())
	p, _ := strconv.Atoi(port)
	m := SMTPMailer{Host: host, Port: p, From: "no-reply@example.com", Timeout: 200 * time.Millisecond}

	start := time.Now()
	err = m.Send(context.Background(), "a@x.com", "Your Vesmo code", "123456")
	if err == nil {
		t.Fatal("want a timeout error")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("Send took %v", d)
	}
}
