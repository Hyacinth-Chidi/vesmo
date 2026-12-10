import { describe, expect, it } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import Shell from "./Shell";
import { mockFetch } from "@/test/mockFetch";
import { navState } from "@/test/nav";
import { getSession, setSession } from "@/lib/session";

describe("Shell", () => {
  it("shellHighlightsCurrentAndSignsOut", async () => {
    setSession({ token: "t1", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
    navState.pathname = "/orders";
    const m = mockFetch({
      "GET /admin/v1/me": { body: { id: 1, email: "owner@x.io" } },
      "POST /admin/v1/logout": { body: { ok: true } },
    });
    render(<Shell><p>content</p></Shell>);
    expect(await screen.findByText("owner@x.io")).toBeInTheDocument();
    expect(document.querySelector('aside svg[aria-label="Vesmo"] path')?.getAttribute("d")).toBe("M6 16H31L44 50L50 72L56 50L69 16H80L94 30L63 86H37Z");
    const orders = screen.getAllByRole("link", { name: "Orders" })[0];
    expect(orders).toHaveAttribute("aria-current", "page");
    expect(screen.getAllByRole("link", { name: "Dashboard" })[0]).not.toHaveAttribute("aria-current");
    const labels = ["Dashboard", "Orders", "Customers", "Payments", "Pricing", "Packs", "Review & alerts", "Settings", "Audit log"];
    for (const l of labels) expect(screen.getAllByRole("link", { name: l }).length).toBeGreaterThan(0);
    await userEvent.setup().click(screen.getByRole("button", { name: "Sign out" }));
    await waitFor(() => expect(navState.replace).toHaveBeenCalledWith("/login"));
    expect(m.last("POST /admin/v1/logout")).toBeTruthy();
    expect(getSession()).toBeNull();
  });

  it("menu button toggles the navigation on phones", async () => {
    setSession({ token: "t1", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
    mockFetch({ "GET /admin/v1/me": { body: { id: 1, email: "owner@x.io" } } });
    render(<Shell><p>content</p></Shell>);
    const btn = screen.getByRole("button", { name: "Menu" });
    expect(btn).toHaveAttribute("aria-expanded", "false");
    await userEvent.setup().click(btn);
    expect(btn).toHaveAttribute("aria-expanded", "true");
  });
});
