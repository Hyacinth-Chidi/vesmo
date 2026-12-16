// Package catalog stores the 5SIM price list and turns it into credit listings.
package catalog

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vesmo/internal/db"
	"vesmo/internal/money"
	"vesmo/internal/pricing"
)

// ErrNotListed means there is no listing for the (product, country) pair.
var ErrNotListed = errors.New("catalog: not listed")

type Store struct {
	DB *pgxpool.Pool

	exportMu   sync.Mutex // guards the cached website export
	exportJSON []byte
	exportAt   time.Time
}

type ServiceItem struct {
	Slug, Name   string
	FromCredits  *money.Credits
	InStock      bool
	CountryCount int
	PopularRank  *int
}

type CountryItem struct {
	Slug, Name, ISO, Prefix string
	Credits                 money.Credits
	SuccessRateBP           *int32
	InStock                 bool
}

type Listing struct {
	Product, Country string
	Credits          money.Credits
	MaxCost          money.USD4
	MarkupBP         int64
	InStock          bool
}

// LoadSettings reads the single settings row.
func LoadSettings(ctx context.Context, q db.Querier) (pricing.Settings, error) {
	var s pricing.Settings
	err := q.QueryRow(ctx, `SELECT default_markup_bp, credit_value_usd6, min_price_credits,
		min_success_rate_bp, max_active_orders, cancel_limit_per_hour, low_balance_usd4 FROM settings WHERE id=1`).
		Scan(&s.DefaultMarkupBP, &s.CreditValueUSD6, &s.MinPriceCredits,
			&s.MinSuccessRateBP, &s.MaxActiveOrders, &s.CancelLimitPerHour, &s.LowBalance)
	if err != nil {
		return s, fmt.Errorf("catalog: load settings: %w", err)
	}
	return s, nil
}

// Services lists services that have at least one listing.
func (s *Store) Services(ctx context.Context, q string, popularOnly bool, limit int) ([]ServiceItem, error) {
	if limit <= 0 {
		limit = 1000
	}
	rows, err := s.DB.Query(ctx, `
		SELECT s.slug, s.name, min(l.credits) FILTER (WHERE l.in_stock), bool_or(l.in_stock), count(*), s.popular_rank
		FROM services s JOIN listings l ON l.product = s.slug
		WHERE ($1 = '' OR strpos(lower(s.slug), lower($1)) > 0 OR strpos(lower(s.name), lower($1)) > 0)
		  AND (NOT $2 OR s.popular_rank IS NOT NULL)
		GROUP BY s.slug, s.name, s.popular_rank
		ORDER BY s.popular_rank NULLS LAST, bool_or(l.in_stock) DESC, s.name
		LIMIT $3`, q, popularOnly, limit)
	if err != nil {
		return nil, fmt.Errorf("catalog: services: %w", err)
	}
	defer rows.Close()
	out := []ServiceItem{}
	for rows.Next() {
		var it ServiceItem
		if err := rows.Scan(&it.Slug, &it.Name, &it.FromCredits, &it.InStock, &it.CountryCount, &it.PopularRank); err != nil {
			return nil, fmt.Errorf("catalog: services scan: %w", err)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// Countries lists a product's countries, in-stock first, then by sort
// ("success" default, or "price"). q filters by country name or slug.
func (s *Store) Countries(ctx context.Context, product, sort, q string) ([]CountryItem, error) {
	order := `l.rate_bp DESC NULLS LAST, l.credits ASC, l.country`
	if sort == "price" {
		order = `l.credits ASC, l.country`
	}
	rows, err := s.DB.Query(ctx, `
		SELECT l.country, COALESCE(NULLIF(c.name,''), l.country), COALESCE(c.iso,''), COALESCE(c.prefix,''),
		       l.credits, l.rate_bp, l.in_stock
		FROM listings l LEFT JOIN countries c ON c.slug = l.country
		WHERE l.product = $1
		  AND ($2 = '' OR strpos(lower(l.country), lower($2)) > 0 OR strpos(lower(COALESCE(c.name,'')), lower($2)) > 0)
		ORDER BY l.in_stock DESC, `+order, product, q)
	if err != nil {
		return nil, fmt.Errorf("catalog: countries: %w", err)
	}
	defer rows.Close()
	out := []CountryItem{}
	for rows.Next() {
		var it CountryItem
		if err := rows.Scan(&it.Slug, &it.Name, &it.ISO, &it.Prefix, &it.Credits, &it.SuccessRateBP, &it.InStock); err != nil {
			return nil, fmt.Errorf("catalog: countries scan: %w", err)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// Listing returns one listing, including out-of-stock ones.
func (s *Store) Listing(ctx context.Context, product, country string) (Listing, error) {
	return LoadListing(ctx, s.DB, product, country)
}

// LoadListing is Listing through q. Inside a transaction, pass the
// transaction: asking the pool for a second connection while holding one
// deadlocks once every connection is held that way.
func LoadListing(ctx context.Context, q db.Querier, product, country string) (Listing, error) {
	l := Listing{Product: product, Country: country}
	err := q.QueryRow(ctx, `
		SELECT l.credits, l.max_cost_usd4, l.in_stock,
		       COALESCE(m.markup_bp, (SELECT default_markup_bp FROM settings WHERE id=1))
		FROM listings l LEFT JOIN service_markups m ON m.product = l.product
		WHERE l.product=$1 AND l.country=$2`, product, country).
		Scan(&l.Credits, &l.MaxCost, &l.InStock, &l.MarkupBP)
	if errors.Is(err, pgx.ErrNoRows) {
		return Listing{}, ErrNotListed
	}
	if err != nil {
		return Listing{}, fmt.Errorf("catalog: listing: %w", err)
	}
	return l, nil
}
