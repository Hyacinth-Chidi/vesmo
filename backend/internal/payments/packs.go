package payments

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"vesmo/internal/currency"
	"vesmo/internal/db"
	"vesmo/internal/money"
)

var (
	ErrPackNotFound = errors.New("payments: pack not found")
	ErrNoPacks      = errors.New("payments: no active packs")
	// ErrNoPrice means a pack has neither a USD price nor a fixed price in a
	// currency, so it can't be sold in it.
	ErrNoPrice = errors.New("payments: pack has no price in this currency")
)

// Pack is a credit pack. Play fields are both nil when the pack is not sold
// through Google Play.
type Pack struct {
	ID      int64
	Name    string
	Credits money.Credits
	// USDCents is the base price; other currencies follow it at today's rate.
	USDCents int64
	// Fixed holds owner-set prices that override the conversion, in minor
	// units, keyed by currency code.
	Fixed map[string]int64
	// KorapayKobo mirrors today's naira price for the previous release and
	// older apps. It is derived, never set by the owner.
	KorapayKobo   money.Kobo
	PlayProductID *string
	PlayKobo      *money.Kobo
	Badge         string
	Sort          int
	Active        bool
}

const packCols = `id, name, credits, korapay_kobo, play_product_id, play_kobo, badge, sort, active, usd_cents,
	COALESCE((SELECT jsonb_object_agg(pp.currency, pp.fixed_minor) FROM pack_prices pp WHERE pp.pack_id = packs.id), '{}')`

func scanPack(row pgx.Row) (Pack, error) {
	var p Pack
	var fixed []byte
	err := row.Scan(&p.ID, &p.Name, &p.Credits, &p.KorapayKobo, &p.PlayProductID, &p.PlayKobo, &p.Badge, &p.Sort, &p.Active,
		&p.USDCents, &fixed)
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(fixed, &p.Fixed); err != nil {
		return p, fmt.Errorf("payments: pack %d fixed prices: %w", p.ID, err)
	}
	return p, nil
}

// PackPrice is what a customer pays for p in c: the fixed price if the owner
// set one, else the USD price converted at c's rate.
func PackPrice(p Pack, c currency.Currency) (int64, error) {
	if v, ok := p.Fixed[c.Code]; ok && v > 0 {
		return v, nil
	}
	if p.USDCents <= 0 {
		return 0, ErrNoPrice
	}
	return currency.Price(p.USDCents, c)
}

