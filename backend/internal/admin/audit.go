package admin

import (
	"context"
	"encoding/json"
	"fmt"

	"vesmo/internal/db"
)

// Audit records an admin action. adminID 0 means the system. detail must
// never contain secret values.
func Audit(ctx context.Context, q db.Querier, adminID int64, action, target string, detail any, ip string) error {
	b := []byte("{}")
	if detail != nil {
		var err error
		if b, err = json.Marshal(detail); err != nil {
			return fmt.Errorf("admin: audit detail: %w", err)
		}
	}
	var aid *int64
	if adminID != 0 {
		aid = &adminID
	}
	if _, err := q.Exec(ctx, `INSERT INTO audit_log (admin_id, action, target, detail, ip) VALUES ($1,$2,$3,$4,$5)`,
		aid, action, target, b, ip); err != nil {
		return fmt.Errorf("admin: audit: %w", err)
	}
	return nil
}
