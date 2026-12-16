package currency

import (
	"errors"
	"testing"
	"time"
)

func ngn() Currency {
	return Currency{Code: "NGN", Symbol: "₦", Digits: 2, Enabled: true, RateE4: 1_550_000_000, MarginBP: 500, StepMinor: 5000, MinMinor: 10000}
}

func TestPriceAddsMarginAndRoundsUpToStep(t *testing.T) {
	// $4.99 at ₦1,550/$ = ₦7,734.50, +5% = ₦8,121.23, up to the ₦50 step.
	got, err := Price(499, ngn())
	if err != nil || got != 815000 {
		t.Fatalf("Price = %d, %v; want 815000", got, err)
	}
}

func TestPriceZeroDigitCurrency(t *testing.T) {
	xof := Currency{Code: "XOF", Digits: 0, Enabled: true, RateE4: 6_000_000, MarginBP: 500, StepMinor: 50}
	got, err := Price(499, xof)
	if err != nil || got != 3150 {
		t.Fatalf("Price = %d, %v; want 3150", got, err)
	}
}

func TestPriceRespectsMinimum(t *testing.T) {
	got, err := Price(1, ngn())
	if err != nil || got != 10000 {
		t.Fatalf("Price = %d, %v; want 10000", got, err)
	}
}

func TestPriceUsesPinnedRate(t *testing.T) {
	c := ngn()
	pinned := int64(1_600_000_000)
	c.PinnedRateE4 = &pinned
	if c.Rate() != pinned {
		t.Fatalf("Rate = %d; want the pinned rate", c.Rate())
	}
	// $4.99 at ₦1,600 = ₦7,984, +5% = ₦8,383.20, up to the step.
	got, err := Price(499, c)
	if err != nil || got != 840000 {
		t.Fatalf("Price = %d, %v; want 840000", got, err)
	}
}

func TestPriceWithoutRate(t *testing.T) {
	c := ngn()
	c.RateE4 = 0
	if _, err := Price(499, c); !errors.Is(err, ErrNoRate) {
		t.Fatalf("err = %v; want ErrNoRate", err)
	}
}

func TestForCountry(t *testing.T) {
	usd := Currency{Code: "USD", Digits: 2, Enabled: true, RateE4: 1_000_000, StepMinor: 1}
	kes := Currency{Code: "KES", Digits: 2, Enabled: false, RateE4: 129_500_000, StepMinor: 500}
	cs := map[string]Currency{"NGN": ngn(), "USD": usd, "KES": kes}

	for _, tc := range []struct{ country, want string }{
		{"NG", "NGN"}, {"ng", "NGN"}, {"KE", "USD"}, {"FR", "USD"}, {"", "USD"},
	} {
		c, ok := ForCountry(tc.country, cs)
		if !ok || c.Code != tc.want {
			t.Errorf("ForCountry(%q) = %s, %v; want %s", tc.country, c.Code, ok, tc.want)
		}
	}

	usd.Enabled = false
	cs["USD"] = usd
	if c, ok := ForCountry("FR", cs); ok {
		t.Errorf("ForCountry(FR) with USD off = %s; want none", c.Code)
	}
}

func TestFormatMajor(t *testing.T) {
	for _, tc := range []struct {
		minor  int64
		digits int
		want   string
	}{
		{815000, 2, "8150"}, {499, 2, "4.99"}, {1050, 2, "10.50"}, {5, 2, "0.05"}, {3150, 0, "3150"},
	} {
		if got := FormatMajor(tc.minor, tc.digits); got != tc.want {
			t.Errorf("FormatMajor(%d, %d) = %q; want %q", tc.minor, tc.digits, got, tc.want)
		}
	}
}

func TestFormat(t *testing.T) {
	for _, tc := range []struct {
		minor int64
		code  string
		want  string
	}{
		{815000, "NGN", "₦8,150"}, {815050, "NGN", "₦8,150.50"}, {65000, "KES", "KSh 650"},
		{3150, "XOF", "CFA 3,150"}, {499, "USD", "$4.99"}, {123456789, "TZS", "TSh 1,234,567.89"},
	} {
		if got := Format(tc.minor, tc.code); got != tc.want {
			t.Errorf("Format(%d, %s) = %q; want %q", tc.minor, tc.code, got, tc.want)
		}
	}
}

func TestToUSD4(t *testing.T) {
	if got := ToUSD4(815000, 1_550_000_000); got != 52580 {
		t.Fatalf("ToUSD4 = %d; want 52580", got)
	}
	if got := ToUSD4(500, 0); got != 0 {
		t.Fatalf("ToUSD4 without a rate = %d; want 0", got)
	}
}

func TestFromUSDCents(t *testing.T) {
	// 363 cents at ₦1,550 = ₦5,626.50.
	if got := FromUSDCents(363, 1_550_000_000); got != 562650 {
		t.Fatalf("FromUSDCents = %d; want 562650", got)
	}
	// Rounds up: 1 cent at KSh 129.50 = 129.5 KES cents → 130.
	if got := FromUSDCents(1, 129_500_000); got != 130 {
		t.Fatalf("FromUSDCents = %d; want 130", got)
	}
}

func TestStale(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	old, fresh := now.Add(-73*time.Hour), now.Add(-time.Hour)
	pin := int64(1)
	cases := []struct {
		c    Currency
		want bool
	}{
		{Currency{Code: "KES", Enabled: true, RateAt: &old}, true},
		{Currency{Code: "KES", Enabled: true}, true}, // never had a rate
		{Currency{Code: "KES", Enabled: true, RateAt: &fresh}, false},
		{Currency{Code: "KES", Enabled: false, RateAt: &old}, false},
		{Currency{Code: "KES", Enabled: true, RateAt: &old, PinnedRateE4: &pin}, false},
		{Currency{Code: "USD", Enabled: true}, false},
	}
	for i, tc := range cases {
		if got := tc.c.Stale(now); got != tc.want {
			t.Errorf("case %d: Stale = %v, want %v", i, got, tc.want)
		}
	}
}
