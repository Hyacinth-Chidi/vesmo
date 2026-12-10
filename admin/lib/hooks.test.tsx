import { describe, expect, it } from "vitest";
import { act, renderHook, waitFor } from "@testing-library/react";
import { useApi, usePaged } from "./hooks";
import { mockFetch } from "@/test/mockFetch";
import { setSession } from "./session";

describe("useApi", () => {
  it("useApiKeepsDataOnError", async () => {
    setSession({ token: "t1", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
    mockFetch({
      "GET /admin/v1/dashboard": ({ call }) =>
        call === 1 ? { body: { cash_in_kobo: 5 } } : { status: 502, body: { error: { code: "provider_error", message: "5SIM is not answering." } } },
    });
    const { result } = renderHook(() => useApi<{ cash_in_kobo: number }>("/dashboard"));
    await waitFor(() => expect(result.current.data?.cash_in_kobo).toBe(5));
    act(() => result.current.reload());
    await waitFor(() => expect(result.current.error?.message).toBe("5SIM is not answering."));
    expect(result.current.data?.cash_in_kobo).toBe(5);
    expect(result.current.loading).toBe(false);
  });

  it("stays idle for a null path", () => {
    const m = mockFetch({});
    const { result } = renderHook(() => useApi<unknown>(null));
    expect(result.current.loading).toBe(false);
    expect(m.calls).toHaveLength(0);
  });
});

describe("usePaged", () => {
  it("usePagedLoadsMore", async () => {
    setSession({ token: "t1", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
    const m = mockFetch({
      "GET /admin/v1/orders": ({ query }) => {
        const before = Number(query.get("before") ?? 0);
        const ids = before === 0 ? Array.from({ length: 50 }, (_, i) => 100 - i) : [50, 49, 48];
        return { body: { orders: ids.map((id) => ({ id })) } };
      },
    });
    const { result } = renderHook(() => usePaged<{ id: number }>("/orders?review=1", "orders"));
    await waitFor(() => expect(result.current.items).toHaveLength(50));
    expect(result.current.hasMore).toBe(true);
    expect(m.calls[0].query.get("review")).toBe("1");
    expect(m.calls[0].query.get("limit")).toBe("50");
    act(() => result.current.loadMore());
    await waitFor(() => expect(result.current.items).toHaveLength(53));
    const last = m.calls[m.calls.length - 1];
    expect(last.query.get("before")).toBe("51");
    expect(last.query.get("review")).toBe("1");
    expect(result.current.hasMore).toBe(false);
  });

  it("resets when the path changes", async () => {
    setSession({ token: "t1", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
    mockFetch({
      "GET /admin/v1/orders": ({ query }) => ({ body: { orders: query.get("status") === "ACTIVE" ? [{ id: 7 }] : [{ id: 1 }, { id: 2 }] } }),
    });
    const { result, rerender } = renderHook(({ p }) => usePaged<{ id: number }>(p, "orders"), { initialProps: { p: "/orders" } });
    await waitFor(() => expect(result.current.items).toHaveLength(2));
    rerender({ p: "/orders?status=ACTIVE" });
    await waitFor(() => expect(result.current.items.map((i) => i.id)).toEqual([7]));
  });
});

describe("useApi path changes", () => {
  it("does not show the previous path's data while the new one loads", async () => {
    setSession({ token: "t1", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
    let release!: () => void;
    const gate = new Promise<void>((r) => (release = r));
    mockFetch({
      "GET /admin/v1/orders/1": { body: { id: 1 } },
      "GET /admin/v1/orders/2": async () => { await gate; return { body: { id: 2 } }; },
    });
    const { result, rerender } = renderHook(({ p }) => useApi<{ id: number }>(p), { initialProps: { p: "/orders/1" } });
    await waitFor(() => expect(result.current.data?.id).toBe(1));
    rerender({ p: "/orders/2" });
    expect(result.current.data).toBeUndefined();
    expect(result.current.loading).toBe(true);
    release();
    await waitFor(() => expect(result.current.data?.id).toBe(2));
  });
});
