package orders

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"vesmo/internal/fivesim"
)

const (
	defaultPollEvery = 4 * time.Second
	// pollBatch bounds one tick. With the client's rate limit (20 req/s by
	// default) a full batch takes well under the tick interval for the
	// expected number of open orders; the oldest-updated go first.
	pollBatch = 200
)

// Poller watches every open order with 5SIM (spec §8.3). It keeps no state of
// its own: everything it needs is loaded from the database each tick, so a
// restart simply resumes.
type Poller struct {
	Svc   *Service
	Every time.Duration
	Log   *slog.Logger
}

func (p *Poller) log() *slog.Logger {
	if p.Log != nil {
		return p.Log
	}
	return slog.Default()
}

// Run ticks every p.Every until ctx is done.
func (p *Poller) Run(ctx context.Context) error {
	every := p.Every
	if every <= 0 {
		every = defaultPollEvery
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if _, err := p.Tick(ctx); err != nil && ctx.Err() == nil {
			p.log().ErrorContext(ctx, "orders: poll tick failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

type pollItem struct {
	id, fid int64
	status  string
	expires *time.Time
}

// Tick checks open orders once and returns how many 5SIM calls it made. It
// stops early when 5SIM rate-limits us; other per-order errors are logged.
func (p *Poller) Tick(ctx context.Context) (int, error) {
	s := p.Svc
	rows, err := s.DB.Query(ctx, `SELECT id, fivesim_id, status, expires_at FROM orders
		WHERE fivesim_id IS NOT NULL
		  AND (status = 'ACTIVE' OR (status = 'COMPLETED' AND finished_at IS NULL))
		ORDER BY updated_at, id LIMIT $1`, pollBatch)
	if err != nil {
		return 0, fmt.Errorf("orders: poll: %w", err)
	}
	var items []pollItem
	for rows.Next() {
		var it pollItem
		if err := rows.Scan(&it.id, &it.fid, &it.status, &it.expires); err != nil {
			rows.Close()
			return 0, fmt.Errorf("orders: poll scan: %w", err)
		}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("orders: poll: %w", err)
	}

	checked := 0
	for _, it := range items {
		if ctx.Err() != nil {
			return checked, nil
		}
		checked++
		var err error
		if it.status == StatusCompleted && it.expires != nil && s.now().After(*it.expires) {
			err = s.finish(ctx, it.id, it.fid)
		} else {
			var remote fivesim.Order
			remote, err = s.FiveSim.Check(ctx, it.fid)
			if err == nil {
				_, err = s.ApplyRemote(ctx, it.id, remote)
			}
		}
		if errors.Is(err, fivesim.ErrRateLimited) {
			p.log().WarnContext(ctx, "orders: 5SIM rate limit hit; ending poll tick early", "checked", checked)
			return checked, nil
		}
		if err != nil && ctx.Err() == nil {
			p.log().WarnContext(ctx, "orders: poll order failed", "order", it.id, "err", err)
		}
	}
	return checked, nil
}
