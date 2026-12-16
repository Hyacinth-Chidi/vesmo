package catalog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"vesmo/internal/db"
	"vesmo/internal/fivesim"
)

// PriceSource is the part of the 5SIM client the catalogue needs.
type PriceSource interface {
	PricesStream(ctx context.Context, fn func(fivesim.Offer) error) error
	Countries(ctx context.Context) ([]fivesim.Country, error)
}

// offerSource adapts a streaming producer to pgx.CopyFromSource. The producer
// goroutine sends over a channel with a ctx-aware send, so cancelling ctx (done
// by Refresh once CopyFrom returns, success or failure) always releases it.
type offerSource struct {
	ch        chan fivesim.Offer
	done      chan struct{} // closed when the producer has returned
	prodErr   error         // valid after done is closed
	cur       fivesim.Offer
	err       error
	products  map[string]struct{}
	countries map[string]struct{}
}

func startOfferSource(ctx context.Context, src PriceSource) *offerSource {
	o := &offerSource{ch: make(chan fivesim.Offer, 256), done: make(chan struct{}), products: map[string]struct{}{}, countries: map[string]struct{}{}}
	go func() {
		defer close(o.done)
		defer close(o.ch)
		o.prodErr = src.PricesStream(ctx, func(of fivesim.Offer) error {
			select {
			case o.ch <- of:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	return o
}

func (o *offerSource) Next() bool {
	of, ok := <-o.ch
	if !ok {
		<-o.done
		o.err = o.prodErr
		return false
	}
	o.cur = of
	o.products[of.Product] = struct{}{}
	o.countries[of.Country] = struct{}{}
	return true
}

func (o *offerSource) Values() ([]any, error) {
	c := o.cur
	return []any{c.Country, c.Product, c.Operator, int64(c.Cost), c.Count, c.RateBP}, nil
}

func (o *offerSource) Err() error { return o.err }

// Refresh replaces the whole catalogue from src in ONE transaction: countries
// are fetched first (small), then offers are streamed into Postgres with COPY,
// countries and services are upserted, and listings are rebuilt inside the same
// transaction. Any failure rolls everything back, so the catalogue never mixes
// generations. It returns the number of offers loaded.
func (s *Store) Refresh(ctx context.Context, src PriceSource) (int, error) {
	countries, err := src.Countries(ctx)
	if err != nil {
		return 0, fmt.Errorf("catalog: countries: %w", err)
	}
	n := 0
	err = db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		if err := lockCatalogue(ctx, tx); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM offers`); err != nil {
			return fmt.Errorf("catalog: clear offers: %w", err)
		}
		cctx, cancel := context.WithCancel(ctx)
		os := startOfferSource(cctx, src)
		cnt, err := tx.CopyFrom(ctx, pgx.Identifier{"offers"},
			[]string{"country", "product", "operator", "cost_usd4", "stock", "rate_bp"}, os)
		cancel() // releases the producer if COPY stopped early
		<-os.done
		if err != nil {
			if os.prodErr != nil && !errors.Is(os.prodErr, context.Canceled) {
				err = os.prodErr
			}
			return fmt.Errorf("catalog: copy offers: %w", err)
		}
		n = int(cnt)
		if n == 0 {
			// 5SIM always lists six-figure offer counts; an empty list is a
			// glitch, and committing it would empty the shop.
			return errors.New("catalog: 5SIM returned an empty price list; keeping the current catalogue")
		}

		b := &pgx.Batch{}
		putCountry := func(c fivesim.Country) {
			b.Queue(`INSERT INTO countries(slug,name,iso,prefix) VALUES($1,$2,$3,$4)
				ON CONFLICT (slug) DO UPDATE SET name=EXCLUDED.name, iso=EXCLUDED.iso, prefix=EXCLUDED.prefix`,
				c.Slug, c.Name, c.ISO, c.Prefix)
		}
		listed := make(map[string]bool, len(countries))
		for _, c := range countries {
			listed[c.Slug] = true
			c.Name = countryName(c.Slug, c.Name)
			putCountry(c)
		}
		// Countries 5SIM sells but leaves off its country list.
		for slug := range os.countries {
			if !listed[slug] {
				putCountry(unlistedCountry(slug))
			}
		}
		for p := range os.products {
			name, rank := serviceInfo(p)
			var r *int
			if rank > 0 {
				r = &rank
			}
			// The curated rank seeds new services only; after that the
			// popular list is the admin's (SetPopular) and refresh keeps it.
			b.Queue(`INSERT INTO services(slug,name,popular_rank) VALUES($1,$2,$3)
				ON CONFLICT (slug) DO UPDATE SET name=EXCLUDED.name`, p, name, r)
		}
		if err := sendBatch(ctx, tx, b); err != nil {
			return fmt.Errorf("catalog: upsert countries/services: %w", err)
		}
		return rebuildTx(ctx, tx)
	})
	if err != nil {
		return 0, err
	}
	s.clearExport()
	return n, nil
}

func sendBatch(ctx context.Context, tx pgx.Tx, b *pgx.Batch) error {
	br := tx.SendBatch(ctx, b)
	for i := 0; i < b.Len(); i++ {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			return err
		}
	}
	return br.Close()
}

// Refresher refreshes the catalogue on a schedule.
type Refresher struct {
	Store *Store
	Src   PriceSource
	Every time.Duration
	Log   *slog.Logger
}

// Run refreshes immediately, then every Every until ctx is done. Errors are
// logged and the loop continues.
func (r *Refresher) Run(ctx context.Context) error {
	tick := func() {
		n, err := r.Store.Refresh(ctx, r.Src)
		if err != nil {
			r.Log.Error("catalogue refresh failed", "err", err)
			return
		}
		r.Log.Info("catalogue refreshed", "offers", n)
	}
	tick()
	t := time.NewTicker(r.Every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
			tick()
		}
	}
}
