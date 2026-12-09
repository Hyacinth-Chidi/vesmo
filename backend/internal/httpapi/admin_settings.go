package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"vesmo/internal/admin"
	"vesmo/internal/catalog"
	"vesmo/internal/db"
	"vesmo/internal/payments"
	"vesmo/internal/ratelimit"
	"vesmo/internal/secrets"
)

func (a *api) adminSettingsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin/v1/settings", a.adminAuthed(a.adminGetSettings))
	mux.HandleFunc("PUT /admin/v1/settings", a.adminAuthed(a.adminPutSettings))
	mux.HandleFunc("GET /admin/v1/fx-history", a.adminAuthed(a.adminFXHistory))
	mux.HandleFunc("GET /admin/v1/markups", a.adminAuthed(a.adminMarkups))
	mux.HandleFunc("PUT /admin/v1/markups/{product}", a.adminAuthed(a.adminSetMarkup))
	mux.HandleFunc("DELETE /admin/v1/markups/{product}", a.adminAuthed(a.adminClearMarkup))
	mux.HandleFunc("PUT /admin/v1/popular", a.adminAuthed(a.adminSetPopular))
	mux.HandleFunc("GET /admin/v1/secrets", a.adminAuthed(a.adminSecrets))
	mux.HandleFunc("PUT /admin/v1/secrets/{name}", a.adminAuthed(a.adminSetSecret))
	mux.HandleFunc("DELETE /admin/v1/secrets/{name}", a.adminAuthed(a.adminDeleteSecret))
	mux.HandleFunc("POST /admin/v1/secrets/fivesim-api-key/test", a.adminAuthed(a.adminTestFiveSim))
}

func badRequest(w http.ResponseWriter, msg string) {
	writeError(w, http.StatusBadRequest, "bad_request", msg, nil)
}

// decodeStrict is decode but rejects unknown fields.
func decodeStrict(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		badRequest(w, "Invalid JSON body: "+err.Error())
		return false
	}
	return true
}

// settingSpec describes one editable settings column.
type settingSpec struct {
	col     string
	isInt   bool
	pricing bool // a change re-prices the catalogue
	min     int64
	max     int64
	check   func(string) bool // strings; "" is always allowed (clears the value)
}

