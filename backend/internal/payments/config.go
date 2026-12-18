// Package payments sells credit packs through Korapay and Google Play and is
// the only place credits are granted for money.
package payments

import (
	"context"
	"fmt"

	"vesmo/internal/db"
)

// Config is the non-secret payment configuration from the settings row.
type Config struct {
	PublicAPIURL       string
	PlayPackage        string
	RTDNAudience       string
	RTDNServiceAccount string
	OwnerAlertEmail    string
	WebsiteURL         string // where website sign-ins come from, e.g. https://vesmo.techfamz.com
	KorapayPublicKey   string // opens Korapay's pop-up checkout on the website
	KorapayInApp       bool   // off hides Korapay in the Android app; the website keeps it

	KorapayFeeBP        int64 // Korapay's fee, basis points of the amount paid
	GoogleExternalFeeBP int64 // Google's service fee on non-Play (Korapay) purchases
	PlayFeeBP           int64 // Google's fee on Play Billing purchases
	CreditValueUSD6     int64 // what one vCredit is worth, millionths of a dollar
}

// LoadConfig reads Config from the settings row.
func LoadConfig(ctx context.Context, q db.Querier) (Config, error) {
	var c Config
	err := q.QueryRow(ctx, `
		SELECT public_api_url, play_package_name, rtdn_audience, rtdn_service_account, owner_alert_email,
		       korapay_fee_bp, google_external_fee_bp, play_fee_bp, credit_value_usd6, website_url, korapay_public_key,
		       korapay_in_app
		  FROM settings`).Scan(&c.PublicAPIURL, &c.PlayPackage, &c.RTDNAudience, &c.RTDNServiceAccount,
		&c.OwnerAlertEmail, &c.KorapayFeeBP, &c.GoogleExternalFeeBP, &c.PlayFeeBP, &c.CreditValueUSD6,
		&c.WebsiteURL, &c.KorapayPublicKey, &c.KorapayInApp)
	if err != nil {
		return Config{}, fmt.Errorf("payments: load config: %w", err)
	}
	return c, nil
}
