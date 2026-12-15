package orders

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"vesmo/internal/catalog"
	"vesmo/internal/fivesim"
	"vesmo/internal/ledger"
	"vesmo/internal/money"
	"vesmo/internal/notify"
)

const (
	recoverAfter    = time.Minute     // CREATED orders younger than this are still being bought
	failAfter       = 5 * time.Minute // with no matching 5SIM order by then, refund
	matchWindow     = 2 * time.Minute // a 5SIM order matches if created within ± this
	recentOrdersLen = 100             // how many recent 5SIM orders to compare against
)

// Reconciler is the safety net (spec §8.6): it settles orders a crash or a
// lost answer left behind, notices drift from 5SIM, and watches the 5SIM
// balance and the ledger.
type Reconciler struct {
	Svc *Service
	Log *slog.Logger
}

func (r *Reconciler) log() *slog.Logger {
	if r.Log != nil {
		return r.Log
	}
	return slog.Default()
}

// RecoverCreated settles CREATED orders older than a minute: adopt the one
// matching 5SIM order, refund when none appeared within five minutes, or flag
// for review when several could be ours.
func (r *Reconciler) RecoverCreated(ctx context.Context) error {
	s := r.Svc
	stale, err := r.createdOlderThan(ctx, recoverAfter)
	if err != nil || len(stale) == 0 {
		return err
	}
	remote, err := s.FiveSim.ListOrders(ctx, recentOrdersLen, 0)
	if err != nil {
		return fmt.Errorf("orders: recover: list 5SIM orders: %w", err)
	}
	linked, err := r.linkedIDs(ctx, remote)
	if err != nil {
		return err
	}
	var errs []error
	for _, o := range stale {
		var matches []fivesim.Order
		for _, ro := range remote {
			if !linked[ro.ID] && candidate(o, ro) {
				matches = append(matches, ro)
			}
		}
		switch {
		case len(matches) == 1:
			adopted, err := s.activate(ctx, o, matches[0])
			if err == nil {
				linked[matches[0].ID] = true
				_, err = s.ApplyRemote(ctx, adopted.ID, matches[0])
			}
			if err != nil {
				errs = append(errs, fmt.Errorf("adopt order %d: %w", o.ID, err))
			}
		case len(matches) > 1:
			if err := r.flagAmbiguous(ctx, o, matches); err != nil {
				errs = append(errs, err)
			}
		case s.now().Sub(o.CreatedAt) >= failAfter:
			err := s.markFailed(ctx, o, "recovery: no matching 5SIM order")
			if err != nil && !errors.Is(err, errSettled) {
				errs = append(errs, fmt.Errorf("fail order %d: %w", o.ID, err))
			}
		}
	}
	return errors.Join(errs...)
}

// candidate reports whether 5SIM order ro could be the purchase behind CREATED order o.
func candidate(o Order, ro fivesim.Order) bool {
	if ro.Product != o.Product || ro.Country != o.Country || ro.ID <= 0 {
		return false
	}
	d := ro.CreatedAt.Sub(o.CreatedAt)
	return d >= -matchWindow && d <= matchWindow
}

