package payments

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"vesmo/internal/dbtest"
	"vesmo/internal/money"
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

func TestStandardRateSmallestPack(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	if _, _, err := StandardRate(ctx, pool); !errors.Is(err, ErrNoPacks) {
		t.Fatalf("no packs: %v", err)
	}
	insertPack(t, pool, "big", 2000, 1000000, true)
	insertPack(t, pool, "starter", 500, 300000, true)
	insertPack(t, pool, "old", 100, 100000, false)
	c, k, err := StandardRate(ctx, pool)
	if err != nil || c != 500 || k != 300000 {
		t.Fatalf("StandardRate = %d, %d, %v", c, k, err)
	}
}

func TestActivePacksAndLookups(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	a := insertPack(t, pool, "a", 500, 300000, true)
	insertPack(t, pool, "b", 2000, 1000000, true)
	off := insertPack(t, pool, "off", 100, 100000, false)
	if _, err := pool.Exec(ctx, `UPDATE packs SET play_product_id='pack_500', play_kobo=350000 WHERE id=$1`, a); err != nil {
		t.Fatal(err)
	}
	list, err := ActivePacks(ctx, pool)
	if err != nil || len(list) != 2 || list[0].ID != a || list[0].PlayProductID == nil || *list[0].PlayKobo != 350000 {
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
	if err != nil || c.KorapayFeeBP != 200 || c.GoogleExternalFeeBP != 1100 || c.PlayFeeBP != 1500 || c.PublicAPIURL != "" {
		t.Fatalf("LoadConfig = %+v, %v", c, err)
	}
}

func TestMarginWarnings(t *testing.T) {
	cfg := Config{CreditValueKobo: 550, KorapayFeeBP: 200, GoogleExternalFeeBP: 1100, PlayFeeBP: 1500}
	play := "pack_b"
	playKobo := money.Kobo(350000)
	packs := []Pack{
		{ID: 1, Credits: 500, KorapayKobo: 300000, Active: true},
		{ID: 2, Credits: 500, KorapayKobo: 330000, PlayProductID: &play, PlayKobo: &playKobo, Active: true},
		{ID: 3, Credits: 500, KorapayKobo: 100000, Active: false},
	}
	w := MarginWarnings(cfg, packs)
	if len(w) != 1 || w[0].PackID != 1 || w[0].Method != "korapay" || w[0].NetKoboPerCreditX100 != 52200 {
		t.Fatalf("warnings = %+v", w)
	}
	cheapPlay := money.Kobo(300000)
	packs[1].PlayKobo = &cheapPlay
	w = MarginWarnings(cfg, packs)
	if len(w) != 2 || w[1].PackID != 2 || w[1].Method != "play" {
		t.Fatalf("warnings = %+v", w)
	}
}
