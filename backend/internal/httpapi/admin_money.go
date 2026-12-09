package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"vesmo/internal/admin"
	"vesmo/internal/notify"
	"vesmo/internal/payments"
)

func (a *api) adminMoneyRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin/v1/payments", a.adminAuthed(a.adminListPayments))
	mux.HandleFunc("GET /admin/v1/payments/{id}", a.adminAuthed(a.adminGetPayment))
	mux.HandleFunc("POST /admin/v1/payments/{id}/recheck", a.adminAuthed(a.adminRecheckPayment))
	mux.HandleFunc("POST /admin/v1/payments/{id}/reverse", a.adminAuthed(a.adminReversePayment))
	mux.HandleFunc("GET /admin/v1/reconcile", a.adminAuthed(a.adminReconcile))
	mux.HandleFunc("POST /admin/v1/reconcile/{id}/resolve", a.adminAuthed(a.adminResolveReconcile))
	mux.HandleFunc("GET /admin/v1/alerts", a.adminAuthed(a.adminAlerts))
	mux.HandleFunc("POST /admin/v1/alerts/{id}/resolve", a.adminAuthed(a.adminResolveAlert))
	mux.HandleFunc("GET /admin/v1/audit", a.adminAuthed(a.adminAudit))
}

// wat is West Africa Time (UTC+1, no DST); "today" starts at its midnight.
var wat = time.FixedZone("WAT", 3600)

// dashboardFrom turns ?period= into a start time.
func dashboardFrom(period string, now time.Time) (time.Time, bool) {
	switch period {
	case "", "30d":
		return now.AddDate(0, 0, -30), true
	case "7d":
		return now.AddDate(0, 0, -7), true
	case "today":
		t := now.In(wat)
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, wat), true
	case "all":
		return time.Unix(0, 0), true
	}
	return time.Time{}, false
}

func (a *api) adminDashboard(w http.ResponseWriter, r *http.Request) {
	from, ok := dashboardFrom(r.URL.Query().Get("period"), time.Now())
	if !ok {
		badRequest(w, "period must be today, 7d, 30d or all.")
		return
	}
	d, err := admin.GetDashboard(r.Context(), a.DB, from)
	if err != nil {
		a.adminFail(w, r, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if p, err := a.Orders.FiveSim.Profile(ctx); err != nil {
		d.FiveSimError = err.Error()
	} else {
		b := int64(p.Balance)
		d.FiveSimBalanceUSD4 = &b
	}
	writeJSON(w, http.StatusOK, d)
}

func (a *api) adminListPayments(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := admin.ListPayments(r.Context(), a.DB, admin.PaymentFilter{Provider: q.Get("provider"), Status: q.Get("status"),
		Query: q.Get("q"), Unreported: qBool(r, "unreported"), UserID: qInt64(r, "user"), BeforeID: qInt64(r, "before"),
		Limit: int(qInt64(r, "limit"))})
	if err != nil {
		a.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"payments": list})
}

func (a *api) adminGetPayment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, err := admin.GetPayment(r.Context(), a.DB, id)
	if err != nil {
		a.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (a *api) adminRecheckPayment(w http.ResponseWriter, r *http.Request) {
	if !a.paymentsReady(w) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := a.Payments.Recheck(r.Context(), id); err != nil {
		if errors.Is(err, payments.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "Not found.", nil)
			return
		}
		writeError(w, http.StatusBadGateway, "provider_error", "The payment provider could not be checked: "+err.Error(), nil)
		return
	}
	a.audit(r, "payment.recheck", strconv.FormatInt(id, 10), nil)
	a.adminGetPayment(w, r)
}

func (a *api) adminReversePayment(w http.ResponseWriter, r *http.Request) {
	if !a.paymentsReady(w) {
		return
	}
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
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		badRequest(w, "A reason is required.")
		return
	}
	aid := adminID(r)
	switch err := a.Payments.Reverse(r.Context(), id, &aid, reason); {
	case errors.Is(err, payments.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Not found.", nil)
		return
	case errors.Is(err, payments.ErrNotReversible):
		writeError(w, http.StatusConflict, "not_reversible", "Only a succeeded payment can be reversed.", nil)
		return
	case err != nil:
		a.adminFail(w, r, err)
		return
	}
	a.audit(r, "payment.reverse", strconv.FormatInt(id, 10), map[string]string{"reason": reason})
	a.adminGetPayment(w, r)
}

func (a *api) adminReconcile(w http.ResponseWriter, r *http.Request) {
	list, err := admin.ListReconcile(r.Context(), a.DB, qBool(r, "open"))
	if err != nil {
		a.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (a *api) adminResolveReconcile(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := admin.ResolveReconcile(r.Context(), a.DB, id); err != nil {
		a.adminFail(w, r, err)
		return
	}
	a.audit(r, "reconcile.resolve", strconv.FormatInt(id, 10), nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *api) adminAlerts(w http.ResponseWriter, r *http.Request) {
	list, err := admin.ListAlerts(r.Context(), a.DB, qBool(r, "open"), 200)
	if err != nil {
		a.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"alerts": list})
}

func (a *api) adminResolveAlert(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := notify.ResolveAlert(r.Context(), a.DB, id); err != nil {
		a.adminFail(w, r, err)
		return
	}
	a.audit(r, "alert.resolve", strconv.FormatInt(id, 10), nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *api) adminAudit(w http.ResponseWriter, r *http.Request) {
	list, err := admin.ListAudit(r.Context(), a.DB, qInt64(r, "before"), int(qInt64(r, "limit")))
	if err != nil {
		a.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": list})
}
