import { describe, expect, it } from "vitest";
import fixture from "@/test/fixtures/catalog.json";
import { buildIndex, type CatalogExport } from "@/lib/catalog";
import { dynamic, GET } from "./route";

describe("/apps.json", () => {
  it("is written once at build time", () => {
    expect(dynamic).toBe("force-static");
  });

  it("lists every app for the buy panel's All apps view, popular first, with only what a row needs", async () => {
    const index = buildIndex(fixture as CatalogExport);
    const body = await (await GET()).json();
    expect(body.apps).toEqual(index.apps.map((a) => ({ slug: a.apiSlug, name: a.name, from: a.from })));
    expect(body.apps).toHaveLength(6);
    expect(body.apps[0]).toEqual({ slug: "whatsapp", name: "WhatsApp", from: 99 });
  });
});
