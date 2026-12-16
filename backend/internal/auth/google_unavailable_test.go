package auth

import (
	"context"
	"errors"
	"testing"
)

// While the owner has not entered Google client IDs in the admin settings,
// Google sign-in is "unavailable", not "bad token".
func TestGoogleVerifierWithoutClientIDsIsUnavailable(t *testing.T) {
	v := GoogleIDTokenVerifier{AudiencesFunc: func(context.Context) ([]string, error) { return nil, nil }}
	if _, err := v.Verify(context.Background(), "token"); !errors.Is(err, ErrGoogleUnavailable) {
		t.Fatalf("err = %v", err)
	}
}

func TestGoogleSignInPassesUnavailableThrough(t *testing.T) {
	e := setup(t)
	e.g.err = ErrGoogleUnavailable
	if _, err := e.svc.GoogleSignIn(context.Background(), "token", ClientApp); !errors.Is(err, ErrGoogleUnavailable) {
		t.Fatalf("err = %v", err)
	}
}
