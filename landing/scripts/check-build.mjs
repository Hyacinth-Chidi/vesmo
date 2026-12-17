// Checks the exported site before it ships: every public page has one <h1>,
// a <title> and a canonical link, and the sitemap lists exactly the public
// pages. Pages that say "noindex" (signed-in pages, the 404) don't count.
// Usage: node scripts/check-build.mjs [outDir]  (default: out)

import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";

const SITE = "https://vesmo.techfamz.com";

/** Every index.html under dir, as site paths ("/", "/terms/"). */
function pages(dir, root = dir) {
  const found = [];
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    const p = join(dir, e.name);
    if (e.isDirectory()) found.push(...pages(p, root));
    else if (e.name === "index.html") {
      const rel = relative(root, dir).split(sep).filter(Boolean).join("/");
      found.push({ path: rel ? `/${rel}/` : "/", file: p });
    }
  }
  return found;
}

const noindex = (html) => /<meta[^>]+name="robots"[^>]+content="[^"]*noindex/i.test(html);

/** The problems with the build in outDir, in a stable order; empty when it's good. */
export function checkBuild(outDir) {
  const problems = [];
  const indexed = [];
  for (const { path, file } of pages(outDir).sort((a, b) => a.path.localeCompare(b.path))) {
    const html = readFileSync(file, "utf8");
    if (noindex(html)) continue;
    indexed.push(path);
    const h1s = (html.match(/<h1[\s>]/g) ?? []).length;
    if (h1s !== 1) problems.push(`${path}: ${h1s} <h1> elements (want 1)`);
    if (!/<title>[^<]+<\/title>/.test(html)) problems.push(`${path}: no <title>`);
    if (!/<link[^>]+rel="canonical"/.test(html)) problems.push(`${path}: no canonical link`);
  }

  const map = join(outDir, "sitemap.xml");
  if (!existsSync(map)) return [...problems, "sitemap.xml is missing"];
  const listed = [...readFileSync(map, "utf8").matchAll(/<loc>([^<]+)<\/loc>/g)].map((m) => m[1].replace(SITE, ""));
  for (const p of indexed) if (!listed.includes(p)) problems.push(`${p}: built but not in the sitemap`);
  for (const p of listed) if (!indexed.includes(p)) problems.push(`${p}: in the sitemap but not built`);
  return problems;
}

if (process.argv[1] && fileURLToPath(import.meta.url) === process.argv[1]) {
  const problems = checkBuild(process.argv[2] ?? "out");
  for (const p of problems) console.error(p);
  process.exit(problems.length ? 1 : 0);
}
