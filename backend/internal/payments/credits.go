package payments

import (
	"math"
	"math/big"

	"vesmo/internal/money"
)

// CreditsFor returns the credits for a payment of paid against a pack priced
// price (spec §10): at or above the price, the pack's credits plus any excess
// at the standard rate; below it, the whole amount at the standard rate. The
// standard rate is stdCredits per stdKobo. Always rounds down.
func CreditsFor(paid, price money.Kobo, packCredits, stdCredits money.Credits, stdKobo money.Kobo) money.Credits {
	if paid <= 0 || stdKobo <= 0 || stdCredits <= 0 {
		return 0
	}
	base, rest := money.Credits(0), paid
	if price > 0 && paid >= price {
		base, rest = packCredits, paid-price
	}
	extra := new(big.Int).Mul(big.NewInt(int64(rest)), big.NewInt(int64(stdCredits)))
	extra.Quo(extra, big.NewInt(int64(stdKobo)))
	if !extra.IsInt64() || extra.Int64() > math.MaxInt64-int64(base) {
		return money.Credits(math.MaxInt64)
	}
	return base + money.Credits(extra.Int64())
}
