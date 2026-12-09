package admin

import (
	"encoding/base32"
	"strings"
	"testing"
)

func TestTOTPRFC6238Vectors(t *testing.T) {
	raw := []byte("12345678901234567890")
	cases := map[int64]string{59 / 30: "287082", 1111111109 / 30: "081804", 1234567890 / 30: "005924", 2000000000 / 30: "279037"}
	for step, want := range cases {
		if got := TOTPCode(raw, step); got != want {
			t.Errorf("step %d: got %s, want %s", step, got, want)
		}
	}
}

func TestNewTOTPSecretAndURI(t *testing.T) {
	raw, b32, err := NewTOTPSecret()
	if err != nil || len(raw) != 20 {
		t.Fatalf("secret %d bytes, %v", len(raw), err)
	}
	dec, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(b32)
	if err != nil || string(dec) != string(raw) || strings.Contains(b32, "=") {
		t.Fatalf("b32 %q does not encode raw", b32)
	}
	uri := OTPAuthURI("o@x.io", b32)
	if !strings.HasPrefix(uri, "otpauth://totp/Vesmo:o@x.io?secret="+b32) || !strings.Contains(uri, "issuer=Vesmo") ||
		!strings.Contains(uri, "digits=6") || !strings.Contains(uri, "period=30") {
		t.Fatalf("uri = %s", uri)
	}
}
