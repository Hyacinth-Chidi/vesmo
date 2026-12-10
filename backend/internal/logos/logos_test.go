package logos_test

import (
	"strings"
	"testing"

	"vesmo/internal/logos"
)

func TestMatchBySlugNameAndAlias(t *testing.T) {
	cases := []struct{ slug, name, want string }{
		{"whatsapp", "WhatsApp", "whatsapp"},
		{"twitter", "X (Twitter)", "x"},
		{"tencentqq", "Tencentqq", "qq"},
		{"weibo", "Weibo", "sinaweibo"},
		{"zzzunknown", "Zzz Unknown", ""},
		{"openai", "OpenAI (ChatGPT)", ""},
	}
	for _, c := range cases {
		got := ""
		if ic := logos.Match(c.slug, c.name); ic != nil {
			got = ic.Slug
		}
		if got != c.want {
			t.Errorf("Match(%q, %q) = %q, want %q", c.slug, c.name, got, c.want)
		}
	}
}

func TestTileUsesBrandColourAndLightensDarkBrands(t *testing.T) {
	wa := string(logos.Tile(logos.Match("whatsapp", "WhatsApp")))
	if !strings.HasPrefix(wa, "<svg") || !strings.Contains(wa, `fill="#25D366"`) || !strings.Contains(wa, `d="M17.472`) {
		t.Fatalf("whatsapp tile: %.200s", wa)
	}
	x := string(logos.Tile(logos.Match("twitter", "X (Twitter)")))
	if !strings.Contains(x, `fill="#F5F5F5"`) {
		t.Fatalf("dark brand not lightened: %.200s", x)
	}
	if nf := string(logos.Tile(logos.Match("netflix", "Netflix"))); !strings.Contains(nf, `fill="#E50914"`) {
		t.Fatalf("red brand lightened: %.200s", nf)
	}
	if pp := string(logos.Tile(logos.Match("paypal", "PayPal"))); !strings.Contains(pp, `fill="#F5F5F5"`) {
		t.Fatalf("navy brand not lightened: %.200s", pp)
	}
}

func TestCheckUpload(t *testing.T) {
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 20)...)
	webp := []byte("RIFF\x10\x00\x00\x00WEBPVP8 ")
	svg := []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10"/></svg>`)
	ok := []struct {
		ct   string
		data []byte
	}{{"image/png", png}, {"image/webp", webp}, {"image/svg+xml", svg}}
	for _, c := range ok {
		if err := logos.CheckUpload(c.ct, c.data); err != nil {
			t.Errorf("%s rejected: %v", c.ct, err)
		}
	}
	bad := []struct {
		ct   string
		data []byte
	}{
		{"image/svg+xml", png},                               // PNG named SVG
		{"image/png", []byte("hello")},                       // text pretending
		{"image/gif", []byte("GIF89a")},                      // unsupported type
		{"image/png", append(png, make([]byte, 256<<10)...)}, // too big
		{"image/svg+xml", []byte(`<svg><script>alert(1)</script></svg>`)},
		{"image/svg+xml", []byte(`<svg onload="alert(1)"></svg>`)},
		{"image/svg+xml", []byte(`<html><svg/></html>`)},
	}
	for i, c := range bad {
		if err := logos.CheckUpload(c.ct, c.data); err == nil {
			t.Errorf("bad upload %d (%s) accepted", i, c.ct)
		}
	}
}
