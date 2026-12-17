import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import { renderToStaticMarkup } from "react-dom/server";
import Page, { dynamicParams, generateMetadata, generateStaticParams } from "./[slug]/page";
import sitemap from "../sitemap";
import robots from "../robots";
import Home from "../page";
import { metadata as privacyMeta } from "../privacy/page";
import { metadata as termsMeta } from "../terms/page";
import { metadata as deleteMeta } from "../delete-account/page";
import { APP_CONTENT } from "@/content/apps";
import { siteIndex } from "@/lib/catalog";
import { SHORT_NAMES } from "@/lib/seo";
import { setAccessToken } from "@/lib/client";
import { SessionProvider } from "@/lib/session";
import { mockFetch } from "@/test/mockFetch";

const push = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, replace: push, prefetch: vi.fn() }) }));

const params = (slug: string) => ({ params: Promise.resolve({ slug }) });

async function renderPage(slug: string) {
  return render(<SessionProvider>{await Page(params(slug))}</SessionProvider>);
}

/** Every JSON-LD block on the page, parsed. */
function jsonLd(container: HTMLElement): Record<string, unknown>[] {
  return [...container.querySelectorAll('script[type="application/ld+json"]')].map((s) => JSON.parse(s.textContent ?? ""));
}

beforeEach(() => {
  setAccessToken(null);
  localStorage.clear();
  delete document.documentElement.dataset.session;
  window.history.replaceState(null, "", "/");
  mockFetch({});
});

