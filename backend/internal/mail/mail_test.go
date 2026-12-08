package mail

import (
	"strings"
	"testing"
	"time"
)

func TestBuildMessage(t *testing.T) {
	b, err := buildMessage("a@x.com", "b@x.com", "Hi", "line1\nline2", time.Unix(0, 0).UTC())
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{"From: a@x.com\r\n", "To: b@x.com\r\n", "Subject: Hi\r\n", "Date: ", "MIME-Version: 1.0\r\n", "\r\n\r\nline1\r\nline2\r\n"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in %q", want, s)
		}
	}
	if strings.Contains(strings.ReplaceAll(s, "\r\n", ""), "\n") {
		t.Error("bare LF present")
	}
}

func TestBuildMessageRejectsInjection(t *testing.T) {
	if _, err := buildMessage("a@x.com", "b@x.com\r\nBcc: z@x.com", "Hi", "x", time.Now()); err == nil {
		t.Error("to injection accepted")
	}
	if _, err := buildMessage("a@x.com", "b@x.com", "Hi\nBcc: z", "x", time.Now()); err == nil {
		t.Error("subject injection accepted")
	}
}
