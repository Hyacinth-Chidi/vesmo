package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"vesmo/internal/admin"
	"vesmo/internal/ratelimit"
)

type adminCtxKey struct{}

// adminRoutes registers the admin API under /admin/v1/. Every write handler
// audits itself; adminAuthed guards everything except login.
func (a *api) adminRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /admin/v1/login", a.adminLogin)
	mux.HandleFunc("POST /admin/v1/logout", a.adminAuthed(a.adminLogout))
	mux.HandleFunc("GET /admin/v1/dashboard", a.adminAuthed(a.adminDashboard))
	a.adminSettingsRoutes(mux)
	a.adminOpsRoutes(mux)
	a.adminPeopleRoutes(mux)
}

func (a *api) adminReady(w http.ResponseWriter) bool {
	if a.Admin == nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "Admin is not available.", nil)
		return false
	}
	return true
}

func bearer(r *http.Request) string {
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return ""
	}
	return strings.TrimSpace(tok)
}

// adminAuthed requires a live admin session and puts the admin id in the context.
func (a *api) adminAuthed(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.adminReady(w) {
			return
		}
		tok := bearer(r)
		if tok == "" {
			writeError(w, http.StatusUnauthorized, "unauthorized", "Please sign in.", nil)
			return
		}
		id, err := a.Admin.Authenticate(r.Context(), tok)
		if err != nil {
			if !errors.Is(err, admin.ErrInvalidSession) {
				a.Log.ErrorContext(r.Context(), "httpapi: admin auth", "err", err)
			}
			writeError(w, http.StatusUnauthorized, "unauthorized", "Please sign in again.", nil)
			return
		}
		h(w, r.WithContext(context.WithValue(r.Context(), adminCtxKey{}, id)))
	}
}

func adminID(r *http.Request) int64 { id, _ := r.Context().Value(adminCtxKey{}).(int64); return id }

// audit records an admin action, logging (not failing) on error. Use
// admin.Audit inside a transaction when the change itself is transactional.
func (a *api) audit(r *http.Request, action, target string, detail any) {
	if err := admin.Audit(r.Context(), a.DB, adminID(r), action, target, detail, ratelimit.ClientIP(r)); err != nil {
		a.Log.ErrorContext(r.Context(), "httpapi: audit", "action", action, "err", err)
	}
}

func (a *api) adminLogin(w http.ResponseWriter, r *http.Request) {
	if !a.adminReady(w) {
		return
	}
	ip := ratelimit.ClientIP(r)
	if !a.AdminLimiter.Allow("admin:" + ip) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many attempts. Try again in a minute.", nil)
		return
	}
	var req struct{ Email, Password, Code string }
	if !decode(w, r, &req) {
		return
	}
	s, err := a.Admin.Login(r.Context(), req.Email, req.Password, req.Code, ip)
	switch {
	case errors.Is(err, admin.ErrBadLogin):
		writeError(w, http.StatusUnauthorized, "bad_login", "Wrong email, password or code.", nil)
		return
	case errors.Is(err, admin.ErrLocked):
		writeError(w, http.StatusLocked, "locked", "Too many failed sign-ins. Try again in 15 minutes.", nil)
		return
	case err != nil:
		a.fail(w, r, err)
		return
	}
	if err := admin.Audit(r.Context(), a.DB, s.AdminID, "admin.login", "", nil, ip); err != nil {
		a.Log.ErrorContext(r.Context(), "httpapi: audit login", "err", err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": s.Token, "expires_at": s.ExpiresAt.UTC().Format(time.RFC3339)})
}

func (a *api) adminLogout(w http.ResponseWriter, r *http.Request) {
	if err := a.Admin.Logout(r.Context(), bearer(r)); err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "admin.logout", "", nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// adminDashboard is filled in by Task 17.
func (a *api) adminDashboard(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{})
}
