package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"

	"vesmo/internal/db"
)

const (
	accessTTL = 15 * time.Minute

	// reuseGrace is how soon after a rotation the old refresh token may turn
	// up again without counting as theft: a renewal whose answer was lost,
	// or two renewals racing. That request still fails; nothing else ends.
	reuseGrace = 30 * time.Second
)

// Client is who holds a refresh token: the app or the website.
type Client string

const (
	ClientApp Client = "app"
	ClientWeb Client = "web"
)

// RefreshTTL is how long a session lasts since it was last used: 60 days in
// the app, 30 on the website (browsers are more often shared).
func (c Client) RefreshTTL() time.Duration {
	if c == ClientWeb {
		return 30 * 24 * time.Hour
	}
	return 60 * 24 * time.Hour
}

func (c Client) valid() Client {
	if c == ClientWeb {
		return ClientWeb
	}
	return ClientApp
}

// Tokens is an access/refresh pair returned to the client.
type Tokens struct {
	AccessToken     string
	AccessExpiresAt time.Time
	RefreshToken    string
	UserID          int64 // whose tokens these are (not sent to the app)

	Client           Client    // who holds the refresh token
	RefreshExpiresAt time.Time // when the refresh token expires unless used
}

// Claims are the verified contents of an access token.
type Claims struct{ UserID int64 }

func hashToken(tok string) []byte {
	h := sha256.Sum256([]byte(tok))
	return h[:]
}

func (s *Service) newAccessToken(userID int64) (string, time.Time, error) {
	now := s.Now()
	exp := now.Add(accessTTL)
	c := jwt.RegisteredClaims{
		Subject:   strconv.FormatInt(userID, 10),
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(exp),
	}
	str, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(s.JWTSecret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("auth: sign access token: %w", err)
	}
	return str, exp, nil
}

// Authenticate verifies an access token (HS256 only) and returns its claims.
func (s *Service) Authenticate(accessToken string) (Claims, error) {
	p := jwt.NewParser(
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithTimeFunc(s.Now),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
	)
	var rc jwt.RegisteredClaims
	tok, err := p.ParseWithClaims(accessToken, &rc, func(*jwt.Token) (any, error) { return s.JWTSecret, nil })
	if err != nil || !tok.Valid {
		return Claims{}, ErrInvalidToken
	}
	id, err := strconv.ParseInt(rc.Subject, 10, 64)
	if err != nil || id <= 0 {
		return Claims{}, ErrInvalidToken
	}
	return Claims{UserID: id}, nil
}

// issueTokens creates a new access token and a stored refresh token; it returns the new refresh row id.
func (s *Service) issueTokens(ctx context.Context, q db.Querier, userID int64, c Client) (Tokens, int64, error) {
	c = c.valid()
	access, exp, err := s.newAccessToken(userID)
	if err != nil {
		return Tokens{}, 0, err
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return Tokens{}, 0, fmt.Errorf("auth: random: %w", err)
	}
	refresh := base64.RawURLEncoding.EncodeToString(raw)
	var id int64
	refreshExp := s.Now().Add(c.RefreshTTL())
	err = q.QueryRow(ctx,
		`INSERT INTO refresh_tokens (user_id, token_hash, expires_at, client) VALUES ($1,$2,$3,$4) RETURNING id`,
		userID, hashToken(refresh), refreshExp, string(c)).Scan(&id)
	if err != nil {
		return Tokens{}, 0, fmt.Errorf("auth: store refresh token: %w", err)
	}
	return Tokens{AccessToken: access, AccessExpiresAt: exp, RefreshToken: refresh, UserID: userID,
		Client: c, RefreshExpiresAt: refreshExp}, id, nil
}

func (s *Service) revokeAll(ctx context.Context, q db.Querier, userID int64) error {
	_, err := q.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`, userID, s.Now())
	if err != nil {
		return fmt.Errorf("auth: revoke tokens: %w", err)
	}
	return nil
}

// Refresh rotates a refresh token. Presenting one that was already rotated or
// revoked is treated as theft: every session of that user is revoked.
func (s *Service) Refresh(ctx context.Context, refreshToken string) (Tokens, error) {
	var out Tokens
	var verdict error
	err := db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		var (
			id, userID int64
			expires    time.Time
			revoked    *time.Time
			replacedBy *int64
			client     string
		)
		err := tx.QueryRow(ctx,
			`SELECT id, user_id, expires_at, revoked_at, replaced_by, client FROM refresh_tokens WHERE token_hash = $1 FOR UPDATE`,
			hashToken(refreshToken)).Scan(&id, &userID, &expires, &revoked, &replacedBy, &client)
		if errors.Is(err, pgx.ErrNoRows) {
			verdict = ErrInvalidToken
			return nil
		}
		if err != nil {
			return fmt.Errorf("auth: load refresh token: %w", err)
		}
		if revoked != nil {
			// A token that was already rotated is being replayed: likely
			// theft, so revoke every session (committed despite the error).
			// Within reuseGrace of the rotation it's far more likely a lost
			// answer or a race, so only this request fails. A token revoked
			// by logout or a password reset is just dead.
			if replacedBy != nil && s.Now().Sub(*revoked) >= reuseGrace {
				if err := s.revokeAll(ctx, tx, userID); err != nil {
					return err
				}
			}
			verdict = ErrInvalidToken
			return nil
		}
		if !s.Now().Before(expires) {
			verdict = ErrInvalidToken
			return nil
		}
		var blocked *time.Time
		if err := tx.QueryRow(ctx, `SELECT blocked_at FROM users WHERE id = $1`, userID).Scan(&blocked); err != nil {
			return fmt.Errorf("auth: load user: %w", err)
		}
		if blocked != nil {
			verdict = ErrBlocked
			return nil
		}
		t, newID, err := s.issueTokens(ctx, tx, userID, Client(client))
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = $2, replaced_by = $3 WHERE id = $1`, id, s.Now(), newID); err != nil {
			return fmt.Errorf("auth: rotate refresh token: %w", err)
		}
		out = t
		return nil
	})
	if err != nil {
		return Tokens{}, err
	}
	if verdict != nil {
		return Tokens{}, verdict
	}
	return out, nil
}

// Logout revokes one refresh token. Unknown tokens are ignored.
func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	_, err := s.DB.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = $2 WHERE token_hash = $1 AND revoked_at IS NULL`,
		hashToken(refreshToken), s.Now())
	if err != nil {
		return fmt.Errorf("auth: logout: %w", err)
	}
	return nil
}
