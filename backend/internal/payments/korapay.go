package payments

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"vesmo/internal/korapay"
	"vesmo/internal/secrets"
)

// ErrBadSignature means a webhook did not prove it came from the provider.
var ErrBadSignature = errors.New("payments: bad webhook signature")

// HandleKorapayWebhook checks the signature and, for a charge event about one
// of our payments, re-queries Korapay and settles what Korapay reports. The
// body's amounts are never used. A returned error other than ErrBadSignature
// or ErrUnavailable is transient: answer 5xx so Korapay retries.
func (s *Service) HandleKorapayWebhook(ctx context.Context, body []byte, signature string) error {
	var env struct {
		Event string          `json:"event"`
		Data  json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil || len(env.Data) == 0 {
		return ErrBadSignature
	}
	key, err := s.Secrets.Get(ctx, secrets.KorapaySecretKey)
	if err != nil {
		return fmt.Errorf("%w: korapay key: %v", ErrUnavailable, err)
	}
	if !korapay.VerifySignature(key, env.Data, signature) {
		// Korapay signs JSON.stringify(data); accept the compact form too.
		var compact bytes.Buffer
		if json.Compact(&compact, env.Data) != nil || !korapay.VerifySignature(key, compact.Bytes(), signature) {
			return ErrBadSignature
		}
	}
	switch env.Event {
	case "charge.success", "charge.failed":
	default:
		return nil
	}
	var d struct {
		Reference string `json:"reference"`
	}
	if err := json.Unmarshal(env.Data, &d); err != nil || d.Reference == "" {
		return nil
	}
	p, err := getPayment(ctx, s.DB, `reference = $1 AND provider = 'korapay'`, d.Reference)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if p.Status != "pending" {
		return nil
	}
	_, err = s.verifyKorapay(ctx, p)
	return err
}

// SweepPending re-checks Korapay payments still pending after 2 minutes (a
// missed webhook) and expires those still unpaid after 24 hours, but only
// right after Korapay has been asked again in this run.
func (s *Service) SweepPending(ctx context.Context) error {
	rows, err := s.DB.Query(ctx, `SELECT `+paymentCols+` FROM payments
		WHERE status = 'pending' AND provider = 'korapay' AND created_at < now() - interval '2 minutes'
		ORDER BY updated_at LIMIT 200`)
	if err != nil {
		return fmt.Errorf("payments: sweep list: %w", err)
	}
	var list []Payment
	for rows.Next() {
		p, err := scanPayment(rows)
		if err != nil {
			rows.Close()
			return fmt.Errorf("payments: sweep scan: %w", err)
		}
		list = append(list, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var failures int
	for _, p := range list {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		np, err := s.verifyKorapay(ctx, p)
		if err != nil {
			failures++
			s.log().WarnContext(ctx, "payments: sweep check failed", "payment", p.Reference, "err", err)
			continue
		}
		if np.Status != "pending" {
			continue
		}
		if _, err := s.DB.Exec(ctx, `UPDATE payments SET status='expired', updated_at=now()
			WHERE id=$1 AND status='pending' AND created_at < now() - interval '24 hours'`, p.ID); err != nil {
			return fmt.Errorf("payments: expire: %w", err)
		}
	}
	if failures > 0 {
		return fmt.Errorf("payments: sweep: %d of %d checks failed", failures, len(list))
	}
	return nil
}
