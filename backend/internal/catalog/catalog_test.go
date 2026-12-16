package catalog_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"vesmo/internal/catalog"
	"vesmo/internal/db"
	"vesmo/internal/dbtest"
	"vesmo/internal/fivesim"
	"vesmo/internal/fivesim/fivesimtest"
	"vesmo/internal/money"
	"vesmo/internal/pricing"
	"vesmo/internal/secrets"

	"github.com/jackc/pgx/v5/pgxpool"
)

const sample = "../fivesim/testdata/prices_sample.json"

type env struct {
	pool  *pgxpool.Pool
	store *catalog.Store
	fake  *fivesimtest.Server
	src   catalog.PriceSource
}

func setup(t *testing.T) *env {
	t.Helper()
	pool := dbtest.New(t)
	_, err := pool.Exec(context.Background(),
		`UPDATE settings SET fx_kobo_per_usd=150000, credit_value_kobo=550, credit_value_usd6=3667, min_price_credits=10`)
	if err != nil {
		t.Fatal(err)
	}
	fake := fivesimtest.NewServer(t)
	fake.ServePricesFile(sample)
	fake.SetCountries([]fivesim.Country{
		{Slug: "nigeria", Name: "Nigeria", ISO: "ng", Prefix: "+234"},
		{Slug: "usa", Name: "USA", ISO: "us", Prefix: "+1"},
		{Slug: "england", Name: "England", ISO: "gb", Prefix: "+44"},
	})
	key := func(context.Context) (string, error) { return "", secrets.ErrNotSet }
	return &env{pool: pool, store: &catalog.Store{DB: pool}, fake: fake, src: fivesim.New(fake.URL, key, 100, nil)}
}

func (e *env) refresh(t *testing.T) {
	t.Helper()
	if _, err := e.store.Refresh(context.Background(), e.src); err != nil {
		t.Fatal(err)
	}
}

func TestRefreshAndListings(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	n, err := e.store.Refresh(ctx, e.src)
	if err != nil || n != 8 {
		t.Fatalf("refresh n=%d err=%v", n, err)
	}
	cs, err := e.store.Countries(ctx, "whatsapp", "success", "")
	if err != nil || len(cs) != 2 {
		t.Fatalf("%v %v", cs, err)
	}
	if cs[0].Slug != "usa" || cs[0].Credits != 302 || cs[0].SuccessRateBP == nil || *cs[0].SuccessRateBP != 2292 || !cs[0].InStock {
		t.Fatalf("usa: %+v", cs[0])
	}
	if cs[1].Slug != "nigeria" || cs[1].Credits != 99 || cs[1].SuccessRateBP == nil || *cs[1].SuccessRateBP != 0 || !cs[1].InStock {
		t.Fatalf("nigeria: %+v", cs[1])
	}
	if cs[1].Name != "Nigeria" || cs[1].ISO != "ng" || cs[1].Prefix != "+234" {
		t.Fatalf("meta: %+v", cs[1])
	}
}

func TestOutOfStockListedLast(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.refresh(t)
	cs, err := e.store.Countries(ctx, "telegram", "price", "")
	if err != nil || len(cs) != 2 {
		t.Fatalf("%v %v", cs, err)
	}
	if cs[0].Slug != "nigeria" || !cs[0].InStock || cs[0].Credits != 114 {
		t.Fatalf("%+v", cs[0])
	}
	if cs[1].Slug != "england" || cs[1].InStock || cs[1].Credits != 178 {
		t.Fatalf("%+v", cs[1])
	}
	l, err := e.store.Listing(ctx, "telegram", "england")
	if err != nil || l.InStock {
		t.Fatalf("%+v %v", l, err)
	}
	if _, err := e.store.Listing(ctx, "telegram", "usa"); err != catalog.ErrNotListed {
		t.Fatalf("want ErrNotListed, got %v", err)
	}
}

func TestCountrySearch(t *testing.T) {
	e := setup(t)
	e.refresh(t)
	cs, err := e.store.Countries(context.Background(), "whatsapp", "success", "NIG")
	if err != nil || len(cs) != 1 || cs[0].Slug != "nigeria" {
		t.Fatalf("%v %v", cs, err)
	}
}

func TestListingsEmptyWhenNotConfigured(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE settings SET credit_value_usd6=0`); err != nil {
		t.Fatal(err)
	}
	e.refresh(t)
	ss, err := e.store.Services(ctx, "", false, 20)
	if err != nil || len(ss) != 0 {
		t.Fatalf("%v %v", ss, err)
	}
}

func TestMinSuccessRateHides(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE settings SET min_success_rate_bp=1000`); err != nil {
		t.Fatal(err)
	}
	e.refresh(t)
	for _, p := range [][2]string{{"whatsapp", "nigeria"}, {"telegram", "nigeria"}, {"telegram", "england"}} {
		if _, err := e.store.Listing(ctx, p[0], p[1]); err != catalog.ErrNotListed {
			t.Fatalf("%v should be hidden: %v", p, err)
		}
	}
	if _, err := e.store.Listing(ctx, "whatsapp", "usa"); err != nil {
		t.Fatal(err)
	}
}

