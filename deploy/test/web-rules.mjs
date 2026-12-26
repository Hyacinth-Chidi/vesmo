// Checks a running site container (admin or landing) against a stand-in API:
// what it serves, what it passes on, what it refuses, and its headers.
// Usage: node deploy/test/web-rules.mjs <admin|landing> <site URL> <API port>
// The site must have been started with API_UPSTREAM=http://127.0.0.1:<API port>.

import assert from "node:assert/strict";
import { createServer, request } from "node:http";

const [part, site, port] = process.argv.slice(2);
if (!["admin", "landing"].includes(part) || !site || !port) {
  console.error("usage: web-rules.mjs <admin|landing> <site URL> <API port>");
  process.exit(2);
}

// The stand-in API reports what reached it, with the API's own headers.
const api = createServer((req, res) => {
  let size = 0;
  req.on("data", (c) => (size += c.length));
  req.on("end", () => {
    res.writeHead(200, { "Content-Type": "application/json", "X-Frame-Options": "DENY", "X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer" });
    res.end(JSON.stringify({ api: true, method: req.method, url: req.url, host: req.headers.host, ip: req.headers["x-real-ip"], size }));
  });
});
await new Promise((ok, no) => api.once("error", no).listen(Number(port), "127.0.0.1", ok));

const HOST = `${part}.example.com`;
function ask(method, path, { body, headers } = {}) {
  return new Promise((ok, no) => {
    const u = new URL(site);
    const req = request({ host: u.hostname, port: u.port || 80, method, path, headers: { Host: HOST, "X-Real-IP": "203.0.113.9", ...headers, ...(body ? { "Content-Length": body.length } : {}) } }, (res) => {
      const parts = [];
      res.on("data", (c) => parts.push(c));
      res.on("end", () => ok({ status: res.statusCode, headers: res.headers, text: Buffer.concat(parts).toString() }));
    });
    req.on("error", no);
    req.end(body);
  });
}

const checks = [];
const check = (name, fn) => checks.push([name, fn]);
const secure = (r, referrer) => {
  assert.equal(r.headers["x-frame-options"], "DENY");
  assert.equal(r.headers["x-content-type-options"], "nosniff");
  assert.equal(r.headers["referrer-policy"], referrer);
  assert.match(r.headers["content-security-policy"] ?? "", /default-src 'self'/);
};
const reached = (r) => {
  assert.equal(r.status, 200);
  const got = JSON.parse(r.text);
  assert.equal(got.api, true);
  return got;
};
const kb = (n) => Buffer.alloc(n * 1024, "x");
const refused = (r) => {
  assert.doesNotMatch(r.text, /"api":true/);
  assert.ok(r.status >= 400, `status ${r.status}`);
};

const referrer = part === "admin" ? "no-referrer" : "strict-origin-when-cross-origin";
const folder = part === "admin" ? "/login" : "/terms";

check("the front page has every security header", async () => {
  const r = await ask("GET", "/");
  assert.equal(r.status, 200);
  assert.match(r.headers["content-type"], /text\/html/);
  assert.equal(r.headers["cache-control"], part === "admin" ? "no-store" : "public, max-age=300");
  secure(r, referrer);
});
check("a missing slash redirects without naming the container", async () => {
  const r = await ask("GET", folder);
  assert.equal(r.status, 301);
  assert.equal(r.headers.location, `${folder}/`);
});
check("an unknown page is a real 404, not a 200", async () => {
  const r = await ask("GET", "/no-such-page");
  assert.equal(r.status, 404);
  assert.match(r.headers["content-type"], /text\/html/);
  secure(r, referrer);
});
check("hashed files are cached for a year, and compressed", async () => {
  const js = (await ask("GET", "/")).text.match(/\/_next\/static\/[^"]+\.js/)[0];
  const r = await ask("GET", js, { headers: { "Accept-Encoding": "gzip" } });
  assert.equal(r.status, 200);
  assert.equal(r.headers["cache-control"], "public, max-age=31536000, immutable");
  assert.equal(r.headers["content-encoding"], "gzip");
});

const route = part === "admin" ? "/admin/v1/orders?q=a%20b" : "/v1/orders?q=a%20b";
check("the API gets the path, host and customer address", async () => {
  const r = await ask("GET", route);
  const got = reached(r);
  assert.deepEqual([got.url, got.host, got.ip], [route, HOST, "203.0.113.9"]);
  secure(r, referrer); // once each: the API's own copies are dropped
});

if (part === "landing") {
  check("signed-in pages are never stored", async () => {
    const r = await ask("GET", "/wallet/");
    assert.equal(r.status, 200);
    assert.equal(r.headers["cache-control"], "no-store");
    secure(r, referrer);
  });
  check("webhooks and the admin API are not on this name", async () => {
    for (const p of ["/v1/webhooks/korapay", "/v1/webhooks/play", "/admin/v1/login"]) {
      const r = await ask("POST", p, { body: kb(1) });
      assert.equal(r.status, 404, p);
      refused(r);
    }
  });
  check("large requests are refused", async () => {
    assert.equal(reached(await ask("POST", "/v1/support/threads", { body: kb(60) })).size, 60 * 1024);
    assert.equal((await ask("POST", "/v1/support/threads", { body: kb(70) })).status, 413);
  });
  check("the public price list is compressed, other API replies are not", async () => {
    const gzip = { headers: { "Accept-Encoding": "gzip" } };
    const list = await ask("GET", "/v1/catalog/export", gzip);
    assert.equal(list.status, 200);
    assert.equal(list.headers["content-encoding"], "gzip");
    const orders = await ask("GET", "/v1/orders", gzip);
    assert.equal(orders.status, 200);
    assert.equal(orders.headers["content-encoding"], undefined);
  });
} else {
  check("logo uploads fit, larger requests are refused", async () => {
    assert.equal(reached(await ask("PUT", "/admin/v1/services/x/logo", { body: kb(256) })).size, 256 * 1024);
    assert.equal((await ask("PUT", "/admin/v1/services/x/logo", { body: kb(310) })).status, 413);
  });
  check("logos can be read but not written here", async () => {
    reached(await ask("GET", "/v1/logos/whatsapp"));
    assert.equal((await ask("POST", "/v1/logos/whatsapp", { body: kb(1) })).status, 403);
  });
  check("customer routes are not on this name", async () => {
    assert.doesNotMatch((await ask("GET", "/v1/packs")).text, /"api":true/);
  });
}

check("the site stays up while the API is down", async () => {
  await new Promise((ok) => { api.close(ok); api.closeAllConnections(); });
  assert.equal((await ask("GET", route)).status, 502);
  assert.equal((await ask("GET", "/")).status, 200);
});

let failed = 0;
for (const [name, fn] of checks) {
  try {
    await fn();
    console.log(`ok    ${name}`);
  } catch (err) {
    failed++;
    console.log(`FAIL  ${name}\n      ${String(err.message).split("\n").join("\n      ")}`);
  }
}
api.close();
api.closeAllConnections();
console.log(`${checks.length - failed} passed, ${failed} failed`);
process.exit(failed ? 1 : 0);
