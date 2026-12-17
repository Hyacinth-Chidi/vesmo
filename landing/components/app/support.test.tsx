import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { mockFetch } from "@/test/mockFetch";
import { setAccessToken } from "@/lib/client";
import { SupportView } from "@/components/app/SupportView";
import { order, renderSignedIn, signedInRoutes } from "./testkit";

const push = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, replace: push, prefetch: vi.fn() }) }));

const asked = { id: 1, author: "customer", body: "I waited the whole time and Google never sent the code.", at: "2026-12-16T09:05:00Z" };
const answered = { id: 2, author: "support", body: "Sorry about that. Your V 38 is already back in your wallet.", at: "2026-12-16T09:20:00Z" };

const t1 = {
  id: "t1",
  topic: "number",
  status: "answered",
  order: { id: "o2", service: "google", country: "usa", status: "REFUNDED" },
  unread: true,
  last_message: answered,
  created_at: "2026-12-16T09:05:00Z",
  updated_at: "2026-12-16T09:20:00Z",
};
const t2 = {
  id: "t2",
  topic: "payment",
  status: "open",
  order: null,
  unread: false,
  last_message: { id: 5, author: "customer", body: "My top up hasn't shown.", at: "2026-12-02T10:00:00Z" },
  created_at: "2026-12-02T10:00:00Z",
  updated_at: "2026-12-02T10:00:00Z",
};

function supportRoutes(over: Record<string, unknown> = {}) {
  return mockFetch({
    ...signedInRoutes,
    "GET /v1/support/threads": { body: { threads: [t1, t2] } },
    "GET /v1/support/threads/t1": { body: { ...t1, unread: false, messages: [asked, answered] } },
    "GET /v1/orders": { body: { orders: [order({ id: "o1", service: "whatsapp", country: "nigeria", status: "COMPLETED" })] } },
    ...over,
  });
}

beforeEach(() => {
  push.mockReset();
  setAccessToken(null);
  localStorage.clear();
  sessionStorage.clear();
  delete document.documentElement.dataset.session;
  window.history.replaceState(null, "", "/support/");
});

afterEach(() => {
  vi.useRealTimers();
});

describe("SupportView", () => {
  it("lists conversations and opens one; a reply is posted and shown", async () => {
    const m = supportRoutes({
      "POST /v1/support/threads/t1/messages": ({ body }: { body: unknown }) => ({
        status: 201,
        body: { id: 3, author: "customer", body: (body as { body: string }).body, at: "2026-12-16T09:30:00Z" },
      }),
    });
    const user = userEvent.setup();
    renderSignedIn(<SupportView />);

    const list = await screen.findByRole("list", { name: "Conversations" });
    const rows = within(list).getAllByRole("listitem");
    expect(rows).toHaveLength(2);
    expect(rows[0]).toHaveTextContent("A number or code");
    expect(rows[0]).toHaveTextContent("Replied");
    expect(rows[1]).toHaveTextContent("Payment or vCredits");

    await user.click(within(rows[0]).getByRole("link"));
    const convo = await screen.findByRole("region", { name: "A number or code" });
    expect(within(convo).getByText(/Google number, United States/)).toBeInTheDocument();
    // Your messages in white bubbles, Vesmo's in dark ones.
    expect(within(convo).getByText(asked.body).closest("[data-author]")).toHaveAttribute("data-author", "you");
    expect(within(convo).getByText(answered.body).closest("[data-author]")).toHaveAttribute("data-author", "vesmo");
    expect(new URLSearchParams(window.location.search).get("id")).toBe("t1");

    await user.type(within(convo).getByRole("textbox", { name: "Write a message" }), "Thanks, I'll try India.");
    await user.click(within(convo).getByRole("button", { name: "Send" }));
    expect(await within(convo).findByText("Thanks, I'll try India.")).toBeInTheDocument();
    expect(m.last("POST /v1/support/threads/t1/messages")!.body).toEqual({ body: "Thanks, I'll try India." });
    expect(within(convo).getByRole("textbox", { name: "Write a message" })).toHaveValue("");
  });

  it("the open conversation polls every 15 s", async () => {
    vi.useFakeTimers();
    window.history.replaceState(null, "", "/support/?id=t1");
    const m = supportRoutes();
    const polls = () => m.calls.filter((c) => c.path === "/v1/support/threads/t1").length;
    renderSignedIn(<SupportView />);

    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(polls()).toBe(1);
    await act(() => vi.advanceTimersByTimeAsync(14000));
    expect(polls()).toBe(1);
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(polls()).toBe(2);
    await act(() => vi.advanceTimersByTimeAsync(15000));
    expect(polls()).toBe(3);
  });

  it("starting a conversation can link a number", async () => {
    window.history.replaceState(null, "", "/support/?new=1&order=o1");
    const created = {
      ...t1,
      id: "t3",
      status: "open",
      order: { id: "o1", service: "whatsapp", country: "nigeria", status: "COMPLETED" },
      unread: false,
      messages: [{ id: 9, author: "customer", body: "The code didn't work in WhatsApp.", at: "2026-12-16T10:00:00Z" }],
    };
    const m = supportRoutes({
      "POST /v1/support/threads": { status: 201, body: created },
      "GET /v1/support/threads/t3": { body: created },
    });
    const user = userEvent.setup();
    renderSignedIn(<SupportView />);

    const form = await screen.findByRole("form", { name: "New message" });
    expect(within(form).getByRole("radio", { name: "A number or code" })).toBeChecked();
    await waitFor(() => expect(within(form).getByRole("combobox", { name: "Which number?" })).toHaveValue("o1"));
    await user.type(within(form).getByRole("textbox", { name: "Your message" }), "The code didn't work in WhatsApp.");
    await user.click(within(form).getByRole("button", { name: "Send" }));

    expect(await screen.findByRole("region", { name: "A number or code" })).toHaveTextContent("The code didn't work in WhatsApp.");
    expect(m.last("POST /v1/support/threads")!.body).toEqual({
      topic: "number",
      order_id: "o1",
      body: "The code didn't work in WhatsApp.",
    });
    expect(new URLSearchParams(window.location.search).get("id")).toBe("t3");
  });

  it("a conversation without a number sends none, and the server's limit is shown", async () => {
    const m = supportRoutes({
      "POST /v1/support/threads": {
        status: 409,
        body: { error: { code: "too_many_open", message: "You already have 5 open conversations. We'll answer those first." } },
      },
    });
    const user = userEvent.setup();
    renderSignedIn(<SupportView />);
    await user.click(await screen.findByRole("button", { name: "New message" }));
    const form = await screen.findByRole("form", { name: "New message" });
    await user.click(within(form).getByRole("radio", { name: "Payment or vCredits" }));
    await user.type(within(form).getByRole("textbox", { name: "Your message" }), "Where is my top up?");
    await user.click(within(form).getByRole("button", { name: "Send" }));

    expect(await screen.findByText("You already have 5 open conversations. We'll answer those first.")).toBeInTheDocument();
    expect(m.last("POST /v1/support/threads")!.body).toEqual({ topic: "payment", body: "Where is my top up?" });
  });
});
