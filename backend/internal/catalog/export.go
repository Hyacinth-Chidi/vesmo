package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"vesmo/internal/money"
)

// exportTTL bounds how stale the website's catalog export can be. Refresh
// and Rebuild clear it sooner.
const exportTTL = 10 * time.Minute

// ServiceInCountry is one app sold in a country.
type ServiceInCountry struct {
	Slug, Name    string
	Credits       money.Credits
	SuccessRateBP *int32
	InStock       bool
	PopularRank   *int
}

type exportService struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	PopularRank *int   `json:"popular_rank"`
}

type exportCountry struct {
	Slug   string `json:"slug"`
	Name   string `json:"name"`
	ISO    string `json:"iso"`
	Prefix string `json:"prefix"`
}

type exportListing struct {
	Service string        `json:"service"`
	Country string        `json:"country"`
	Credits money.Credits `json:"credits"`
	Stock   int64         `json:"stock"`
}

// Export returns everything the website's search pages are built from: the
// in-stock listings with their stock, and the apps and countries they name.
// The JSON is cached for up to exportTTL.
func (s *Store) Export(ctx context.Context) ([]byte, error) {
	s.exportMu.Lock()
	defer s.exportMu.Unlock()
	if s.exportJSON != nil && time.Since(s.exportAt) < exportTTL {
		return s.exportJSON, nil
	}
	rows, err := s.DB.Query(ctx, `
		SELECT l.product, sv.name, sv.popular_rank,
		       l.country, COALESCE(NULLIF(c.name,''), l.country), COALESCE(c.iso,''), COALESCE(c.prefix,''),
		       l.credits, COALESCE((SELECT sum(o.stock) FROM offers o WHERE o.product = l.product AND o.country = l.country), 0)
		FROM listings l
		JOIN services sv ON sv.slug = l.product
		LEFT JOIN countries c ON c.slug = l.country
		WHERE l.in_stock
		ORDER BY l.product, l.country`)
	if err != nil {
		return nil, fmt.Errorf("catalog: export: %w", err)
	}
	defer rows.Close()
	doc := struct {
		GeneratedAt string          `json:"generated_at"`
		Services    []exportService `json:"services"`
		Countries   []exportCountry `json:"countries"`
		Listings    []exportListing `json:"listings"`
	}{GeneratedAt: time.Now().UTC().Format(time.RFC3339), Services: []exportService{}, Countries: []exportCountry{}, Listings: []exportListing{}}
	seenS, seenC := map[string]bool{}, map[string]bool{}
	for rows.Next() {
		var sv exportService
		var c exportCountry
		var l exportListing
		if err := rows.Scan(&sv.Slug, &sv.Name, &sv.PopularRank, &c.Slug, &c.Name, &c.ISO, &c.Prefix, &l.Credits, &l.Stock); err != nil {
			return nil, fmt.Errorf("catalog: export scan: %w", err)
		}
		l.Service, l.Country = sv.Slug, c.Slug
		doc.Listings = append(doc.Listings, l)
		if !seenS[sv.Slug] {
			seenS[sv.Slug] = true
			doc.Services = append(doc.Services, sv)
		}
		if !seenC[c.Slug] {
			seenC[c.Slug] = true
			doc.Countries = append(doc.Countries, c)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("catalog: export rows: %w", err)
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("catalog: export encode: %w", err)
	}
	s.exportJSON, s.exportAt = raw, time.Now()
	return raw, nil
}

// clearExport drops the cached export after the catalogue changes.
func (s *Store) clearExport() {
	s.exportMu.Lock()
	s.exportJSON = nil
	s.exportMu.Unlock()
}

// ServicesIn lists the apps sold in a country: in stock first, then the
// popular ones by rank, then by price and name. q filters by app name or slug.
func (s *Store) ServicesIn(ctx context.Context, country, q string) ([]ServiceInCountry, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT sv.slug, sv.name, l.credits, l.rate_bp, l.in_stock, sv.popular_rank
		FROM listings l JOIN services sv ON sv.slug = l.product
		WHERE l.country = $1
		  AND ($2 = '' OR strpos(lower(sv.slug), lower($2)) > 0 OR strpos(lower(sv.name), lower($2)) > 0)
		ORDER BY l.in_stock DESC, sv.popular_rank NULLS LAST, l.credits, sv.name`, country, q)
	if err != nil {
		return nil, fmt.Errorf("catalog: services in country: %w", err)
	}
	defer rows.Close()
	out := []ServiceInCountry{}
	for rows.Next() {
		var it ServiceInCountry
		if err := rows.Scan(&it.Slug, &it.Name, &it.Credits, &it.SuccessRateBP, &it.InStock, &it.PopularRank); err != nil {
			return nil, fmt.Errorf("catalog: services in country scan: %w", err)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}