describe("app and country pages", () => {
  it("builds one page per app and per country, and nothing else", async () => {
    const index = await siteIndex();
    const slugs = (await generateStaticParams()).map((p) => p.slug).sort();
    expect(slugs).toEqual([...index.apps, ...index.countries].map((p) => p.slug).sort());
    expect(slugs).toContain("whatsapp");
    expect(slugs).toContain("united-kingdom");
    expect(dynamicParams).toBe(false);
  });

  it("an app page has its H1, figures, steps, FAQ and 'Also popular'", async () => {
    const { container } = await renderPage("whatsapp");
    expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("WhatsApp virtual number");

    const figures = screen.getByRole("list", { name: "WhatsApp in numbers" });
    expect(figures).toHaveTextContent("V 99");
    expect(figures).toHaveTextContent("cheapest, Nigeria");
    expect(figures).toHaveTextContent("4countries");
    expect(figures).toHaveTextContent("2,349,620numbers in stock");

    const steps = screen.getByRole("region", { name: "How to verify WhatsApp with a virtual number" });
    expect(within(steps).getAllByRole("heading", { level: 3 })).toHaveLength(3);

    const faq = screen.getByRole("region", { name: "WhatsApp number questions" });
    for (const f of APP_CONTENT.whatsapp.faq) expect(faq).toHaveTextContent(f.q);

    const also = screen.getByRole("navigation", { name: "Also popular" });
    const links = within(also).getAllByRole("link");
    expect(links.length).toBeGreaterThan(0);
    expect(links.length).toBeLessThanOrEqual(6);
    expect(links.map((l) => l.getAttribute("href"))).not.toContain("/virtual-number/whatsapp/");

    // Phones: the cheapest countries with a Buy pill each.
    const cheapest = screen.getByRole("region", { name: "Cheapest countries for WhatsApp" });
    const rows = within(cheapest).getAllByRole("listitem");
    expect(rows[0]).toHaveTextContent("Nigeria");
    expect(within(rows[0]).getByRole("button", { name: "Buy for V 99" })).toBeInTheDocument();

    // The breadcrumb and the footer.
    const crumbs = screen.getByRole("navigation", { name: "Breadcrumb" });
    expect(within(crumbs).getByRole("link", { name: "Virtual numbers" })).toHaveAttribute("href", "/");
    expect(screen.getByRole("contentinfo")).toBeInTheDocument();
    expect(jsonLd(container).map((j) => j["@type"]).sort()).toEqual(["BreadcrumbList", "FAQPage"]);
  });

  it("an app without hand-written text gets the template, and the buy panel opens on it", async () => {
    const index = await siteIndex();
    const airbnb = index.apps.find((a) => a.apiSlug === "airbnb")!;
    expect(APP_CONTENT.airbnb).toBeUndefined();
    await renderPage(airbnb.slug);
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Airbnb virtual number");
    expect(screen.getByRole("region", { name: "Airbnb number questions" })).toHaveTextContent("Will Airbnb accept a virtual number?");
    // The desktop buy panel opens on Airbnb even though it isn't a popular app.
    expect(screen.getByRole("heading", { name: "Airbnb" })).toBeInTheDocument();
  });

  it("a country page has its H1 with the short name, the prefix and its apps", async () => {
    const { container } = await renderPage("united-kingdom");
    expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("UK virtual phone number");
    expect(screen.getByRole("main")).toHaveTextContent("+44");

    const apps = screen.getByRole("region", { name: "Apps that work with UK numbers" });
    const rows = within(apps).getAllByRole("listitem");
    expect(rows).toHaveLength(3);
    expect(rows.map((r) => r.textContent).join(" ")).toMatch(/WhatsApp.*V 450|V 450.*WhatsApp/);
    expect(within(apps).getByRole("button", { name: "Buy for V 175" })).toBeInTheDocument();
    expect(jsonLd(container).map((j) => j["@type"]).sort()).toEqual(["BreadcrumbList", "FAQPage"]);
    expect(SHORT_NAMES["United Kingdom"]).toBe("UK");
  });

  it("a V price never breaks across lines in page text", async () => {
    await renderPage("united-kingdom");
    // Raw textContent: jest-dom's text matchers turn non-breaking spaces into plain ones.
    expect(screen.getByRole("main").textContent).toMatch(/on Vesmo, from V\u00a0175\./);
    const also = screen.getByRole("navigation", { name: "Also popular" });
    expect(within(also).getAllByText(/^from V\u00a0\d/, { normalizer: (t) => t })).not.toHaveLength(0);
  });

  it("metadata has the title pattern and a canonical with a trailing slash", async () => {
    const app = await generateMetadata(params("whatsapp"));
    expect(app.title).toEqual({ absolute: "WhatsApp virtual number for SMS verification | Vesmo" });
    expect(app.alternates?.canonical).toBe("/virtual-number/whatsapp/");
    expect(app.openGraph?.url).toBe("/virtual-number/whatsapp/");
    expect(app.description).toBeTruthy();

    const country = await generateMetadata(params("united-kingdom"));
    expect(country.title).toEqual({ absolute: "United Kingdom virtual phone number (+44) | Vesmo" });
    expect(country.alternates?.canonical).toBe("/virtual-number/united-kingdom/");
  });

  it("JSON-LD is valid JSON with BreadcrumbList and FAQPage", async () => {
    const { container } = await renderPage("whatsapp");
    const [crumbs, faq] = ["BreadcrumbList", "FAQPage"].map((t) => jsonLd(container).find((j) => j["@type"] === t)!);
    expect(crumbs["@context"]).toBe("https://schema.org");
    expect(crumbs.itemListElement).toEqual([
      { "@type": "ListItem", position: 1, name: "Virtual numbers", item: "https://vesmo.techfamz.com/" },
      { "@type": "ListItem", position: 2, name: "WhatsApp", item: "https://vesmo.techfamz.com/virtual-number/whatsapp/" },
    ]);
    const entities = faq.mainEntity as { "@type": string; name: string; acceptedAnswer: { "@type": string; text: string } }[];
    expect(entities).toHaveLength(APP_CONTENT.whatsapp.faq.length);
    expect(entities[0]).toEqual({
      "@type": "Question",
      name: APP_CONTENT.whatsapp.faq[0].q,
      acceptedAnswer: { "@type": "Answer", text: APP_CONTENT.whatsapp.faq[0].a },
    });
    // A "</script>" inside the data can't end the tag early.
    for (const s of container.querySelectorAll('script[type="application/ld+json"]')) expect(s.innerHTML).not.toContain("</");
  });

  it("the homepage carries the Organization JSON-LD", async () => {
    mockFetch({});
    const html = renderToStaticMarkup(<SessionProvider>{await Home()}</SessionProvider>);
    const blocks = [...html.matchAll(/<script type="application\/ld\+json">([\s\S]*?)<\/script>/g)].map((m) => JSON.parse(m[1]));
    expect(blocks.map((b) => b["@type"])).toContain("Organization");
    expect(blocks.find((b) => b["@type"] === "Organization")).toMatchObject({ name: "Vesmo", url: "https://vesmo.techfamz.com/" });
  });

  it("the legal pages have a canonical address", () => {
    const pages = { "/privacy/": privacyMeta, "/terms/": termsMeta, "/delete-account/": deleteMeta };
    for (const [path, meta] of Object.entries(pages)) expect(meta.alternates?.canonical, path).toBe(path);
  });

  it("the sitemap lists exactly the index pages and the four fixed pages", async () => {
    const index = await siteIndex();
    const urls = (await sitemap()).map((e) => e.url).sort();
    const want = ["/", "/privacy/", "/terms/", "/delete-account/", ...[...index.apps, ...index.countries].map((p) => `/virtual-number/${p.slug}/`)]
      .map((p) => `https://vesmo.techfamz.com${p}`)
      .sort();
    expect(urls).toEqual(want);
  });

  it("robots disallows the signed-in pages", () => {
    const r = robots();
    const rules = Array.isArray(r.rules) ? r.rules[0] : r.rules;
    expect(rules.allow).toBe("/");
    expect(rules.disallow).toEqual(["/numbers/", "/wallet/", "/support/", "/account/"]);
    expect(r.sitemap).toBe("https://vesmo.techfamz.com/sitemap.xml");
  });

  it("no page text promises delivery times", async () => {
    const home = renderToStaticMarkup(<SessionProvider>{await Home()}</SessionProvider>);
    expect(home, "home").not.toMatch(/within a minute|seconds to receive|in seconds|instantly/i);
    const index = await siteIndex();
    for (const p of [...index.apps, ...index.countries]) {
      const html = renderToStaticMarkup(<SessionProvider>{await Page(params(p.slug))}</SessionProvider>);
      expect(html, p.slug).not.toMatch(/within a minute|seconds to receive|in seconds|instantly/i);
    }
    for (const c of Object.values(APP_CONTENT)) {
      const text = [...c.intro, ...c.faq.flatMap((f) => [f.q, f.a])].join(" ");
      expect(text).not.toMatch(/within a minute|seconds to receive|instantly|guaranteed/i);
    }
  });

  it("hand-written text covers the top 20 apps with two or three sentences and their own questions", () => {
    const keys = Object.keys(APP_CONTENT);
    expect(keys).toHaveLength(20);
    for (const top of ["whatsapp", "telegram", "google", "facebook", "instagram", "tiktok", "openai", "twitter"]) expect(keys).toContain(top);
    for (const [slug, c] of Object.entries(APP_CONTENT)) {
      expect(c.intro.length, slug).toBeGreaterThanOrEqual(2);
      expect(c.intro.length, slug).toBeLessThanOrEqual(3);
      expect(c.faq.length, slug).toBeGreaterThanOrEqual(2);
    }
  });
});
