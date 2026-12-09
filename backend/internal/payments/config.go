// Package payments sells credit packs through Korapay and Google Play and is
// the only place credits are granted for money.
package payments

import (
	"context"
	"fmt"

	"vesmo/internal/db"
	"vesmo/internal/money"
)

// Config is the non-secret payment configuration from the settings row.
type Config struct {
	PublicAPIURL       string
	PlayPackage        string
	RTDNAudience       string
	RTDNServiceAccount string
	OwnerAlertEmail    string

	KorapayFeeBP        int64 // Korapay's fee, basis points of the amount paid
	GoogleExternalFeeBP int64 // Google's service fee on non-Play (Korapay) purchases
	PlayFeeBP           int64 // Google's fee on Play Billing purchases
	CreditValueKobo     money.Kobo
}

// LoadConfig reads Config from the settings row.
func LoadConfig(ctx context.Context, q db.Querier) (Config, error) {
	var c Config
	err := q.QueryRow(ctx, `
		SELECT public_api_url, play_package_name, rtdn_audience, rtdn_service_account, owner_alert_email,
		       korapay_fee_bp, google_external_fee_bp, play_fee_bp, credit_value_kobo
		  FROM settings`).Scan(&c.PublicAPIURL, &c.PlayPackage, &c.RTDNAudience, &c.RTDNServiceAccount,
		&c.OwnerAlertEmail, &c.KorapayFeeBP, &c.GoogleExternalFeeBP, &c.PlayFeeBP, &c.CreditValueKobo)
	if err != nil {
		return Config{}, fmt.Errorf("payments: load config: %w", err)
	}
	return c, nil
}
