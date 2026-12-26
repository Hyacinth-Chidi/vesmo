import { beforeEach, describe, expect, it } from "vitest";
import fixture from "@/test/fixtures/catalog.json";
import { mockFetch } from "@/test/mockFetch";
import { buildIndex, type CatalogExport } from "@/lib/catalog";
import { forgetLivePrices, getLivePrices, pricesFrom } from "@/lib/livePrices";

const catalog = fixture as CatalogExport;

beforeEach(() => forgetLivePrices());

describe("pricesFrom", () => {
  it("gives the same lowest prices the build writes into the pages", () => {
    const index = buildIndex(catalog);
    const live = pricesFrom(catalog);
    for (const a of index.apps) {
      expect(live.app(a.apiSlug), a.apiSlug).toBe(a.from);
      expect(live.cheapestCountry(a.apiSlug), a.apiSlug).toBe(a.countries[0].name);
      for (const c of a.countries) expect(live.listing(a.apiSlug, c.apiSlug), `${a.apiSlug}/${c.apiSlug}`).toBe(c.credits);
    }
    for (const k of index.countries) expect(live.country(k.apiSlug), k.apiSlug).toBe(k.from);
  });

  it("knows nothing about an app, country or listing the catalog leaves out", () => {
    const live = pricesFrom(catalog);
    expect(live.app("nope")).toBeUndefined();
    expect(live.country("nope")).toBeUndefined();
    expect(live.listing("whatsapp", "nope")).toBeUndefined();
    expect(live.cheapestCountry("nope")).toBeUndefined();
  });
});

describe("getLivePrices", () => {
  it("asks the server once for every caller on the page", async () => {
    const { calls } = mockFetch({ "GET /v1/catalog/export": { body: catalog } });
    const [a, b] = await Promise.all([getLivePrices(), getLivePrices()]);
    expect(a?.app("whatsapp")).toBe(99);
    expect(b).toBe(a);
    expect(await getLivePrices()).toBe(a);
    expect(calls.filter((c) => c.path === "/v1/catalog/export")).toHaveLength(1);
  });

  it("gives null when the server fails, and asks again next time", async () => {
    const { calls } = mockFetch({
      "GET /v1/catalog/export": ({ call }) => (call === 1 ? { status: 503 } : { body: catalog }),
    });
    expect(await getLivePrices()).toBeNull();
    expect((await getLivePrices())?.country("nigeria")).toBe(99);
    expect(calls).toHaveLength(2);
  });

  it("gives null for an answer that isn't a catalog", async () => {
    mockFetch({ "GET /v1/catalog/export": { body: { listings: "no" } } });
    expect(await getLivePrices()).toBeNull();
  });
});
