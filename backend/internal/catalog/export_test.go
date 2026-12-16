package catalog_test

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
)

type exportDoc struct {
	GeneratedAt string `json:"generated_at"`
	Services    []struct {
		Slug        string `json:"slug"`
		Name        string `json:"name"`
		PopularRank *int   `json:"popular_rank"`
	} `json:"services"`
	Countries []struct {
		Slug, Name, ISO, Prefix string
	} `json:"countries"`
	Listings []struct {
		Service string `json:"service"`
		Country string `json:"country"`
		Credits int64  `json:"credits"`
		Stock   int64  `json:"stock"`
	} `json:"listings"`
}

func (e *env) export(t *testing.T) ([]byte, exportDoc) {
	t.Helper()
	raw, err := e.store.Export(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var d exportDoc
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatalf("export is not JSON: %v\n%s", err, raw)
	}
	return raw, d
}

func TestExportListsInStockOnly(t *testing.T) {
	e := setup(t)
	e.refresh(t)
	// Facebook is only sold in England; with it out of stock, both Facebook
	// and England (whose Telegram offer is already empty) have nothing to sell.
	if _, err := e.pool.Exec(context.Background(), `UPDATE listings SET in_stock=false WHERE product='facebook'`); err != nil {
		t.Fatal(err)
	}
	_, d := e.export(t)
	if d.GeneratedAt == "" {
		t.Error("no generated_at")
	}
	pairs := map[string]int64{}
	for _, l := range d.Listings {
		pairs[l.Service+"/"+l.Country] = l.Stock
	}
	want := map[string]int64{"whatsapp/nigeria": 2299967, "telegram/nigeria": 5000, "whatsapp/usa": 49453}
	if len(pairs) != len(want) {
		t.Fatalf("listings = %v, want %v", pairs, want)
	}
	for k, v := range want {
		if pairs[k] != v {
			t.Errorf("%s stock = %d, want %d", k, pairs[k], v)
		}
	}
	for _, s := range d.Services {
		if s.Slug == "facebook" {
			t.Error("facebook has no stock but is exported")
		}
	}
	countries := map[string]string{}
	for _, c := range d.Countries {
		countries[c.Slug] = c.Name
	}
	if _, ok := countries["england"]; ok {
		t.Error("england has no stock but is exported")
	}
	if countries["nigeria"] != "Nigeria" || countries["usa"] == "" || len(countries) != 2 {
		t.Errorf("countries = %v", countries)
	}
	if len(d.Services) != 2 {
		t.Errorf("services = %+v", d.Services)
	}
}

func TestExportCachedUntilRefresh(t *testing.T) {
	e := setup(t)
	e.refresh(t)
	first, _ := e.export(t)
	again, _ := e.export(t)
	if !bytes.Equal(first, again) {
		t.Fatal("two exports in a row differ")
	}
	if _, err := e.pool.Exec(context.Background(), `UPDATE listings SET credits = credits + 1`); err != nil {
		t.Fatal(err)
	}
	cached, _ := e.export(t)
	if !bytes.Equal(first, cached) {
		t.Fatal("export changed before the cache was cleared")
	}
	e.refresh(t)
	if _, err := e.pool.Exec(context.Background(), `UPDATE listings SET credits = credits + 1`); err != nil {
		t.Fatal(err)
	}
	fresh, _ := e.export(t)
	if bytes.Equal(first, fresh) {
		t.Fatal("refresh did not clear the export cache")
	}
}

func TestServicesInCountry(t *testing.T) {
	e := setup(t)
	e.refresh(t)
	ctx := context.Background()
	// Nigeria: WhatsApp (99 credits) and Telegram. Make Telegram cheaper and
	// popular-less, and check in-stock first, then popular rank, then credits.
	if _, err := e.pool.Exec(ctx, `UPDATE services SET popular_rank = NULL WHERE slug='telegram'`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE services SET popular_rank = 1 WHERE slug='whatsapp'`); err != nil {
		t.Fatal(err)
	}
	got, err := e.store.ServicesIn(ctx, "nigeria", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Slug != "whatsapp" || got[1].Slug != "telegram" {
		t.Fatalf("order = %+v", got)
	}
	if !got[0].InStock || got[0].Credits != 99 || got[0].PopularRank == nil || got[0].Name != "WhatsApp" {
		t.Fatalf("whatsapp = %+v", got[0])
	}
	// Out of stock sinks below everything, popular or not.
	if _, err := e.pool.Exec(ctx, `UPDATE listings SET in_stock=false WHERE product='whatsapp' AND country='nigeria'`); err != nil {
		t.Fatal(err)
	}
	got, _ = e.store.ServicesIn(ctx, "nigeria", "")
	if len(got) != 2 || got[0].Slug != "telegram" || got[1].InStock {
		t.Fatalf("out of stock not last: %+v", got)
	}
	got, _ = e.store.ServicesIn(ctx, "nigeria", "tele")
	if len(got) != 1 || got[0].Slug != "telegram" {
		t.Fatalf("q filter = %+v", got)
	}
	got, err = e.store.ServicesIn(ctx, "nowhere", "")
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("unknown country = %+v, %v", got, err)
	}
}
