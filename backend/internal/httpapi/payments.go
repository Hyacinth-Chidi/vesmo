package httpapi

import (
	"net/http"

	"vesmo/internal/payments"
)

type playPrice struct {
	ProductID string `json:"product_id"`
	Kobo      int64  `json:"kobo"`
}

type packJSON struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Credits     int64      `json:"credits"`
	Badge       string     `json:"badge"`
	KorapayKobo int64      `json:"korapay_kobo"`
	Play        *playPrice `json:"play"`
}

func toPackJSON(p payments.Pack) packJSON {
	j := packJSON{ID: p.ID, Name: p.Name, Credits: int64(p.Credits), Badge: p.Badge, KorapayKobo: int64(p.KorapayKobo)}
	if p.PlayProductID != nil && p.PlayKobo != nil {
		j.Play = &playPrice{ProductID: *p.PlayProductID, Kobo: int64(*p.PlayKobo)}
	}
	return j
}

// packs lists the credit packs on sale (public).
func (a *api) packs(w http.ResponseWriter, r *http.Request) {
	list, err := payments.ActivePacks(r.Context(), a.DB)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]packJSON, 0, len(list))
	for _, p := range list {
		out = append(out, toPackJSON(p))
	}
	writeJSON(w, http.StatusOK, map[string]any{"packs": out})
}
