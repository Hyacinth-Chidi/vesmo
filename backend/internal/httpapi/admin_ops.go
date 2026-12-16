package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"vesmo/internal/admin"
	"vesmo/internal/currency"
	"vesmo/internal/db"
	"vesmo/internal/money"
	"vesmo/internal/payments"
	"vesmo/internal/ratelimit"
)

func (a *api) adminOpsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin/v1/packs", a.adminAuthed(a.adminPacks))
	mux.HandleFunc("POST /admin/v1/packs", a.adminAuthed(a.adminCreatePack))
	mux.HandleFunc("PUT /admin/v1/packs/order", a.adminAuthed(a.adminReorderPacks))
	mux.HandleFunc("PUT /admin/v1/packs/{id}", a.adminAuthed(a.adminUpdatePack))
}

// pathID parses an integer {id}; invalid ids are not found.
func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "not_found", "Not found.", nil)
		return 0, false
	}
	return id, true
}

type adminPackJSON struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Credits  int64  `json:"credits"`
	USDCents int64  `json:"usd_cents"`
	// Fixed are the owner's fixed prices; Prices what customers pay in
	// each enabled currency today.
	Fixed         map[string]int64 `json:"fixed"`
	Prices        map[string]int64 `json:"prices"`
	KorapayKobo   int64            `json:"korapay_kobo"`
	PlayProductID *string          `json:"play_product_id"`
	PlayKobo      *int64           `json:"play_kobo"`
	Badge         string           `json:"badge"`
	Sort          int              `json:"sort"`
	Active        bool             `json:"active"`
}

func toAdminPack(p payments.Pack, cs map[string]currency.Currency) adminPackJSON {
	j := adminPackJSON{ID: p.ID, Name: p.Name, Credits: int64(p.Credits), USDCents: p.USDCents, Fixed: p.Fixed,
		Prices: map[string]int64{}, KorapayKobo: int64(p.KorapayKobo), PlayProductID: p.PlayProductID, Badge: p.Badge,
		Sort: p.Sort, Active: p.Active}
	if j.Fixed == nil {
		j.Fixed = map[string]int64{}
	}
	for code, c := range cs {
		if !c.Enabled {
			continue
		}
		if v, err := payments.PackPrice(p, c); err == nil {
			j.Prices[code] = v
		}
	}
	if p.PlayKobo != nil {
		k := int64(*p.PlayKobo)
		j.PlayKobo = &k
	}
	return j
}

// adminPackIn is what the owner edits; prices and the naira mirror are derived.
type adminPackIn struct {
	Name          string           `json:"name"`
	Credits       int64            `json:"credits"`
	USDCents      int64            `json:"usd_cents"`
	Fixed         map[string]int64 `json:"fixed"`
	PlayProductID *string          `json:"play_product_id"`
	PlayKobo      *int64           `json:"play_kobo"`
	Badge         string           `json:"badge"`
	Sort          int              `json:"sort"`
	Active        bool             `json:"active"`
}

func (j adminPackIn) pack(id int64) payments.Pack {
	p := payments.Pack{ID: id, Name: j.Name, Credits: money.Credits(j.Credits), USDCents: j.USDCents, Fixed: j.Fixed,
		PlayProductID: j.PlayProductID, Badge: j.Badge, Sort: j.Sort, Active: j.Active}
	if j.PlayKobo != nil {
		k := money.Kobo(*j.PlayKobo)
		p.PlayKobo = &k
	}
	return p
}

// packFloors checks every active pack against its fee floors.
func packFloors(ctx context.Context, q db.Querier, cs map[string]currency.Currency) ([]payments.Floor, error) {
	cfg, err := payments.LoadConfig(ctx, q)
	if err != nil {
		return nil, err
	}
	packs, err := payments.ActivePacks(ctx, q)
	if err != nil {
		return nil, err
	}
	return payments.Floors(cfg, packs, cs), nil
}

func (a *api) adminPacks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	list, err := payments.ListPacks(ctx, a.DB, true)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	cs, err := currency.Load(ctx, a.DB)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	fs, err := packFloors(ctx, a.DB, cs)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]adminPackJSON, 0, len(list))
	for _, p := range list {
		out = append(out, toAdminPack(p, cs))
	}
	writeJSON(w, http.StatusOK, map[string]any{"packs": out, "floors": fs})
}

func (a *api) savePack(w http.ResponseWriter, r *http.Request, status int, action string,
	save func(q db.Querier, p payments.Pack) (payments.Pack, error), id int64) {
	var in adminPackIn
	if !decodeStrict(w, r, &in) {
		return
	}
	var saved payments.Pack
	var cs map[string]currency.Currency
	ctx := r.Context()
	err := db.WithTx(ctx, a.DB, func(tx pgx.Tx) error {
		var err error
		if saved, err = save(tx, in.pack(id)); err != nil {
			return err
		}
		if cs, err = currency.Load(ctx, tx); err != nil {
			return err
		}
		return admin.Audit(ctx, tx, adminID(r), action, strconv.FormatInt(saved.ID, 10), toAdminPack(saved, cs), ratelimit.ClientIP(r))
	})
	if errors.Is(err, payments.ErrInvalidPack) {
		badRequest(w, strings.TrimPrefix(err.Error(), payments.ErrInvalidPack.Error()+": "))
		return
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	fs, err := packFloors(ctx, a.DB, cs)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, status, map[string]any{"pack": toAdminPack(saved, cs), "floors": fs})
}

func (a *api) adminCreatePack(w http.ResponseWriter, r *http.Request) {
	a.savePack(w, r, http.StatusCreated, "pack.create", func(q db.Querier, p payments.Pack) (payments.Pack, error) {
		return payments.CreatePack(r.Context(), q, p)
	}, 0)
}

func (a *api) adminUpdatePack(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a.savePack(w, r, http.StatusOK, "pack.update", func(q db.Querier, p payments.Pack) (payments.Pack, error) {
		return payments.UpdatePack(r.Context(), q, p)
	}, id)
}

func (a *api) adminReorderPacks(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []int64 `json:"ids"`
	}
	if !decodeStrict(w, r, &req) {
		return
	}
	ctx := r.Context()
	err := db.WithTx(ctx, a.DB, func(tx pgx.Tx) error {
		if err := payments.ReorderPacks(ctx, tx, req.IDs); err != nil {
			return err
		}
		return admin.Audit(ctx, tx, adminID(r), "pack.reorder", "", map[string]any{"ids": req.IDs}, ratelimit.ClientIP(r))
	})
	if errors.Is(err, payments.ErrInvalidPack) {
		badRequest(w, "Every id must be an existing pack, once.")
		return
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.adminPacks(w, r)
}
