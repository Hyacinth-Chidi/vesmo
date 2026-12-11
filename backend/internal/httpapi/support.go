package httpapi

import (
	"errors"
	"net/http"

	"github.com/google/uuid"

	"vesmo/internal/support"
)

func (a *api) supportStore() *support.Store { return &support.Store{DB: a.DB, Mail: a.Mail, Log: a.Log} }

// supportError answers a support.* error, or reports false if err is nil.
func (a *api) supportError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, support.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Not found.", nil)
	case errors.Is(err, support.ErrInvalid):
		badRequest(w, "Pick a topic and write a message of up to 4,000 characters.")
	case errors.Is(err, support.ErrTooManyOpen):
		writeError(w, http.StatusConflict, "too_many_open", "You already have 5 open conversations. We'll answer those first.", nil)
	case errors.Is(err, support.ErrRateLimited):
		writeError(w, http.StatusTooManyRequests, "rate_limited", "That's a lot of messages. Please wait a little before sending more.", nil)
	default:
		a.fail(w, r, err)
	}
	return true
}

func pathUUID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "Not found.", nil)
		return uuid.Nil, false
	}
	return id, true
}

func (a *api) supportThreads(w http.ResponseWriter, r *http.Request) {
	list, err := a.supportStore().List(r.Context(), userID(r))
	if a.supportError(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"threads": list})
}

func (a *api) supportCreate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Topic   string     `json:"topic"`
		OrderID *uuid.UUID `json:"order_id"`
		Body    string     `json:"body"`
	}
	if !decode(w, r, &in) {
		return
	}
	t, err := a.supportStore().Create(r.Context(), userID(r), in.Topic, in.OrderID, in.Body)
	if a.supportError(w, r, err) {
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (a *api) supportThread(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r)
	if !ok {
		return
	}
	t, err := a.supportStore().Get(r.Context(), userID(r), id)
	if a.supportError(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (a *api) supportReply(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r)
	if !ok {
		return
	}
	var in struct{ Body string }
	if !decode(w, r, &in) {
		return
	}
	m, err := a.supportStore().Reply(r.Context(), userID(r), id, in.Body)
	if a.supportError(w, r, err) {
		return
	}
	writeJSON(w, http.StatusCreated, m)
}

func (a *api) adminSupportList(w http.ResponseWriter, r *http.Request) {
	rows, err := a.supportStore().AdminList(r.Context(), r.URL.Query().Get("status"), clampInt(r.URL.Query().Get("limit"), 100, 1, 200))
	if a.supportError(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"threads": rows})
}

func (a *api) adminSupportCounts(w http.ResponseWriter, r *http.Request) {
	c, err := a.supportStore().Counts(r.Context())
	if a.supportError(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (a *api) adminSupportGet(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r)
	if !ok {
		return
	}
	d, err := a.supportStore().AdminGet(r.Context(), id)
	if a.supportError(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (a *api) adminSupportReply(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r)
	if !ok {
		return
	}
	var in struct{ Body string }
	if !decode(w, r, &in) {
		return
	}
	m, err := a.supportStore().AdminReply(r.Context(), adminID(r), id, in.Body)
	if a.supportError(w, r, err) {
		return
	}
	a.audit(r, "support.reply", id.String(), map[string]any{"chars": len([]rune(m.Body))})
	writeJSON(w, http.StatusCreated, m)
}

func (a *api) adminSupportStatus(status, action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathUUID(w, r)
		if !ok {
			return
		}
		if a.supportError(w, r, a.supportStore().SetStatus(r.Context(), id, status)) {
			return
		}
		a.audit(r, action, id.String(), nil)
		writeJSON(w, http.StatusOK, map[string]any{"status": status})
	}
}
