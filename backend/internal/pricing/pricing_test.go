package pricing

import (
	"math"
	"testing"

	"vesmo/internal/money"
)

var S = Settings{FXKoboPerUSD: 150000, CreditValueKobo: 550, MinPriceCredits: 10, DefaultMarkupBP: 3000}

func TestCreditPriceSpecExample(t *testing.T) {
	if got := CreditPrice(8500, S, 3000); got != 302 {
		t.Fatalf("got %d", got)
	}
}

func TestCreditPriceSmall(t *testing.T) {
	if got := CreditPrice(600, S, 3000); got != 22 {
		t.Fatalf("got %d", got)
	}
}

func TestCreditPriceMinFloor(t *testing.T) {
	if got := CreditPrice(100, S, 3000); got != 10 {
		t.Fatalf("got %d", got)
	}
}

func TestMaxCostCoversCost(t *testing.T) {
	if got := MaxCost(302, S, 3000); got != 8517 {
		t.Fatalf("got %d", got)
	}
}

func TestMaxCostRoundTrip(t *testing.T) {
	for c := money.USD4(1); c <= 200000; c += 997 {
		if got := MaxCost(CreditPrice(c, S, 3000), S, 3000); got < c {
			t.Fatalf("cost %d: MaxCost %d < cost", c, got)
		}
	}
}

func TestNoOverflow(t *testing.T) {
	s := Settings{FXKoboPerUSD: 10_000_000, CreditValueKobo: 550, MinPriceCredits: 10}
	if got := CreditPrice(10_000_000, s, 100_000); got != 200_000_000 {
		t.Fatalf("got %d", got)
	}
}

func TestConfigured(t *testing.T) {
	if !S.Configured() {
		t.Fatal("S should be configured")
	}
	if (Settings{CreditValueKobo: 550}).Configured() {
		t.Fatal("zero FX")
	}
	if (Settings{FXKoboPerUSD: 150000}).Configured() {
		t.Fatal("zero credit value")
	}
}

func TestUnconfiguredGuards(t *testing.T) {
	u := Settings{MinPriceCredits: 10}
	if got := CreditPrice(8500, u, 3000); got != 10 {
		t.Fatalf("CreditPrice got %d", got)
	}
	if got := MaxCost(302, u, 3000); got != 0 {
		t.Fatalf("MaxCost got %d", got)
	}
}

func TestNegativeInputsTreatedAsZero(t *testing.T) {
	if got := CreditPrice(-5, S, 3000); got != 10 {
		t.Fatalf("got %d", got)
	}
	if got := MaxCost(-5, S, 3000); got != 0 {
		t.Fatalf("got %d", got)
	}
}

func TestMarkupBelowMinusHundredPercent(t *testing.T) {
	if got := CreditPrice(8500, S, -20000); got != 10 {
		t.Fatalf("got %d", got)
	}
	if got := MaxCost(302, S, -20000); got != 0 {
		t.Fatalf("MaxCost got %d", got)
	}
}

func TestCreditPriceClampsToInt64(t *testing.T) {
	s := Settings{FXKoboPerUSD: math.MaxInt64, CreditValueKobo: 1, MinPriceCredits: 10}
	if got := CreditPrice(math.MaxInt64, s, 1_000_000); got != math.MaxInt64 {
		t.Fatalf("got %d", got)
	}
}

func TestMaxCostClampsToInt64(t *testing.T) {
	s := Settings{FXKoboPerUSD: 1, CreditValueKobo: math.MaxInt64}
	if got := MaxCost(math.MaxInt64, s, 0); got != math.MaxInt64 {
		t.Fatalf("got %d", got)
	}
}
