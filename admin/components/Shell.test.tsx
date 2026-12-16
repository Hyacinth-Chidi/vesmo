import { describe, expect, it } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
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
    expect(await within(screen.getByRole("complementary")).findByText("owner@x.io")).toBeInTheDocument();
    const mark = document.querySelector('aside svg[aria-label="Vesmo"]');
    expect([...(mark?.querySelectorAll("path") ?? [])].map((p) => p.getAttribute("d"))).toEqual(["M31 14H58.5Q60.5 14 62 15.5L76.5 30Q78 31.5 78 33.5V77Q78 86 69 86H31Q22 86 22 77V23Q22 14 31 14Z", "M34.79 46.04H43.29L47.71 57.6L49.75 65.08L51.79 57.6L56.21 46.04H59.95L64.71 50.8L54.17 69.84H45.33Z"]);
    expect(mark?.querySelector("rect")).not.toBeNull(); // the chip frame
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

  it("every menu link has an icon, on desktop and in the phone menu", async () => {
    setSession({ token: "t1", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
    mockFetch({ "GET /admin/v1/me": { body: { id: 1, email: "owner@x.io" } } });
    render(<Shell><p>content</p></Shell>);
    await userEvent.setup().click(screen.getByRole("button", { name: "Menu" }));
    const navs = screen.getAllByRole("navigation", { name: "Main" });
    expect(navs).toHaveLength(2);
    for (const nav of navs) {
      const links = nav.querySelectorAll("a");
      expect(links).toHaveLength(11);
      for (const a of links) expect(a.querySelectorAll('svg[aria-hidden="true"]')).toHaveLength(1);
    }
  });

  it("the profile sits at the bottom of a sidebar that stays put", async () => {
    setSession({ token: "t1", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
    mockFetch({ "GET /admin/v1/me": { body: { id: 1, email: "owner@x.io", two_step: false } } });
    render(<Shell><p>content</p></Shell>);
    const side = screen.getByRole("complementary");
    // Fixed to the window, not sticky: nothing on a page can carry it off when scrolling.
    expect(side.className).toMatch(/(^| )fixed( |$)/);
    expect(side.className).not.toMatch(/sticky/);
    expect(side.className).toMatch(/h-dvh/);
    expect(screen.getByText("content").closest("main")!.parentElement!.className).toMatch(/md:pl-60/);
    const profile = await within(side).findByRole("group", { name: "Signed in as owner@x.io" });
    expect(within(profile).getByText("owner@x.io")).toBeInTheDocument();
    expect(within(profile).getByText("O")).toBeInTheDocument();
    expect(within(profile).getByRole("button", { name: "Sign out" })).toBeInTheDocument();
    const nav = within(side).getByRole("navigation", { name: "Main" });
    expect(nav.compareDocumentPosition(profile) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(within(screen.getByRole("banner")).queryByText("owner@x.io")).not.toBeInTheDocument();
  });

  it("on phones the profile closes the menu", async () => {
    setSession({ token: "t1", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
    mockFetch({ "GET /admin/v1/me": { body: { id: 1, email: "owner@x.io", two_step: false } } });
    render(<Shell><p>content</p></Shell>);
    await userEvent.setup().click(screen.getByRole("button", { name: "Menu" }));
    const drawer = document.getElementById("mobile-nav")!;
    expect(await within(drawer).findByRole("group", { name: "Signed in as owner@x.io" })).toBeInTheDocument();
  });

  it("on phones the menu opens as a sidebar from the left", async () => {
    setSession({ token: "t1", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
    mockFetch({ "GET /admin/v1/me": { body: { id: 1, email: "owner@x.io", two_step: false } } });
    render(<Shell><p>content</p></Shell>);
    expect(screen.queryByRole("dialog", { name: "Menu" })).not.toBeInTheDocument();
    const u = userEvent.setup();
    await u.click(screen.getByRole("button", { name: "Menu" }));
    const drawer = screen.getByRole("dialog", { name: "Menu" });
    expect(drawer).toHaveAttribute("aria-modal", "true");
    expect(drawer.className).toMatch(/left-0/);
    expect(drawer.className).toMatch(/translate-x-0/);
    expect(drawer.className).toMatch(/h-dvh/);
    const nav = within(drawer).getByRole("navigation", { name: "Main" });
    const profile = await within(drawer).findByRole("group", { name: "Signed in as owner@x.io" });
    expect(nav.compareDocumentPosition(profile) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(within(drawer).getByRole("button", { name: "Close menu" })).toHaveFocus();
    expect(document.body.style.overflow).toBe("hidden");
  });

  it("Escape, the dimmed page and the close button each close the phone sidebar", async () => {
    setSession({ token: "t1", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
    mockFetch({ "GET /admin/v1/me": { body: { id: 1, email: "owner@x.io" } } });
    render(<Shell><p>content</p></Shell>);
    const u = userEvent.setup();
    const menu = screen.getByRole("button", { name: "Menu" });
    const shut = async () => {
      expect(screen.queryByRole("dialog", { name: "Menu" })).not.toBeInTheDocument();
      expect(menu).toHaveAttribute("aria-expanded", "false");
      expect(menu).toHaveFocus();
      expect(document.body.style.overflow).toBe("");
    };
    await u.click(menu);
    await u.keyboard("{Escape}");
    await shut();
    await u.click(menu);
    await u.click(screen.getByTestId("menu-backdrop"));
    await shut();
    await u.click(menu);
    await u.click(screen.getByRole("button", { name: "Close menu" }));
    await shut();
  });

  it("picking a page in the phone sidebar closes it, even the page already open", async () => {
    setSession({ token: "t1", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
    navState.pathname = "/orders";
    mockFetch({ "GET /admin/v1/me": { body: { id: 1, email: "owner@x.io" } } });
    render(<Shell><p>content</p></Shell>);
    const u = userEvent.setup();
    await u.click(screen.getByRole("button", { name: "Menu" }));
    await u.click(within(screen.getByRole("dialog", { name: "Menu" })).getByRole("link", { name: "Orders" }));
    expect(screen.queryByRole("dialog", { name: "Menu" })).not.toBeInTheDocument();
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