func TestServicesSearchAndPopular(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.refresh(t)
	ss, err := e.store.Services(ctx, "whats", false, 20)
	if err != nil || len(ss) != 1 || ss[0].Name != "WhatsApp" || ss[0].FromCredits == nil || *ss[0].FromCredits != 99 || !ss[0].InStock {
		t.Fatalf("%+v %v", ss, err)
	}
	ss, err = e.store.Services(ctx, "tele", false, 20)
	if err != nil || len(ss) != 1 || ss[0].Name != "Telegram" || *ss[0].FromCredits != 114 || ss[0].CountryCount != 2 {
		t.Fatalf("%+v %v", ss, err)
	}
	ss, err = e.store.Services(ctx, "", false, 20)
	if err != nil || len(ss) != 3 || ss[0].Slug != "whatsapp" || ss[1].Slug != "telegram" || ss[2].Slug != "facebook" {
		t.Fatalf("%+v %v", ss, err)
	}
	if ss[2].FromCredits == nil || !ss[2].InStock || ss[2].PopularRank == nil || *ss[2].PopularRank != 4 {
		t.Fatalf("facebook: %+v", ss[2])
	}
	ss, err = e.store.Services(ctx, "", true, 20)
	if err != nil || len(ss) != 3 {
		t.Fatalf("%+v %v", ss, err)
	}
}

func TestServiceMarkupOverride(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.refresh(t)
	if _, err := e.pool.Exec(ctx, `INSERT INTO service_markups(product, markup_bp) VALUES ('whatsapp', 5000)`); err != nil {
		t.Fatal(err)
	}
	if err := e.store.Rebuild(ctx); err != nil {
		t.Fatal(err)
	}
	s, err := catalog.LoadSettings(ctx, e.pool)
	if err != nil {
		t.Fatal(err)
	}
	l, err := e.store.Listing(ctx, "whatsapp", "usa")
	if err != nil {
		t.Fatal(err)
	}
	want := pricing.CreditPrice(money.USD4(8500), s, 5000)
	if l.Credits != want || l.MarkupBP != 5000 {
		t.Fatalf("got %+v want credits %d", l, want)
	}
}