func (r *Reconciler) createdOlderThan(ctx context.Context, age time.Duration) ([]Order, error) {
	rows, err := r.Svc.DB.Query(ctx, `SELECT `+orderCols+` FROM orders
		WHERE status = 'CREATED' AND created_at < $1 ORDER BY id`, r.Svc.now().Add(-age))
	if err != nil {
		return nil, fmt.Errorf("orders: recover: %w", err)
	}
	defer rows.Close()
	var out []Order
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, fmt.Errorf("orders: recover scan: %w", err)
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// linkedIDs returns which of the given 5SIM order ids already belong to a local order.
func (r *Reconciler) linkedIDs(ctx context.Context, remote []fivesim.Order) (map[int64]bool, error) {
	ids := make([]int64, len(remote))
	for i, ro := range remote {
		ids[i] = ro.ID
	}
	rows, err := r.Svc.DB.Query(ctx, `SELECT fivesim_id FROM orders WHERE fivesim_id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("orders: linked ids: %w", err)
	}
	defer rows.Close()
	linked := make(map[int64]bool)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("orders: linked ids scan: %w", err)
		}
		linked[id] = true
	}
	return linked, rows.Err()
}

func (r *Reconciler) flagAmbiguous(ctx context.Context, o Order, matches []fivesim.Order) error {
	ids := make([]int64, len(matches))
	for i, m := range matches {
		ids[i] = m.ID
	}
	if _, err := r.Svc.DB.Exec(ctx, `UPDATE orders SET needs_review = true, updated_at = now() WHERE id = $1`, o.ID); err != nil {
		return fmt.Errorf("orders: flag ambiguous %d: %w", o.ID, err)
	}
	return r.item(ctx, "created_ambiguous", strconv.FormatInt(o.ID, 10),
		fmt.Sprintf("CREATED order %d matches several 5SIM orders %v", o.ID, ids))
}

// item records a reconciliation finding once per (kind, ref).
func (r *Reconciler) item(ctx context.Context, kind, ref, detail string) error {
	_, err := r.Svc.DB.Exec(ctx, `INSERT INTO reconcile_items (kind, ref, detail) VALUES ($1, $2, $3)
		ON CONFLICT (kind, ref) DO NOTHING`, kind, ref, truncate(detail, 1000))
	if err != nil {
		return fmt.Errorf("orders: reconcile item: %w", err)
	}
	return nil
}

// SyncRecent compares 5SIM's recent orders with ours: linked ones are applied
// (catching anything the poller missed); unknown ones are recorded.
func (r *Reconciler) SyncRecent(ctx context.Context) error {
	s := r.Svc
	remote, err := s.FiveSim.ListOrders(ctx, recentOrdersLen, 0)
	if err != nil {
		return fmt.Errorf("orders: sync: list 5SIM orders: %w", err)
	}
	ids := make([]int64, len(remote))
	for i, ro := range remote {
		ids[i] = ro.ID
	}
	rows, err := s.DB.Query(ctx, `SELECT id, fivesim_id FROM orders WHERE fivesim_id = ANY($1)`, ids)
	if err != nil {
		return fmt.Errorf("orders: sync: %w", err)
	}
	local := make(map[int64]int64)
	for rows.Next() {
		var id, fid int64
		if err := rows.Scan(&id, &fid); err != nil {
			rows.Close()
			return fmt.Errorf("orders: sync scan: %w", err)
		}
		local[fid] = id
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("orders: sync: %w", err)
	}
	created, err := r.createdOlderThan(ctx, 0)
	if err != nil {
		return err
	}

	var errs []error
	for _, ro := range remote {
		if id, ok := local[ro.ID]; ok {
			if _, err := s.ApplyRemote(ctx, id, ro); err != nil {
				errs = append(errs, fmt.Errorf("apply 5SIM order %d: %w", ro.ID, err))
			}
			continue
		}
		explained := false
		for _, o := range created {
			if candidate(o, ro) {
				explained = true // RecoverCreated adopts it
				break
			}
		}
		if !explained {
			err := r.item(ctx, "unknown_5sim_order", strconv.FormatInt(ro.ID, 10),
				fmt.Sprintf("5SIM order %d (%s/%s, %s, created %s) has no local order",
					ro.ID, ro.Product, ro.Country, ro.Status, ro.CreatedAt.UTC().Format(time.RFC3339)))
			if err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// CheckBalance alerts the owner when the 5SIM balance falls below the
// configured threshold, or when 5SIM can't be reached with the key.
func (r *Reconciler) CheckBalance(ctx context.Context) error {
	s := r.Svc
	p, err := s.FiveSim.Profile(ctx)
	if errors.Is(err, fivesim.ErrNoAPIKey) || errors.Is(err, fivesim.ErrUnauthorized) {
		s.alert(ctx, "fivesim-key", "5SIM API key is missing or rejected; buying is down")
		return nil
	}
	if err != nil {
		return fmt.Errorf("orders: balance check: %w", err)
	}
	settings, err := catalog.LoadSettings(ctx, s.DB)
	if err != nil {
		return err
	}
	// The key works: a "key missing" alert is over.
	r.resolve(ctx, "fivesim-key")
	if settings.LowBalance > 0 && p.Balance < settings.LowBalance {
		s.alert(ctx, "fivesim-low-balance", fmt.Sprintf("5SIM balance is low: %s (alert below %s). Top it up.",
			money.FormatUSD4(p.Balance), money.FormatUSD4(settings.LowBalance)))
	} else {
		// Topped up: close the alert, so the next drop opens (and emails) afresh.
		r.resolve(ctx, "fivesim-low-balance")
	}
	return nil
}

// resolve closes an alert whose fault is gone. A failure is logged only: the
// next check tries again.
func (r *Reconciler) resolve(ctx context.Context, key string) {
	if err := notify.ResolveKey(ctx, r.Svc.DB, key); err != nil {
		r.Svc.log().ErrorContext(ctx, "orders: close alert", "key", key, "err", err)
	}
}

// VerifyLedger records every customer whose cached balance differs from the
// sum of their ledger entries.
func (r *Reconciler) VerifyLedger(ctx context.Context) error {
	mm, err := ledger.VerifyBalances(ctx, r.Svc.DB)
	if err != nil {
		return err
	}
	var errs []error
	for _, m := range mm {
		errs = append(errs, r.item(ctx, "ledger", strconv.FormatInt(m.UserID, 10),
			fmt.Sprintf("user %d: cached balance %d, ledger sum %d", m.UserID, m.Cached, m.Sum)))
	}
	if len(mm) > 0 {
		r.Svc.alert(ctx, "ledger-mismatch", fmt.Sprintf("%d customer balance(s) differ from the ledger", len(mm)))
	}
	return errors.Join(errs...)
}

// Run performs each check once immediately, then on its own interval, until
// ctx is done. A non-positive interval disables that check.
func (r *Reconciler) Run(ctx context.Context, recoverEvery, syncEvery, balanceEvery, ledgerEvery time.Duration) error {
	type job struct {
		name  string
		every time.Duration
		fn    func(context.Context) error
	}
	jobs := []job{
		{"recover created orders", recoverEvery, r.RecoverCreated},
		{"sync recent orders", syncEvery, r.SyncRecent},
		{"check 5SIM balance", balanceEvery, r.CheckBalance},
		{"verify ledger", ledgerEvery, r.VerifyLedger},
	}
	done := make(chan struct{})
	n := 0
	for _, j := range jobs {
		if j.every <= 0 {
			continue
		}
		n++
		go func(j job) {
			defer func() { done <- struct{}{} }()
			t := time.NewTicker(j.every)
			defer t.Stop()
			for {
				if err := j.fn(ctx); err != nil && ctx.Err() == nil {
					r.log().ErrorContext(ctx, "orders: reconciler job failed", "job", j.name, "err", err)
				}
				select {
				case <-ctx.Done():
					return
				case <-t.C:
				}
			}
		}(j)
	}
	for i := 0; i < n; i++ {
		<-done
	}
	return nil
}
