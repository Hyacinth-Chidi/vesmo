package auth

import (
	"context"
	"errors"
	"testing"
)

// Reuse detection (revoke every session) is for a refresh token that was
// already rotated — a sign of theft. A token that was merely logged out must
// not sign the customer out of their other devices.
func TestLoggedOutTokenDoesNotRevokeOtherDevices(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	phone, err := e.svc.Register(ctx, "a@x.com", "password123", "A", ClientApp)
	if err != nil {
		t.Fatal(err)
	}
	tablet, err := e.svc.Login(ctx, "a@x.com", "password123", ClientApp)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Logout(ctx, phone.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Refresh(ctx, phone.RefreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("logged-out token: err = %v", err)
	}
	if _, err := e.svc.Refresh(ctx, tablet.RefreshToken); err != nil {
		t.Fatalf("other device was signed out: %v", err)
	}
}
