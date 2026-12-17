import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, renderHook, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { mockFetch } from "@/test/mockFetch";
import { setAccessToken } from "@/lib/client";
import { usePolledOrder } from "@/lib/orders";
import { NumbersView } from "@/components/app/NumbersView";
import { order, renderSignedIn, signedInRoutes } from "./testkit";

const push = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, replace: push, prefetch: vi.fn() }) }));

function setVisibility(state: "visible" | "hidden") {
  Object.defineProperty(document, "visibilityState", { configurable: true, get: () => state });
  document.dispatchEvent(new Event("visibilitychange"));
}

beforeEach(() => {
  push.mockReset();
  setAccessToken(null);
  localStorage.clear();
  sessionStorage.clear();
  delete document.documentElement.dataset.session;
  window.history.replaceState(null, "", "/numbers/");
  setVisibility("visible");
});

afterEach(() => {
  vi.useRealTimers();
});

describe("usePolledOrder", () => {
  it("polls every 3 s while visible and every 15 s while hidden, and stops when the order finishes", async () => {
    vi.useFakeTimers();
    setAccessToken("t1");
    const m = mockFetch({
      "GET /v1/orders/o1": ({ call }) => ({ body: order(call >= 4 ? { status: "COMPLETED", can_cancel: false } : {}) }),
    });
    const polls = () => m.calls.filter((c) => c.path === "/v1/orders/o1").length;
    const { result } = renderHook(() => usePolledOrder("o1"));

    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(polls()).toBe(1);
    await act(() => vi.advanceTimersByTimeAsync(3000));
    expect(polls()).toBe(2);

    setVisibility("hidden");
    await act(() => vi.advanceTimersByTimeAsync(3000));
    expect(polls()).toBe(2);
    await act(() => vi.advanceTimersByTimeAsync(12000));
    expect(polls()).toBe(3);

    // Coming back to the tab checks at once; the order has finished, so polling stops.
    setVisibility("visible");
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(polls()).toBe(4);
    expect(result.current.order?.status).toBe("COMPLETED");
    await act(() => vi.advanceTimersByTimeAsync(60000));
    expect(polls()).toBe(4);
  });
});

describe("NumbersView", () => {
  it("the code appears on the SIM card when it arrives", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    mockFetch({
      ...signedInRoutes,
      "GET /v1/orders": () => ({ body: { orders: [order()] } }),
      "GET /v1/orders/o1": () => ({
        body: order({ can_cancel: false, sms: [{ sender: "Telegram", text: "Telegram code: 482913", code: "482913", received_at: "2026-12-16T09:02:00Z" }] }),
      }),
    });
    renderSignedIn(<NumbersView />);

    const card = await screen.findByRole("group", { name: /Telegram number/ });
    expect(within(card).getByText("+44 7700 900412")).toBeInTheDocument();
    expect(within(card).getByText("Waiting for the code")).toBeInTheDocument();
    expect(screen.getByText("Use this number in Telegram. The code appears here the moment it arrives.")).toBeInTheDocument();

    await act(() => vi.advanceTimersByTimeAsync(3000));
    await waitFor(() => expect(within(card).getByText("482 913")).toBeInTheDocument());
    expect(within(card).getByText("Your Telegram code")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Copy code" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Done" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Cancel and refund" })).not.toBeInTheDocument();
  });

  it("Cancel and refund posts cancel and updates the card", async () => {
    let cancelled = false;
    const refunded = order({ status: "REFUNDED", can_cancel: false });
    const m = mockFetch({
      ...signedInRoutes,
      "GET /v1/orders": ({ query }) => ({
        body: { orders: cancelled ? (query.get("active") === "1" ? [] : [refunded]) : [order()] },
      }),
      "POST /v1/orders/o1/cancel": () => {
        cancelled = true;
        return { body: refunded };
      },
    });
    renderSignedIn(<NumbersView />);

    await screen.findByRole("group", { name: /Telegram number/ });
    await userEvent.click(screen.getByRole("button", { name: "Cancel and refund" }));
    expect(screen.getByText("Cancel this number? Your V 120 come back.")).toBeInTheDocument();
    expect(m.last("POST /v1/orders/o1/cancel")).toBeUndefined();
    await userEvent.click(screen.getByRole("button", { name: "Yes, cancel" }));

    await waitFor(() => expect(screen.queryByRole("group", { name: /Telegram number/ })).not.toBeInTheDocument());
    expect(m.last("POST /v1/orders/o1/cancel")).toBeDefined();
    expect(await screen.findByText("Number cancelled. V 120 are back in your balance.")).toBeInTheDocument();
    const row = screen.getByText("+44 7700 900412").closest("li") as HTMLElement;
    expect(within(row).getByText("Refunded")).toBeInTheDocument();
  });

  it("earlier numbers show their codes with Done or Refunded", async () => {
    mockFetch({
      ...signedInRoutes,
      "GET /v1/orders": ({ query }) => ({
        body: {
          orders: query.get("active") === "1" ? [] : [
            order({ id: "o2", service: "whatsapp", country: "nigeria", phone: "+2348035550192", status: "COMPLETED", can_cancel: false,
              sms: [{ sender: "WhatsApp", text: "Your WhatsApp code 551-204", code: "551204", received_at: "2026-12-16T08:00:00Z" }] }),
            order({ id: "o3", service: "google", country: "usa", phone: "+14155550144", status: "FAILED", can_cancel: false }),
          ],
        },
      }),
    });
    renderSignedIn(<NumbersView />);

    const done = (await screen.findByText("+234 8035 550192")).closest("li") as HTMLElement;
    expect(within(done).getByText("WhatsApp")).toBeInTheDocument();
    expect(within(done).getByText("551 204")).toBeInTheDocument();
    expect(within(done).getByText("Done")).toBeInTheDocument();
    const failed = screen.getByText("+1 415 555 0144").closest("li") as HTMLElement;
    expect(within(failed).getByText("No code came")).toBeInTheDocument();
    expect(within(failed).getByText("Refunded")).toBeInTheDocument();
    // No active number: the SIM card still shows, empty.
    const card = screen.getByRole("group", { name: "No active number" });
    expect(card).toHaveClass("simcard");
    expect(within(card).getByText("No active number")).toBeInTheDocument();
    expect(within(card).getByText("Pick an app to get one")).toBeInTheDocument();
    expect(within(card).getByText("Your code shows up here")).toBeInTheDocument();
  });
});
