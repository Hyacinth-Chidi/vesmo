import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { mockFetch } from "@/test/mockFetch";
import { api, hasHint, onSignedOut, refreshSession, setAccessToken, setHint } from "@/lib/client";

const signedIn = (token: string) => ({ body: { access_token: token, access_expires_at: "2026-12-16T12:00:00Z" } });

beforeEach(() => {
  setAccessToken(null);
  localStorage.clear();
  sessionStorage.clear();
  delete document.documentElement.dataset.session;
});

afterEach(() => {
  Reflect.deleteProperty(navigator, "locks");
});

describe("refreshSession", () => {
  it("refresh sends the web header and same-origin credentials with an empty body", async () => {
    const m = mockFetch({ "POST /v1/auth/refresh": signedIn("tok-1") });
    const r = await refreshSession();
    expect(r?.access_token).toBe("tok-1");
    const call = m.last("POST /v1/auth/refresh")!;
    expect(call.headers.get("X-Vesmo-Client")).toBe("web");
    expect(call.headers.get("Content-Type")).toBe("application/json");
    expect(call.body).toEqual({});
    expect(m.fetchMock.mock.calls[0][1]?.credentials).toBe("same-origin");
  });

  it("two refreshSession calls at once make one request", async () => {
    const m = mockFetch({ "POST /v1/auth/refresh": signedIn("tok-1") });
    const [a, b] = await Promise.all([refreshSession(), refreshSession()]);
    expect(a?.access_token).toBe("tok-1");
    expect(b?.access_token).toBe("tok-1");
    expect(m.calls.filter((c) => c.path === "/v1/auth/refresh")).toHaveLength(1);
  });

  it("refresh runs inside navigator.locks when available", async () => {
    mockFetch({ "POST /v1/auth/refresh": signedIn("tok-1") });
    const request = vi.fn((_name: string, cb: () => Promise<unknown>) => cb());
    Object.defineProperty(navigator, "locks", { configurable: true, value: { request } });
    await refreshSession();
    expect(request).toHaveBeenCalledTimes(1);
    expect(request.mock.calls[0][0]).toBe("vesmo-refresh");
  });

  it("a refused refresh clears the hint and returns null", async () => {
    setHint(true);
    mockFetch({ "POST /v1/auth/refresh": { status: 401, body: { error: { code: "unauthorized", message: "Please sign in again." } } } });
    expect(await refreshSession()).toBeNull();
    expect(hasHint()).toBe(false);
    expect(document.documentElement.dataset.session).toBeUndefined();
  });

  it("a network failure throws with status 0", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => { throw new TypeError("offline"); }));
    await expect(refreshSession()).rejects.toMatchObject({ status: 0 });
  });

  it("a refresh that hangs gives up after 15 seconds, so other tabs aren't kept waiting", async () => {
    vi.useFakeTimers();
    try {
      setHint(true);
      // Never answers; only an abort ends it.
      const hang = vi.fn(
        (_: RequestInfo | URL, init?: RequestInit) =>
          new Promise<Response>((_resolve, reject) => {
            init?.signal?.addEventListener("abort", () => reject(new DOMException("aborted", "AbortError")));
          }),
      );
      vi.stubGlobal("fetch", hang);
      const first = refreshSession();
      const settled = expect(first).rejects.toMatchObject({ status: 0, code: "network" });
      await vi.advanceTimersByTimeAsync(15_000);
      await settled;
      expect(hasHint()).toBe(true);

      // The lock is free again: the next refresh makes its own request.
      mockFetch({ "POST /v1/auth/refresh": signedIn("t2") });
      await expect(refreshSession()).resolves.toMatchObject({ access_token: "t2" });
    } finally {
      vi.useRealTimers();
    }
  });
});

describe("api", () => {
  it("api retries once after a 401 with the refreshed token", async () => {
    setAccessToken("old");
    const m = mockFetch({
      "GET /v1/me": ({ call }) => (call === 1
        ? { status: 401, body: { error: { code: "unauthorized", message: "Please sign in again." } } }
        : { body: { id: "u1" } }),
      "POST /v1/auth/refresh": signedIn("new"),
    });
    const me = await api<{ id: string }>("/v1/me");
    expect(me.id).toBe("u1");
    const meCalls = m.calls.filter((c) => c.path === "/v1/me");
    expect(meCalls).toHaveLength(2);
    expect(meCalls[0].headers.get("Authorization")).toBe("Bearer old");
    expect(meCalls[1].headers.get("Authorization")).toBe("Bearer new");
    expect(meCalls[1].headers.get("X-Vesmo-Client")).toBe("web");
  });

  it("api signs out when refresh fails", async () => {
    setAccessToken("old");
    setHint(true);
    const unauthorized = { status: 401, body: { error: { code: "unauthorized", message: "Please sign in again." } } };
    mockFetch({ "GET /v1/me": unauthorized, "POST /v1/auth/refresh": unauthorized });
    const listener = vi.fn();
    const off = onSignedOut(listener);
    await expect(api("/v1/me")).rejects.toMatchObject({ status: 401 });
    off();
    expect(listener).toHaveBeenCalledTimes(1);
    expect(hasHint()).toBe(false);
  });

  it("api turns error bodies into ApiError with code and extras", async () => {
    setAccessToken("t");
    mockFetch({ "POST /v1/orders": { status: 409, body: { error: { code: "price_changed", message: "Price changed.", current_credits: 120 } } } });
    await expect(api("/v1/orders", { method: "POST", body: { a: 1 } })).rejects.toMatchObject({
      status: 409, code: "price_changed", message: "Price changed.", extra: { current_credits: 120 },
    });
  });

  it("the access token is never written to storage", async () => {
    mockFetch({ "POST /v1/auth/refresh": signedIn("secret-token-xyz") });
    await refreshSession();
    setHint(true);
    const stored = [
      ...Object.keys(localStorage).map((k) => localStorage.getItem(k) ?? ""),
      ...Object.keys(sessionStorage).map((k) => sessionStorage.getItem(k) ?? ""),
    ];
    expect(stored.some((v) => v.includes("secret-token-xyz"))).toBe(false);
  });
});
