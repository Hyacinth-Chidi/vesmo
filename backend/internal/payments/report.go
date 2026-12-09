package payments

import (
	"context"
	"errors"
	"fmt"
	"time"

	"vesmo/internal/money"
)

// reportAlertAfter is when a failing report becomes urgent; Google's deadline
// is 24 hours after the transaction.
const reportAlertAfter = 12 * time.Hour

// ReportGoogle reports Korapay purchases made through Google's billing-choice
// flow (they carry an external transaction token), then reports refunds of
// reported purchases that were reversed.
func (s *Service) ReportGoogle(ctx context.Context) error {
	type item struct {
		id        int64
		ref       string
		paid      money.Kobo
		settledAt time.Time
		token     string
	}
	rows, err := s.DB.Query(ctx, `SELECT id, reference, paid_kobo, settled_at, ext_txn_token FROM payments
		WHERE provider = 'korapay' AND status IN ('succeeded', 'reversed') AND COALESCE(ext_txn_token, '') <> ''
		  AND google_reported_at IS NULL AND paid_kobo > 0 AND settled_at IS NOT NULL
		ORDER BY id LIMIT 200`)
	if err != nil {
		return fmt.Errorf("payments: report list: %w", err)
	}
	var list []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.ref, &it.paid, &it.settledAt, &it.token); err != nil {
			rows.Close()
			return err
		}
		list = append(list, it)
	}
	rows.Close()
	if len(list) > 0 && s.Play == nil {
		s.alert(ctx, "google-report-unconfigured", "Korapay purchases are waiting to be reported to Google, but Google Play is not configured.")
		return nil
	}
	var failed int
	for _, it := range list {
		err := s.Play.ReportExternal(ctx, it.ref, it.paid, it.settledAt, it.token)
		if errors.Is(err, ErrPlayNotConfigured) {
			s.alert(ctx, "google-report-unconfigured", "Korapay purchases are waiting to be reported to Google, but Google Play is not configured.")
			return nil
		}
		if err != nil {
			failed++
			if _, uerr := s.DB.Exec(ctx, `UPDATE payments SET google_report_error = $2, updated_at = now() WHERE id = $1`,
				it.id, truncate(err.Error(), 300)); uerr != nil {
				return uerr
			}
			if s.now().Sub(it.settledAt) > reportAlertAfter {
				s.alert(ctx, "google-report:"+it.ref, "Korapay purchase "+it.ref+" is not yet reported to Google (deadline 24 h): "+truncate(err.Error(), 200))
			}
			continue
		}
		if _, err := s.DB.Exec(ctx, `UPDATE payments SET google_reported_at = now(), google_report_error = NULL, updated_at = now()
			WHERE id = $1`, it.id); err != nil {
			return err
		}
	}
	if err := s.reportRefunds(ctx); err != nil {
		return err
	}
	if failed > 0 {
		return fmt.Errorf("payments: %d of %d Google reports failed", failed, len(list))
	}
	return nil
}

func (s *Service) reportRefunds(ctx context.Context) error {
	if s.Play == nil {
		return nil
	}
	rows, err := s.DB.Query(ctx, `SELECT id, reference FROM payments
		WHERE provider = 'korapay' AND status = 'reversed' AND google_reported_at IS NOT NULL
		  AND google_refund_reported_at IS NULL ORDER BY id LIMIT 200`)
	if err != nil {
		return fmt.Errorf("payments: refund report list: %w", err)
	}
	type item struct {
		id  int64
		ref string
	}
	var list []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.ref); err != nil {
			rows.Close()
			return err
		}
		list = append(list, it)
	}
	rows.Close()
	for _, it := range list {
		if err := s.Play.RefundExternal(ctx, it.ref, s.now()); err != nil {
			s.log().WarnContext(ctx, "payments: refund report failed", "payment", it.ref, "err", err)
			continue
		}
		if _, err := s.DB.Exec(ctx, `UPDATE payments SET google_refund_reported_at = now(), updated_at = now() WHERE id = $1`, it.id); err != nil {
			return err
		}
	}
	return nil
}
