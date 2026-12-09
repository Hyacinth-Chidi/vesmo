package catalog

import (
	"context"
	"errors"
	"fmt"

	"vesmo/internal/db"
)

// ErrUnknownService means a slug is not in the catalogue (or is repeated).
var ErrUnknownService = errors.New("catalog: unknown or repeated service")

// SetPopular makes slugs, in order, the popular services (rank 1..n) and
// clears every other rank. Call it inside a transaction.
func SetPopular(ctx context.Context, q db.Querier, slugs []string) error {
	seen := map[string]bool{}
	for _, s := range slugs {
		if seen[s] {
			return fmt.Errorf("%w: %s", ErrUnknownService, s)
		}
		seen[s] = true
	}
	var n int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM services WHERE slug = ANY($1)`, slugs).Scan(&n); err != nil {
		return fmt.Errorf("catalog: check services: %w", err)
	}
	if n != len(slugs) {
		return ErrUnknownService
	}
	if _, err := q.Exec(ctx, `UPDATE services SET popular_rank = NULL WHERE popular_rank IS NOT NULL`); err != nil {
		return fmt.Errorf("catalog: clear popular: %w", err)
	}
	for i, s := range slugs {
		if _, err := q.Exec(ctx, `UPDATE services SET popular_rank = $2 WHERE slug = $1`, s, i+1); err != nil {
			return fmt.Errorf("catalog: set popular: %w", err)
		}
	}
	return nil
}
