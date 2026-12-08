// Package fivesim is the rate-limited client for the 5SIM API.
package fivesim

import (
	"time"

	"vesmo/internal/money"
)

type Profile struct {
	Balance, FrozenBalance money.USD4
	Rating                 int
}

type Country struct{ Slug, Name, ISO, Prefix string }

type SMS struct {
	CreatedAt, Date    time.Time
	Sender, Text, Code string
}

type Order struct {
	ID                                        int64
	Phone, Operator, Product, Country, Status string
	Price                                     money.USD4
	CreatedAt, Expires                        time.Time
	SMS                                       []SMS
}
