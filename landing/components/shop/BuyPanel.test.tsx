import { StrictMode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import fixture from "@/test/fixtures/catalog.json";
import { mockFetch } from "@/test/mockFetch";
import { buildIndex, type AppRow, type CatalogExport, type CountryRow } from "@/lib/catalog";
import { setAccessToken, setHint } from "@/lib/client";
import { SessionProvider } from "@/lib/session";
import { ToastHost } from "@/components/Toast";
import SheetHost from "@/components/sheets/SheetHost";
import { BuyPanel } from "@/components/shop/BuyPanel";

const push = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, replace: push, prefetch: vi.fn() }) }));

const index = buildIndex(fixture as CatalogExport);
const popular: AppRow[] = index.apps.filter((a) => a.rank !== null)
  .map((a) => ({ apiSlug: a.apiSlug, slug: a.slug, name: a.name, rank: a.rank, credits: a.from, stock: a.stock }));
const countries: CountryRow[] = index.countries
  .map((c) => ({ apiSlug: c.apiSlug, slug: c.slug, name: c.name, iso: c.iso, prefix: c.prefix, credits: c.from, stock: c.stock }));

const waCountries = {
  body: {
    countries: [
      { slug: "nigeria", name: "Nigeria", iso: "ng", prefix: "+234", credits: 99, success_rate: 61.5, in_stock: true },
      { slug: "usa", name: "United States", iso: "us", prefix: "+1", credits: 302, success_rate: 22.9, in_stock: true },
      { slug: "england", name: "United Kingdom", iso: "gb", prefix: "+44", credits: 450, success_rate: null, in_stock: false },
    ],
  },
};
const me = { id: "u1", email: "ada@example.com", name: "Ada", email_verified: true, balance: 500, support_unread: 0 };
const refreshed = { body: { access_token: "t1", access_expires_at: "2026-12-16T12:00:00Z" } };
const PENDING = "vesmo.pendingBuy";

function renderShop(strict = false) {
  const tree = (
    <SessionProvider>
      <BuyPanel popular={popular} countries={countries} />
      <SheetHost />
      <ToastHost />
    </SessionProvider>
  );
  return render(strict ? <StrictMode>{tree}</StrictMode> : tree);
}

function rowOf(name: string) {
  return screen.getByText(name).closest("li") as HTMLElement;
}

async function pickWhatsApp() {
  await userEvent.click(screen.getByRole("button", { name: /WhatsApp/ }));
  await screen.findByText("United States");
}

beforeEach(() => {
  push.mockReset();
  setAccessToken(null);
  localStorage.clear();
  sessionStorage.clear();
  delete document.documentElement.dataset.session;
  window.history.replaceState(null, "", "/");
});

