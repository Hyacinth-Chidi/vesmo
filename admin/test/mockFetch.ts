import { vi } from "vitest";

export type Call = { method: string; path: string; query: URLSearchParams; body: unknown; raw: unknown; headers: Headers };
type Reply = { status?: number; body?: unknown };
type Handler = (req: { body: unknown; query: URLSearchParams; call: number }) => Reply | Promise<Reply>;

/** mockFetch({"GET /admin/v1/orders": () => ({body: {orders: []}})}) stubs fetch; unknown routes answer 404. */
export function mockFetch(routes: Record<string, Handler | Reply>) {
  const calls: Call[] = [];
  const counts: Record<string, number> = {};
  const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(String(input), "http://admin.test");
    const method = (init?.method ?? "GET").toUpperCase();
    const body = typeof init?.body === "string" ? JSON.parse(init.body) : undefined;
    const call: Call = { method, path: url.pathname, query: url.searchParams, body, raw: init?.body, headers: new Headers(init?.headers) };
    calls.push(call);
    const key = `${method} ${url.pathname}`;
    counts[key] = (counts[key] ?? 0) + 1;
    const h = routes[key];
    const reply: Reply = h === undefined
      ? { status: 404, body: { error: { code: "not_found", message: "Not found." } } }
      : typeof h === "function" ? await h({ body, query: url.searchParams, call: counts[key] }) : h;
    return new Response(reply.body === undefined ? null : JSON.stringify(reply.body), {
      status: reply.status ?? 200,
      headers: { "Content-Type": "application/json" },
    });
  });
  vi.stubGlobal("fetch", fetchMock);
  return { calls, fetchMock, last: (key: string) => [...calls].reverse().find((c) => `${c.method} ${c.path}` === key) };
}
