import { describe, expect, it } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import SupportPage from "./page";
import Shell from "@/components/Shell";
import { mockFetch } from "@/test/mockFetch";
import { navState } from "@/test/nav";
import { setSession } from "@/lib/session";
import { queryClient } from "@/lib/queryClient";

const signIn = () => setSession({ token: "t", expiresAt: new Date(Date.now() + 3600_000).toISOString() });

const row = {
  id: "th-1", topic: "number", status: "open", user_id: 9, email: "tunde@example.com",
  preview: "The code never came and the time ran out", last_author: "customer",
  last_message_at: "2026-12-11T10:44:00Z", created_at: "2026-12-11T10:44:00Z",
};
const detail = (status = "open") => ({
  id: "th-1", topic: "number", status, created_at: "2026-12-11T10:44:00Z",
  messages: [{ id: 1, author: "customer", body: "The code never came and the time ran out", at: "2026-12-11T10:44:00Z", admin_id: null }],
  customer: { id: 9, email: "tunde@example.com", name: "Tunde", balance: 698 },
  order: { id: 5, public_id: "o-5", service: "whatsapp", country: "usa", status: "REFUNDED", credits: 302, phone: "+15550001234" },
});

function setup(status = "open") {
  signIn();
  return mockFetch({
    "GET /admin/v1/support": ({ query }) => ({ body: { threads: query.get("status") === "closed" ? [] : [row] } }),
    "GET /admin/v1/support/counts": { body: { open: 3, answered: 1, closed: 7 } },
    "GET /admin/v1/support/th-1": { body: detail(status) },
    "POST /admin/v1/support/th-1/messages": ({ body }) => ({ status: 201, body: { id: 2, author: "support", body: (body as { body: string }).body, at: "2026-12-11T11:00:00Z" } }),
    "POST /admin/v1/support/th-1/close": { body: { status: "closed" } },
    "POST /admin/v1/support/th-1/reopen": { body: { status: "open" } },
  });
}

describe("support inbox", () => {
  it("lists conversations needing a reply", async () => {
    const m = setup();
    render(<SupportPage />);
    const list = await screen.findByRole("list", { name: "Conversations" });
    expect(within(list).getByText("tunde@example.com")).toBeInTheDocument();
    expect(within(list).getByText(/The code never came/)).toBeInTheDocument();
    expect(within(list).getByText("A number or code")).toBeInTheDocument();
    expect(within(list).getByRole("link", { name: /tunde@example.com/ })).toHaveAttribute("href", "/support?status=open&id=th-1");
    expect(m.last("GET /admin/v1/support")?.query.get("status")).toBe("open");
    expect(screen.getByRole("link", { name: /Needs reply/ })).toHaveTextContent("3");
  });

  it("shows the conversation with the customer and their number", async () => {
    setup();
    navState.search = "status=open&id=th-1";
    render(<SupportPage />);
    const convo = await screen.findByRole("region", { name: "Conversation" });
    expect(within(convo).getByText("The code never came and the time ran out")).toBeInTheDocument();
    const side = screen.getByRole("complementary", { name: "Customer and number" });
    expect(within(side).getByText("tunde@example.com")).toBeInTheDocument();
    expect(within(side).getByText("698")).toBeInTheDocument();
    expect(within(side).getByRole("link", { name: "Open customer" })).toHaveAttribute("href", "/customers/view?id=9");
    expect(within(side).getByRole("link", { name: "Open order" })).toHaveAttribute("href", "/orders/view?id=5");
  });

  it("sends a reply", async () => {
    const m = setup();
    navState.search = "status=open&id=th-1";
    render(<SupportPage />);
    const u = userEvent.setup();
    await u.type(await screen.findByLabelText("Reply"), "Your vCredits went back at 11:01.");
    await u.click(screen.getByRole("button", { name: "Send reply" }));
    await waitFor(() => expect(m.last("POST /admin/v1/support/th-1/messages")?.body).toEqual({ body: "Your vCredits went back at 11:01." }));
    expect(await screen.findByText("Reply sent. The customer gets an email.")).toBeInTheDocument();
  });

  it("closes and reopens", async () => {
    const m = setup();
    navState.search = "status=open&id=th-1";
    const { unmount } = render(<SupportPage />);
    const u = userEvent.setup();
    await u.click(await screen.findByRole("button", { name: "Close conversation" }));
    await waitFor(() => expect(m.last("POST /admin/v1/support/th-1/close")).toBeDefined());
    unmount();
    queryClient.clear(); // a later visit, after the cached copy has expired
    const m2 = setup("closed");
    navState.search = "status=closed&id=th-1";
    render(<SupportPage />);
    await u.click(await screen.findByRole("button", { name: "Reopen" }));
    await waitFor(() => expect(m2.last("POST /admin/v1/support/th-1/reopen")).toBeDefined());
  });
});

describe("support badge", () => {
  it("shows how many conversations need a reply", async () => {
    signIn();
    mockFetch({
      "GET /admin/v1/me": { body: { email: "owner@x.io" } },
      "GET /admin/v1/support/counts": { body: { open: 3, answered: 0, closed: 0 } },
    });
    render(<Shell><p>content</p></Shell>);
    await waitFor(() => expect(screen.getAllByRole("link", { name: /Support/ })[0]).toHaveTextContent("3"));
  });
});
