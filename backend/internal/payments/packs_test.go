package payments

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"vesmo/internal/currency"
	"vesmo/internal/dbtest"
)

func insertPack(t *testing.T, pool *pgxpool.Pool, name string, credits int64, kobo int64, active bool) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO packs (name, credits, korapay_kobo, active) VALUES ($1,$2,$3,$4) RETURNING id`,
		name, credits, kobo, active).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestStandardRateSmallestPricedPack(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	kes := testCurrencies()["KES"]
	if _, _, err := StandardRate(ctx, pool, kes); !errors.Is(err, ErrNoPacks) {
		t.Fatalf("no packs: %v", err)
	}
	insertPack(t, pool, "unpriced", 50, 10000, true) // no dollar price: not sold in KES
	big := insertPack(t, pool, "big", 2000, 1000000, true)
	starter := insertPack(t, pool, "starter", 500, 300000, true)
	old := insertPack(t, pool, "old", 100, 100000, false)
	for id, cents := range map[int64]int{big: 1999, starter: 499, old: 99} {
		if _, err := pool.Exec(ctx, `UPDATE packs SET usd_cents=$2 WHERE id=$1`, id, cents); err != nil {
			t.Fatal(err)
		}
	}
	c, k, err := StandardRate(ctx, pool, kes)
	if err != nil || c != 500 || k != 68000 {
		t.Fatalf("StandardRate = %d, %d, %v; want 500 credits for KSh 680", c, k, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO pack_prices (pack_id, currency, fixed_minor) VALUES ($1, 'KES', 65000)`, starter); err != nil {
		t.Fatal(err)
	}
	if c, k, err = StandardRate(ctx, pool, kes); err != nil || c != 500 || k != 65000 {
		t.Fatalf("with a fixed price = %d, %d, %v", c, k, err)
	}
}