var (
	packageRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]*(\.[a-zA-Z][a-zA-Z0-9_]*)+$`)
	emailish  = func(s string) bool {
		at := strings.Index(s, "@")
		return at > 0 && at < len(s)-1 && !strings.ContainsAny(s, " \t")
	}
)

func publicURL(s string) bool {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.Path != "" && u.Path != "/" || u.RawQuery != "" {
		return false
	}
	switch u.Scheme {
	case "https":
		return true
	case "http":
		h := u.Hostname()
		return h == "localhost" || h == "127.0.0.1"
	}
	return false
}

func httpsURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Host != ""
}

const maxInt = int64(1) << 53

var settingSpecs = map[string]settingSpec{
	"fx_kobo_per_usd":        {col: "fx_kobo_per_usd", isInt: true, pricing: true, min: 1, max: maxInt},
	"default_markup_bp":      {col: "default_markup_bp", isInt: true, pricing: true, min: 0, max: 1000000},
	"credit_value_kobo":      {col: "credit_value_kobo", isInt: true, pricing: true, min: 1, max: maxInt},
	"min_price_credits":      {col: "min_price_credits", isInt: true, pricing: true, min: 1, max: maxInt},
	"min_success_rate_bp":    {col: "min_success_rate_bp", isInt: true, pricing: true, min: 0, max: 10000},
	"max_active_orders":      {col: "max_active_orders", isInt: true, min: 1, max: 20},
	"cancel_limit_per_hour":  {col: "cancel_limit_per_hour", isInt: true, min: 1, max: 100},
	"low_balance_usd4":       {col: "low_balance_usd4", isInt: true, min: 0, max: maxInt},
	"korapay_fee_bp":         {col: "korapay_fee_bp", isInt: true, min: 0, max: 5000},
	"google_external_fee_bp": {col: "google_external_fee_bp", isInt: true, min: 0, max: 5000},
	"play_fee_bp":            {col: "play_fee_bp", isInt: true, min: 0, max: 5000},
	"public_api_url":         {col: "public_api_url", check: publicURL},
	"play_package_name":      {col: "play_package_name", check: packageRe.MatchString},
	"rtdn_audience":          {col: "rtdn_audience", check: httpsURL},
	"rtdn_service_account":   {col: "rtdn_service_account", check: emailish},
	"owner_alert_email":      {col: "owner_alert_email", check: emailish},
}

// settingsView is the settings row plus derived fields for the admin.
func (a *api) settingsView(ctx context.Context) (map[string]any, error) {
	var raw []byte
	if err := a.DB.QueryRow(ctx, `SELECT row_to_json(s) FROM settings s WHERE id = 1`).Scan(&raw); err != nil {
		return nil, err
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	out := map[string]any{}
	if err := d.Decode(&out); err != nil {
		return nil, err
	}
	delete(out, "id")
	ps, err := catalog.LoadSettings(ctx, a.DB)
	if err != nil {
		return nil, err
	}
	out["configured"] = ps.Configured()
	cfg, err := payments.LoadConfig(ctx, a.DB)
	if err != nil {
		return nil, err
	}
	packs, err := payments.ActivePacks(ctx, a.DB)
	if err != nil {
		return nil, err
	}
	out["warnings"] = payments.MarginWarnings(cfg, packs)
	return out, nil
}

func (a *api) adminGetSettings(w http.ResponseWriter, r *http.Request) {
	v, err := a.settingsView(r.Context())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *api) adminPutSettings(w http.ResponseWriter, r *http.Request) {
	var in map[string]json.RawMessage
	if !decode(w, r, &in) {
		return
	}
	if len(in) == 0 {
		badRequest(w, "Nothing to change.")
		return
	}
	var sets []string
	var args []any
	changed := map[string]any{}
	pricing := false
	for k, raw := range in {
		spec, ok := settingSpecs[k]
		if !ok {
			badRequest(w, "Unknown setting "+k+".")
			return
		}
		var val any
		if spec.isInt {
			var n int64
			if err := json.Unmarshal(raw, &n); err != nil || n < spec.min || n > spec.max {
				badRequest(w, fmt.Sprintf("%s must be a whole number from %d to %d.", k, spec.min, spec.max))
				return
			}
			val = n
		} else {
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				badRequest(w, k+" must be text.")
				return
			}
			s = strings.TrimSpace(s)
			if s != "" && !spec.check(s) {
				badRequest(w, "Invalid value for "+k+".")
				return
			}
			val = s
		}
		args = append(args, val)
		sets = append(sets, spec.col+" = $"+strconv.Itoa(len(args)))
		changed[k] = val
		pricing = pricing || spec.pricing
	}
	ctx := r.Context()
	var oldFX, oldCV int64
	err := db.WithTx(ctx, a.DB, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT fx_kobo_per_usd, credit_value_kobo FROM settings WHERE id = 1 FOR UPDATE`).Scan(&oldFX, &oldCV); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE settings SET `+strings.Join(sets, ", ")+`, updated_at = now() WHERE id = 1`, args...); err != nil {
			return err
		}
		if fx, ok := changed["fx_kobo_per_usd"].(int64); ok && fx != oldFX {
			if _, err := tx.Exec(ctx, `INSERT INTO fx_history (fx_kobo_per_usd, admin_id) VALUES ($1, $2)`, fx, adminID(r)); err != nil {
				return err
			}
		}
		return admin.Audit(ctx, tx, adminID(r), "settings.update", "settings", changed, ratelimit.ClientIP(r))
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if pricing {
		if err := a.Catalog.Rebuild(ctx); err != nil {
			a.fail(w, r, fmt.Errorf("re-price catalogue: %w", err))
			return
		}
	}
	v, err := a.settingsView(ctx)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if cv, ok := changed["credit_value_kobo"].(int64); ok && cv > oldCV {
		var held int64
		if err := a.DB.QueryRow(ctx, `SELECT COALESCE(sum(balance) FILTER (WHERE balance > 0), 0)::bigint FROM users`).Scan(&held); err != nil {
			a.fail(w, r, err)
			return
		}
		v["warning_credits_bought_cheaper"] = held
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *api) adminFXHistory(w http.ResponseWriter, r *http.Request) {
	limit := clampInt(r.URL.Query().Get("limit"), 50, 1, 500)
	rows, err := a.DB.Query(r.Context(), `SELECT fx_kobo_per_usd, admin_id, at FROM fx_history ORDER BY id DESC LIMIT $1`, limit)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	defer rows.Close()
	type item struct {
		FX      int64     `json:"fx_kobo_per_usd"`
		AdminID *int64    `json:"admin_id"`
		At      time.Time `json:"at"`
	}
	out := []item{}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.FX, &it.AdminID, &it.At); err != nil {
			a.fail(w, r, err)
			return
		}
		out = append(out, it)
	}
	writeJSON(w, http.StatusOK, map[string]any{"history": out})
}

// clampInt parses s, defaulting to def and clamping to [lo, hi].
func clampInt(s string, def, lo, hi int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		n = def
	}
	return max(lo, min(hi, n))
}

func (a *api) adminMarkups(w http.ResponseWriter, r *http.Request) {
	rows, err := a.DB.Query(r.Context(), `SELECT product, markup_bp FROM service_markups ORDER BY product`)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	defer rows.Close()
	type item struct {
		Product  string `json:"product"`
		MarkupBP int64  `json:"markup_bp"`
	}
	out := []item{}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.Product, &it.MarkupBP); err != nil {
			a.fail(w, r, err)
			return
		}
		out = append(out, it)
	}
	writeJSON(w, http.StatusOK, map[string]any{"markups": out})
}

func (a *api) adminSetMarkup(w http.ResponseWriter, r *http.Request) {
	product := r.PathValue("product")
	var req struct {
		MarkupBP *int64 `json:"markup_bp"`
	}
	if !decodeStrict(w, r, &req) {
		return
	}
	if req.MarkupBP == nil || *req.MarkupBP < 0 || *req.MarkupBP > 1000000 {
		badRequest(w, "markup_bp must be a whole number of basis points, 0 or more.")
		return
	}
	ctx := r.Context()
	var exists bool
	if err := a.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM services WHERE slug = $1)`, product).Scan(&exists); err != nil {
		a.fail(w, r, err)
		return
	}
	if !exists {
		badRequest(w, "Unknown service "+product+".")
		return
	}
	err := db.WithTx(ctx, a.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO service_markups (product, markup_bp) VALUES ($1, $2)
			ON CONFLICT (product) DO UPDATE SET markup_bp = EXCLUDED.markup_bp`, product, *req.MarkupBP); err != nil {
			return err
		}
		return admin.Audit(ctx, tx, adminID(r), "markup.set", product, map[string]int64{"markup_bp": *req.MarkupBP}, ratelimit.ClientIP(r))
	})
	if err == nil {
		err = a.Catalog.Rebuild(ctx)
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"product": product, "markup_bp": *req.MarkupBP})
}

func (a *api) adminClearMarkup(w http.ResponseWriter, r *http.Request) {
	product := r.PathValue("product")
	ctx := r.Context()
	err := db.WithTx(ctx, a.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM service_markups WHERE product = $1`, product); err != nil {
			return err
		}
		return admin.Audit(ctx, tx, adminID(r), "markup.clear", product, nil, ratelimit.ClientIP(r))
	})
	if err == nil {
		err = a.Catalog.Rebuild(ctx)
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *api) adminSetPopular(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Services []string `json:"services"`
	}
	if !decodeStrict(w, r, &req) {
		return
	}
	if len(req.Services) > 50 {
		badRequest(w, "At most 50 popular services.")
		return
	}
	if req.Services == nil {
		req.Services = []string{}
	}
	ctx := r.Context()
	err := db.WithTx(ctx, a.DB, func(tx pgx.Tx) error {
		if err := catalog.SetPopular(ctx, tx, req.Services); err != nil {
			return err
		}
		return admin.Audit(ctx, tx, adminID(r), "popular.set", "", map[string]any{"services": req.Services}, ratelimit.ClientIP(r))
	})
	if errors.Is(err, catalog.ErrUnknownService) {
		badRequest(w, "Every service must exist in the catalogue, once.")
		return
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"services": req.Services})
}

