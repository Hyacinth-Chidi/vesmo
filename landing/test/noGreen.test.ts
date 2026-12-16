import { readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { expect, it } from "vitest";

// The owner's rule: no green anywhere in the interface (success is black and white).
function files(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name);
    return statSync(p).isDirectory() ? files(p) : /\.(tsx?|css)$/.test(name) ? [p] : [];
  });
}

it("no component or page uses green", () => {
  const offenders = [...files("components"), ...files("app")].filter((f) => {
    const text = readFileSync(f, "utf8")
      .split("\n")
      .filter((line) => !/^\s*--green:/.test(line)) // the variable's own definition
      .join("\n");
    return /var\(--green\)|#3dd68c/i.test(text);
  });
  expect(offenders).toEqual([]);
});
