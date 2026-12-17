import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { checkBuild } from "./check-build.mjs";

let out: string;

function page(path: string, html: string) {
  const dir = join(out, ...path.split("/").filter(Boolean));
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, "index.html"), html);
}

const good = (path: string) =>
  `<html><head><title>T</title><link rel="canonical" href="https://vesmo.techfamz.com${path}"/></head><body><h1>One</h1></body></html>`;

function sitemap(paths: string[]) {
  writeFileSync(
    join(out, "sitemap.xml"),
    `<?xml version="1.0" encoding="UTF-8"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` +
      paths.map((p) => `<url><loc>https://vesmo.techfamz.com${p}</loc></url>`).join("") +
      `</urlset>`,
  );
}

beforeEach(() => {
  out = mkdtempSync(join(tmpdir(), "vesmo-out-"));
  page("/", good("/"));
  page("/virtual-number/whatsapp/", good("/virtual-number/whatsapp/"));
  // Signed-in pages and the not-found page say noindex and don't count.
  page("/wallet/", `<html><head><meta name="robots" content="noindex"/><title>Wallet</title></head><body></body></html>`);
  page("/404/", `<html><head><meta name="robots" content="noindex"/><title>404</title></head><body><h1>404</h1></body></html>`);
});

afterEach(() => rmSync(out, { recursive: true, force: true }));

describe("checkBuild", () => {
  it("a clean folder has no problems", () => {
    sitemap(["/", "/virtual-number/whatsapp/"]);
    expect(checkBuild(out)).toEqual([]);
  });

  it("a page with two H1s is reported", () => {
    page("/terms/", `<html><head><title>T</title><link rel="canonical" href="/terms/"/></head><body><h1>A</h1><h1>B</h1></body></html>`);
    sitemap(["/", "/virtual-number/whatsapp/", "/terms/"]);
    expect(checkBuild(out)).toEqual(["/terms/: 2 <h1> elements (want 1)"]);
  });

  it("a page without a title or canonical is reported", () => {
    page("/privacy/", `<html><head></head><body><h1>P</h1></body></html>`);
    sitemap(["/", "/virtual-number/whatsapp/", "/privacy/"]);
    expect(checkBuild(out)).toEqual(["/privacy/: no <title>", "/privacy/: no canonical link"]);
  });

  it("a page missing from the sitemap is reported, and so is a sitemap entry with no page", () => {
    sitemap(["/", "/virtual-number/telegram/"]);
    expect(checkBuild(out)).toEqual([
      "/virtual-number/whatsapp/: built but not in the sitemap",
      "/virtual-number/telegram/: in the sitemap but not built",
    ]);
  });

  it("a missing sitemap is reported", () => {
    expect(checkBuild(out)).toEqual(["sitemap.xml is missing"]);
  });
});
