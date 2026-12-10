package httpapi

import (
	"errors"
	"net/http"

	"vesmo/internal/legal"
)

func (a *api) legalStore() *legal.Store { return &legal.Store{DB: a.DB} }

// legalDoc serves one site page (terms, privacy, delete-account) to the public.
func (a *api) legalDoc(w http.ResponseWriter, r *http.Request) {
	d, err := a.legalStore().Get(r.Context(), r.PathValue("doc"))
	if errors.Is(err, legal.ErrUnknown) {
		writeError(w, http.StatusNotFound, "not_found", "No such page.", nil)
		return
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	writeJSON(w, http.StatusOK, d)
}

func (a *api) adminLegalDocs(w http.ResponseWriter, r *http.Request) {
	docs, err := a.legalStore().All(r.Context())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"docs": docs})
}

func (a *api) adminSaveLegalDoc(w http.ResponseWriter, r *http.Request) {
	var in struct{ Title, Body string }
	if !decode(w, r, &in) {
		return
	}
	doc := r.PathValue("doc")
	d, err := a.legalStore().Save(r.Context(), doc, in.Title, in.Body, adminID(r))
	switch {
	case errors.Is(err, legal.ErrUnknown):
		writeError(w, http.StatusNotFound, "not_found", "No such page.", nil)
		return
	case errors.Is(err, legal.ErrInvalid):
		badRequest(w, "The page needs a title and some text, and must be 100 KB or smaller.")
		return
	case err != nil:
		a.fail(w, r, err)
		return
	}
	a.audit(r, "legal.update", doc, map[string]any{"title": d.Title, "bytes": len(d.Body)})
	writeJSON(w, http.StatusOK, d)
}
