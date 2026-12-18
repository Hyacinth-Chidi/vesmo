import { describe, expect, it } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import PacksPage from "./page";
import { mockFetch } from "@/test/mockFetch";
import { setSession } from "@/lib/session";
import type { Floor, Pack } from "@/lib/types";

const pack = (over: Partial<Pack> = {}): Pack => ({
  id: 1, name: "Starter", credits: 1000, usd_cents: 499, fixed: {}, prices: { NGN: 790000, KES: 68000, USD: 499 },
  korapay_kobo: 790000, play_product_id: null, badge: "", sort: 0, active: true, ...over,
});

const cur = (code: string, symbol: string, enabled: boolean) => ({
  code, symbol, digits: 2, enabled, rate_e4: 1, rate_at: null, pinned_rate_e4: null, margin_bp: 500, step_minor: 1, min_minor: 0, stale: false,
});

function setup(packs: Pack[] = [pack()], floors: Floor[] = [], settings: Record<string, number> = {}) {
  setSession({ token: "t", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
  return mockFetch({
    "GET /admin/v1/packs": { body: { packs, floors } },
    "GET /admin/v1/settings": { body: { credit_value_usd6: 3548, korapay_fee_bp: 200, google_external_fee_bp: 0, play_fee_bp: 1500, ...settings } },
    "GET /admin/v1/currencies": { body: { currencies: [cur("GHS", "GH₵", false), cur("KES", "KSh", true), cur("NGN", "₦", true), cur("USD", "$", true)],
      source: { name: "ExchangeRate-API", url: "https://www.exchangerate-api.com" } } },
    "POST /admin/v1/packs": ({ body }) => ({ status: 201, body: { pack: { id: 2, sort: 0, ...(body as object) }, floors: [] } }),
    "PUT /admin/v1/packs/1": ({ body }) => ({ body: { pack: { ...pack(), ...(body as object) }, floors: [] } }),
    "PUT /admin/v1/packs/order": { body: { packs, floors } },
  });
}

async function openNew() {
  const u = userEvent.setup();
  await u.click(await screen.findByRole("button", { name: "New pack" }));
  await u.type(screen.getByLabelText("Name"), "Big");
  await u.type(screen.getByLabelText("Credits"), "2000");
  return u;
}

const item = (name: string) => screen.getByText(name).closest("li") as HTMLElement;

describe("packs", () => {
  it("shows each pack's prices and the price that covers its fees", async () => {
    setup();
    render(<PacksPage />);
    expect(await screen.findByText("Covers fees from $3.63")).toBeInTheDocument();
    const row = within(item("Starter"));
    expect(row.getByText(/\$4\.99/)).toBeInTheDocument();
    expect(row.getByText(/KSh 680\.00/)).toBeInTheDocument();
    expect(row.getByText(/₦7,900\.00/)).toBeInTheDocument();
  });

  it("warns when a price is below its fee floor, naming the method and currency", async () => {
    setup([pack()], [
      { pack_id: 1, method: "korapay", currency: "KES", floor_minor: 70000, price_minor: 68000, below: true },
      { pack_id: 1, method: "korapay", currency: "NGN", floor_minor: 550000, price_minor: 790000, below: false },
    ]);
    render(<PacksPage />);
    expect(await screen.findByText("Korapay price in KES is below its fee floor: KSh 680.00 is under KSh 700.00.")).toBeInTheDocument();
    expect(screen.queryByText(/Korapay price in NGN/)).not.toBeInTheDocument();
  });

  it("edits a fixed price in one currency and sends it as fixed", async () => {
    const m = setup();
    render(<PacksPage />);
    const u = userEvent.setup();
    await screen.findByText("Starter");
    await u.click(within(item("Starter")).getByRole("button", { name: "Edit" }));
    expect(screen.getByLabelText("Price ($)")).toHaveValue("4.99");
    expect(screen.getByText("Customers pay KSh 680.00")).toBeInTheDocument();
    expect(screen.queryByLabelText("Fixed price (GH₵)")).not.toBeInTheDocument();
    expect(screen.queryByLabelText("Fixed price ($)")).not.toBeInTheDocument();
    await u.type(screen.getByLabelText("Fixed price (KSh)"), "650");
    await u.click(screen.getByRole("button", { name: "Save pack" }));
    await waitFor(() => expect(m.last("PUT /admin/v1/packs/1")?.body).toMatchObject({ usd_cents: 499, fixed: { KES: 65000 } }));
    expect(m.last("PUT /admin/v1/packs/1")?.body).not.toHaveProperty("korapay_kobo");
  });

  it("clears a fixed price and keeps fixed prices in currencies that are off", async () => {
    const m = setup([pack({ fixed: { NGN: 500000, GHS: 9000 } })]);
    render(<PacksPage />);
    const u = userEvent.setup();
    await screen.findByText("Starter");
    await u.click(within(item("Starter")).getByRole("button", { name: "Edit" }));
    const ngn = screen.getByLabelText("Fixed price (₦)");
    expect(ngn).toHaveValue("5000");
    await u.clear(ngn);
    await u.click(screen.getByRole("button", { name: "Save pack" }));
    await waitFor(() => expect(m.last("PUT /admin/v1/packs/1")?.body).toMatchObject({ fixed: { GHS: 9000 } }));
    expect((m.last("PUT /admin/v1/packs/1")?.body as { fixed: object }).fixed).toEqual({ GHS: 9000 });
  });

  it("starts a new pack's price at its Korapay fee floor", async () => {
    const m = setup();
    render(<PacksPage />);
    const u = await openNew();
    const price = screen.getByLabelText("Price ($)");
    expect(price).toHaveValue("7.25");
    await u.clear(price);
    await u.type(price, "9.99");
    await u.type(screen.getByLabelText("Credits"), "0");
    expect(price).toHaveValue("9.99");
    await u.click(screen.getByRole("button", { name: "Save pack" }));
    await waitFor(() => expect(m.last("POST /admin/v1/packs")?.body).toMatchObject({ name: "Big", credits: 20000, usd_cents: 999, fixed: {} }));
  });

  it("rejects a bad dollar price before sending", async () => {
    const m = setup();
    render(<PacksPage />);
    const u = await openNew();
    const price = screen.getByLabelText("Price ($)");
    await u.clear(price);
    await u.type(price, "4.999");
    await u.click(screen.getByRole("button", { name: "Save pack" }));
    expect(screen.getByText("Enter a price in US dollars, like 4.99")).toBeInTheDocument();
    expect(m.last("POST /admin/v1/packs")).toBeUndefined();
  });

  it("a Google Play pack needs only its product ID", async () => {
    const m = setup([pack({ play_product_id: "pack_1000" })], [], { credit_value_usd6: 10000, play_fee_bp: 1500 });
    render(<PacksPage />);
    expect(await screen.findByText(/Google Play \(pack_1000\)/)).toBeInTheDocument();
    const u = userEvent.setup();
    await u.click(screen.getByRole("button", { name: "New pack" }));
    await u.type(screen.getByLabelText("Name"), "Pro");
    await u.type(screen.getByLabelText("Credits"), "330");
    await u.click(screen.getByRole("checkbox", { name: "Also sell on Google Play" }));
    // 330 V at $0.01 each, after Google's 15%: $3.30 ÷ 0.85 = $3.89.
    expect(screen.getByText("Set at least $3.89 in Play Console")).toBeInTheDocument();
    expect(screen.queryByLabelText(/Google Play price/)).not.toBeInTheDocument();
    await u.click(screen.getByRole("button", { name: "Save pack" }));
    expect(screen.getByText("Enter the Play product ID")).toBeInTheDocument();
    expect(m.last("POST /admin/v1/packs")).toBeUndefined();
    await u.type(screen.getByLabelText("Play product ID"), "pack_330");
    await u.click(screen.getByRole("button", { name: "Save pack" }));
    await waitFor(() => expect(m.last("POST /admin/v1/packs")?.body).toMatchObject({ play_product_id: "pack_330" }));
    expect(m.last("POST /admin/v1/packs")?.body).not.toHaveProperty("play_kobo");
  });

  it("shows API validation messages", async () => {
    setup();
    mockFetch({
      "GET /admin/v1/packs": { body: { packs: [pack()], floors: [] } },
      "GET /admin/v1/settings": { body: { credit_value_usd6: 3548, korapay_fee_bp: 200, google_external_fee_bp: 0 } },
      "GET /admin/v1/currencies": { body: { currencies: [], source: { name: "ExchangeRate-API", url: "https://www.exchangerate-api.com" } } },
      "POST /admin/v1/packs": { status: 400, body: { error: { code: "bad_request", message: "Another pack already uses that Google Play product ID." } } },
    });
    render(<PacksPage />);
    const u = await openNew();
    await u.click(screen.getByRole("button", { name: "Save pack" }));
    expect(await screen.findByText("Another pack already uses that Google Play product ID.")).toBeInTheDocument();
  });

  it("reorders packs", async () => {
    const m = setup([pack(), pack({ id: 2, name: "Big", credits: 2000, sort: 1 })]);
    render(<PacksPage />);
    const u = userEvent.setup();
    await u.click(await screen.findByRole("button", { name: "Move Big up" }));
    await u.click(screen.getByRole("button", { name: "Save order" }));
    await waitFor(() => expect(m.last("PUT /admin/v1/packs/order")?.body).toEqual({ ids: [2, 1] }));
  });
});
