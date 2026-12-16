package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"vesmo/internal/auth"
	"vesmo/internal/ledger"
	"vesmo/internal/money"
)

// meJSON is the signed-in customer's profile: GET /v1/me, and the "me" in
// sign-in and sign-up answers.
type meJSON struct {
	ID            uuid.UUID     `json:"id"`
	Email         string        `json:"email"`
	Name          string        `json:"name"`
	EmailVerified bool          `json:"email_verified"`
	Balance       money.Credits `json:"balance"`
	SupportUnread int           `json:"support_unread"`
}

func (a *api) loadMe(ctx context.Context, userID int64) (meJSON, error) {
	var out meJSON
	err := a.DB.QueryRow(ctx, `SELECT public_id, email, name, email_verified_at IS NOT NULL, balance
		FROM users WHERE id = $1`, userID).Scan(&out.ID, &out.Email, &out.Name, &out.EmailVerified, &out.Balance)
	if err == nil {
		out.SupportUnread, err = a.supportStore().Unread(ctx, userID)
	}
	if err != nil {
		return meJSON{}, fmt.Errorf("httpapi: me: %w", err)
	}
	return out, nil
}

func (a *api) me(w http.ResponseWriter, r *http.Request) {
	out, err := a.loadMe(r.Context(), userID(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type entryJSON struct {
	ID        int64         `json:"id"`
	Kind      string        `json:"kind"`
	Amount    money.Credits `json:"amount"`
	CreatedAt time.Time     `json:"created_at"`
	OrderID   *uuid.UUID    `json:"order_id"`
	Paid      *paidJSON     `json:"paid"` // what a top-up cost; null for other kinds
}

type paidJSON struct {
	Minor    int64  `json:"minor"`
	Currency string `json:"currency"`
}

func (a *api) ledger(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	if before < 0 {
		before = 0
	}
	limit := 50
	if n, err := strconv.Atoi(q.Get("limit")); err == nil && n >= 1 && n <= 100 {
		limit = n
	}
	entries, err := ledger.History(r.Context(), a.DB, userID(r), before, limit)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	var orderIDs, paymentIDs []int64
	for _, e := range entries {
		if e.OrderID != nil {
			orderIDs = append(orderIDs, *e.OrderID)
		}
		if e.Kind == ledger.KindTopup && e.PaymentID != nil {
			paymentIDs = append(paymentIDs, *e.PaymentID)
		}
	}
	paid := map[int64]paidJSON{}
	if len(paymentIDs) > 0 {
		rows, err := a.DB.Query(r.Context(), `SELECT id, paid_kobo, currency FROM payments
			WHERE id = ANY($1) AND paid_kobo IS NOT NULL`, paymentIDs)
		if err != nil {
			a.fail(w, r, fmt.Errorf("httpapi: ledger payments: %w", err))
			return
		}
		for rows.Next() {
			var id int64
			var p paidJSON
			if err := rows.Scan(&id, &p.Minor, &p.Currency); err != nil {
				rows.Close()
				a.fail(w, r, fmt.Errorf("httpapi: ledger payments scan: %w", err))
				return
			}
			paid[id] = p
		}
		rows.Close()
	}
	public := map[int64]uuid.UUID{}
	if len(orderIDs) > 0 {
		rows, err := a.DB.Query(r.Context(), `SELECT id, public_id FROM orders WHERE id = ANY($1)`, orderIDs)
		if err != nil {
			a.fail(w, r, fmt.Errorf("httpapi: ledger orders: %w", err))
			return
		}
		for rows.Next() {
			var id int64
			var pid uuid.UUID
			if err := rows.Scan(&id, &pid); err != nil {
				rows.Close()
				a.fail(w, r, fmt.Errorf("httpapi: ledger orders scan: %w", err))
				return
			}
			public[id] = pid
		}
		rows.Close()
	}
	out := make([]entryJSON, len(entries))
	for i, e := range entries {
		out[i] = entryJSON{ID: e.ID, Kind: string(e.Kind), Amount: e.Amount, CreatedAt: e.CreatedAt.UTC()}
		if e.OrderID != nil {
			if pid, ok := public[*e.OrderID]; ok {
				out[i].OrderID = &pid
			}
		}
		if e.Kind == ledger.KindTopup && e.PaymentID != nil {
			if p, ok := paid[*e.PaymentID]; ok {
				out[i].Paid = &p
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": out})
}

func (a *api) pushToken(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token string }
	if !decode(w, r, &in) {
		return
	}
	in.Token = strings.TrimSpace(in.Token)
	if in.Token == "" || len(in.Token) > 4096 {
		writeError(w, http.StatusBadRequest, "bad_request", "Invalid push token.", nil)
		return
	}
	_, err := a.DB.Exec(r.Context(), `INSERT INTO push_tokens (token, user_id, platform, updated_at)
		VALUES ($1, $2, 'android', now())
		ON CONFLICT (token) DO UPDATE SET user_id = EXCLUDED.user_id, updated_at = now()`, in.Token, userID(r))
	if err != nil {
		a.fail(w, r, fmt.Errorf("httpapi: push token: %w", err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// deleteAccount closes the signed-in customer's account (see auth.DeleteAccount).
func (a *api) deleteAccount(w http.ResponseWriter, r *http.Request) {
	var in struct{ Password, Email string }
	if !decode(w, r, &in) {
		return
	}
	err := a.Auth.DeleteAccount(r.Context(), userID(r), in.Password, in.Email)
	switch {
	case errors.Is(err, auth.ErrWrongConfirmation):
		writeError(w, http.StatusForbidden, "wrong_password", "That password isn't right.", nil)
	case errors.Is(err, auth.ErrActiveOrders):
		writeError(w, http.StatusConflict, "active_orders", "Finish or cancel your active numbers first.", nil)
	case errors.Is(err, auth.ErrAccountDeleted):
		writeError(w, http.StatusUnauthorized, "signed_out", "This account was deleted.", nil)
	case err != nil:
		a.fail(w, r, err)
	default:
		writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
	}
}
