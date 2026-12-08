package catalog

import "strings"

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
	if slug == "" {
		return slug, 0
	}
	return strings.ToUpper(slug[:1]) + slug[1:], 0
}
