import { renderToStaticMarkup } from "react-dom/server";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import Home, { metadata } from "./page";
import RootLayout from "./layout";
import PlayButton from "@/components/PlayButton";
import { SiteHeader } from "@/components/SiteHeader";
import { homeFigures, homeLead } from "@/components/landing/copy";
import { HINT_SCRIPT, setAccessToken, setHint } from "@/lib/client";
import { SessionProvider } from "@/lib/session";
import { mockFetch } from "@/test/mockFetch";

const push = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, replace: push, prefetch: vi.fn() }) }));

const packs = { currency: { code: "NGN", symbol: "₦", digits: 2 }, packs: [
  { id: 1, name: "Starter", credits: 500, badge: "", price_minor: 300000 },
] };
const me = { id: "u1", email: "ada@example.com", name: "Ada Obi", email_verified: true, balance: 1250, support_unread: 0 };

async function renderHome() {
  return render(<SessionProvider>{await Home()}</SessionProvider>);
}

beforeEach(() => {
  push.mockReset();
  setAccessToken(null);
  localStorage.clear();
  sessionStorage.clear();
  delete document.documentElement.dataset.session;
  window.history.replaceState(null, "", "/");
});

describe("home", () => {
  it("one H1, the keyword headline", async () => {
    mockFetch({ "GET /v1/packs": { body: packs } });
    await renderHome();
    const h1s = screen.getAllByRole("heading", { level: 1 });
    expect(h1s).toHaveLength(1);
    expect(h1s[0]).toHaveTextContent("Virtual numbers for SMS verification");
  });

  it("the lead and figures come from the catalog", async () => {
    mockFetch({ "GET /v1/packs": { body: packs } });
    await renderHome();
    // The fixture has 5 countries, 6 apps and 2,356,089 numbers in stock.
    expect(screen.getByText(
      "Receive SMS online with a virtual phone number from 5 countries. Verify WhatsApp, Telegram, Google and 3 other apps without giving out your own number.",
    )).toBeInTheDocument();
    const figs = screen.getByRole("list", { name: "Vesmo in numbers" });
    expect(within(figs).getByText("5")).toBeInTheDocument();
    expect(within(figs).getByText("countries")).toBeInTheDocument();
    expect(within(figs).getByText("6")).toBeInTheDocument();
    expect(within(figs).getByText("apps and websites")).toBeInTheDocument();
    expect(within(figs).getByText("2.4M")).toBeInTheDocument();
    expect(within(figs).getByText("numbers in stock")).toBeInTheDocument();
    expect(screen.queryByText(/minutes? to receive/)).toBeNull();
  });

  it("rounds the lead and figures down for a full catalog", () => {
    const totals = { countries: 152, apps: 1234, stock: 2_412_000 };
    expect(homeLead(totals)).toBe(
      "Receive SMS online with a virtual phone number from 150+ countries. Verify WhatsApp, Telegram, Google and 1,200 other apps without giving out your own number.",
    );
    expect(homeFigures(totals)).toEqual([
      { value: "150+", label: "countries" },
      { value: "1,200+", label: "apps and websites" },
      { value: "2.4M", label: "numbers in stock" },
    ]);
  });

  it("phone sections appear in order with their headings", async () => {
    mockFetch({ "GET /v1/packs": { body: packs } });
    await renderHome();
    const headings = screen.getAllByRole("heading").map((h) => h.textContent);
    const order = [
      "Virtual numbers for SMS verification",
      "Get a virtual number for any app",
      "How to receive SMS online",
      "Virtual numbers for popular apps",
      "Virtual phone numbers by country",
      "Top up once, spend on any app",
      "Questions about virtual SMS",
    ];
    const at = order.map((h) => headings.indexOf(h));
    expect(at.every((i) => i >= 0)).toBe(true);
    expect([...at].sort((a, b) => a - b)).toEqual(at);
    expect(screen.getByRole("link", { name: "Get a virtual number" })).toHaveAttribute("href", "#buy");
    expect(screen.getByText("No code, no charge. Refunds are automatic.")).toBeInTheDocument();
    for (const step of ["Choose the app and a country", "Use your virtual number", "Read the SMS code here"]) {
      expect(screen.getByRole("heading", { name: step })).toBeInTheDocument();
    }
    expect(screen.getByRole("link", { name: /WhatsApp virtual number/ })).toHaveAttribute("href", "/virtual-number/whatsapp/");
    expect(screen.getByRole("link", { name: /United Kingdom number/ })).toHaveAttribute("href", "/virtual-number/united-kingdom/");
    // A V price stays on one line in the phone lists.
    const apps = screen.getByRole("link", { name: /WhatsApp virtual number/ });
    expect(apps.textContent).toMatch(/from V\u00a0\d/);
    const uk = screen.getByRole("link", { name: /United Kingdom number/ });
    expect(uk.textContent).toMatch(/from V\u00a0\d/);
  });

  it("the buy panel shows prices in the visitor's money, sharing one packs request with the prices section", async () => {
    const m = mockFetch({ "GET /v1/packs": { body: packs } });
    await renderHome();
    // WhatsApp from 99 credits at ₦3,000 per 500.
    const panel = screen.getByRole("region", { name: "Buy a number" });
    const whatsapp = within(panel).getByRole("button", { name: /WhatsApp/ });
    expect(await within(whatsapp).findByText("≈ ₦594")).toBeInTheDocument();
    expect(await screen.findByText("₦3,000")).toBeInTheDocument();
    expect(m.calls.filter((c) => c.path === "/v1/packs")).toHaveLength(1);
  });

  it("the header offers How it works, Prices, Sign in and Create account", async () => {
    mockFetch({ "GET /v1/packs": { body: packs } });
    await renderHome();
    const header = screen.getByRole("banner");
    const brand = within(header).getByRole("link", { name: "Vesmo home" });
    expect(brand.querySelector("svg rect")).not.toBeNull(); // the chip frame of the mark
    expect(within(header).getByRole("link", { name: "How it works" })).toHaveAttribute("href", "/#how");
    expect(within(header).getByRole("link", { name: "Prices" })).toHaveAttribute("href", "/#prices");
    within(header).getByRole("button", { name: "Sign in" }).click();
    expect(new URLSearchParams(window.location.search).get("sheet")).toBe("sign-in");
  });

  it("signed in on a page with the landing header: one link back to the shop instead of Sign in", async () => {
    setHint(true);
    mockFetch({
      "POST /v1/auth/refresh": { body: { access_token: "t1", access_expires_at: "2026-12-16T12:00:00Z" } },
      "GET /v1/me": { body: me },
    });
    render(
      <SessionProvider>
        <SiteHeader variant="landing" />
      </SessionProvider>,
    );
    const header = screen.getByRole("banner");
    expect(await within(header).findByRole("link", { name: "My numbers" })).toHaveAttribute("href", "/");
    expect(within(header).queryByRole("button", { name: "Sign in" })).toBeNull();
    expect(within(header).queryByRole("button", { name: "Create account" })).toBeNull();
  });

  it("signed out: footer with Terms, Privacy, Delete account and support", async () => {
    mockFetch({ "GET /v1/packs": { body: packs } });
    await renderHome();
    const footer = screen.getByRole("contentinfo");
    expect(within(footer).getByRole("link", { name: "Terms" })).toHaveAttribute("href", "/terms/");
    expect(within(footer).getByRole("link", { name: "Privacy" })).toHaveAttribute("href", "/privacy/");
    expect(within(footer).getByRole("link", { name: "Delete account" })).toHaveAttribute("href", "/delete-account/");
    expect(within(footer).getByRole("link", { name: "support@techfamz.com" })).toHaveAttribute("href", "mailto:support@techfamz.com");
  });

  it("signed in: the numbers view and no footer", async () => {
    setHint(true);
    mockFetch({
      "POST /v1/auth/refresh": { body: { access_token: "t1", access_expires_at: "2026-12-16T12:00:00Z" } },
      "GET /v1/me": { body: me },
      "GET /v1/orders": { body: { orders: [] } },
      "GET /v1/packs": { body: packs },
    });
    await renderHome();
    expect(await screen.findByRole("heading", { name: "Your numbers" })).toBeInTheDocument();
    expect(screen.queryByRole("contentinfo")).toBeNull();
    expect(screen.queryByRole("heading", { level: 1, name: "Virtual numbers for SMS verification" })).toBeNull();
    expect(screen.getByText("1,250")).toBeInTheDocument();
  });

  it("answers questions about virtual SMS in expandable items, honestly", async () => {
    mockFetch({ "GET /v1/packs": { body: packs } });
    await renderHome();
    for (const q of ["What is a virtual phone number?", "Can I use a virtual number for WhatsApp?", "What if the SMS code never arrives?", "Can I get my vCredits back as cash?"]) {
      expect(screen.getByText(q).closest("details")).not.toBeNull();
    }
    expect(screen.getByText(/sometimes block/)).toBeInTheDocument();
    expect(screen.queryByText(/as naira/)).toBeNull();
    expect(screen.queryByText(/usually within a minute/)).toBeNull();
  });

  it("metadata: title, description, canonical /", () => {
    expect(metadata.title).toEqual({ absolute: "Virtual numbers for SMS verification | Vesmo" });
    expect(metadata.description).toBe(
      "Receive SMS online with a virtual phone number. Verify WhatsApp, Telegram, Google and other apps, pay in your own currency, and get your vCredits back if no code comes.",
    );
    expect(metadata.alternates?.canonical).toBe("/");
  });

  it("the layout includes the hint script", () => {
    const html = renderToStaticMarkup(RootLayout({ children: null }));
    expect(html).toContain(HINT_SCRIPT);
  });
});

describe("play button", () => {
  it("is not a link until the store listing exists", () => {
    render(<PlayButton url={undefined} />);
    expect(screen.getByText("Coming soon")).toBeInTheDocument();
    expect(screen.queryByRole("link")).toBeNull();
  });

  it("links to the store listing once set", () => {
    render(<PlayButton url="https://play.google.com/store/apps/details?id=com.techfamz.vesmo" />);
    expect(screen.getByRole("link", { name: /Get it on Google Play/ })).toHaveAttribute(
      "href", "https://play.google.com/store/apps/details?id=com.techfamz.vesmo");
  });
});
