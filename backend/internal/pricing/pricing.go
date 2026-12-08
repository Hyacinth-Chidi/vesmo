// Package pricing converts 5SIM dollar costs into credit prices and back.
package pricing

import (
	"math"
	"math/big"

	"vesmo/internal/money"
)

// Settings are the owner-configurable pricing and policy values.
type Settings struct {
	FXKoboPerUSD       money.Kobo
	DefaultMarkupBP    int64
	CreditValueKobo    money.Kobo
	MinPriceCredits    money.Credits
	MinSuccessRateBP   int32
	MaxActiveOrders    int
	CancelLimitPerHour int
	LowBalance         money.USD4
}

// Configured reports whether FX and credit value are usable for pricing.
func (s Settings) Configured() bool { return s.FXKoboPerUSD > 0 && s.CreditValueKobo > 0 }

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

// CreditPrice = max(MinPriceCredits, ceil(cost*FX*(10000+markup) / (10000*10000*CreditValue))).
func CreditPrice(cost money.USD4, s Settings, markupBP int64) money.Credits {
	if !s.Configured() {
		return s.MinPriceCredits
	}
	if cost < 0 {
		cost = 0
	}
	num := big.NewInt(int64(cost))
	num.Mul(num, big.NewInt(int64(s.FXKoboPerUSD)))
	num.Mul(num, big.NewInt(factor(markupBP)))
	den := big.NewInt(100_000_000)
	den.Mul(den, big.NewInt(int64(s.CreditValueKobo)))
	// ceil on non-negative integers
	num.Add(num, den)
	num.Sub(num, big.NewInt(1))
	num.Quo(num, den)
	price := money.Credits(clamp(num))
	if price < s.MinPriceCredits {
		return s.MinPriceCredits
	}
	return price
}

// MaxCost = floor(credits*10000*10000*CreditValue / (FX*(10000+markup))): the
// largest 5SIM dollar cost a credit price covers.
func MaxCost(credits money.Credits, s Settings, markupBP int64) money.USD4 {
	f := factor(markupBP)
	if !s.Configured() || f == 0 {
		return 0
	}
	if credits < 0 {
		credits = 0
	}
	num := big.NewInt(int64(credits))
	num.Mul(num, big.NewInt(100_000_000))
	num.Mul(num, big.NewInt(int64(s.CreditValueKobo)))
	den := big.NewInt(int64(s.FXKoboPerUSD))
	den.Mul(den, big.NewInt(f))
	num.Quo(num, den)
	return money.USD4(clamp(num))
}
