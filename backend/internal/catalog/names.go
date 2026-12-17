package catalog

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"vesmo/internal/fivesim"
)

type popularService struct{ slug, name string }

// popular lists the curated services; popular_rank is the 1-based index.
var popular = []popularService{
	{"whatsapp", "WhatsApp"},
	{"telegram", "Telegram"},
	{"google", "Google"},
	{"facebook", "Facebook"},
	{"instagram", "Instagram"},
	{"tiktok", "TikTok"},
	{"openai", "OpenAI (ChatGPT)"},
	{"twitter", "X (Twitter)"},
}

// serviceInfo returns the display name and popular rank (0 = not popular).
func serviceInfo(slug string) (name string, rank int) {
	for i, p := range popular {
		if p.slug == slug {
			return p.name, i + 1
		}
	}
	if n, ok := serviceNames[slug]; ok {
		return n, 0
	}
	if slug == "" {
		return slug, 0
	}
	return strings.ToUpper(slug[:1]) + slug[1:], 0
}

// serviceNames spells brands a capitalised slug gets wrong ("Linkedin"),
// because these names reach page titles and search results.
var serviceNames = map[string]string{
	"linkedin": "LinkedIn", "paypal": "PayPal", "wechat": "WeChat", "youtube": "YouTube",
	"ebay": "eBay", "icq": "ICQ", "aliexpress": "AliExpress", "playstation": "PlayStation",
}

// countryNames corrects names 5SIM spells wrongly or oddly, by 5SIM slug.
// Search still matches the slug, so "england" finds the United Kingdom.
var countryNames = map[string]string{
	"england":    "United Kingdom", // 5SIM's slug for +44
	"puertorico": "Puerto Rico",
	"salvador":   "El Salvador",
	"swaziland":  "Eswatini",
	"seychelles": "Seychelles", // 5SIM says "Republic of Seychelles"
	"reunion":    "Réunion",
}

// countryName is the name customers see: a correction when there is one,
// else 5SIM's name with each word capitalised ("belarus" → "Belarus"),
// else the slug when 5SIM sends no name.
func countryName(slug, fiveSim string) string {
	if n, ok := countryNames[slug]; ok {
		return n
	}
	name := strings.TrimSpace(fiveSim)
	if name == "" {
		name = slug
	}
	words := strings.Fields(name)
	for i, w := range words {
		if lower := strings.ToLower(w); lower == "and" || lower == "the" || lower == "of" {
			if i > 0 {
				continue
			}
		}
		r, size := utf8.DecodeRuneInString(w)
		words[i] = string(unicode.ToUpper(r)) + w[size:]
	}
	return strings.Join(words, " ")
}

// unlistedCountries fills in countries 5SIM sells but leaves off its country
// list (seen in December 2026), so they still get a flag and dialling code.
var unlistedCountries = map[string]fivesim.Country{
	"belarus": {Slug: "belarus", Name: "Belarus", ISO: "by", Prefix: "+375"},
	"ukraine": {Slug: "ukraine", Name: "Ukraine", ISO: "ua", Prefix: "+380"},
}

// unlistedCountry is the row for a country missing from 5SIM's list: a known
// one in full, else just a tidy name from the slug.
func unlistedCountry(slug string) fivesim.Country {
	if c, ok := unlistedCountries[slug]; ok {
		return c
	}
	return fivesim.Country{Slug: slug, Name: countryName(slug, "")}
}
