package catalog

import "testing"

// Brands whose casing a capitalised slug gets wrong show up in page titles
// and Google results, so they're spelled the way each brand spells itself.
func TestServiceNamesKeepBrandCasing(t *testing.T) {
	want := map[string]string{
		"linkedin": "LinkedIn", "paypal": "PayPal", "wechat": "WeChat", "youtube": "YouTube",
		"ebay": "eBay", "icq": "ICQ", "whatsapp": "WhatsApp", "telegram": "Telegram", "airbnb": "Airbnb",
	}
	for slug, name := range want {
		if got, _ := serviceInfo(slug); got != name {
			t.Errorf("%s: got %q, want %q", slug, got, name)
		}
	}
	if _, rank := serviceInfo("linkedin"); rank != 0 {
		t.Errorf("linkedin: rank %d, want 0 (named, not popular)", rank)
	}
}
