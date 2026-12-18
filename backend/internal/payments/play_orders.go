package payments

import (
	"context"
	"fmt"
	"time"

	"vesmo/internal/currency"
)

const (
	// OrderEvery is how often Google's order details are fetched.
	OrderEvery = 5 * time.Minute
	// PlayOrderGiveUp is how long a sale waits for its order details before
	// it keeps counting at the pack's dollar price.
	PlayOrderGiveUp = 24 * time.Hour
)

// FetchPlayOrders records what Google really collected for credited Play
// sales: the buyer's currency, the total, the tax and your payout, and the
// dollar values of the total and of what Google kept. Test purchases count
// as nothing. A sale whose details never arrive (an error, an unknown
// currency, no order ID) is retried until PlayOrderGiveUp, then keeps its
// estimate and gets a reconcile item.
func (s *Service) FetchPlayOrders(ctx context.Context) error {
	if s.Play == nil {
		return nil
	}
	rows, err := s.DB.Query(ctx, `SELECT id, reference, COALESCE(provider_ref, ''), play_test, settled_at FROM payments
		WHERE provider = 'play' AND status = 'succeeded' AND play_order_at IS NULL ORDER BY settled_at LIMIT 100`)
	if err != nil {
		return fmt.Errorf("payments: play orders list: %w", err)
	}
	type sale struct {
		id           int64
		ref, orderID string
		test         bool
		settledAt    time.Time
	}
	var sales []sale
	for rows.Next() {
		var x sale
		if err := rows.Scan(&x.id, &x.ref, &x.orderID, &x.test, &x.settledAt); err != nil {
			rows.Close()
			return fmt.Errorf("payments: play orders scan: %w", err)
		}
		sales = append(sales, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("payments: play orders list: %w", err)
	}
	for _, x := range sales {
		if x.test {
			if _, err := s.DB.Exec(ctx, `UPDATE payments SET paid_usd4 = 0, fees_usd4 = 0, play_order_at = $2
				WHERE id = $1 AND play_order_at IS NULL`, x.id, s.now()); err != nil {
				return fmt.Errorf("payments: play test order: %w", err)
			}
			continue
		}
		if x.orderID != "" {
			o, err := s.Play.GetOrder(ctx, x.orderID)
			if err == nil {
				paid, err1 := currency.MicrosToUSD4(ctx, s.DB, o.Currency, o.TotalMicros)
				kept, err2 := currency.MicrosToUSD4(ctx, s.DB, o.Currency, o.TotalMicros-o.PayoutMicros)
				if err1 == nil && err2 == nil {
					if _, err := s.DB.Exec(ctx, `UPDATE payments SET play_currency = $2, play_total_micros = $3,
						play_tax_micros = $4, play_payout_micros = $5, paid_usd4 = $6, fees_usd4 = $7, play_order_at = $8
						WHERE id = $1 AND play_order_at IS NULL`,
						x.id, o.Currency, o.TotalMicros, o.TaxMicros, o.PayoutMicros, paid, kept, s.now()); err != nil {
						return fmt.Errorf("payments: play order: %w", err)
					}
					continue
				}
			} else {
				s.log().WarnContext(ctx, "payments: play order not fetched; will retry", "payment", x.ref, "err", err)
			}
		}
		if s.now().Sub(x.settledAt) <= PlayOrderGiveUp {
			continue
		}
		if _, err := s.DB.Exec(ctx, `UPDATE payments SET play_order_at = $2 WHERE id = $1 AND play_order_at IS NULL`,
			x.id, s.now()); err != nil {
			return fmt.Errorf("payments: play order give up: %w", err)
		}
		if _, err := s.DB.Exec(ctx, `INSERT INTO reconcile_items (kind, ref, detail) VALUES ('play-order-missing', $1, $2)
			ON CONFLICT (kind, ref) DO NOTHING`, x.ref,
			"Google's order details never arrived. The sale counts at the pack's dollar price."); err != nil {
			return fmt.Errorf("payments: reconcile item: %w", err)
		}
	}
	return nil
}
