import { describe, expect, it } from "vitest";
import { TABS, tabFromQuery, tabStatus } from "./settingsTabs";
import type { SecretItem, Settings } from "./types";

const settings = (over: Partial<Settings> = {}): Settings => ({
  public_api_url: "", owner_alert_email: "", play_package_name: "", rtdn_audience: "", rtdn_service_account: "",
  website_url: "https://vesmo.techfamz.com", google_web_client_id: "", korapay_public_key: "pk_live_abc",
  korapay_fee_bp: 200, google_external_fee_bp: 1100, play_fee_bp: 1500,
  max_active_orders: 3, cancel_limit_per_hour: 5, low_balance_usd4: 500000, updated_at: "2026-12-09T09:00:00Z",
  ...over,
} as Settings);

const secrets = (...set: string[]): SecretItem[] =>
  ["fivesim-api-key", "korapay-secret-key", "google-play-service-account", "firebase-service-account", "google-client-ids",
    "smtp-host", "smtp-user", "smtp-pass", "smtp-from"].map((name) => ({ name, set: set.includes(name) }));

describe("tabStatus", () => {
  it("5SIM: connected once the key is set", () => {
    expect(tabStatus("5sim", secrets("fivesim-api-key"), settings(), false)).toEqual({ tone: "green", text: "Connected" });
    expect(tabStatus("5sim", secrets(), settings(), false)).toEqual({ tone: "amber", text: "Key missing" });
  });

  it("Korapay: needs the key and the payment notices address", () => {
    expect(tabStatus("korapay", secrets(), settings({ public_api_url: "https://api.vesmo.techfamz.com" }), false))
      .toEqual({ tone: "amber", text: "Key missing" });
    expect(tabStatus("korapay", secrets("korapay-secret-key"), settings(), false)).toEqual({ tone: "amber", text: "Address missing" });
    expect(tabStatus("korapay", secrets("korapay-secret-key"), settings({ public_api_url: "https://api.vesmo.techfamz.com" }), false))
      .toEqual({ tone: "green", text: "Ready" });
  });

  it("Korapay: the website's pop-up checkout needs the public key", () => {
    expect(tabStatus("korapay", secrets("korapay-secret-key"),
      settings({ public_api_url: "https://api.vesmo.techfamz.com", korapay_public_key: "" }), false))
      .toEqual({ tone: "amber", text: "Public key missing" });
  });

  it("Google Play: not set up, incomplete or ready", () => {
    expect(tabStatus("google-play", secrets(), settings(), false)).toEqual({ tone: "grey", text: "Not set up" });
    expect(tabStatus("google-play", secrets(), settings({ play_package_name: "com.techfamz.vesmo" }), false))
      .toEqual({ tone: "amber", text: "Incomplete" });
    expect(tabStatus("google-play", secrets("google-play-service-account"), settings({
      play_package_name: "com.techfamz.vesmo", rtdn_audience: "aud", rtdn_service_account: "sa@x.iam.gserviceaccount.com",
    }), false)).toEqual({ tone: "green", text: "Ready" });
  });

  it("App sign-in: needs the Google client IDs", () => {
    expect(tabStatus("app-sign-in", secrets("google-client-ids"), settings(), false)).toEqual({ tone: "green", text: "Ready" });
    expect(tabStatus("app-sign-in", secrets("firebase-service-account"), settings(), false)).toEqual({ tone: "amber", text: "Client IDs missing" });
  });

  it("Email: not set up, incomplete or ready", () => {
    expect(tabStatus("email", secrets(), settings(), false)).toEqual({ tone: "grey", text: "Not set up" });
    expect(tabStatus("email", secrets("smtp-host"), settings(), false)).toEqual({ tone: "amber", text: "Incomplete" });
    expect(tabStatus("email", secrets("smtp-host", "smtp-user", "smtp-pass", "smtp-from"), settings({ owner_alert_email: "o@x.io" }), false))
      .toEqual({ tone: "green", text: "Ready" });
  });

  it("Security: two-step on or off", () => {
    expect(tabStatus("security", secrets(), settings(), true)).toEqual({ tone: "green", text: "Two-step on" });
    expect(tabStatus("security", secrets(), settings(), false)).toEqual({ tone: "grey", text: "Two-step off" });
  });
});

describe("currencies status", () => {
  const cur = (code: string, stale: boolean) => ({
    code, symbol: "$", digits: 2, enabled: true, rate_e4: 1, rate_at: null, pinned_rate_e4: null,
    margin_bp: 500, step_minor: 1, min_minor: 0, stale,
  });

  it("is up to date when no enabled currency is stale", () => {
    expect(tabStatus("currencies", secrets(), settings(), false, [cur("NGN", false), cur("USD", false)]))
      .toEqual({ tone: "green", text: "Up to date" });
  });

  it("counts stale rates", () => {
    expect(tabStatus("currencies", secrets(), settings(), false, [cur("NGN", true), cur("USD", false)]))
      .toEqual({ tone: "amber", text: "1 stale rate" });
    expect(tabStatus("currencies", secrets(), settings(), false, [cur("NGN", true), cur("KES", true)]))
      .toEqual({ tone: "amber", text: "2 stale rates" });
  });
});

describe("tabs", () => {
  it("are the services in order, each owning its fields", () => {
    expect(TABS.map((t) => t.label)).toEqual(["5SIM", "Korapay", "Currencies", "Google Play", "App sign-in", "Email", "Security"]);
    expect(TABS.find((t) => t.id === "currencies")!.blurb)
      .toBe("Prices in your customers' currencies: today's rates, your margin and rounding.");
    expect(TABS.find((t) => t.id === "korapay")!.fields)
      .toEqual(["korapay_public_key", "public_api_url", "website_url", "korapay_fee_bp", "google_external_fee_bp"]);
    expect(TABS.find((t) => t.id === "app-sign-in")!.fields).toEqual(["google_web_client_id"]);
    expect(TABS.find((t) => t.id === "email")!.secrets).toEqual(["smtp-host", "smtp-user", "smtp-pass", "smtp-from"]);
  });

  it("reads the tab from the URL, falling back to 5SIM", () => {
    expect(tabFromQuery("korapay")).toBe("korapay");
    expect(tabFromQuery("nope")).toBe("5sim");
    expect(tabFromQuery(null)).toBe("5sim");
  });
});
