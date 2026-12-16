import type { CurrencyRow, SecretItem, Settings } from "./types";

export type TabId = "5sim" | "korapay" | "currencies" | "google-play" | "app-sign-in" | "email" | "security";
export type TabStatus = { tone: "green" | "amber" | "grey"; text: string };
export type Tab = { id: TabId; label: string; blurb: string; secrets: string[]; fields: (keyof Settings)[] };

/** Settings grouped by service, in the order the owner sets them up. */
export const TABS: Tab[] = [
  { id: "5sim", label: "5SIM", blurb: "Where the numbers come from: your API key, the low-balance alert and order limits.",
    secrets: ["fivesim-api-key"], fields: ["low_balance_usd4", "max_active_orders", "cancel_limit_per_hour"] },
  { id: "korapay", label: "Korapay", blurb: "Card and bank-transfer payments for credit packs.",
    secrets: ["korapay-secret-key"], fields: ["korapay_public_key", "public_api_url", "website_url", "korapay_fee_bp", "google_external_fee_bp"] },
  { id: "currencies", label: "Currencies", blurb: "Prices in your customers' currencies: today's rates, your margin and rounding.",
    secrets: [], fields: [] },
  { id: "google-play", label: "Google Play", blurb: "In-app purchases, Google's fee and purchase notices.",
    secrets: ["google-play-service-account"], fields: ["play_package_name", "play_fee_bp", "rtdn_audience", "rtdn_service_account"] },
  { id: "app-sign-in", label: "App sign-in", blurb: "Google sign-in in the app and on the website, and push notifications.",
    secrets: ["google-client-ids", "firebase-service-account"], fields: ["google_web_client_id"] },
  { id: "email", label: "Email", blurb: "Sending email to customers, and where your alerts go.",
    secrets: ["smtp-host", "smtp-user", "smtp-pass", "smtp-from"], fields: ["owner_alert_email"] },
  { id: "security", label: "Security", blurb: "How you sign in to this panel.", secrets: [], fields: [] },
];

export function tabFromQuery(v: string | null): TabId {
  return TABS.find((t) => t.id === v)?.id ?? "5sim";
}

const ready: TabStatus = { tone: "green", text: "Ready" };

/** All, none or some of the parts set: Ready, Not set up, Incomplete. */
function parts(set: boolean[]): TabStatus {
  if (set.every(Boolean)) return ready;
  if (!set.some(Boolean)) return { tone: "grey", text: "Not set up" };
  return { tone: "amber", text: "Incomplete" };
}

/** Whether a tab's service is set up, as a dot colour and a few words. */
export function tabStatus(id: TabId, secrets: SecretItem[], s: Settings, twoStep: boolean, currencies: CurrencyRow[] = []): TabStatus {
  const has = (name: string) => secrets.some((x) => x.name === name && x.set);
  const filled = (k: keyof Settings) => String(s[k] ?? "").trim() !== "";
  switch (id) {
    case "5sim":
      return has("fivesim-api-key") ? { tone: "green", text: "Connected" } : { tone: "amber", text: "Key missing" };
    case "korapay":
      if (!has("korapay-secret-key")) return { tone: "amber", text: "Key missing" };
      if (!filled("public_api_url")) return { tone: "amber", text: "Address missing" };
      return filled("korapay_public_key") ? ready : { tone: "amber", text: "Public key missing" };
    case "currencies": {
      const stale = currencies.filter((c) => c.stale).length;
      return stale === 0 ? { tone: "green", text: "Up to date" } : { tone: "amber", text: `${stale} stale ${stale === 1 ? "rate" : "rates"}` };
    }
    case "google-play":
      return parts([has("google-play-service-account"), filled("play_package_name"), filled("rtdn_audience"), filled("rtdn_service_account")]);
    case "app-sign-in":
      return has("google-client-ids") ? ready : { tone: "amber", text: "Client IDs missing" };
    case "email":
      return parts([has("smtp-host"), has("smtp-user"), has("smtp-pass"), has("smtp-from"), filled("owner_alert_email")]);
    case "security":
      return twoStep ? { tone: "green", text: "Two-step on" } : { tone: "grey", text: "Two-step off" };
  }
}
