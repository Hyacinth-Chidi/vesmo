import { describe, expect, it } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import SettingsPage from "./page";
import { mockFetch } from "@/test/mockFetch";
import { setSession } from "@/lib/session";

const settings = {
  public_api_url: "", owner_alert_email: "", play_package_name: "", rtdn_audience: "", rtdn_service_account: "",
  korapay_fee_bp: 200, google_external_fee_bp: 1100, play_fee_bp: 1500,
  max_active_orders: 3, cancel_limit_per_hour: 5, low_balance_usd4: 50000, updated_at: "2026-12-09T09:00:00Z", warnings: [],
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
    ...extra,
  });
}

const row = (label: string) => screen.getByText(label).closest("[data-secret]") as HTMLElement;

describe("settings", () => {
  it("has the two-step sign-in section", async () => {
    setup();
    render(<SettingsPage />);
    expect(await screen.findByRole("heading", { name: "Two-step sign-in" })).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: "Turn on" })).toBeInTheDocument();
  });

  it("lists credentials masked", async () => {
    setup();
    render(<SettingsPage />);
    expect(await screen.findByText("5SIM API key")).toBeInTheDocument();
    expect(within(row("5SIM API key")).getByText(/••••abcd/)).toBeInTheDocument();
    expect(within(row("Korapay secret key")).getByText("Not set")).toBeInTheDocument();
  });

  it("secretReplaceNeverEchoes", async () => {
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
    setup();
    render(<SettingsPage />);
    const u = userEvent.setup();
    await u.click(await screen.findByRole("button", { name: "Set Korapay secret key" }));
    const input = screen.getByLabelText("New value for Korapay secret key");
    expect(input).toHaveAttribute("type", "password");
    expect(input).toHaveAttribute("autocomplete", "off");
    await u.click(screen.getByRole("button", { name: "Set Google Play service account (JSON)" }));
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
    const m = setup();
    render(<SettingsPage />);
    const u = userEvent.setup();
    const fee = await screen.findByLabelText("Korapay fee (%)");
    expect(fee).toHaveValue("2");
    await u.clear(fee);
    await u.type(fee, "1.5");
    await u.click(screen.getByRole("button", { name: "Save payment settings" }));
    await waitFor(() => expect(m.last("PUT /admin/v1/settings")?.body).toEqual({ korapay_fee_bp: 150 }));
  });

  it("saves text settings trimmed", async () => {
    const m = setup();
    render(<SettingsPage />);
    const u = userEvent.setup();
    await u.type(await screen.findByLabelText("Public API address"), " https://api.vesmo.techfamz.com ");
    await u.click(screen.getByRole("button", { name: "Save payment settings" }));
    await waitFor(() => expect(m.last("PUT /admin/v1/settings")?.body).toEqual({ public_api_url: "https://api.vesmo.techfamz.com" }));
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
    await u.click(screen.getByRole("button", { name: "Save limits" }));
    await waitFor(() => expect(m.last("PUT /admin/v1/settings")?.body).toEqual({ low_balance_usd4: 100000 }));
  });

  it("shows API validation errors", async () => {
    setup({ "PUT /admin/v1/settings": { status: 400, body: { error: { code: "bad_request", message: "Invalid value for public_api_url." } } } });
    render(<SettingsPage />);
    const u = userEvent.setup();
    await u.type(await screen.findByLabelText("Public API address"), "http://evil.example");
    await u.click(screen.getByRole("button", { name: "Save payment settings" }));
    expect(await screen.findByText("Invalid value for public_api_url.")).toBeInTheDocument();
  });
});
