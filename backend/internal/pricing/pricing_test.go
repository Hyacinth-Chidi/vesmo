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
	if got, ok := MaxCost(302, S, 3000); !ok || got != 8517 {
		t.Fatalf("got %d ok=%v", got, ok)
	}
}

func TestMaxCostRoundTrip(t *testing.T) {
	for c := money.USD4(1); c <= 200000; c += 997 {
		if got, ok := MaxCost(CreditPrice(c, S, 3000), S, 3000); !ok || got < c {
			t.Fatalf("cost %d: MaxCost %d ok=%v", c, got, ok)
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

func TestCreditPriceClampsToInt64(t *testing.T) {
	s := Settings{FXKoboPerUSD: math.MaxInt64, CreditValueKobo: 1, MinPriceCredits: 10}
	if got := CreditPrice(math.MaxInt64, s, 1_000_000); got != math.MaxInt64 {
		t.Fatalf("got %d", got)
	}
}

func TestCreditPriceGuards(t *testing.T) {
	u := Settings{MinPriceCredits: 10}
	if got := CreditPrice(8500, u, 3000); got != 10 {
		t.Fatalf("unconfigured got %d", got)
	}
	if got := CreditPrice(-5, S, 3000); got != 10 {
		t.Fatalf("negative cost got %d", got)
	}
	if got := CreditPrice(8500, S, -20000); got != 10 {
		t.Fatalf("markup got %d", got)
	}
}

func TestCreditPriceNeverBelowOne(t *testing.T) {
	if got := CreditPrice(8500, Settings{}, 3000); got != 1 {
		t.Fatalf("unconfigured got %d", got)
	}
	s := Settings{FXKoboPerUSD: 150000, CreditValueKobo: 550}
	if got := CreditPrice(0, s, 3000); got < 1 {
		t.Fatalf("zero cost got %d", got)
	}
	if got := CreditPrice(1, s, 3000); got < 1 {
		t.Fatalf("tiny cost got %d", got)
	}
}

func TestCreditPriceExactDivision(t *testing.T) {
	s := Settings{FXKoboPerUSD: 150000, CreditValueKobo: 550, MinPriceCredits: 1}
	// 110*150000*10000 = 3 * 10000*10000*550 exactly.
	if got := CreditPrice(110, s, 0); got != 3 {
		t.Fatalf("got %d", got)
	}
}

func TestMaxCostNoUsableCap(t *testing.T) {
	tiny := Settings{FXKoboPerUSD: 1_000_000_000, CreditValueKobo: 1}
	cases := []struct {
		name    string
		credits money.Credits
		s       Settings
		bp      int64
	}{
		{"unconfigured", 302, Settings{}, 3000},
		{"markup -10000", 302, S, -10000},
		{"markup -20000", 302, S, -20000},
		{"credits 0", 0, S, 3000},
		{"credits -5", -5, S, 3000},
		{"truncates to 0", 1, tiny, 0},
	}
	for _, c := range cases {
		if got, ok := MaxCost(c.credits, c.s, c.bp); ok || got != 0 {
			t.Errorf("%s: got %d ok=%v", c.name, got, ok)
		}
	}
}

func TestMaxCostClampsToInt64(t *testing.T) {
	s := Settings{FXKoboPerUSD: 1, CreditValueKobo: math.MaxInt64}
	if got, ok := MaxCost(math.MaxInt64, s, 0); !ok || got != math.MaxInt64 {
		t.Fatalf("got %d ok=%v", got, ok)
	}
}
