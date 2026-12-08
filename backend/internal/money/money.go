// Package money defines integer money types. No floats are used anywhere.
package money

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// Credits is the in-app credit unit.
type Credits int64

// Kobo is 1/100 of a naira.
type Kobo int64

// USD4 is US dollars in units of 1/10000.
type USD4 int64

var errInvalid = errors.New("money: invalid decimal amount")
var errOverflow = errors.New("money: amount overflows")

// ParseUSD4 parses decimal text (at most 8 fractional digits) exactly,
// rounding half-up to 4 decimals.
func ParseUSD4(s string) (USD4, error) {
	if s == "" {
		return 0, errInvalid
	}
	intPart, frac, hasDot := strings.Cut(s, ".")
	if intPart == "" || (hasDot && frac == "") || len(frac) > 8 {
		return 0, errInvalid
	}
	if !allDigits(intPart) || !allDigits(frac) {
		return 0, errInvalid
	}
	var n int64
	for _, c := range intPart {
		d := int64(c - '0')
		if n > (math.MaxInt64-d)/10 {
			return 0, errOverflow
		}
		n = n*10 + d
	}
	if n > math.MaxInt64/10000 {
		return 0, errOverflow
	}
	n *= 10000
	for len(frac) < 5 {
		frac += "0"
	}
	var f int64
	for _, c := range frac[:4] {
		f = f*10 + int64(c-'0')
	}
	if frac[4] >= '5' {
		f++
	}
	if n > math.MaxInt64-f {
		return 0, errOverflow
	}
	return USD4(n + f), nil
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// FormatUSD4 renders v with exactly 4 decimals.
func FormatUSD4(v USD4) string {
	neg := ""
	u := uint64(v)
	if v < 0 {
		neg = "-"
		u = -u
	}
	return fmt.Sprintf("%s%d.%04d", neg, u/10000, u%10000)
}
