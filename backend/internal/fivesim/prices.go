package fivesim

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"vesmo/internal/money"
)

// Offer is one operator's price entry for a country/product pair.
type Offer struct {
	Country, Product, Operator string
	Cost                       money.USD4
	Count                      int64
	// RateBP is rate x 100 rounded half-up; nil when 5SIM omits rate.
	RateBP *int32
}

// PricesStream streams GET /guest/prices through DecodePrices without
// buffering the (multi-megabyte) body.
func (c *Client) PricesStream(ctx context.Context, fn func(Offer) error) error {
	body, err := c.doStream(ctx, "/guest/prices", nil)
	if err != nil {
		return err
	}
	defer body.Close()
	return DecodePrices(body, fn)
}

type wireOperator struct {
	Cost  *json.Number `json:"cost"`
	Count *json.Number `json:"count"`
	Rate  *json.Number `json:"rate"`
}

// DecodePrices walks {country:{product:{operator:{...}}}} one operator object
// at a time, calling fn for each. It stops at the first error from fn.
func DecodePrices(r io.Reader, fn func(Offer) error) error {
	dec := json.NewDecoder(r)
	dec.UseNumber()
	err := eachKey(dec, func(country string) error {
		return eachKey(dec, func(product string) error {
			return eachKey(dec, func(operator string) error {
				var w wireOperator
				if err := dec.Decode(&w); err != nil {
					return fmt.Errorf("decoding %s/%s/%s: %w", country, product, operator, err)
				}
				o, err := w.offer(country, product, operator)
				if err != nil {
					return err
				}
				return fn(o)
			})
		})
	})
	if err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		if err == nil {
			err = fmt.Errorf("trailing data")
		}
		return fmt.Errorf("fivesim: prices: %w", err)
	}
	return nil
}

func (w wireOperator) offer(country, product, operator string) (Offer, error) {
	name := country + "/" + product + "/" + operator
	if w.Cost == nil {
		return Offer{}, fmt.Errorf("fivesim: prices: %s: missing cost", name)
	}
	cost, err := money.ParseUSD4(w.Cost.String())
	if err != nil {
		return Offer{}, fmt.Errorf("fivesim: prices: %s: cost %q: %w", name, w.Cost.String(), err)
	}
	o := Offer{Country: country, Product: product, Operator: operator, Cost: cost}
	if w.Count != nil {
		if o.Count, err = strconv.ParseInt(w.Count.String(), 10, 64); err != nil {
			return Offer{}, fmt.Errorf("fivesim: prices: %s: count %q: %w", name, w.Count.String(), err)
		}
	}
	if w.Rate != nil {
		bp, err := rateBP(w.Rate.String())
		if err != nil {
			return Offer{}, fmt.Errorf("fivesim: prices: %s: rate %q: %w", name, w.Rate.String(), err)
		}
		o.RateBP = &bp
	}
	return o, nil
}

// rateBP returns s x 100 rounded half-up, using decimal text only (no floats).
func rateBP(s string) (int32, error) {
	if _, err := money.ParseUSD4(s); err != nil { // validates decimal syntax
		return 0, err
	}
	intPart, frac, _ := strings.Cut(s, ".")
	for len(frac) < 3 {
		frac += "0"
	}
	n, err := strconv.ParseInt(intPart+frac[:2], 10, 64)
	if err != nil {
		return 0, err
	}
	if frac[2] >= '5' {
		n++
	}
	if n > math.MaxInt32 {
		return 0, fmt.Errorf("rate overflows")
	}
	return int32(n), nil
}

// eachKey consumes one JSON object from dec, calling fn for each key with the
// decoder positioned at that key's value (fn must consume exactly that value).
func eachKey(dec *json.Decoder, fn func(key string) error) error {
	t, err := dec.Token()
	if err != nil {
		return fmt.Errorf("fivesim: prices: %w", err)
	}
	if d, ok := t.(json.Delim); !ok || d != '{' {
		return fmt.Errorf("fivesim: prices: expected object, got %v", t)
	}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return fmt.Errorf("fivesim: prices: %w", err)
		}
		key, ok := kt.(string)
		if !ok {
			return fmt.Errorf("fivesim: prices: expected key, got %v", kt)
		}
		if err := fn(key); err != nil {
			return err
		}
	}
	if _, err := dec.Token(); err != nil { // closing '}'
		return fmt.Errorf("fivesim: prices: %w", err)
	}
	return nil
}