func TestActivePacksAndLookups(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	a := insertPack(t, pool, "a", 500, 300000, true)
	insertPack(t, pool, "b", 2000, 1000000, true)
	off := insertPack(t, pool, "off", 100, 100000, false)
	if _, err := pool.Exec(ctx, `UPDATE packs SET play_product_id='pack_500' WHERE id=$1`, a); err != nil {
		t.Fatal(err)
	}
	list, err := ActivePacks(ctx, pool)
	if err != nil || len(list) != 2 || list[0].ID != a || list[0].PlayProductID == nil || *list[0].PlayProductID != "pack_500" {
		t.Fatalf("ActivePacks = %+v, %v", list, err)
	}
	if _, err := PackByID(ctx, pool, off); err != nil {
		t.Fatalf("PackByID inactive: %v", err)
	}
	if _, err := PackByID(ctx, pool, 9999); !errors.Is(err, ErrPackNotFound) {
		t.Fatalf("missing pack: %v", err)
	}
	p, err := PackByPlayProduct(ctx, pool, "pack_500")
	if err != nil || p.ID != a {
		t.Fatalf("PackByPlayProduct = %+v, %v", p, err)
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	pool := dbtest.New(t)
	c, err := LoadConfig(context.Background(), pool)
	if err != nil || c.KorapayFeeBP != 200 || c.GoogleExternalFeeBP != 0 || c.PlayFeeBP != 1500 || c.PublicAPIURL != "" {
		t.Fatalf("LoadConfig = %+v, %v", c, err)
	}
}

func testCurrencies() map[string]currency.Currency {
	return map[string]currency.Currency{
		"NGN": {Code: "NGN", Digits: 2, Enabled: true, RateE4: 1_550_000_000, MarginBP: 500, StepMinor: 5000, MinMinor: 10000},
		"USD": {Code: "USD", Digits: 2, Enabled: true, RateE4: 1_000_000, StepMinor: 1},
		"KES": {Code: "KES", Digits: 2, Enabled: false, RateE4: 129_500_000, MarginBP: 500, StepMinor: 500},
	}
}

func TestPackPriceUsesFixedPrice(t *testing.T) {
	cs := testCurrencies()
	p := Pack{USDCents: 499, Fixed: map[string]int64{"NGN": 500000}}
	if got, err := PackPrice(p, cs["NGN"]); err != nil || got != 500000 {
		t.Fatalf("NGN = %d, %v; want the fixed 500000", got, err)
	}
	if got, err := PackPrice(p, cs["USD"]); err != nil || got != 499 {
		t.Fatalf("USD = %d, %v; want 499", got, err)
	}
}

func TestPackPriceConverts(t *testing.T) {
	if got, err := PackPrice(Pack{USDCents: 499}, testCurrencies()["NGN"]); err != nil || got != 815000 {
		t.Fatalf("NGN = %d, %v; want 815000", got, err)
	}
}

func TestPackPriceWithoutBasePrice(t *testing.T) {
	cs := testCurrencies()
	if _, err := PackPrice(Pack{}, cs["NGN"]); !errors.Is(err, ErrNoPrice) {
		t.Fatalf("err = %v; want ErrNoPrice", err)
	}
	if got, err := PackPrice(Pack{Fixed: map[string]int64{"NGN": 500000}}, cs["NGN"]); err != nil || got != 500000 {
		t.Fatalf("fixed only = %d, %v", got, err)
	}
}

func findFloor(fs []Floor, packID int64, method, cur string) (Floor, bool) {
	for _, f := range fs {
		if f.PackID == packID && f.Method == method && f.Currency == cur {
			return f, true
		}
	}
	return Floor{}, false
}

// 1,000 V at $0.003548 = $3.548; with Korapay's 2% the pack must cost $3.63.
var floorCfg = Config{CreditValueUSD6: 3548, KorapayFeeBP: 200, PlayFeeBP: 1500}

func TestFloorsFlagPriceBelowFee(t *testing.T) {
	cs := testCurrencies()
	fs := Floors(floorCfg, []Pack{{ID: 1, Credits: 1000, USDCents: 350, Active: true}}, cs)
	f, ok := findFloor(fs, 1, "korapay", "USD")
	if !ok || f.FloorMinor != 363 || f.PriceMinor != 350 || !f.Below {
		t.Fatalf("USD floor = %+v (found %v); want 363 / 350 below", f, ok)
	}
	if n, _ := findFloor(fs, 1, "korapay", "NGN"); n.Below {
		t.Fatalf("NGN floor = %+v; the converted price covers it", n)
	}
	if _, ok := findFloor(fs, 1, "korapay", "KES"); ok {
		t.Fatal("a switched-off currency has a floor")
	}
	fs = Floors(floorCfg, []Pack{{ID: 1, Credits: 1000, USDCents: 400, Active: true}}, cs)
	if f, _ := findFloor(fs, 1, "korapay", "USD"); f.Below {
		t.Fatalf("USD floor = %+v; $4.00 covers it", f)
	}
	if fs := Floors(floorCfg, []Pack{{ID: 2, Credits: 1000, USDCents: 1, Active: false}}, cs); len(fs) != 0 {
		t.Fatalf("inactive pack floors = %+v", fs)
	}
}

func TestFloorsCheckFixedLocalPrices(t *testing.T) {
	cs := testCurrencies()
	p := Pack{ID: 1, Credits: 1000, USDCents: 400, Active: true, Fixed: map[string]int64{"NGN": 600000}}
	if f, _ := findFloor(Floors(floorCfg, []Pack{p}, cs), 1, "korapay", "NGN"); f.FloorMinor != 562650 || f.Below {
		t.Fatalf("NGN floor = %+v; want 562650, covered", f)
	}
	p.Fixed["NGN"] = 500000
	if f, _ := findFloor(Floors(floorCfg, []Pack{p}, cs), 1, "korapay", "NGN"); f.PriceMinor != 500000 || !f.Below {
		t.Fatalf("NGN floor = %+v; ₦5,000 is below it", f)
	}
}

func ngnRate(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `UPDATE currencies SET rate_e4 = 1_550_000_000, pinned_rate_e4 = NULL WHERE code = 'NGN'`); err != nil {
		t.Fatal(err)
	}
}

func korapayKobo(t *testing.T, pool *pgxpool.Pool, id int64) int64 {
	t.Helper()
	var k int64
	if err := pool.QueryRow(context.Background(), `SELECT korapay_kobo FROM packs WHERE id = $1`, id).Scan(&k); err != nil {
		t.Fatal(err)
	}
	return k
}