func (a *api) secretsReady(w http.ResponseWriter) bool {
	if a.Secrets == nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "Credential storage is not available.", nil)
		return false
	}
	return true
}

func (a *api) adminSecrets(w http.ResponseWriter, r *http.Request) {
	if !a.secretsReady(w) {
		return
	}
	type item struct {
		Name      string     `json:"name"`
		Set       bool       `json:"set"`
		Masked    string     `json:"masked,omitempty"`
		UpdatedAt *time.Time `json:"updated_at,omitempty"`
	}
	out := []item{}
	for _, name := range secrets.Order {
		masked, at, err := a.Secrets.Masked(r.Context(), secrets.Names[name])
		switch {
		case errors.Is(err, secrets.ErrNotSet):
			out = append(out, item{Name: name})
		case err != nil:
			a.fail(w, r, err)
			return
		default:
			at := at.UTC()
			out = append(out, item{Name: name, Set: true, Masked: masked, UpdatedAt: &at})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"secrets": out})
}

func (a *api) adminSetSecret(w http.ResponseWriter, r *http.Request) {
	if !a.secretsReady(w) {
		return
	}
	name := r.PathValue("name")
	stored, ok := secrets.Names[name]
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Unknown credential.", nil)
		return
	}
	var req struct {
		Value string `json:"value"`
	}
	if !decodeStrict(w, r, &req) {
		return
	}
	value := strings.TrimSpace(req.Value)
	if secrets.IsServiceAccount(stored) {
		if err := secrets.ValidateServiceAccount(value); err != nil {
			badRequest(w, "Paste the whole service-account JSON key file.")
			return
		}
	}
	err := a.Secrets.Set(r.Context(), stored, value, fmt.Sprintf("admin:%d", adminID(r)))
	if errors.Is(err, secrets.ErrValueTooShort) || value == "" {
		badRequest(w, "That value is too short.")
		return
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "secret.set", name, map[string]string{"name": name})
	writeJSON(w, http.StatusOK, map[string]any{"name": name, "set": true})
}

func (a *api) adminDeleteSecret(w http.ResponseWriter, r *http.Request) {
	if !a.secretsReady(w) {
		return
	}
	name := r.PathValue("name")
	stored, ok := secrets.Names[name]
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Unknown credential.", nil)
		return
	}
	if err := a.Secrets.Delete(r.Context(), stored); err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "secret.delete", name, map[string]string{"name": name})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// adminTestFiveSim reads the 5SIM balance with the stored key.
func (a *api) adminTestFiveSim(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	p, err := a.Orders.FiveSim.Profile(ctx)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "balance_usd4": int64(p.Balance), "rating": p.Rating})
}
