package auth

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/api/idtoken"
)

// GoogleIdentity is the verified content of a Google ID token.
type GoogleIdentity struct {
	Sub, Email, Name string
	EmailVerified    bool
}

// IDTokenVerifier validates a Google ID token.
type IDTokenVerifier interface {
	Verify(ctx context.Context, idToken string) (GoogleIdentity, error)
}

// GoogleIDTokenVerifier validates tokens against Google's keys for any of the
// configured audiences (OAuth client IDs).
// GoogleIDTokenVerifier validates Google ID tokens against the app's OAuth
// client IDs. AudiencesFunc, when set, is consulted on every call (the IDs are
// admin-managed settings); otherwise the fixed Audiences are used.
type GoogleIDTokenVerifier struct {
	Audiences     []string
	AudiencesFunc func(context.Context) ([]string, error)
}

// ErrGoogleUnavailable means Google sign-in is not configured yet.
var ErrGoogleUnavailable = errors.New("auth: google sign-in is not configured")

// Verify implements IDTokenVerifier.
func (v GoogleIDTokenVerifier) Verify(ctx context.Context, idToken string) (GoogleIdentity, error) {
	auds := v.Audiences
	if v.AudiencesFunc != nil {
		a, err := v.AudiencesFunc(ctx)
		if err != nil {
			return GoogleIdentity{}, fmt.Errorf("%w: %v", ErrGoogleUnavailable, err)
		}
		auds = a
	}
	if len(auds) == 0 {
		return GoogleIdentity{}, ErrGoogleUnavailable
	}
	var last error
	for _, aud := range auds {
		p, err := idtoken.Validate(ctx, idToken, aud)
		if err != nil {
			last = err
			continue
		}
		id := GoogleIdentity{Sub: p.Subject}
		id.Email, _ = p.Claims["email"].(string)
		id.Name, _ = p.Claims["name"].(string)
		switch ev := p.Claims["email_verified"].(type) {
		case bool:
			id.EmailVerified = ev
		case string:
			id.EmailVerified = ev == "true"
		}
		return id, nil
	}
	return GoogleIdentity{}, last
}