func TestRebuildSkipsUncappableListings(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `INSERT INTO service_markups(product, markup_bp) VALUES ('whatsapp', -10000)`); err != nil {
		t.Fatal(err)
	}
	e.refresh(t)
	var n int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM listings WHERE product='whatsapp'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM listings WHERE product='telegram'`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("n=%d err=%v", n, err)
	}
}

func TestRefreshReplacesOffers(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.refresh(t)
	if _, err := e.store.Listing(ctx, "facebook", "england"); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "p.json")
	body := `{"nigeria":{"whatsapp":{"virtual34":{"cost":0.2769,"count":5,"rate":0}}}}`
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	e.fake.ServePricesFile(p)
	e.refresh(t)
	if _, err := e.store.Listing(ctx, "facebook", "england"); err != catalog.ErrNotListed {
		t.Fatalf("got %v", err)
	}
}

func TestRefreshFailureKeepsOldCatalogue(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.refresh(t)
	p := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(p, []byte(`{"nigeria":{"whatsapp":{"virtual2":{"cost":0.27,"count":`), 0o600); err != nil {
		t.Fatal(err)
	}
	e.fake.ServePricesFile(p)
	if _, err := e.store.Refresh(ctx, e.src); err == nil {
		t.Fatal("expected error")
	}
	cs, err := e.store.Countries(ctx, "whatsapp", "success", "")
	if err != nil || len(cs) != 2 {
		t.Fatalf("%v %v", cs, err)
	}
	ss, err := e.store.Services(ctx, "", false, 20)
	if err != nil || len(ss) != 3 {
		t.Fatalf("%v %v", ss, err)
	}
	var n int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM offers`).Scan(&n); err != nil || n != 8 {
		t.Fatalf("offers=%d %v", n, err)
	}
}

func TestMissingCountryRowGetsATidyName(t *testing.T) {
	e := setup(t)
	e.fake.SetCountries([]fivesim.Country{{Slug: "usa", Name: "USA", ISO: "us", Prefix: "+1"}})
	e.refresh(t)
	cs, err := e.store.Countries(context.Background(), "whatsapp", "success", "")
	if err != nil || len(cs) != 2 || cs[1].Slug != "nigeria" || cs[1].Name != "Nigeria" {
		t.Fatalf("%+v %v", cs, err)
	}
}

// 5SIM sells Belarus and Ukraine numbers but leaves both off its country
// list, so they came through with no name, flag or dialling code.
func TestCountriesMissingFrom5SIMGetFlagAndCode(t *testing.T) {
	e := setup(t)
	prices := filepath.Join(t.TempDir(), "prices.json")
	err := os.WriteFile(prices, []byte(`{
		"nigeria":{"whatsapp":{"virtual34":{"cost":0.3,"count":10,"rate":50}}},
		"belarus":{"whatsapp":{"virtual4":{"cost":0.5,"count":10,"rate":40}}},
		"ukraine":{"whatsapp":{"virtual4":{"cost":0.6,"count":10,"rate":30}}}}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	e.fake.ServePricesFile(prices)
	e.refresh(t)
	cs, err := e.store.Countries(context.Background(), "whatsapp", "success", "")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, c := range cs {
		got[c.Slug] = c.Name + " " + c.ISO + " " + c.Prefix
	}
	want := map[string]string{"nigeria": "Nigeria ng +234", "belarus": "Belarus by +375", "ukraine": "Ukraine ua +380"}
	for slug, w := range want {
		if got[slug] != w {
			t.Errorf("%s: got %q, want %q", slug, got[slug], w)
		}
	}
}

var _ = db.Open

func TestRebuildSpansCursorChunks(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	_, err := e.pool.Exec(ctx, `INSERT INTO offers(country,product,operator,cost_usd4,stock,rate_bp)
		SELECT 'c'||g, 'p'||(g%3), 'op'||o, 1000+o, 5, 100 FROM generate_series(1,7000) g, generate_series(1,2) o`)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.store.Rebuild(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM listings`).Scan(&n); err != nil || n != 7000 {
		t.Fatalf("n=%d err=%v", n, err)
	}
}

func TestRefreshKeepsAdminPopularRank(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.refresh(t)
	if err := catalog.SetPopular(ctx, e.pool, []string{"facebook", "telegram"}); err != nil {
		t.Fatal(err)
	}
	e.refresh(t)
	ss, err := e.store.Services(ctx, "", true, 20)
	if err != nil || len(ss) != 2 || ss[0].Slug != "facebook" || ss[1].Slug != "telegram" || *ss[0].PopularRank != 1 {
		t.Fatalf("popular after refresh = %+v, %v", ss, err)
	}
	if err := catalog.SetPopular(ctx, e.pool, []string{"facebook", "no-such-service"}); !errors.Is(err, catalog.ErrUnknownService) {
		t.Fatalf("unknown slug: %v", err)
	}
	if err := catalog.SetPopular(ctx, e.pool, []string{"facebook", "facebook"}); !errors.Is(err, catalog.ErrUnknownService) {
		t.Fatalf("duplicate slug: %v", err)
	}
}

func TestCountryNamesAreTidied(t *testing.T) {
	e := setup(t)
	e.fake.SetCountries([]fivesim.Country{
		{Slug: "nigeria", Name: "Nigeria", ISO: "ng", Prefix: "+234"},
		{Slug: "usa", Name: "USA", ISO: "us", Prefix: "+1"},
		{Slug: "england", Name: "England", ISO: "gb", Prefix: "+44"},
		{Slug: "belarus", Name: "belarus", ISO: "by", Prefix: "+375"},
		{Slug: "puertorico", Name: "Puertorico", ISO: "pr", Prefix: "+1"},
		{Slug: "salvador", Name: "Salvador", ISO: "sv", Prefix: "+503"},
		{Slug: "swaziland", Name: "Swaziland", ISO: "sz", Prefix: "+268"},
		{Slug: "seychelles", Name: "Republic of Seychelles", ISO: "sc", Prefix: "+248"},
		{Slug: "reunion", Name: "Reunion", ISO: "re", Prefix: "+262"},
		{Slug: "newcaledonia", Name: "new caledonia", ISO: "nc", Prefix: "+687"},
		{Slug: "nowhere", Name: "", ISO: "", Prefix: ""},
		{Slug: "aland", Name: "åland islands", ISO: "ax", Prefix: "+358"},
	})
	e.refresh(t)
	want := map[string]string{
		"nigeria": "Nigeria", "usa": "USA", "england": "United Kingdom", "belarus": "Belarus",
		"puertorico": "Puerto Rico", "salvador": "El Salvador", "swaziland": "Eswatini",
		"seychelles": "Seychelles", "reunion": "Réunion", "newcaledonia": "New Caledonia", "nowhere": "Nowhere", "aland": "Åland Islands",
	}
	rows, err := e.pool.Query(context.Background(), `SELECT slug, name FROM countries`)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for rows.Next() {
		var slug, name string
		if err := rows.Scan(&slug, &name); err != nil {
			t.Fatal(err)
		}
		got[slug] = name
	}
	for slug, name := range want {
		if got[slug] != name {
			t.Errorf("%s: got %q, want %q", slug, got[slug], name)
		}
	}
	// Customers who type the old name still find the country.
	cs, err := e.store.Countries(context.Background(), "telegram", "success", "england")
	if err != nil || len(cs) != 1 || cs[0].Name != "United Kingdom" {
		t.Fatalf("search england: %v %v", cs, err)
	}
}
