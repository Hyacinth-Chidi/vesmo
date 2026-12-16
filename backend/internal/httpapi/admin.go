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
	mux.HandleFunc("GET /admin/v1/me", a.adminAuthed(a.adminMe))
	mux.HandleFunc("POST /admin/v1/me/two-step/setup", a.adminAuthed(a.adminTwoStepSetup))
	mux.HandleFunc("POST /admin/v1/me/two-step/enable", a.adminAuthed(a.adminTwoStepEnable))
	mux.HandleFunc("POST /admin/v1/me/two-step/disable", a.adminAuthed(a.adminTwoStepDisable))
	mux.HandleFunc("GET /admin/v1/services", a.adminAuthed(a.adminServices))
	mux.HandleFunc("GET /admin/v1/support", a.adminAuthed(a.adminSupportList))
	mux.HandleFunc("GET /admin/v1/support/counts", a.adminAuthed(a.adminSupportCounts))
	mux.HandleFunc("GET /admin/v1/support/{id}", a.adminAuthed(a.adminSupportGet))
	mux.HandleFunc("POST /admin/v1/support/{id}/messages", a.adminAuthed(a.adminSupportReply))
	mux.HandleFunc("POST /admin/v1/support/{id}/close", a.adminAuthed(a.adminSupportStatus("closed", "support.close")))
	mux.HandleFunc("POST /admin/v1/support/{id}/reopen", a.adminAuthed(a.adminSupportStatus("open", "support.reopen")))
	mux.HandleFunc("GET /admin/v1/legal", a.adminAuthed(a.adminLegalDocs))
	mux.HandleFunc("PUT /admin/v1/legal/{doc}", a.adminAuthed(a.adminSaveLegalDoc))
	mux.HandleFunc("GET /admin/v1/services/{slug}/logo", a.adminAuthed(a.logo))
	mux.HandleFunc("PUT /admin/v1/services/{slug}/logo", a.adminAuthed(a.adminPutLogo))
	mux.HandleFunc("DELETE /admin/v1/services/{slug}/logo", a.adminAuthed(a.adminDeleteLogo))
	a.adminSettingsRoutes(mux)
	a.adminCurrencyRoutes(mux)
	a.adminOpsRoutes(mux)
	a.adminPeopleRoutes(mux)
	a.adminMoneyRoutes(mux)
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
	case errors.Is(err, admin.ErrCodeRequired):
		writeError(w, http.StatusUnauthorized, "code_required", "Enter the 6-digit code from your authenticator app.", nil)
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

func (a *api) adminMe(w http.ResponseWriter, r *http.Request) {
	var email string
	var twoStep bool
	if err := a.DB.QueryRow(r.Context(), `SELECT email, totp_ct IS NOT NULL FROM admins WHERE id = $1`, adminID(r)).
		Scan(&email, &twoStep); err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": adminID(r), "email": email, "two_step": twoStep})
}

// adminTwoStepSetup starts turning two-step sign-in on: the key and link for
// the authenticator app. Nothing changes until a code confirms it.
func (a *api) adminTwoStepSetup(w http.ResponseWriter, r *http.Request) {
	key, uri, err := a.Admin.SetUpTwoStep(r.Context(), adminID(r))
	if a.twoStepFailed(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"key": key, "uri": uri})
}

func (a *api) adminTwoStepEnable(w http.ResponseWriter, r *http.Request) {
	a.twoStepChange(w, r, a.Admin.EnableTwoStep, "admin.two_step.on")
}

func (a *api) adminTwoStepDisable(w http.ResponseWriter, r *http.Request) {
	a.twoStepChange(w, r, a.Admin.DisableTwoStep, "admin.two_step.off")
}

func (a *api) twoStepChange(w http.ResponseWriter, r *http.Request, change func(context.Context, int64, string) error, action string) {
	var req struct{ Code string }
	if !decode(w, r, &req) {
		return
	}
	if a.twoStepFailed(w, r, change(r.Context(), adminID(r), req.Code)) {
		return
	}
	a.audit(r, action, "", nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// twoStepFailed answers a two-step error. A wrong code is 400, never 401: the
// panel treats a 401 as "signed out".
func (a *api) twoStepFailed(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, admin.ErrBadCode):
		writeError(w, http.StatusBadRequest, "bad_code", "That code didn't match. Use the newest code in your authenticator app.", nil)
	case errors.Is(err, admin.ErrLocked):
		writeError(w, http.StatusLocked, "locked", "Too many wrong codes. Try again in 15 minutes.", nil)
	case errors.Is(err, admin.ErrNoSetup):
		writeError(w, http.StatusConflict, "no_setup", "Press \"Turn on\" again to get a new QR code.", nil)
	case errors.Is(err, admin.ErrTwoStepOn):
		writeError(w, http.StatusConflict, "two_step_on", "Two-step sign-in is already on.", nil)
	case errors.Is(err, admin.ErrTwoStepOff):
		writeError(w, http.StatusConflict, "two_step_off", "Two-step sign-in is already off.", nil)
	default:
		a.fail(w, r, err)
	}
	return true
}

// adminServices searches the catalogue's services for the pricing screens.
func (a *api) adminServices(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items, err := a.Catalog.Services(r.Context(), q.Get("q"), q.Get("popular") == "1", clampInt(q.Get("limit"), 50, 1, 200))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	type svc struct {
		Slug         string `json:"slug"`
		Name         string `json:"name"`
		PopularRank  *int   `json:"popular_rank"`
		InStock      bool   `json:"in_stock"`
		CountryCount int    `json:"country_count"`
		LogoSource   any    `json:"logo_source"`
	}
	slugs := make([]string, len(items))
	for i, it := range items {
		slugs[i] = it.Slug
	}
	uploaded := map[string]bool{}
	rows, err := a.DB.Query(r.Context(), `SELECT product FROM service_logos WHERE product = ANY($1)`, slugs)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			rows.Close()
			a.fail(w, r, err)
			return
		}
		uploaded[p] = true
	}
	rows.Close()
	out := make([]svc, len(items))
	for i, it := range items {
		out[i] = svc{Slug: it.Slug, Name: it.Name, PopularRank: it.PopularRank, InStock: it.InStock, CountryCount: it.CountryCount,
			LogoSource: logoSource(uploaded[it.Slug], it.Slug, it.Name)}
	}
	writeJSON(w, http.StatusOK, map[string]any{"services": out})
}
