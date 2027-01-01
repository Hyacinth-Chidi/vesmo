import { renderToStaticMarkup } from "react-dom/server";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import Home, { metadata } from "./page";
import RootLayout, { metadata as siteMetadata } from "./layout";
import PlayButton from "@/components/PlayButton";
import { SiteHeader } from "@/components/SiteHeader";
import SiteNav from "@/components/SiteNav";
import { homeFigures, homeLead } from "@/components/landing/copy";
import { AndroidApp } from "@/components/landing/AndroidApp";
import { WhyVesmo } from "@/components/landing/WhyVesmo";
import { HINT_SCRIPT, setAccessToken, setHint } from "@/lib/client";
import { SessionProvider } from "@/lib/session";
import { mockFetch } from "@/test/mockFetch";
import fixture from "@/test/fixtures/catalog.json";
import type { CatalogExport } from "@/lib/catalog";
import { forgetLivePrices } from "@/lib/livePrices";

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
  forgetLivePrices();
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
    const figs = screen.getByRole("list", { name: "Vesmo at a glance" });
    expect(within(figs).getByText("5")).toBeInTheDocument();
    expect(within(figs).getByText("countries")).toBeInTheDocument();
    expect(within(figs).getByText("6")).toBeInTheDocument();
    expect(within(figs).getByText("apps and websites")).toBeInTheDocument();
    expect(within(figs).getByText("No code, no charge")).toBeInTheDocument();
    // "Numbers in stock" is gone: it read as "16B" and isn't in the design.
    expect(screen.queryByText("numbers in stock")).toBeNull();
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
    ]);
  });

  it("the hero: the rolling code on phones, the app running in a phone on computers, all decorative", async () => {
    mockFetch({ "GET /v1/packs": { body: packs } });
    await renderHome();
    const hero = screen.getByRole("region", { name: "Virtual numbers for SMS verification" });
    const code = hero.querySelector(".lp-hero-code");
    expect(code).toHaveClass("phone-only");
    expect(code?.querySelector(".lp-rc")).toHaveAttribute("aria-hidden", "true");
    const art = hero.querySelector(".lp-hero-art");
    expect(art).toHaveClass("desk-only");
    expect(art?.querySelector(".lp-art")).toHaveAttribute("aria-hidden", "true");
    expect(art?.querySelectorAll(".lp-ob")).toHaveLength(10);
    expect(art?.querySelector(".lp-pd")).not.toHaveClass("lp-pd-web");
    expect(hero.querySelector(".lp-facts")).toHaveClass("desk-only");
    expect(within(hero).getByText("No code, no charge. Refunds are automatic.")).toHaveClass("phone-only");
    // The Play button stays a quiet "Coming soon" until the listing exists.
    expect(within(hero).getByText("Coming soon")).toBeInTheDocument();
  });

  it("phone sections appear in order with their headings", async () => {
    mockFetch({ "GET /v1/packs": { body: packs } });
    await renderHome();
    const headings = screen.getAllByRole("heading").map((h) => h.textContent);
    const order = [
      "Virtual numbers for SMS verification",
      "How to receive SMS online",
      "Get a virtual number for any app",
      "Verify any app. Keep your own number.",
      "What people use Vesmo for",
      "Top up once, spend on any app",
      "Virtual numbers for popular apps",
      "Virtual phone numbers by country",
      "Questions about virtual SMS",
      "Get your first virtual number",
    ];
    const at = order.map((h) => headings.indexOf(h));
    expect(at.every((i) => i >= 0)).toBe(true);
    expect([...at].sort((a, b) => a - b)).toEqual(at);
    expect(screen.getByRole("link", { name: "Get a number" })).toHaveAttribute("href", "#buy");
    const hero = screen.getByRole("region", { name: "Virtual numbers for SMS verification" });
    expect(within(hero).getByText("No code, no charge. Refunds are automatic.")).toBeInTheDocument();
    // The steps sit in the stage, under the demo.
    const how = document.getElementById("how") as HTMLElement;
    expect(within(how).getByRole("heading", { level: 2 })).toHaveTextContent("How to receive SMS online");
    for (const step of ["Choose the app and a country", "Use your virtual number", "Read the SMS code here"]) {
      expect(within(how).getByRole("heading", { level: 3, name: step })).toBeInTheDocument();
    }
    const main = screen.getByRole("main");
    expect(within(main).getByRole("link", { name: /WhatsApp virtual number/ })).toHaveAttribute("href", "/virtual-number/whatsapp/");
    expect(within(main).getByRole("link", { name: /United Kingdom number/ })).toHaveAttribute("href", "/virtual-number/united-kingdom/");
    // A V price stays on one line in the phone lists.
    const apps = screen.getByRole("link", { name: /WhatsApp virtual number/ });
    expect(apps.textContent).toMatch(/from V\u00a0\d/);
    const uk = screen.getByRole("link", { name: /United Kingdom number/ });
    expect(uk.textContent).toMatch(/from V\u00a0\d/);
  });

  it("the app and country lists and the packs' WhatsApp line switch to today's prices", async () => {
    // WhatsApp in Nigeria dropped from 99 to 6 since the site was built.
    const catalog = fixture as CatalogExport;
    const today = { ...catalog, listings: catalog.listings.map((l) => (l.service === "whatsapp" && l.country === "nigeria" ? { ...l, credits: 6 } : l)) };
    const m = mockFetch({ "GET /v1/packs": { body: packs }, "GET /v1/catalog/export": { body: today } });
    await renderHome();
    const main = screen.getByRole("main");
    const wa = within(main).getByRole("link", { name: /WhatsApp virtual number/ });
    await waitFor(() => expect(wa).toHaveTextContent("from V 6 in 4 countries"));
    expect(within(main).getByRole("link", { name: /Nigeria number/ })).toHaveTextContent("from V 6");
    expect(within(main).getByRole("link", { name: /United Kingdom number/ })).toHaveTextContent("from V 175");
    // 500 credits at 6 each.
    expect(await screen.findByText("About 83 WhatsApp numbers")).toBeInTheDocument();
    expect(m.calls.filter((c) => c.path === "/v1/catalog/export")).toHaveLength(1);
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

  it("why Vesmo: six benefits, with the catalog's own figures", async () => {
    mockFetch({ "GET /v1/packs": { body: packs } });
    await renderHome();
    const why = screen.getByRole("region", { name: "Verify any app. Keep your own number." });
    const titles = within(why).getAllByRole("heading", { level: 3 }).map((h) => h.textContent);
    expect(titles).toEqual([
      "Refunds are automatic",
      "Your own number stays private",
      "5 countries, 6 apps",
      "Pay in your own money",
      "One balance for every app",
      "Works in your browser",
    ]);
    expect(within(why).getByText("No code before the timer ends? Your vCredits come back on their own.")).toBeInTheDocument();
    // Each reason sits beside a silver icon tile.
    expect(why.querySelectorAll(".lp-why-list > li > .lp-tile svg")).toHaveLength(6);
  });

  it("the buy section's heading is visible and the panel's own title is not duplicated", async () => {
    mockFetch({ "GET /v1/packs": { body: packs } });
    await renderHome();
    const buy = document.getElementById("buy") as HTMLElement;
    expect(buy).toHaveClass("lp-buy");
    const h2 = within(buy).getByRole("heading", { level: 2, name: "Get a virtual number for any app" });
    expect(h2).not.toHaveClass("sr-only");
    expect(within(buy).getByText("Search the app you need to verify, then pick a country.")).toBeInTheDocument();
    // The panel's own "Buy a number" heading stays for other pages; CSS hides it here.
    expect(within(buy).getByRole("heading", { name: "Buy a number" })).toHaveClass("bp-title");
  });

  it("what people use Vesmo for: four uses", async () => {
    mockFetch({ "GET /v1/packs": { body: packs } });
    await renderHome();
    const uses = screen.getByRole("region", { name: "What people use Vesmo for" });
    expect(within(uses).getAllByRole("heading", { level: 3 }).map((h) => h.textContent)).toEqual([
      "Sign up without your personal number",
      "Run a second account",
      "Test your own app's sign-up",
      "Sell online privately",
    ]);
    // Each use has a silver object: a mini SIM, WhatsApp and Telegram, the code, a tag.
    const objs = [...uses.querySelectorAll(".lp-use-obj")];
    expect(objs).toHaveLength(4);
    for (const o of objs) expect(o).toHaveAttribute("aria-hidden", "true");
    expect(objs[0].querySelector(".lp-minisim")).not.toBeNull();
    const tiles = objs[1].querySelectorAll<HTMLElement>(".lp-apptile");
    expect(tiles).toHaveLength(2);
    expect(tiles[0]).toHaveStyle({ color: "#25D366" });
    expect(tiles[1]).toHaveStyle({ color: "#2AABEE" });
    expect(objs[2]).toHaveTextContent("482 913");
    expect(objs[3].querySelector(".lp-tile svg")).not.toBeNull();
  });

  it("the closing section lists Korapay, refunds, local prices and the support email", async () => {
    mockFetch({ "GET /v1/packs": { body: packs } });
    await renderHome();
    const closing = screen.getByRole("region", { name: "Get your first virtual number" });
    const facts = within(closing).getByRole("list", { name: "Payments and support" });
    for (const t of ["Payments by Korapay", "No code, no charge", "Prices in your currency"]) {
      expect(within(facts).getByText(t)).toBeInTheDocument();
    }
    expect(within(facts).getByRole("link", { name: /support@techfamz\.com/ })).toHaveAttribute("href", "mailto:support@techfamz.com");
    // The facts are no longer a strip of their own.
    expect(screen.queryByRole("region", { name: "Payments and support" })).toBeNull();
  });

  it("the app and country lists sit together under #apps, each row with a chevron", async () => {
    mockFetch({ "GET /v1/packs": { body: packs } });
    await renderHome();
    const apps = document.getElementById("apps") as HTMLElement;
    expect(apps).toHaveClass("lp-links");
    expect(within(apps).getByRole("heading", { level: 2, name: "Virtual numbers for popular apps" })).toBeInTheDocument();
    expect(within(apps).getByRole("heading", { level: 2, name: "Virtual phone numbers by country" })).toBeInTheDocument();
    for (const name of [/WhatsApp virtual number/, /United Kingdom number/]) {
      const row = within(apps).getByRole("link", { name });
      expect(row).toHaveClass("lp-ln");
      expect(row.querySelector(".lp-ln-chev")).toHaveAttribute("aria-hidden", "true");
    }
  });

  it("the first question is open, the rest closed", async () => {
    mockFetch({ "GET /v1/packs": { body: packs } });
    await renderHome();
    const questions = screen.getByRole("region", { name: "Questions about virtual SMS" });
    const items = [...questions.querySelectorAll("details")];
    expect(items).toHaveLength(7);
    expect(items[0]).toHaveAttribute("open");
    for (const d of items.slice(1)) expect(d).not.toHaveAttribute("open");
    // The round + button is decoration; the question is the summary's name.
    expect(items[0].querySelector("summary .lp-fq-x")).toHaveAttribute("aria-hidden", "true");
    expect(within(questions).getByRole("link", { name: "support@techfamz.com" })).toHaveAttribute("href", "mailto:support@techfamz.com");
  });

  it("no Android section until the Play Store listing exists", async () => {
    mockFetch({ "GET /v1/packs": { body: packs } });
    await renderHome();
    expect(screen.queryByRole("heading", { name: "Vesmo on your phone" })).toBeNull();
  });

  it("ends with a call to action: create an account or see prices", async () => {
    mockFetch({ "GET /v1/packs": { body: packs } });
    await renderHome();
    const cta = screen.getByRole("region", { name: "Get your first virtual number" });
    expect(within(cta).getByRole("button", { name: "Create account" })).toBeInTheDocument();
    expect(within(cta).getByRole("link", { name: "See prices" })).toHaveAttribute("href", "#prices");
    expect(cta.querySelector(".lp-close-mark")).toHaveAttribute("aria-hidden", "true");
  });

  it("the footer has columns: Vesmo, Popular apps, Legal and Support", async () => {
    mockFetch({ "GET /v1/packs": { body: packs } });
    await renderHome();
    const footer = screen.getByRole("contentinfo");
    const vesmo = within(footer).getByRole("navigation", { name: "Vesmo" });
    expect(within(vesmo).getByRole("link", { name: "Buy a number" })).toHaveAttribute("href", "/#buy");
    expect(within(vesmo).getByRole("link", { name: "How it works" })).toHaveAttribute("href", "/#how");
    expect(within(vesmo).getByRole("link", { name: "Prices" })).toHaveAttribute("href", "/#prices");
    expect(within(vesmo).getByRole("link", { name: "Questions" })).toHaveAttribute("href", "/#questions");
    const popular = within(footer).getByRole("navigation", { name: "Popular" });
    expect(within(popular).getByRole("link", { name: "WhatsApp number" })).toHaveAttribute("href", "/virtual-number/whatsapp/");
    expect(within(popular).getAllByRole("link").length).toBeLessThanOrEqual(4);
    expect(within(footer).getByRole("navigation", { name: "Legal" })).toBeInTheDocument();
    expect(within(footer).getByRole("navigation", { name: "Support" })).toBeInTheDocument();
  });

  it("the header offers How it works, Prices, Apps, Questions, Sign in and Create account", () => {
    render(<SessionProvider><SiteHeader /></SessionProvider>);
    const nav = screen.getByRole("navigation", { name: "Main" });
    expect(within(nav).getAllByRole("link").map((a) => [a.textContent, a.getAttribute("href")])).toEqual([
      ["How it works", "/#how"], ["Prices", "/#prices"], ["Apps", "/#apps"], ["Questions", "/#questions"],
    ]);
    const header = screen.getByRole("banner");
    expect(within(header).getByRole("button", { name: "Create account" })).toBeInTheDocument();
    within(header).getByRole("button", { name: "Sign in" }).click();
    expect(new URLSearchParams(window.location.search).get("sheet")).toBe("sign-in");
  });

  it("the phone menu holds How it works, Prices, Apps, Questions and Create account", async () => {
    const user = userEvent.setup();
    render(<SessionProvider><SiteHeader /></SessionProvider>);
    await user.click(screen.getByRole("button", { name: "Menu" }));
    const menu = document.querySelector(".sh-menu") as HTMLElement;
    expect(within(menu).getAllByRole("link").map((a) => [a.textContent, a.getAttribute("href")])).toEqual([
      ["How it works", "/#how"], ["Prices", "/#prices"], ["Apps", "/#apps"], ["Questions", "/#questions"],
    ]);
    expect(within(menu).getByRole("button", { name: "Create account" })).toBeInTheDocument();
  });

  it("the header logo is the pill: the ink mark and Vesmo in an inner pill, named Vesmo home", () => {
    render(<SessionProvider><SiteHeader /></SessionProvider>);
    const home = screen.getByRole("link", { name: "Vesmo home" });
    expect(home).toHaveAttribute("href", "/");
    expect(home.querySelector(".bpill .bpill-name")).toHaveTextContent("Vesmo");
    expect(home.querySelector(".bpill svg path")).toHaveAttribute("fill", "#000");
  });

  it("the footer brand is the logo pill", async () => {
    mockFetch({ "GET /v1/packs": { body: packs } });
    await renderHome();
    const footer = screen.getByRole("contentinfo");
    expect(footer.querySelector(".foot-brand .bpill .bpill-name")).toHaveTextContent("Vesmo");
  });

  it("the legal pages' header uses the logo pill too", () => {
    render(<SiteNav />);
    const home = screen.getByRole("link", { name: "Vesmo home" });
    expect(home.querySelector(".bpill .bpill-name")).toHaveTextContent("Vesmo");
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

  it("every page carries the Google Search Console verification tag", () => {
    expect(siteMetadata.verification?.google).toBe("4FYKO26HyOrmUSDInaXUqfoLgq_jR5fVgnyfGQZSHhY");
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

describe("landing sections that depend on the Play Store listing", () => {
  it("the Android section shows once the listing exists", () => {
    render(<AndroidApp url="https://play.google.com/store/apps/details?id=com.techfamz.vesmo" />);
    expect(screen.getByRole("heading", { name: "Vesmo on your phone" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /Get it on Google Play/ })).toBeInTheDocument();
    expect(screen.getByText("A notification when your code arrives")).toBeInTheDocument();
    // Its three points sit on the page's silver icon tiles.
    expect(document.querySelectorAll(".lp-android-points .lp-tile")).toHaveLength(3);
  });

  it("the Android section is empty without the listing", () => {
    const { container } = render(<AndroidApp url={undefined} />);
    expect(container).toBeEmptyDOMElement();
  });

  it("why Vesmo names Android only once the app is on Google Play", () => {
    render(<WhyVesmo totals={{ countries: 152, apps: 1234, stock: 1 }} playUrl="https://play.google.com/x" />);
    expect(screen.getByRole("heading", { name: "On the web and on Android" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "150+ countries, 1,200+ apps" })).toBeInTheDocument();
  });
});
