// Serves the exported site (out/) like nginx will: static files with
// try_files semantics, plus proxying of every customer route under /v1/ to
// the local backend (webhooks and /admin/ answer 404, as on the server).
// For checking a build before deploying:
//   npm run build && node scripts/serve.mjs   (http://localhost:3300)
import http from "node:http";
import { readFile, stat } from "node:fs/promises";
import { extname, join, normalize } from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../out/", import.meta.url));
const api = new URL(process.env.VESMO_API ?? "http://127.0.0.1:8080");
const port = Number(process.env.PORT ?? 3300);
const types = { ".html": "text/html; charset=utf-8", ".js": "text/javascript", ".css": "text/css", ".txt": "text/plain",
  ".ttf": "font/ttf", ".svg": "image/svg+xml", ".png": "image/png", ".ico": "image/x-icon", ".json": "application/json" };
const hidden = /^\/(v1\/webhooks|admin)\//;

async function file(p) {
  try {
    const s = await stat(p);
    return s.isFile() ? p : null;
  } catch {
    return null;
  }
}

http.createServer(async (req, res) => {
  const url = new URL(req.url, "http://x");
  if (hidden.test(url.pathname)) return res.writeHead(404).end();
  if (url.pathname.startsWith("/v1/")) {
    const up = http.request(
      { host: api.hostname, port: api.port, method: req.method, path: url.pathname + url.search,
        headers: { ...req.headers, "x-real-ip": "127.0.0.1" } },
      (r) => { res.writeHead(r.statusCode ?? 502, r.headers); r.pipe(res); });
    up.on("error", () => res.writeHead(502).end());
    return req.pipe(up);
  }
  const rel = normalize(decodeURIComponent(url.pathname)).replace(/^[/\\]+/, "");
  if (rel.startsWith("..")) return res.writeHead(400).end();
  const base = join(root, rel);
  const hit = (await file(base)) ?? (await file(join(base, "index.html"))) ?? (await file(base + ".html"));
  const path = hit ?? join(root, "404.html");
  res.writeHead(hit ? 200 : 404, { "content-type": types[extname(path)] ?? "application/octet-stream" });
  res.end(await readFile(path));
}).listen(port, () => console.log(`serving ${root} on http://localhost:${port}`));
