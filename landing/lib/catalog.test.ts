import { describe, expect, it, vi } from "vitest";
import fixture from "@/test/fixtures/catalog.json";
import { buildIndex, loadCatalog, slugify, topApps, type CatalogExport } from "@/lib/catalog";

const catalog = fixture as CatalogExport;

describe("slugify", () => {
  it.each([
    ["United Kingdom", "united-kingdom"],
    ["Réunion", "reunion"],
    ["Côte d'Ivoire", "cote-divoire"],
    ["X (Twitter)", "x-twitter"],
  ])("%s → %s", (name, slug) => {
    expect(slugify(name, "fallback")).toBe(slug);
  });

  it("uses the fallback when nothing is left", () => {
    expect(slugify("+++", "plus")).toBe("plus");
  });
});

describe("buildIndex", () => {
  const index = buildIndex(catalog);

  it("lists an app's countries cheapest first", () => {
    const wa = index.bySlug.get("whatsapp");
    expect(wa?.kind).toBe("app");
    if (wa?.kind !== "app") return;
    expect(wa.countries.map((c) => c.slug)).toEqual(["nigeria", "cote-divoire", "united-states", "united-kingdom"]);
    expect(wa.countries[0]).toMatchObject({ apiSlug: "nigeria", name: "Nigeria", iso: "ng", prefix: "+234", credits: 99 });
    expect(wa.from).toBe(99);
    expect(wa.stock).toBe(2299967 + 49453 + 120 + 80);
  });

  it("lists a country's apps popular first, then cheapest", () => {
    const uk = index.bySlug.get("united-kingdom");
    expect(uk?.kind).toBe("country");
    if (uk?.kind !== "country") return;
    expect(uk.apiSlug).toBe("england");
    expect(uk.apps.map((a) => a.apiSlug)).toEqual(["whatsapp", "telegram", "google"]);
    const us = index.bySlug.get("united-states");
    if (us?.kind !== "country") throw new Error("no united-states");
    expect(us.apps.map((a) => a.apiSlug)).toEqual(["whatsapp", "google", "twitter"]);
    expect(us.from).toBe(90);
  });

  it("orders apps popular first then by name, and countries by name", () => {
    expect(index.apps.map((a) => a.apiSlug)).toEqual(["whatsapp", "telegram", "google", "airbnb", "reunionradio", "twitter"]);
    expect(index.countries.map((c) => c.name)).toEqual(["Côte d'Ivoire", "Nigeria", "Réunion", "United Kingdom", "United States"]);
  });

  it("totals countries, apps and stock", () => {
    const stock = catalog.listings.reduce((n, l) => n + l.stock, 0);
    expect(index.totals).toEqual({ countries: 5, apps: 6, stock });
  });

  it("refuses a page address used twice, and an override fixes it", () => {
    const clash: CatalogExport = {
      ...catalog,
      services: [...catalog.services, { slug: "ngapp", name: "Nigeria", popular_rank: null }],
      listings: [...catalog.listings, { service: "ngapp", country: "usa", credits: 10, stock: 1 }],
    };
    expect(() => buildIndex(clash)).toThrow(/nigeria/);
    try {
      buildIndex(clash);
    } catch (e) {
      expect(String(e)).toMatch(/Nigeria/);
      expect(String(e)).toMatch(/app/);
      expect(String(e)).toMatch(/country/);
    }
    const fixed = buildIndex(clash, { "app:ngapp": "nigeria-app" });
    expect(fixed.bySlug.get("nigeria-app")?.kind).toBe("app");
    expect(fixed.bySlug.get("nigeria")?.kind).toBe("country");
  });
});

describe("loadCatalog", () => {
  it("reads the file named by VESMO_CATALOG_FILE", async () => {
    const c = await loadCatalog();
    expect(c.services).toHaveLength(6);
    expect(c.generated_at).toBe("2026-12-16T06:00:00Z");
  });

  it("rejects when the API answers with an error", async () => {
    vi.stubEnv("VESMO_CATALOG_FILE", "");
    vi.stubGlobal("fetch", vi.fn(async () => new Response("oops", { status: 500 })));
    await expect(loadCatalog()).rejects.toThrow(/catalog: /);
  });

  it("rejects a catalog without listings", async () => {
    vi.stubEnv("VESMO_CATALOG_FILE", "");
    vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ services: [] }), { status: 200 })));
    await expect(loadCatalog()).rejects.toThrow(/catalog: /);
  });

  it("says what to do when nothing is for sale yet", async () => {
    vi.stubEnv("VESMO_CATALOG_FILE", "");
    vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ services: [], countries: [], listings: [] }), { status: 200 })));
    await expect(loadCatalog()).rejects.toThrow(/price list is empty.*Credit value/);
  });
});

describe("topApps", () => {
  const index = buildIndex(catalog);

  it("lists popular apps first, then the ones with the most numbers", () => {
    expect(topApps(index.apps, 5).map((a) => a.apiSlug)).toEqual(["whatsapp", "telegram", "google", "twitter", "airbnb"]);
  });

  it("stops at the limit", () => {
    expect(topApps(index.apps, 2).map((a) => a.apiSlug)).toEqual(["whatsapp", "telegram"]);
  });
});
