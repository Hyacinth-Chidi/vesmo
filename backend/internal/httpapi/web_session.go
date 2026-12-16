package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"vesmo/internal/auth"
)

// refreshCookie holds the website's refresh token. Page scripts can't read
// it (HttpOnly), and the browser only sends it to the sign-in endpoints.
const refreshCookie = "vesmo_refresh"

// webClient reports whether the request comes from the Vesmo website.
func webClient(r *http.Request) bool {
	return r.Header.Get("X-Vesmo-Client") == "web"
}

func clientOf(r *http.Request) auth.Client {
	if webClient(r) {
		return auth.ClientWeb
	}
	return auth.ClientApp
}

// websiteURL is the address website sign-in renewals must come from.
func (a *api) websiteURL(ctx context.Context) (string, error) {
	var u string
	if err := a.DB.QueryRow(ctx, `SELECT website_url FROM settings WHERE id = 1`).Scan(&u); err != nil {
		return "", fmt.Errorf("httpapi: website url: %w", err)
	}
	return u, nil
}

// sameOrigin compares scheme and host:port. An empty or malformed origin
// never matches.
func sameOrigin(origin, website string) bool {
	o, err1 := url.Parse(strings.TrimSpace(origin))
	s, err2 := url.Parse(strings.TrimSpace(website))
	if err1 != nil || err2 != nil || o.Scheme == "" || o.Host == "" || s.Host == "" {
		return false
	}
	return strings.EqualFold(o.Scheme, s.Scheme) && strings.EqualFold(hostPort(o), hostPort(s))
}

func hostPort(u *url.URL) string {
	port := u.Port()
	if port == "" || (u.Scheme == "https" && port == "443") || (u.Scheme == "http" && port == "80") {
		return u.Hostname()
	}
	return u.Hostname() + ":" + port
}

func setRefreshCookie(w http.ResponseWriter, t auth.Tokens) {
	// Each renewal restarts the session, so the cookie lasts the full length.
	maxAge := int(t.Client.RefreshTTL() / time.Second)
	http.SetCookie(w, &http.Cookie{
		Name: refreshCookie, Value: t.RefreshToken, Path: "/v1/auth/",
		MaxAge: maxAge, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	})
}

func clearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: refreshCookie, Value: "", Path: "/v1/auth/",
		MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	})
}

// cookieToken returns the website's refresh token from its cookie, after
// checking the request really comes from the website. ok is false when an
// answer has already been written.
func (a *api) cookieToken(w http.ResponseWriter, r *http.Request) (token string, ok bool) {
	website, err := a.websiteURL(r.Context())
	if err != nil {
		a.fail(w, r, err)
		return "", false
	}
	if !sameOrigin(r.Header.Get("Origin"), website) {
		writeError(w, http.StatusForbidden, "bad_origin", "Sign in again on the Vesmo website.", nil)
		return "", false
	}
	c, err := r.Cookie(refreshCookie)
	if err != nil || c.Value == "" {
		clearRefreshCookie(w)
		writeError(w, http.StatusUnauthorized, "unauthorized", "Please sign in again.", nil)
		return "", false
	}
	return c.Value, true
}
