package httpapi

import (
	"net/http"

	"vesmo/internal/money"
)

// webConfig tells the website what it can't know at build time. It is
// public: the Google web client ID is not a secret.
func (a *api) webConfig(w http.ResponseWriter, r *http.Request) {
	var id string
	if err := a.DB.QueryRow(r.Context(), `SELECT google_web_client_id FROM settings WHERE id = 1`).Scan(&id); err != nil {
		a.fail(w, r, err)
		return
	}
	var out struct {
		GoogleClientID *string `json:"google_client_id"`
	}
	if id != "" {
		out.GoogleClientID = &id
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	writeJSON(w, http.StatusOK, out)
}

// catalogExport serves the catalog the website's search pages are built from.
func (a *api) catalogExport(w http.ResponseWriter, r *http.Request) {
	raw, err := a.Catalog.Export(r.Context())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write(raw)
}

type countryServiceJSON struct {
	Slug        string        `json:"slug"`
	Name        string        `json:"name"`
	Credits     money.Credits `json:"credits"`
	InStock     bool          `json:"in_stock"`
	SuccessRate *float64      `json:"success_rate"` // percent, display only
}

// countryServices lists the apps sold in one country.
func (a *api) countryServices(w http.ResponseWriter, r *http.Request) {
	items, err := a.Catalog.ServicesIn(r.Context(), r.PathValue("slug"), r.URL.Query().Get("q"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]countryServiceJSON, len(items))
	for i, it := range items {
		s := countryServiceJSON{Slug: it.Slug, Name: it.Name, Credits: it.Credits, InStock: it.InStock}
		if it.SuccessRateBP != nil {
			pct := float64(*it.SuccessRateBP) / 100
			s.SuccessRate = &pct
		}
		out[i] = s
	}
	writeJSON(w, http.StatusOK, map[string]any{"services": out})
}
