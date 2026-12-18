import { describe, expect, it } from "vitest";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import SettingsPage from "./page";
import { mockFetch } from "@/test/mockFetch";
import { setSession } from "@/lib/session";
import { navState } from "@/test/nav";
import { queryClient } from "@/lib/queryClient";

const settings = {
  public_api_url: "", owner_alert_email: "", play_package_name: "", rtdn_audience: "", rtdn_service_account: "",
  website_url: "https://vesmo.techfamz.com", google_web_client_id: "", korapay_public_key: "",
  korapay_fee_bp: 200, google_external_fee_bp: 1100, play_fee_bp: 1500, korapay_in_app: true,
  max_active_orders: 3, cancel_limit_per_hour: 5, low_balance_usd4: 50000, updated_at: "2026-12-09T09:00:00Z",
};

const secrets = [
  { name: "fivesim-api-key", set: true, masked: "••••abcd", updated_at: "2026-12-09T13:05:00Z" },
  { name: "korapay-secret-key", set: false },
  { name: "google-play-service-account", set: false },
];

function setup(extra: Record<string, unknown> = {}) {
  setSession({ token: "t", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
  return mockFetch({
    "GET /admin/v1/settings": { body: settings },
    "PUT /admin/v1/settings": ({ body }) => ({ body: { ...settings, ...(body as object) } }),
    "GET /admin/v1/secrets": { body: { secrets } },
    "PUT /admin/v1/secrets/korapay-secret-key": { body: { name: "korapay-secret-key", set: true } },
    "GET /admin/v1/me": { body: { id: 1, email: "owner@x.io", two_step: false } },
    "GET /admin/v1/currencies": { body: { currencies: [
      { code: "NGN", symbol: "₦", digits: 2, enabled: true, rate_e4: 1_500_000_000, rate_at: new Date().toISOString(), pinned_rate_e4: null,
        margin_bp: 500, step_minor: 5000, min_minor: 10000, stale: false },
      { code: "KES", symbol: "KSh", digits: 2, enabled: true, rate_e4: 129_500_000, rate_at: "2026-12-01T00:00:00Z", pinned_rate_e4: null,
        margin_bp: 500, step_minor: 500, min_minor: 0, stale: true },
    ], source: { name: "ExchangeRate-API", url: "https://www.exchangerate-api.com" } } },
    ...extra,
  });
}

const row = (label: string) => screen.getByText(label).closest("[data-secret]") as HTMLElement;

const tab = (name: RegExp) => screen.findByRole("tab", { name });

describe("settings", () => {
  it("opens on 5SIM: its key and limits, nothing else", async () => {
    setup();
    render(<SettingsPage />);
    expect(await screen.findByText("5SIM API key")).toBeInTheDocument();
    expect(within(row("5SIM API key")).getByText(/••••abcd/)).toBeInTheDocument();
    expect(screen.getByLabelText("Low 5SIM balance alert ($)")).toBeInTheDocument();
    expect(screen.getByLabelText("Max active orders per customer")).toBeInTheDocument();
    expect(screen.queryByLabelText("Korapay fee (%)")).not.toBeInTheDocument();
    expect(screen.queryByText("Korapay secret key")).not.toBeInTheDocument();
    expect(await tab(/^5SIM/)).toHaveAttribute("aria-selected", "true");
  });

  it("each tab says whether its service is set up", async () => {
    setup();
    render(<SettingsPage />);
    expect(await screen.findByRole("tab", { name: "5SIM, Connected" })).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "Korapay, Key missing" })).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "Email, Not set up" })).toBeInTheDocument();
    expect(await screen.findByRole("tab", { name: "Currencies, 1 stale rate" })).toBeInTheDocument();
    expect(await screen.findByRole("tab", { name: "Security, Two-step off" })).toBeInTheDocument();
  });

  it("switching tabs shows that service and keeps the tab in the address", async () => {
    setup();
    render(<SettingsPage />);
    await userEvent.setup().click(await tab(/^Korapay/));
    expect(navState.replace).toHaveBeenCalledWith("/settings?tab=korapay");
    expect(within(row("Korapay secret key")).getByText("Not set")).toBeInTheDocument();
    expect(screen.getByLabelText("Public API address")).toBeInTheDocument();
    expect(screen.getByLabelText("Korapay fee (%)")).toBeInTheDocument();
    expect(screen.getByLabelText("Google fee on Korapay sales (%)")).toBeInTheDocument();
    expect(screen.queryByText("5SIM API key")).not.toBeInTheDocument();
  });

  it("has the currencies under Currencies", async () => {
    setup();
    render(<SettingsPage />);
    const u = userEvent.setup();
    await u.click(await tab(/^Currencies/));
    expect(await screen.findByRole("switch", { name: "Sell in KES" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Rates by ExchangeRate-API" })).toBeInTheDocument();
  });

  it("has the two-step sign-in section under Security", async () => {
    navState.search = "tab=security";
    setup();
    render(<SettingsPage />);
    expect(await screen.findByRole("heading", { name: "Two-step sign-in" })).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: "Turn on" })).toBeInTheDocument();
  });

  it("keeps what you typed through a background refresh", async () => {
    navState.search = "tab=korapay";
    // The refresh brings back changed settings, as when another session saved.
    setup({ "GET /admin/v1/settings": ({ call }: { call: number }) => ({ body: call === 1 ? settings : { ...settings, updated_at: "2026-12-14T10:00:00Z" } }) });
    render(<SettingsPage />);
    const u = userEvent.setup();
    const fee = await screen.findByLabelText("Korapay fee (%)");
    await u.clear(fee);
    await u.type(fee, "1.75");
    // TanStack tells components on a 0 ms timer: wait for that render too.
    await act(async () => { await queryClient.invalidateQueries(); await new Promise((r) => setTimeout(r, 0)); });
    expect(screen.getByLabelText("Korapay fee (%)")).toHaveValue("1.75");
  });

  it("secretReplaceNeverEchoes", async () => {
    navState.search = "tab=korapay";
    const m = setup();
    render(<SettingsPage />);
    const u = userEvent.setup();
    await u.click(await screen.findByRole("button", { name: "Set Korapay secret key" }));
    await u.type(screen.getByLabelText("New value for Korapay secret key"), "sk_live_abcdefgh1234");
    await u.click(screen.getByRole("button", { name: "Save Korapay secret key" }));
    await waitFor(() => expect(m.last("PUT /admin/v1/secrets/korapay-secret-key")?.body).toEqual({ value: "sk_live_abcdefgh1234" }));
    await waitFor(() => expect(screen.queryByLabelText("New value for Korapay secret key")).not.toBeInTheDocument());
    expect(document.body.textContent).not.toContain("sk_live_abcdefgh");
  });

  it("secretInputsArePasswordFields", async () => {
    navState.search = "tab=korapay";
    setup();
    render(<SettingsPage />);
    const u = userEvent.setup();
    await u.click(await screen.findByRole("button", { name: "Set Korapay secret key" }));
    const input = screen.getByLabelText("New value for Korapay secret key");
    expect(input).toHaveAttribute("type", "password");
    expect(input).toHaveAttribute("autocomplete", "off");
    await u.click(await tab(/^Google Play/));
    await u.click(await screen.findByRole("button", { name: "Set Google Play service account (JSON)" }));
    expect(screen.getByLabelText("New value for Google Play service account (JSON)").tagName).toBe("TEXTAREA");
  });

  it("fiveSimTestConnection", async () => {
    let ok = true;
    setup({
      "POST /admin/v1/secrets/fivesim-api-key/test": () => ({ body: ok ? { ok: true, balance_usd4: 12000, rating: 96 } : { ok: false, error: "fivesim: unauthorized" } }),
    });
    render(<SettingsPage />);
    const u = userEvent.setup();
    await u.click(await screen.findByRole("button", { name: "Test connection" }));
    expect(await screen.findByText("Connected — balance $1.2000, rating 96")).toBeInTheDocument();
    ok = false;
    await u.click(screen.getByRole("button", { name: "Test connection" }));
    expect(await screen.findByText("fivesim: unauthorized")).toBeInTheDocument();
  });

  it("feesSaveAsBP", async () => {
    navState.search = "tab=korapay";
    const m = setup();
    render(<SettingsPage />);
    const u = userEvent.setup();
    const fee = await screen.findByLabelText("Korapay fee (%)");
    expect(fee).toHaveValue("2");
    await u.clear(fee);
    await u.type(fee, "1.5");
    await u.click(screen.getByRole("button", { name: "Save Korapay settings" }));
    await waitFor(() => expect(m.last("PUT /admin/v1/settings")?.body).toEqual({ korapay_fee_bp: 150 }));
  });

  it("saves text settings trimmed", async () => {
    navState.search = "tab=korapay";
    const m = setup();
    render(<SettingsPage />);
    const u = userEvent.setup();
    await u.type(await screen.findByLabelText("Public API address"), " https://api.vesmo.techfamz.com ");
    await u.click(screen.getByRole("button", { name: "Save Korapay settings" }));
    await waitFor(() => expect(m.last("PUT /admin/v1/settings")?.body).toEqual({ public_api_url: "https://api.vesmo.techfamz.com" }));
  });

  it("has the website's Korapay key and address under Korapay", async () => {
    navState.search = "tab=korapay";
    const m = setup();
    render(<SettingsPage />);
    const u = userEvent.setup();
    expect(await screen.findByLabelText("Korapay public key")).toBeInTheDocument();
    expect(screen.getByText("Starts with pk_live_. Opens Korapay's checkout on the website.")).toBeInTheDocument();
    expect(screen.getByText("Your website's address. Website sign-ins only work from here.")).toBeInTheDocument();
    await u.type(screen.getByLabelText("Korapay public key"), "pk_live_abc123");
    await u.click(screen.getByRole("button", { name: "Save Korapay settings" }));
    await waitFor(() => expect(m.last("PUT /admin/v1/settings")?.body).toEqual({ korapay_public_key: "pk_live_abc123" }));
  });

  it("turning Korapay off in the app", async () => {
    navState.search = "tab=korapay";
    const m = setup();
    render(<SettingsPage />);
    const sw = await screen.findByRole("switch", { name: "Korapay in the app" });
    expect(sw).toHaveAttribute("aria-checked", "true");
    expect(screen.getByText("Off hides Korapay in the Android app. The website keeps it.")).toBeInTheDocument();
    await userEvent.setup().click(sw);
    await waitFor(() => expect(m.last("PUT /admin/v1/settings")?.body).toEqual({ korapay_in_app: false }));
    await waitFor(() => expect(sw).toHaveAttribute("aria-checked", "false"));
  });

  it("has the Google web client ID under App sign-in", async () => {
    navState.search = "tab=app-sign-in";
    const m = setup();
    render(<SettingsPage />);
    const u = userEvent.setup();
    await u.type(await screen.findByLabelText("Google web client ID"), "123-abc.apps.googleusercontent.com");
    expect(screen.getByText("From Google Cloud → Credentials → Web application. Lets customers sign in with Google on the website.")).toBeInTheDocument();
    await u.click(screen.getByRole("button", { name: "Save App sign-in settings" }));
    await waitFor(() => expect(m.last("PUT /admin/v1/settings")?.body).toEqual({ google_web_client_id: "123-abc.apps.googleusercontent.com" }));
  });

  it("lowBalanceUSD", async () => {
    const m = setup();
    render(<SettingsPage />);
    const u = userEvent.setup();
    const low = await screen.findByLabelText("Low 5SIM balance alert ($)");
    await u.clear(low);
    await u.type(low, "5");
    expect(low).toHaveValue("5");
    await u.clear(low);
    await u.type(low, "10");
    await u.click(screen.getByRole("button", { name: "Save 5SIM settings" }));
    await waitFor(() => expect(m.last("PUT /admin/v1/settings")?.body).toEqual({ low_balance_usd4: 100000 }));
  });

  it("shows API validation errors", async () => {
    navState.search = "tab=korapay";
    setup({ "PUT /admin/v1/settings": { status: 400, body: { error: { code: "bad_request", message: "Invalid value for public_api_url." } } } });
    render(<SettingsPage />);
    const u = userEvent.setup();
    await u.type(await screen.findByLabelText("Public API address"), "http://evil.example");
    await u.click(screen.getByRole("button", { name: "Save Korapay settings" }));
    expect(await screen.findByText("Invalid value for public_api_url.")).toBeInTheDocument();
  });
});