describe("BuyPanel", () => {
  it("lists popular apps and countries from the build data before any request", () => {
    const m = mockFetch({});
    renderShop();
    expect(screen.getByRole("button", { name: /WhatsApp/ })).toHaveTextContent("V 99");
    expect(screen.getByRole("button", { name: /Telegram/ })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /United Kingdom/ })).toBeInTheDocument();
    expect(screen.getByText("All 5")).toBeInTheDocument();
    expect(m.calls).toHaveLength(0);
  });

  it("filters the lists as you type", async () => {
    mockFetch({ "GET /v1/catalog/services": { body: { services: [] } } });
    renderShop();
    await userEvent.type(screen.getByRole("searchbox"), "tele");
    expect(screen.getByRole("button", { name: /Telegram/ })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /WhatsApp/ })).toBeNull();
    expect(screen.queryByRole("button", { name: /Nigeria/ })).toBeNull();
  });

  it("picking an app loads its countries cheapest first; out-of-stock rows can't be bought", async () => {
    const m = mockFetch({ "GET /v1/catalog/services/whatsapp/countries": waCountries });
    renderShop();
    await pickWhatsApp();
    expect(m.last("GET /v1/catalog/services/whatsapp/countries")?.query.get("sort")).toBe("price");
    const names = screen.getAllByRole("listitem").map((li) => li.textContent ?? "");
    expect(names[0]).toMatch(/Nigeria/);
    expect(names[1]).toMatch(/United States/);
    expect(within(rowOf("Nigeria")).getByRole("button", { name: "Buy for V 99" })).toBeInTheDocument();
    expect(within(rowOf("United Kingdom")).getByText("Out of stock")).toBeInTheDocument();
    expect(within(rowOf("United Kingdom")).queryByRole("button")).toBeNull();
  });

  it("picking a country loads the apps sold there", async () => {
    mockFetch({
      "GET /v1/catalog/countries/nigeria/services": {
        body: { services: [
          { slug: "whatsapp", name: "WhatsApp", credits: 99, in_stock: true, success_rate: 61.5 },
          { slug: "telegram", name: "Telegram", credits: 120, in_stock: true, success_rate: null },
        ] },
      },
    });
    renderShop();
    await userEvent.click(screen.getByRole("button", { name: /Nigeria/ }));
    await screen.findByText("Telegram");
    expect(within(rowOf("Telegram")).getByRole("button", { name: "Buy for V 120" })).toBeInTheDocument();
  });

  it("Buy while signed out opens sign-in and buys exactly once after signing in", async () => {
    const m = mockFetch({
      "GET /v1/catalog/services/whatsapp/countries": waCountries,
      "POST /v1/auth/login": { body: { ...refreshed.body, me } },
      "POST /v1/orders": { status: 201, body: { id: "o1", status: "active" } },
    });
    renderShop();
    await pickWhatsApp();
    await userEvent.click(within(rowOf("Nigeria")).getByRole("button", { name: "Buy for V 99" }));
    expect(await screen.findByRole("dialog", { name: "Sign in" })).toBeInTheDocument();
    const pending = JSON.parse(sessionStorage.getItem(PENDING) ?? "null");
    expect(pending).toMatchObject({ service: "whatsapp", country: "nigeria", credits: 99 });
    expect(pending.key).toBeTruthy();

    await userEvent.type(screen.getByLabelText("Email"), "ada@example.com");
    await userEvent.type(screen.getByLabelText("Password"), "password123");
    await userEvent.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(push).toHaveBeenCalledWith("/numbers/?id=o1"));
    const orders = m.calls.filter((c) => c.method === "POST" && c.path === "/v1/orders");
    expect(orders).toHaveLength(1);
    expect(orders[0].body).toEqual({ service: "whatsapp", country: "nigeria", credits: 99, idempotency_key: pending.key });
    expect(sessionStorage.getItem(PENDING)).toBeNull();
    expect(await screen.findByText("Number ready")).toBeInTheDocument();
  });

  it("a pending buy survives a reload and is bought once", async () => {
    setHint(true);
    sessionStorage.setItem(PENDING, JSON.stringify({ service: "telegram", country: "nigeria", credits: 120, key: "k-123" }));
    const m = mockFetch({
      "POST /v1/auth/refresh": refreshed,
      "GET /v1/me": { body: me },
      "POST /v1/orders": { status: 201, body: { id: "o2", status: "active" } },
    });
    renderShop(true);
    await waitFor(() => expect(push).toHaveBeenCalledWith("/numbers/?id=o2"));
    await new Promise((r) => setTimeout(r, 30));
    const orders = m.calls.filter((c) => c.method === "POST" && c.path === "/v1/orders");
    expect(orders).toHaveLength(1);
    expect(orders[0].body).toMatchObject({ idempotency_key: "k-123" });
    expect(sessionStorage.getItem(PENDING)).toBeNull();
  });

  it("a price change shows the new price and doesn't buy", async () => {
    setHint(true);
    mockFetch({
      "POST /v1/auth/refresh": refreshed,
      "GET /v1/me": { body: me },
      "GET /v1/catalog/services/whatsapp/countries": waCountries,
      "POST /v1/orders": { status: 409, body: { error: { code: "price_changed", message: "The price changed.", current_credits: 120 } } },
    });
    renderShop();
    await pickWhatsApp();
    await userEvent.click(within(rowOf("Nigeria")).getByRole("button", { name: "Buy for V 99" }));
    expect(await screen.findByText("The price changed to V 120. Tap Buy again.")).toBeInTheDocument();
    expect(within(rowOf("Nigeria")).getByRole("button", { name: "Buy for V 120" })).toBeInTheDocument();
    expect(push).not.toHaveBeenCalled();
  });

  it("not enough vCredits goes to the wallet", async () => {
    setHint(true);
    mockFetch({
      "POST /v1/auth/refresh": refreshed,
      "GET /v1/me": { body: me },
      "GET /v1/catalog/services/whatsapp/countries": waCountries,
      "POST /v1/orders": { status: 402, body: { error: { code: "insufficient_credits", message: "Not enough vCredits.", balance: 10 } } },
    });
    renderShop();
    await pickWhatsApp();
    await userEvent.click(within(rowOf("United States")).getByRole("button", { name: "Buy for V 302" }));
    await waitFor(() => expect(push).toHaveBeenCalledWith("/wallet/"));
    expect(screen.getByText("Not enough vCredits")).toBeInTheDocument();
  });
});