// ListPacks returns packs ordered for display (sort, credits, id).
func ListPacks(ctx context.Context, q db.Querier, includeInactive bool) ([]Pack, error) {
	rows, err := q.Query(ctx, `SELECT `+packCols+` FROM packs WHERE active OR $1 ORDER BY sort, credits, id`, includeInactive)
	if err != nil {
		return nil, fmt.Errorf("payments: list packs: %w", err)
	}
	defer rows.Close()
	out := []Pack{}
	for rows.Next() {
		p, err := scanPack(rows)
		if err != nil {
			return nil, fmt.Errorf("payments: scan pack: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ActivePacks returns the packs customers can buy.
func ActivePacks(ctx context.Context, q db.Querier) ([]Pack, error) { return ListPacks(ctx, q, false) }

func onePack(ctx context.Context, q db.Querier, where string, arg any) (Pack, error) {
	p, err := scanPack(q.QueryRow(ctx, `SELECT `+packCols+` FROM packs WHERE `+where, arg))
	if errors.Is(err, pgx.ErrNoRows) {
		return Pack{}, ErrPackNotFound
	}
	if err != nil {
		return Pack{}, fmt.Errorf("payments: get pack: %w", err)
	}
	return p, nil
}

// PackByID returns a pack, active or not.
func PackByID(ctx context.Context, q db.Querier, id int64) (Pack, error) {
	return onePack(ctx, q, `id = $1`, id)
}

// PackByPlayProduct returns the pack sold as a Play product, active or not
// (a purchase may complete after the pack was switched off).
func PackByPlayProduct(ctx context.Context, q db.Querier, productID string) (Pack, error) {
	return onePack(ctx, q, `play_product_id = $1`, productID)
}

// StandardRate is the price per credit, in c, of the smallest active pack sold
// in c (fewest credits, then lowest id), used for over- and underpayments.
func StandardRate(ctx context.Context, q db.Querier, c currency.Currency) (money.Credits, int64, error) {
	list, err := ActivePacks(ctx, q)
	if err != nil {
		return 0, 0, err
	}
	var best *Pack
	var bestPrice int64
	for i := range list {
		p := &list[i]
		price, err := PackPrice(*p, c)
		if errors.Is(err, ErrNoPrice) || errors.Is(err, currency.ErrNoRate) {
			continue // not sold in c
		}
		if err != nil {
			return 0, 0, err
		}
		if best == nil || p.Credits < best.Credits || (p.Credits == best.Credits && p.ID < best.ID) {
			best, bestPrice = p, price
		}
	}
	if best == nil {
		return 0, 0, ErrNoPacks
	}
	return best.Credits, bestPrice, nil
}

// Floor is the lowest price at which a pack still nets its vCredits' worth
// after a payment method's fees, against the price customers pay.
type Floor struct {
	PackID     int64  `json:"pack_id"`
	Method     string `json:"method"` // "korapay" or "play"
	Currency   string `json:"currency"`
	FloorMinor int64  `json:"floor_minor"`
	PriceMinor int64  `json:"price_minor"`
	Below      bool   `json:"below"`
}

// floorCents is ceil(credits × value ÷ (1 − fee)) in US cents.
func floorCents(credits money.Credits, valueUSD6, feeBP int64) (int64, bool) {
	keep := 10000 - feeBP
	if keep <= 0 || credits <= 0 {
		return 0, false
	}
	n := new(big.Int).Mul(big.NewInt(int64(credits)), big.NewInt(valueUSD6))
	q, r := new(big.Int).QuoRem(n, big.NewInt(keep), new(big.Int))
	if r.Sign() > 0 {
		q.Add(q, big.NewInt(1))
	}
	return q.Int64(), true
}

// Floors checks every active pack's price in every enabled currency against
// its Korapay floor, and its Play price against its Play floor in naira.
// The currency margin is not counted towards a floor: it covers conversion.
func Floors(cfg Config, packs []Pack, cs map[string]currency.Currency) []Floor {
	codes := make([]string, 0, len(cs))
	for code, c := range cs {
		if c.Enabled && c.Rate() > 0 {
			codes = append(codes, code)
		}
	}
	sort.Strings(codes)
	out := []Floor{}
	for _, p := range packs {
		if !p.Active {
			continue
		}
		if fc, ok := floorCents(p.Credits, cfg.CreditValueUSD6, cfg.KorapayFeeBP+cfg.GoogleExternalFeeBP); ok {
			for _, code := range codes {
				c := cs[code]
				price, err := PackPrice(p, c)
				if err != nil {
					continue
				}
				floor := currency.FromUSDCents(fc, c.Rate())
				out = append(out, Floor{PackID: p.ID, Method: "korapay", Currency: code, FloorMinor: floor,
					PriceMinor: price, Below: price < floor})
			}
		}
		ngn, ok := cs["NGN"]
		if p.PlayKobo == nil || !ok || ngn.Rate() <= 0 {
			continue
		}
		if fc, ok := floorCents(p.Credits, cfg.CreditValueUSD6, cfg.PlayFeeBP); ok {
			floor := currency.FromUSDCents(fc, ngn.Rate())
			out = append(out, Floor{PackID: p.ID, Method: "play", Currency: "NGN", FloorMinor: floor,
				PriceMinor: int64(*p.PlayKobo), Below: int64(*p.PlayKobo) < floor})
		}
	}
	return out
}

// ErrInvalidPack carries a message the admin can act on.
var ErrInvalidPack = errors.New("payments: invalid pack")

var productIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._]{0,138}$`)

func invalidPack(msg string) error { return fmt.Errorf("%w: %s", ErrInvalidPack, msg) }

func validatePack(p Pack, cs map[string]currency.Currency) error {
	for code, v := range p.Fixed {
		if _, ok := cs[code]; !ok {
			return invalidPack("There is no currency " + code + ".")
		}
		if v <= 0 {
			return invalidPack("A fixed price must be more than 0.")
		}
	}
	switch {
	case strings.TrimSpace(p.Name) == "" || len(p.Name) > 60:
		return invalidPack("Name is required (at most 60 characters).")
	case p.Credits <= 0:
		return invalidPack("Credits must be more than 0.")
	case p.USDCents <= 0:
		return invalidPack("The price in US dollars must be more than 0.")
	case (p.PlayProductID == nil) != (p.PlayKobo == nil):
		return invalidPack("Set both the Google Play product ID and its price, or neither.")
	case p.PlayProductID != nil && !productIDRe.MatchString(*p.PlayProductID):
		return invalidPack("The Play product ID may use lowercase letters, numbers, _ and . only.")
	case p.PlayKobo != nil && *p.PlayKobo <= 0:
		return invalidPack("The Play price must be more than 0.")
	case len(p.Badge) > 30:
		return invalidPack("The badge is at most 30 characters.")
	}
	return nil
}

func packWriteErr(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return invalidPack("Another pack already uses that Google Play product ID.")
	}
	if errors.As(err, &pg) && pg.Code == "23514" {
		return invalidPack("Those values are not allowed.")
	}
	return fmt.Errorf("payments: save pack: %w", err)
}

// nairaMirror is the value korapay_kobo should hold: today's naira price,
// rounded up to whole naira and at least ₦100 (the column's own rule).
// ok is false when naira can't be priced (no rate and no fixed price).
func nairaMirror(p Pack, cs map[string]currency.Currency) (money.Kobo, bool) {
	ngn, ok := cs["NGN"]
	if !ok {
		return 0, false
	}
	price, err := PackPrice(p, ngn)
	if err != nil {
		return 0, false
	}
	return money.Kobo(max((price+99)/100*100, 10000)), true
}

// savePack validates p, writes it with write (which gets the naira mirror, or
// nil to keep the stored one), and replaces its fixed prices.
func savePack(ctx context.Context, q db.Querier, p Pack, write func(mirror *money.Kobo) (int64, error)) (Pack, error) {
	cs, err := currency.Load(ctx, q)
	if err != nil {
		return Pack{}, err
	}
	if err := validatePack(p, cs); err != nil {
		return Pack{}, err
	}
	var mirror *money.Kobo
	if k, ok := nairaMirror(p, cs); ok {
		mirror = &k
	}
	id, err := write(mirror)
	if err != nil {
		return Pack{}, err
	}
	if _, err := q.Exec(ctx, `DELETE FROM pack_prices WHERE pack_id = $1`, id); err != nil {
		return Pack{}, fmt.Errorf("payments: save pack prices: %w", err)
	}
	for code, v := range p.Fixed {
		if _, err := q.Exec(ctx, `INSERT INTO pack_prices (pack_id, currency, fixed_minor) VALUES ($1, $2, $3)`, id, code, v); err != nil {
			return Pack{}, packWriteErr(err)
		}
	}
	return PackByID(ctx, q, id)
}

// CreatePack adds a pack. Packs are never deleted (payments reference them).
func CreatePack(ctx context.Context, q db.Querier, p Pack) (Pack, error) {
	return savePack(ctx, q, p, func(mirror *money.Kobo) (int64, error) {
		k := money.Kobo(10000) // placeholder until naira can be priced
		if mirror != nil {
			k = *mirror
		}
		var id int64
		err := q.QueryRow(ctx, `INSERT INTO packs (name, credits, usd_cents, korapay_kobo, play_product_id, play_kobo, badge, sort, active)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
			strings.TrimSpace(p.Name), p.Credits, p.USDCents, k, p.PlayProductID, p.PlayKobo, p.Badge, p.Sort, p.Active).Scan(&id)
		if err != nil {
			return 0, packWriteErr(err)
		}
		return id, nil
	})
}

