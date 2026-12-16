package payments

import (
	"math"
	"math/big"

	"vesmo/internal/money"
)

// CreditsFor returns the credits for a payment of paid against a pack priced
// price (spec §10): at or above the price, the pack's credits plus any excess
// at the standard rate; below it, the whole amount at the standard rate. The
// standard rate is stdCredits per stdMinor. All amounts are minor units of the
// payment's one currency. Always rounds down.
func CreditsFor(paid, price int64, packCredits, stdCredits money.Credits, stdMinor int64) money.Credits {
	if paid <= 0 || stdMinor <= 0 || stdCredits <= 0 {
		return 0
	}
	base, rest := money.Credits(0), paid
	if price > 0 && paid >= price {
		base, rest = packCredits, paid-price
	}
	extra := new(big.Int).Mul(big.NewInt(rest), big.NewInt(int64(stdCredits)))
	extra.Quo(extra, big.NewInt(stdMinor))
	if !extra.IsInt64() || extra.Int64() > math.MaxInt64-int64(base) {
		return money.Credits(math.MaxInt64)
	}
	return base + money.Credits(extra.Int64())
}
