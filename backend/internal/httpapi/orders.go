package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"vesmo/internal/money"
	"vesmo/internal/orders"
)

type smsJSON struct {
	Sender     string    `json:"sender"`
	Text       string    `json:"text"`
	Code       string    `json:"code"`
	ReceivedAt time.Time `json:"received_at"`
}

type orderJSON struct {
	ID          uuid.UUID     `json:"id"`
	Service     string        `json:"service"`
	Country     string        `json:"country"`
	CountryISO  string        `json:"country_iso"`
	Credits     money.Credits `json:"credits"`
	Status      string        `json:"status"`
	Phone       string        `json:"phone"`
	ExpiresAt   *time.Time    `json:"expires_at"`
	CreatedAt   time.Time     `json:"created_at"`
	NeedsReview bool          `json:"needs_review"`
	CanCancel   bool          `json:"can_cancel"`
	SMS         []smsJSON     `json:"sms"`
}

func toOrderJSON(o orders.Order) orderJSON {
	out := orderJSON{ID: o.PublicID, Service: o.Product, Country: o.Country, CountryISO: o.CountryISO,
		Credits: o.Credits, Status: o.Status,
		Phone: o.Phone, CreatedAt: o.CreatedAt.UTC(), NeedsReview: o.NeedsReview,
		CanCancel: o.Status == orders.StatusActive && len(o.SMS) == 0, SMS: make([]smsJSON, len(o.SMS))}
	if o.ExpiresAt != nil {
		e := o.ExpiresAt.UTC()
		out.ExpiresAt = &e
	}
	for i, m := range o.SMS {
		out.SMS[i] = smsJSON{m.Sender, m.Text, m.Code, m.ReceivedAt.UTC()}
	}
	return out
}

func (a *api) buy(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Service        string        `json:"service"`
		Country        string        `json:"country"`
		Credits        money.Credits `json:"credits"`
		IdempotencyKey string        `json:"idempotency_key"`
	}
	if !decode(w, r, &in) {
		return
	}
	o, err := a.Orders.Buy(r.Context(), userID(r), orders.BuyRequest{Product: in.Service, Country: in.Country,
		ShownCredits: in.Credits, IdempotencyKey: in.IdempotencyKey})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	// A key re-used for a different purchase is a client bug; never hand back
	// an unrelated order as if it were this one.
	if o.Product != in.Service || o.Country != in.Country {
		writeError(w, http.StatusConflict, "idempotency_conflict",
			"This request key was already used for a different purchase.", nil)
		return
	}
	writeJSON(w, http.StatusCreated, toOrderJSON(o))
}

func (a *api) listOrders(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	list, err := a.Orders.List(r.Context(), userID(r), q.Get("active") == "1", before, limit)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]orderJSON, len(list))
	for i, o := range list {
		out[i] = toOrderJSON(o)
	}
	writeJSON(w, http.StatusOK, map[string]any{"orders": out})
}

// orderID parses the {id} path value; an invalid id is simply not found.
func orderID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "Not found.", nil)
		return uuid.UUID{}, false
	}
	return id, true
}

func (a *api) getOrder(w http.ResponseWriter, r *http.Request) {
	a.orderAction(w, r, a.Orders.Get)
}

func (a *api) cancelOrder(w http.ResponseWriter, r *http.Request) {
	a.orderAction(w, r, a.Orders.Cancel)
}

func (a *api) usedOrder(w http.ResponseWriter, r *http.Request) {
	a.orderAction(w, r, a.Orders.ReportUsed)
}

func (a *api) doneOrder(w http.ResponseWriter, r *http.Request) {
	a.orderAction(w, r, a.Orders.Done)
}

// orderAction runs fn on the caller's order and answers with the order.
func (a *api) orderAction(w http.ResponseWriter, r *http.Request,
	fn func(ctx context.Context, userID int64, id uuid.UUID) (orders.Order, error)) {
	id, ok := orderID(w, r)
	if !ok {
		return
	}
	o, err := fn(r.Context(), userID(r), id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toOrderJSON(o))
}

func (a *api) problemOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := orderID(w, r)
	if !ok {
		return
	}
	var in struct{ Note string }
	if !decode(w, r, &in) {
		return
	}
	if err := a.Orders.ReportProblem(r.Context(), userID(r), id, in.Note); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
