package catalog

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"vesmo/internal/db"
	"vesmo/internal/money"
	"vesmo/internal/pricing"
)

const (
	fetchSize   = 5000
	insertBatch = 1000
)

// Rebuild recomputes all listings from offers in one transaction.
func (s *Store) Rebuild(ctx context.Context) error {
	if err := db.WithTx(ctx, s.DB, func(tx pgx.Tx) error { return rebuildTx(ctx, tx) }); err != nil {
		return err
	}
	s.clearExport()
	return nil
}

type offerRow struct {
	cost  money.USD4
	stock int64
	rate  *int32
}

type listingRow struct {
	product, country string
	credits, maxCost int64
	rate             *int32
	inStock          bool
}

// rebuildTx deletes and re-inserts listings inside tx. Offers are read through
// a server-side cursor (FETCH in chunks) so that reads and COPY inserts can
// interleave on the single transaction connection without holding all offers
// or listings in memory; only one (product, country) group is held at a time.
// catalogueLockKey is the transaction-scoped advisory lock that serialises
// everything rewriting offers/listings (refresh, admin re-pricing), across
// processes. Arbitrary constant.
const catalogueLockKey = 0x7665736d6f01 // "vesmo" + 1

func lockCatalogue(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, int64(catalogueLockKey)); err != nil {
		return fmt.Errorf("catalog: lock: %w", err)
	}
	return nil
}

func rebuildTx(ctx context.Context, tx pgx.Tx) error {
	if err := lockCatalogue(ctx, tx); err != nil {
		return err
	}
	set, err := LoadSettings(ctx, tx)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM listings`); err != nil {
		return fmt.Errorf("catalog: clear listings: %w", err)
	}
	if !set.Configured() {
		return nil
	}
	markups := map[string]int64{}
	mrows, err := tx.Query(ctx, `SELECT product, markup_bp FROM service_markups`)
	if err != nil {
		return fmt.Errorf("catalog: markups: %w", err)
	}
	for mrows.Next() {
		var p string
		var m int64
		if err := mrows.Scan(&p, &m); err != nil {
			mrows.Close()
			return err
		}
		markups[p] = m
	}
	mrows.Close()
	if err := mrows.Err(); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `DECLARE offers_cur NO SCROLL CURSOR FOR
		SELECT product, country, stock, cost_usd4, rate_bp FROM offers
		ORDER BY product, country, (stock > 0) DESC, cost_usd4`); err != nil {
		return fmt.Errorf("catalog: declare cursor: %w", err)
	}
	var (
		batch   []listingRow
		group   []offerRow
		curProd string
		curCty  string
	)
	flushBatch := func() error {
		if len(batch) == 0 {
			return nil
		}
		_, err := tx.CopyFrom(ctx, pgx.Identifier{"listings"},
			[]string{"product", "country", "credits", "max_cost_usd4", "rate_bp", "in_stock"},
			pgx.CopyFromSlice(len(batch), func(i int) ([]any, error) {
				b := batch[i]
				return []any{b.product, b.country, b.credits, b.maxCost, b.rate, b.inStock}, nil
			}))
		batch = batch[:0]
		if err != nil {
			return fmt.Errorf("catalog: insert listings: %w", err)
		}
		return nil
	}
	flushGroup := func() error {
		if len(group) == 0 {
			return nil
		}
		markup, ok := markups[curProd]
		if !ok {
			markup = set.DefaultMarkupBP
		}
		if l, ok := buildListing(curProd, curCty, group, set, markup); ok {
			batch = append(batch, l)
		}
		group = group[:0]
		if len(batch) >= insertBatch {
			return flushBatch()
		}
		return nil
	}

	for {
		rows, err := tx.Query(ctx, fmt.Sprintf(`FETCH %d FROM offers_cur`, fetchSize))
		if err != nil {
			return fmt.Errorf("catalog: fetch offers: %w", err)
		}
		n := 0
		var ferr error
		for rows.Next() {
			n++
			var p, c string
			var o offerRow
			if err := rows.Scan(&p, &c, &o.stock, &o.cost, &o.rate); err != nil {
				ferr = err
				break
			}
			if p != curProd || c != curCty {
				// rows is open: only buffer here; flush after the chunk.
				if len(group) > 0 {
					markup, ok := markups[curProd]
					if !ok {
						markup = set.DefaultMarkupBP
					}
					if l, ok := buildListing(curProd, curCty, group, set, markup); ok {
						batch = append(batch, l)
					}
					group = group[:0]
				}
				curProd, curCty = p, c
			}
			group = append(group, o)
		}
		rows.Close()
		if ferr == nil {
			ferr = rows.Err()
		}
		if ferr != nil {
			return fmt.Errorf("catalog: read offers: %w", ferr)
		}
		if len(batch) >= insertBatch || n == 0 {
			if n == 0 {
				if err := flushGroup(); err != nil {
					return err
				}
			}
			if err := flushBatch(); err != nil {
				return err
			}
		}
		if n == 0 {
			break
		}
	}
	if _, err := tx.Exec(ctx, `CLOSE offers_cur`); err != nil {
		return fmt.Errorf("catalog: close cursor: %w", err)
	}
	return nil
}

// buildListing prices one (product, country) group, ordered in-stock first then
// by cost. ok=false means skip: no usable price cap, or below the min success rate.
func buildListing(product, country string, g []offerRow, s pricing.Settings, markup int64) (listingRow, bool) {
	inStock := g[0].stock > 0
	minCost := g[0].cost
	credits := pricing.CreditPrice(minCost, s, markup)
	maxCost, ok := pricing.MaxCost(credits, s, markup)
	if !ok {
		return listingRow{}, false
	}
	var rate *int32
	for _, o := range g {
		if inStock && (o.stock <= 0 || o.cost > maxCost) {
			continue
		}
		if o.rate != nil && (rate == nil || *o.rate > *rate) {
			r := *o.rate
			rate = &r
		}
	}
	if s.MinSuccessRateBP > 0 && (rate == nil || *rate < s.MinSuccessRateBP) {
		return listingRow{}, false
	}
	return listingRow{product, country, int64(credits), int64(maxCost), rate, inStock}, true
}
