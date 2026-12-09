// Package admin holds admin accounts (password + TOTP), sessions, the audit
// log and the read models behind the admin API.
package admin

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewTOTPSecret returns a 160-bit secret and its unpadded base32 form.
func NewTOTPSecret() ([]byte, string, error) {
	raw := make([]byte, 20)
	if _, err := rand.Read(raw); err != nil {
		return nil, "", fmt.Errorf("admin: totp secret: %w", err)
	}
	return raw, b32.EncodeToString(raw), nil
}

// TOTPCode is the RFC 6238 code (HMAC-SHA1, 6 digits) for a 30-second step.
func TOTPCode(raw []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	m := hmac.New(sha1.New, raw)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", v%1000000)
}

// OTPAuthURI is the authenticator-app enrolment link.
func OTPAuthURI(email, secretB32 string) string {
	return "otpauth://totp/Vesmo:" + url.PathEscape(email) + "?secret=" + url.QueryEscape(secretB32) +
		"&issuer=Vesmo&digits=6&period=30"
}
