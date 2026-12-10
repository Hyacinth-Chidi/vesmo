import { beforeAll, describe, expect, it } from "vitest";
import { execSync } from "node:child_process";
import { existsSync, readdirSync, statSync } from "node:fs";
import { join } from "node:path";

const out = join(process.cwd(), "out");

function dirs(p: string): string[] {
  return readdirSync(p).flatMap((n) => {
    const f = join(p, n);
    return statSync(f).isDirectory() ? [f, ...dirs(f)] : [];
  });
}

describe("static export", () => {
  beforeAll(() => {
    execSync("npm run build", { stdio: "ignore", env: { ...process.env, NODE_ENV: "production" } });
  }, 240_000);

  it("writes every page as plain HTML", () => {
    for (const page of ["index.html", "login/index.html", "orders/index.html", "orders/view/index.html", "customers/view/index.html",
      "payments/view/index.html", "pricing/index.html", "packs/index.html", "review/index.html", "settings/index.html", "audit/index.html"]) {
      expect(existsSync(join(out, page)), page).toBe(true);
    }
  });

  it("has no dynamic route folders", () => {
    expect(dirs(out).filter((d) => /[[\]]/.test(d))).toEqual([]);
  });
});
