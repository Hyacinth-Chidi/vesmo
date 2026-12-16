// Package pricing converts 5SIM dollar costs into credit prices and back.
package pricing

import (
	"math"
	"math/big"

	"vesmo/internal/money"
)

// Settings are the owner-configurable pricing and policy values.
type Settings struct {
	DefaultMarkupBP int64
	// CreditValueUSD6 is what one vCredit is worth, in millionths of a dollar.
	CreditValueUSD6    int64
	MinPriceCredits    money.Credits
	MinSuccessRateBP   int32
	MaxActiveOrders    int
	CancelLimitPerHour int
	LowBalance         money.USD4
}

// Configured reports whether the credit value is usable for pricing.
func (s Settings) Configured() bool { return s.CreditValueUSD6 > 0 }

// factor returns 10000+markupBP, with markup floored at -10000 bp.
func factor(markupBP int64) int64 {
	if markupBP < -10000 {
		markupBP = -10000
	}
	return 10000 + markupBP
}

func clamp(v *big.Int) int64 {
	if !v.IsInt64() {
		return math.MaxInt64
	}
	return v.Int64()
}

// CreditPrice = max(MinPriceCredits, 1, ceil(cost*100*(10000+markup) / (10000*CreditValueUSD6))):
// the 5SIM cost in millionths of a dollar, plus markup, in vCredits.
// It never returns less than 1 credit, even for unconfigured settings. Call it
// and MaxCost with the same settings and markup.
func CreditPrice(cost money.USD4, s Settings, markupBP int64) money.Credits {
	floor := s.MinPriceCredits
	if floor < 1 {
		floor = 1
	}
	if !s.Configured() {
		return floor
	}
	if cost < 0 {
		cost = 0
	}
	num := big.NewInt(int64(cost))
	num.Mul(num, big.NewInt(100))
	num.Mul(num, big.NewInt(factor(markupBP)))
	den := big.NewInt(10_000)
	den.Mul(den, big.NewInt(s.CreditValueUSD6))
	// ceil on non-negative integers
	num.Add(num, den)
	num.Sub(num, big.NewInt(1))
	num.Quo(num, den)
	price := money.Credits(clamp(num))
	if price < floor {
		return floor
	}
	return price
}

// MaxCost = floor(credits*10000*CreditValueUSD6 / (100*(10000+markup))): the
// largest 5SIM dollar cost a credit price covers. ok is false when there is no
// usable positive cap (unconfigured settings, markup <= -100%, credits <= 0, or
// a result that truncates to 0); callers must refuse to sell in that case and
// never send "no maxPrice" to 5SIM. When ok is true the value is > 0. Call it
// and CreditPrice with the same settings and markup.
func MaxCost(credits money.Credits, s Settings, markupBP int64) (money.USD4, bool) {
	f := factor(markupBP)
	if !s.Configured() || f == 0 || credits <= 0 {
		return 0, false
	}
	num := big.NewInt(int64(credits))
	num.Mul(num, big.NewInt(10_000))
	num.Mul(num, big.NewInt(s.CreditValueUSD6))
	den := big.NewInt(100)
	den.Mul(den, big.NewInt(f))
	num.Quo(num, den)
	v := money.USD4(clamp(num))
	if v <= 0 {
		return 0, false
	}
	return v, true
}
