package httpapi

import (
	"net/http"
	"strconv"

	"vesmo/internal/money"
)

type serviceJSON struct {
	Slug         string         `json:"slug"`
	Name         string         `json:"name"`
	FromCredits  *money.Credits `json:"from_credits"`
	InStock      bool           `json:"in_stock"`
	CountryCount int            `json:"country_count"`
	Popular      bool           `json:"popular"`
}

type countryJSON struct {
	Slug        string        `json:"slug"`
	Name        string        `json:"name"`
	ISO         string        `json:"iso"`
	Prefix      string        `json:"prefix"`
	Credits     money.Credits `json:"credits"`
	SuccessRate *float64      `json:"success_rate"` // percent, display only
	InStock     bool          `json:"in_stock"`
}

func (a *api) services(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 50
	if n, err := strconv.Atoi(q.Get("limit")); err == nil && n > 0 && n <= 200 {
		limit = n
	}
	items, err := a.Catalog.Services(r.Context(), q.Get("q"), q.Get("popular") == "1", limit)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]serviceJSON, len(items))
	for i, it := range items {
		out[i] = serviceJSON{Slug: it.Slug, Name: it.Name, FromCredits: it.FromCredits, InStock: it.InStock,
			CountryCount: it.CountryCount, Popular: it.PopularRank != nil}
	}
	writeJSON(w, http.StatusOK, map[string]any{"services": out})
}

func (a *api) countries(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	sort := q.Get("sort")
	if sort != "price" {
		sort = "success"
	}
	items, err := a.Catalog.Countries(r.Context(), r.PathValue("slug"), sort, q.Get("q"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]countryJSON, len(items))
	for i, it := range items {
		c := countryJSON{Slug: it.Slug, Name: it.Name, ISO: it.ISO, Prefix: it.Prefix,
			Credits: it.Credits, InStock: it.InStock}
		if it.SuccessRateBP != nil {
			pct := float64(*it.SuccessRateBP) / 100
			c.SuccessRate = &pct
		}
		out[i] = c
	}
	writeJSON(w, http.StatusOK, map[string]any{"countries": out})
}
