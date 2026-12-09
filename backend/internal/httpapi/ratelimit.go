package httpapi

import (
	"net/http"

	"vesmo/internal/ratelimit"
)

// limitAuth applies the per-IP auth limiter.
func (a *api) limitAuth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.AuthLimiter.Allow("auth:" + ratelimit.ClientIP(r)) {
			writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many requests. Try again in a minute.", nil)
			return
		}
		h(w, r)
	}
}
