package payments

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"vesmo/internal/db"
	"vesmo/internal/money"
)

var (
	ErrPackNotFound = errors.New("payments: pack not found")
	ErrNoPacks      = errors.New("payments: no active packs")
)

// Pack is a credit pack. Play fields are both nil when the pack is not sold
// through Google Play.
type Pack struct {
	ID            int64
	Name          string
	Credits       money.Credits
	KorapayKobo   money.Kobo
	PlayProductID *string
	PlayKobo      *money.Kobo
	Badge         string
	Sort          int
	Active        bool
}

const packCols = `id, name, credits, korapay_kobo, play_product_id, play_kobo, badge, sort, active`

func scanPack(row pgx.Row) (Pack, error) {
	var p Pack
	err := row.Scan(&p.ID, &p.Name, &p.Credits, &p.KorapayKobo, &p.PlayProductID, &p.PlayKobo, &p.Badge, &p.Sort, &p.Active)
	return p, err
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

// StandardRate is the Korapay price per credit of the smallest active pack
// (fewest credits, then lowest id), used for over- and underpayments.
func StandardRate(ctx context.Context, q db.Querier) (money.Credits, money.Kobo, error) {
	var c money.Credits
	var k money.Kobo
	err := q.QueryRow(ctx, `SELECT credits, korapay_kobo FROM packs WHERE active ORDER BY credits, id LIMIT 1`).Scan(&c, &k)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, ErrNoPacks
	}
	if err != nil {
		return 0, 0, fmt.Errorf("payments: standard rate: %w", err)
	}
	return c, k, nil
}

// Warning says an active pack nets less than the credit value for pricing
// after fees, so some orders paid with its credits would lose money.
type Warning struct {
	PackID               int64  `json:"pack_id"`
	Method               string `json:"method"` // "korapay" or "play"
	NetKoboPerCreditX100 int64  `json:"net_kobo_per_credit_x100"`
}

// MarginWarnings checks every active pack and payment method against the
// credit value for pricing.
func MarginWarnings(cfg Config, packs []Pack) []Warning {
	out := []Warning{}
	check := func(p Pack, method string, price money.Kobo, feeBP int64) {
		if p.Credits <= 0 {
			return
		}
		// net/credit < value  <=>  price·(10000−fee) < value·credits·10000
		net := new(big.Int).Mul(big.NewInt(int64(price)), big.NewInt(10000-feeBP))
		floor := new(big.Int).Mul(big.NewInt(int64(cfg.CreditValueKobo)), big.NewInt(int64(p.Credits)))
		floor.Mul(floor, big.NewInt(10000))
		if net.Cmp(floor) >= 0 {
			return
		}
		perX100 := new(big.Int).Mul(net, big.NewInt(100))
		perX100.Quo(perX100, big.NewInt(10000*int64(p.Credits)))
		out = append(out, Warning{PackID: p.ID, Method: method, NetKoboPerCreditX100: perX100.Int64()})
	}
	for _, p := range packs {
		if !p.Active {
			continue
		}
		check(p, "korapay", p.KorapayKobo, cfg.KorapayFeeBP+cfg.GoogleExternalFeeBP)
		if p.PlayKobo != nil {
			check(p, "play", *p.PlayKobo, cfg.PlayFeeBP)
		}
	}
	return out
}

// ErrInvalidPack carries a message the admin can act on.
var ErrInvalidPack = errors.New("payments: invalid pack")

var productIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._]{0,138}$`)

func invalidPack(msg string) error { return fmt.Errorf("%w: %s", ErrInvalidPack, msg) }

func validatePack(p Pack) error {
	switch {
	case strings.TrimSpace(p.Name) == "" || len(p.Name) > 60:
		return invalidPack("Name is required (at most 60 characters).")
	case p.Credits <= 0:
		return invalidPack("Credits must be more than 0.")
	case p.KorapayKobo < 10000 || p.KorapayKobo%100 != 0:
		return invalidPack("The Korapay price must be whole naira, ₦100 or more.")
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

// CreatePack adds a pack. Packs are never deleted (payments reference them).
func CreatePack(ctx context.Context, q db.Querier, p Pack) (Pack, error) {
	if err := validatePack(p); err != nil {
		return Pack{}, err
	}
	out, err := scanPack(q.QueryRow(ctx, `INSERT INTO packs (name, credits, korapay_kobo, play_product_id, play_kobo, badge, sort, active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING `+packCols,
		strings.TrimSpace(p.Name), p.Credits, p.KorapayKobo, p.PlayProductID, p.PlayKobo, p.Badge, p.Sort, p.Active))
	if err != nil {
		return Pack{}, packWriteErr(err)
	}
	return out, nil
}

// UpdatePack replaces every editable field of pack p.ID.
func UpdatePack(ctx context.Context, q db.Querier, p Pack) (Pack, error) {
	if err := validatePack(p); err != nil {
		return Pack{}, err
	}
	out, err := scanPack(q.QueryRow(ctx, `UPDATE packs SET name=$2, credits=$3, korapay_kobo=$4, play_product_id=$5, play_kobo=$6,
		badge=$7, sort=$8, active=$9, updated_at=now() WHERE id=$1 RETURNING `+packCols,
		p.ID, strings.TrimSpace(p.Name), p.Credits, p.KorapayKobo, p.PlayProductID, p.PlayKobo, p.Badge, p.Sort, p.Active))
	if errors.Is(err, pgx.ErrNoRows) {
		return Pack{}, ErrPackNotFound
	}
	if err != nil {
		return Pack{}, packWriteErr(err)
	}
	return out, nil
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
