import { describe, expect, it } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import AuditPage from "./page";
import { mockFetch } from "@/test/mockFetch";
import { setSession } from "@/lib/session";

describe("audit log", () => {
  it("auditLoadMoreAndLabels", async () => {
    setSession({ token: "t", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
    const m = mockFetch({
      "GET /admin/v1/audit": ({ query }) => {
        const before = Number(query.get("before") ?? 0);
        const ids = before === 0 ? Array.from({ length: 50 }, (_, i) => 200 - i) : [150];
        return {
          body: {
            entries: ids.map((id) => ({
              id, admin_id: id === 200 ? null : 1, admin_email: id === 200 ? null : "owner@x.io",
              action: id === 200 ? "secret.set" : "order.refund", target: "5", detail: { reason: "spam" }, ip: "203.0.113.9",
              at: "2026-12-09T10:00:00Z",
            })),
          },
        };
      },
    });
    render(<AuditPage />);
    expect((await screen.findAllByText("Replaced a credential")).length).toBeGreaterThan(0);
    expect(screen.getAllByText("System").length).toBeGreaterThan(0);
    expect(screen.getAllByText("Refunded an order").length).toBeGreaterThan(0);
    await userEvent.setup().click(screen.getByRole("button", { name: "Load more" }));
    await waitFor(() => expect(m.last("GET /admin/v1/audit")!.query.get("before")).toBe("151"));
  });
});