func TestSavePackKeepsKorapayKoboValid(t *testing.T) {
	pool := dbtest.New(t)
	ngnRate(t, pool)
	ctx := context.Background()
	// 7¢ at ₦1,550 + 5% = ₦113.93, up to the ₦50 step = ₦150.
	p, err := CreatePack(ctx, pool, Pack{Name: "Tiny", Credits: 10, USDCents: 7, Active: true})
	if err != nil || korapayKobo(t, pool, p.ID) != 15000 {
		t.Fatalf("CreatePack = %+v, %v; korapay_kobo %d, want 15000", p, err, korapayKobo(t, pool, p.ID))
	}
	// A fixed naira price is mirrored, rounded up to whole naira.
	p.Fixed = map[string]int64{"NGN": 12345}
	if _, err := UpdatePack(ctx, pool, p); err != nil || korapayKobo(t, pool, p.ID) != 12400 {
		t.Fatalf("UpdatePack: %v; korapay_kobo %d, want 12400", err, korapayKobo(t, pool, p.ID))
	}
}

func TestSavePackReplacesFixedPrices(t *testing.T) {
	pool := dbtest.New(t)
	ngnRate(t, pool)
	ctx := context.Background()
	p, err := CreatePack(ctx, pool, Pack{Name: "Starter", Credits: 1000, USDCents: 400, Active: true,
		Fixed: map[string]int64{"NGN": 600000, "KES": 65000}})
	if err != nil || p.USDCents != 400 || len(p.Fixed) != 2 || p.Fixed["KES"] != 65000 || p.KorapayKobo != 600000 {
		t.Fatalf("CreatePack = %+v, %v", p, err)
	}
	p.Fixed = map[string]int64{"KES": 70000}
	got, err := UpdatePack(ctx, pool, p)
	if err != nil || len(got.Fixed) != 1 || got.Fixed["KES"] != 70000 {
		t.Fatalf("UpdatePack = %+v, %v", got, err)
	}
	// Naira is no longer fixed: $4.00 at ₦1,550 + 5% = ₦6,510 → ₦6,550.
	if got.KorapayKobo != 655000 {
		t.Fatalf("korapay_kobo = %d; want 655000", got.KorapayKobo)
	}
}

func TestSavePackValidation(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	for _, p := range []Pack{
		{Name: "No price", Credits: 10},
		{Name: "Unknown currency", Credits: 10, USDCents: 100, Fixed: map[string]int64{"JPY": 100}},
		{Name: "Zero fixed", Credits: 10, USDCents: 100, Fixed: map[string]int64{"NGN": 0}},
	} {
		if _, err := CreatePack(ctx, pool, p); !errors.Is(err, ErrInvalidPack) {
			t.Errorf("%s: err = %v; want ErrInvalidPack", p.Name, err)
		}
	}
}

func TestPlayProductIDWithoutPrice(t *testing.T) {
	pool := dbtest.New(t)
	ngnRate(t, pool)
	ctx := context.Background()
	id := "pack_330"
	p, err := CreatePack(ctx, pool, Pack{Name: "Pro", Credits: 330, USDCents: 349, Active: true, PlayProductID: &id})
	if err != nil || p.PlayProductID == nil || *p.PlayProductID != "pack_330" {
		t.Fatalf("CreatePack = %+v, %v", p, err)
	}
	bad := "Pack 330"
	_, err = CreatePack(ctx, pool, Pack{Name: "Bad", Credits: 330, USDCents: 349, Active: true, PlayProductID: &bad})
	if !errors.Is(err, ErrInvalidPack) || !strings.Contains(err.Error(), "The Play product ID may use lowercase letters, numbers, _ and . only.") {
		t.Fatalf("bad product id: err = %v", err)
	}
}

func TestFloorsAreKorapayOnly(t *testing.T) {
	id := "pack_1000"
	p := Pack{ID: 1, Credits: 1000, USDCents: 400, Active: true, PlayProductID: &id}
	fs := Floors(floorCfg, []Pack{p}, testCurrencies())
	if len(fs) == 0 {
		t.Fatal("no Korapay floors")
	}
	for _, f := range fs {
		if f.Method != "korapay" {
			t.Fatalf("floor %+v; Play prices are set in Play Console, so only Korapay floors are checked", f)
		}
	}
}
