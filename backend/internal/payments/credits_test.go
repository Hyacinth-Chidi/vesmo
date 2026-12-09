package payments

import (
	"testing"

	"vesmo/internal/money"
)

func TestCreditsForExact(t *testing.T) {
	if got := CreditsFor(300000, 300000, 500, 500, 300000); got != 500 {
		t.Fatalf("got %d, want 500", got)
	}
}

func TestCreditsForOverpay(t *testing.T) {
	cases := map[money.Kobo]money.Credits{330000: 550, 300599: 500, 300600: 501}
	for paid, want := range cases {
		if got := CreditsFor(paid, 300000, 500, 500, 300000); got != want {
			t.Errorf("paid %d: got %d, want %d", paid, got, want)
		}
	}
}

func TestCreditsForUnderpay(t *testing.T) {
	cases := map[money.Kobo]money.Credits{150000: 250, 599: 0, 0: 0, -5: 0}
	for paid, want := range cases {
		if got := CreditsFor(paid, 300000, 500, 500, 300000); got != want {
			t.Errorf("paid %d: got %d, want %d", paid, got, want)
		}
	}
	if got := CreditsFor(150000, 300000, 500, 500, 0); got != 0 {
		t.Errorf("zero std rate: got %d", got)
	}
}