// UpdatePack replaces every editable field of pack p.ID.
func UpdatePack(ctx context.Context, q db.Querier, p Pack) (Pack, error) {
	return savePack(ctx, q, p, func(mirror *money.Kobo) (int64, error) {
		var id int64
		err := q.QueryRow(ctx, `UPDATE packs SET name=$2, credits=$3, usd_cents=$4, korapay_kobo=COALESCE($5, korapay_kobo),
			play_product_id=$6, play_kobo=$7, badge=$8, sort=$9, active=$10, updated_at=now() WHERE id=$1 RETURNING id`,
			p.ID, strings.TrimSpace(p.Name), p.Credits, p.USDCents, mirror, p.PlayProductID, p.PlayKobo, p.Badge, p.Sort, p.Active).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrPackNotFound
		}
		if err != nil {
			return 0, packWriteErr(err)
		}
		return id, nil
	})
}

// ReorderPacks sets sort = position for each id, in order.
func ReorderPacks(ctx context.Context, q db.Querier, ids []int64) error {
	var n int
	if err := q.QueryRow(ctx, `SELECT count(DISTINCT id) FROM packs WHERE id = ANY($1)`, ids).Scan(&n); err != nil {
		return err
	}
	if n != len(ids) {
		return invalidPack("Every id must be an existing pack, once.")
	}
	for i, id := range ids {
		if _, err := q.Exec(ctx, `UPDATE packs SET sort=$2, updated_at=now() WHERE id=$1`, id, i); err != nil {
			return err
		}
	}
	return nil
}
