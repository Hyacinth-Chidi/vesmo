package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"vesmo/internal/admin"
	"vesmo/internal/db"
	"vesmo/internal/ledger"
	"vesmo/internal/money"
	"vesmo/internal/orders"
	"vesmo/internal/ratelimit"
)

func (a *api) adminPeopleRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin/v1/orders", a.adminAuthed(a.adminListOrders))
	mux.HandleFunc("GET /admin/v1/orders/{id}", a.adminAuthed(a.adminGetOrder))
	mux.HandleFunc("POST /admin/v1/orders/{id}/refund", a.adminAuthed(a.adminRefundOrder))
	mux.HandleFunc("POST /admin/v1/orders/{id}/recheck", a.adminAuthed(a.adminRecheckOrder))
	mux.HandleFunc("POST /admin/v1/orders/{id}/resolve", a.adminAuthed(a.adminResolveOrder))
	mux.HandleFunc("GET /admin/v1/users", a.adminAuthed(a.adminListUsers))
	mux.HandleFunc("GET /admin/v1/users/{id}", a.adminAuthed(a.adminGetUser))
	mux.HandleFunc("POST /admin/v1/users/{id}/adjust", a.adminAuthed(a.adminAdjust))
	mux.HandleFunc("POST /admin/v1/users/{id}/block", a.adminAuthed(a.adminBlock(true)))
	mux.HandleFunc("POST /admin/v1/users/{id}/unblock", a.adminAuthed(a.adminBlock(false)))
}

func qInt64(r *http.Request, key string) int64 {
	n, _ := strconv.ParseInt(r.URL.Query().Get(key), 10, 64)
	return n
}

func qBool(r *http.Request, key string) bool {
	v := r.URL.Query().Get(key)
	return v == "1" || strings.EqualFold(v, "true")
}

// adminFail maps admin-side errors, falling back to the customer mapping.
func (a *api) adminFail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, admin.ErrNotFound), errors.Is(err, orders.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Not found.", nil)
	case errors.Is(err, admin.ErrBadRequest), errors.Is(err, orders.ErrBadRequest):
		badRequest(w, "Credits (not 0) and a reason are required.")
	case errors.Is(err, ledger.ErrInsufficient):
		writeError(w, http.StatusConflict, "insufficient_credits", "That would take the balance below zero.", nil)
	case errors.Is(err, orders.ErrNotActive):
		writeError(w, http.StatusConflict, "not_active", "That isn't possible for this order now.", nil)
	default:
		a.fail(w, r, err)
	}
}

func (a *api) adminListOrders(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := admin.ListOrders(r.Context(), a.DB, admin.OrderFilter{Query: q.Get("q"), Status: q.Get("status"),
		Review: qBool(r, "review"), UserID: qInt64(r, "user"), BeforeID: qInt64(r, "before"), Limit: int(qInt64(r, "limit"))})
	if err != nil {
		a.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"orders": list})
}

func (a *api) adminGetOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	d, err := admin.GetOrder(r.Context(), a.DB, id)
	if err != nil {
		a.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (a *api) adminRefundOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if !decodeStrict(w, r, &req) {
		return
	}
	if err := a.Orders.AdminRefund(r.Context(), id, adminID(r), req.Reason); err != nil {
		a.adminFail(w, r, err)
		return
	}
	a.audit(r, "order.refund", strconv.FormatInt(id, 10), map[string]string{"reason": strings.TrimSpace(req.Reason)})
	a.adminGetOrder(w, r)
}

func (a *api) adminRecheckOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	remote, changed, err := a.Orders.Recheck(r.Context(), id)
	if err != nil {
		a.adminFail(w, r, err)
		return
	}
	a.audit(r, "order.recheck", strconv.FormatInt(id, 10), map[string]bool{"changed": changed})
	writeJSON(w, http.StatusOK, map[string]any{"changed": changed, "remote": remote})
}

func (a *api) adminResolveOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := a.Orders.ResolveReview(r.Context(), id); err != nil {
		a.adminFail(w, r, err)
		return
	}
	a.audit(r, "order.resolve", strconv.FormatInt(id, 10), nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *api) adminListUsers(w http.ResponseWriter, r *http.Request) {
	list, err := admin.ListUsers(r.Context(), a.DB, r.URL.Query().Get("q"), qInt64(r, "before"), int(qInt64(r, "limit")))
	if err != nil {
		a.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": list})
}

func (a *api) adminGetUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	d, err := admin.GetUser(r.Context(), a.DB, id)
	if err != nil {
		a.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (a *api) adminAdjust(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Credits int64  `json:"credits"`
		Reason  string `json:"reason"`
	}
	if !decodeStrict(w, r, &req) {
		return
	}
	ctx := r.Context()
	var bal money.Credits
	err := db.WithTx(ctx, a.DB, func(tx pgx.Tx) error {
		var err error
		if bal, err = admin.Adjust(ctx, tx, id, adminID(r), money.Credits(req.Credits), req.Reason); err != nil {
			return err
		}
		return admin.Audit(ctx, tx, adminID(r), "user.adjust", strconv.FormatInt(id, 10),
			map[string]any{"credits": req.Credits, "reason": strings.TrimSpace(req.Reason)}, ratelimit.ClientIP(r))
	})
	if err != nil {
		a.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user_id": id, "balance": int64(bal)})
}

func (a *api) adminBlock(blocked bool) http.HandlerFunc {
	action := "user.unblock"
	if blocked {
		action = "user.block"
	}
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		ctx := r.Context()
		err := db.WithTx(ctx, a.DB, func(tx pgx.Tx) error {
			if err := admin.SetBlocked(ctx, tx, id, blocked); err != nil {
				return err
			}
			return admin.Audit(ctx, tx, adminID(r), action, strconv.FormatInt(id, 10), nil, ratelimit.ClientIP(r))
		})
		if err != nil {
			a.adminFail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"user_id": id, "blocked": blocked})
	}
}
