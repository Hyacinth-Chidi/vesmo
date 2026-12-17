package legal

import (
	"strings"
	"testing"
)

// Vesmo sells in many currencies: the shipped pages mustn't assume naira, and
// customers abroad are told they keep their own country's rights.
func TestDefaultsAreCurrencyNeutral(t *testing.T) {
	for _, doc := range Docs {
		if body := fallback(doc).Body; strings.Contains(strings.ToLower(body), "naira") {
			t.Errorf("%s default mentions naira", doc)
		}
	}
	terms := fallback("terms").Body
	for _, want := range []string{
		"vCredits can't be swapped back to money.",
		"You buy them in packs priced in your local currency, or in US dollars where Korapay doesn't support your currency",
		"Nothing in these terms removes rights you have under Nigerian consumer law. If you live outside Nigeria, you also keep the rights your own country's consumer laws give you.",
	} {
		if !strings.Contains(terms, want) {
			t.Errorf("terms lack %q", want)
		}
	}
	privacy := fallback("privacy").Body
	if want := "you can complain to the Nigeria Data Protection Commission. If you live outside Nigeria, you may also have rights under your own country's data protection law, and you can complain to its regulator."; !strings.Contains(privacy, want) {
		t.Errorf("privacy lacks %q", want)
	}
}

// The website keeps people signed in with a cookie; the policy says which, why and for how long.
func TestPrivacyMentionsSignInCookie(t *testing.T) {
	want := "The website keeps you signed in with one cookie, `vesmo_refresh`. It's strictly necessary, can't be read by the site's scripts, and lasts 30 days since you last used the website, or until you sign out. Vesmo uses no tracking or advertising cookies."
	if !strings.Contains(fallback("privacy").Body, want) {
		t.Errorf("privacy lacks the cookie paragraph %q", want)
	}
}
