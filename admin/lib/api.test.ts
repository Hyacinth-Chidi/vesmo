import { describe, expect, it, vi } from "vitest";
import { api, ApiError, nav } from "./api";
import { getSession, setSession } from "./session";
import { mockFetch } from "@/test/mockFetch";

const future = new Date(Date.now() + 3600_000).toISOString();

describe("api client", () => {
  it("apiClientSendsTokenAndParses", async () => {
    setSession({ token: "t1", expiresAt: future });
    const m = mockFetch({ "GET /admin/v1/orders": { body: { orders: [{ id: 1 }] } } });
    const got = await api<{ orders: { id: number }[] }>("/orders?review=1");
    expect(got.orders[0].id).toBe(1);
    const c = m.calls[0];
    expect(c.path).toBe("/admin/v1/orders");
    expect(c.query.get("review")).toBe("1");
    expect(c.headers.get("Authorization")).toBe("Bearer t1");
  });

  it("sends JSON bodies", async () => {
    setSession({ token: "t1", expiresAt: future });
    const m = mockFetch({ "POST /admin/v1/orders/5/refund": { body: { ok: true } } });
    await api("/orders/5/refund", { method: "POST", body: { reason: "spam" } });
    expect(m.calls[0].body).toEqual({ reason: "spam" });
    expect(m.calls[0].headers.get("Content-Type")).toBe("application/json");
  });

  it("apiClientSignsOutOn401", async () => {
    setSession({ token: "t1", expiresAt: future });
    window.history.pushState({}, "", "/payments?status=pending");
    const assign = vi.spyOn(nav, "assign").mockImplementation(() => {});
    mockFetch({ "GET /admin/v1/payments": { status: 401, body: { error: { code: "unauthorized", message: "Please sign in again." } } } });
    const err = (await api("/payments").catch((e) => e)) as ApiError;
    expect(err).toBeInstanceOf(ApiError);
    expect(err.status).toBe(401);
    expect(getSession()).toBeNull();
    expect(assign).toHaveBeenCalledWith("/login?next=%2Fpayments%3Fstatus%3Dpending");
  });

  it("does not redirect when the login call itself answers 401", async () => {
    const assign = vi.spyOn(nav, "assign").mockImplementation(() => {});
    mockFetch({ "POST /admin/v1/login": { status: 401, body: { error: { code: "bad_login", message: "Wrong email, password or code." } } } });
    const err = (await api("/login", { method: "POST", body: {} }).catch((e) => e)) as ApiError;
    expect(err.code).toBe("bad_login");
    expect(assign).not.toHaveBeenCalled();
  });

  it("apiClientErrorMessage", async () => {
    setSession({ token: "t1", expiresAt: future });
    mockFetch({ "POST /admin/v1/orders/5/refund": { status: 409, body: { error: { code: "not_active", message: "That isn't possible for this order now." } } } });
    const err = (await api("/orders/5/refund", { method: "POST", body: { reason: "x" } }).catch((e) => e)) as ApiError;
    expect(err).toMatchObject({ status: 409, code: "not_active", message: "That isn't possible for this order now." });

    vi.stubGlobal("fetch", vi.fn(async () => { throw new TypeError("Failed to fetch"); }));
    const net = (await api("/orders").catch((e) => e)) as ApiError;
    expect(net.message).toBe("Could not reach the server. Check your connection and try again.");
    expect(net.status).toBe(0);
  });

  it("treats an expired session as signed out", () => {
    setSession({ token: "t1", expiresAt: new Date(Date.now() - 1000).toISOString() });
    expect(getSession()).toBeNull();
  });
});
