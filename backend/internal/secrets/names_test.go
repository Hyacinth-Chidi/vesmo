package secrets

import (
	"bytes"
	"errors"
	"testing"
)

func TestSealOpenRoundTrip(t *testing.T) {
	s, _, _ := newStore(t)
	b := []byte("totp-secret-bytes")
	nonce, ct, err := s.Seal("admin_totp:1", b)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Open("admin_totp:1", nonce, ct)
	if err != nil || !bytes.Equal(got, b) {
		t.Fatalf("Open = %q, %v", got, err)
	}
	if _, err := s.Open("admin_totp:2", nonce, ct); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("Open with other aad = %v, want ErrDecrypt", err)
	}
}

func TestValidateServiceAccount(t *testing.T) {
	good := `{"type":"service_account","client_email":"a@b.iam.gserviceaccount.com","private_key":"-----BEGIN PRIVATE KEY-----\n..."}`
	if err := ValidateServiceAccount(good); err != nil {
		t.Fatalf("good rejected: %v", err)
	}
	for _, bad := range []string{
		"not json",
		`{"type":"authorized_user","client_email":"a@b","private_key":"k"}`,
		`{"type":"service_account","private_key":"k"}`,
		`{"type":"service_account","client_email":"a@b"}`,
	} {
		if err := ValidateServiceAccount(bad); !errors.Is(err, ErrBadServiceAccount) {
			t.Errorf("ValidateServiceAccount(%q) = %v", bad, err)
		}
	}
}

func TestNamesCoverOrder(t *testing.T) {
	if Names["korapay-secret-key"] != KorapaySecretKey || KorapaySecretKey != "korapay_secret_key" {
		t.Fatal("korapay name missing")
	}
	for _, n := range Order {
		if _, ok := Names[n]; !ok {
			t.Errorf("Order entry %q not in Names", n)
		}
	}
	if len(Order) != len(Names) {
		t.Errorf("Order has %d, Names %d", len(Order), len(Names))
	}
}
