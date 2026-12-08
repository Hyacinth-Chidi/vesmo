package auth

import (
	"context"
	"errors"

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
type GoogleIDTokenVerifier struct{ Audiences []string }

// Verify implements IDTokenVerifier.
func (v GoogleIDTokenVerifier) Verify(ctx context.Context, idToken string) (GoogleIdentity, error) {
	var last error = errors.New("auth: no google audiences configured")
	for _, aud := range v.Audiences {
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
