package auth

import (
	"context"
	"errors"
	"strings"

	"vesmo/internal/secrets"
)

// Audiences merges the Google client IDs Google sign-in accepts: the app's
// comma-separated list (a secret; not set means none) and the website's
// client ID (a setting). Blanks are dropped and repeats removed.
func Audiences(listed func(context.Context) (string, error), web func(context.Context) (string, error)) func(context.Context) ([]string, error) {
	return func(ctx context.Context) ([]string, error) {
		raw, err := listed(ctx)
		if err != nil && !errors.Is(err, secrets.ErrNotSet) {
			return nil, err
		}
		w, err := web(ctx)
		if err != nil {
			return nil, err
		}
		out := []string{}
		seen := map[string]bool{}
		for _, id := range append(strings.Split(raw, ","), w) {
			if id = strings.TrimSpace(id); id != "" && !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
		return out, nil
	}
}
