import { beforeEach, describe, expect, it, vi } from "vitest";
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { mockFetch } from "@/test/mockFetch";
import { setAccessToken } from "@/lib/client";
import { AppFrame } from "@/components/app/AppFrame";
import { build, order, renderSignedIn, signedInRoutes } from "./testkit";

const push = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, replace: push, prefetch: vi.fn() }) }));

beforeEach(() => {
  push.mockReset();
  setAccessToken(null);
  localStorage.clear();
  sessionStorage.clear();
  delete document.documentElement.dataset.session;
  window.history.replaceState(null, "", "/numbers/");
});

describe("AppFrame", () => {
  it("shows the balance, Top up and the buy panel, with no footer", async () => {
    mockFetch({ ...signedInRoutes, "GET /v1/orders": { body: { orders: [] } } });
    renderSignedIn(<AppFrame tab="orders" build={build}><p>Page body</p></AppFrame>);

    expect(await screen.findByText("Page body")).toBeInTheDocument();
    expect(screen.getByText("1,250")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Top up" })).toHaveAttribute("href", "/wallet/");
    expect(screen.getByRole("heading", { name: "Buy a number" })).toBeInTheDocument();
    expect(screen.queryByRole("contentinfo")).not.toBeInTheDocument();
  });

  it("the logo is the pill and goes home", async () => {
    mockFetch({ ...signedInRoutes, "GET /v1/orders": { body: { orders: [] } } });
    renderSignedIn(<AppFrame tab="orders" build={build}><p>Page body</p></AppFrame>);
    await screen.findByText("Page body");
    const home = screen.getByRole("link", { name: "Vesmo" });
    expect(home).toHaveAttribute("href", "/");
    expect(home.querySelector(".bpill .bpill-name")).toHaveTextContent("Vesmo");
  });

  it("the avatar menu lists the pages and signs out", async () => {
    const m = mockFetch({
      ...signedInRoutes,
      "GET /v1/orders": { body: { orders: [order()] } },
      "POST /v1/auth/logout": { status: 204 },
    });
    renderSignedIn(<AppFrame tab="orders" build={build}><p>Page body</p></AppFrame>);

    await userEvent.click(await screen.findByRole("button", { name: "Account menu" }));
    const menu = screen.getByRole("navigation", { name: "Account menu" });
    expect(within(menu).getByText("Ada Obi")).toBeInTheDocument();
    expect(within(menu).getByText("ada@example.com")).toBeInTheDocument();
    expect(within(menu).getByRole("link", { name: /Your numbers/ })).toHaveAttribute("href", "/numbers/");
    await waitFor(() => expect(within(menu).getByRole("link", { name: /Your numbers/ })).toHaveTextContent("1"));
    expect(within(menu).getByRole("link", { name: "Wallet" })).toHaveAttribute("href", "/wallet/");
    expect(within(menu).getByRole("link", { name: "Support" })).toHaveAttribute("href", "/support/");
    expect(within(menu).getByRole("link", { name: "Account" })).toHaveAttribute("href", "/account/");

    await userEvent.click(within(menu).getByRole("button", { name: "Sign out" }));
    await waitFor(() => expect(push).toHaveBeenCalledWith("/"));
    expect(m.last("POST /v1/auth/logout")).toBeDefined();
    expect(new URLSearchParams(window.location.search).get("sheet")).toBeNull();
  });

  it("the phone tab bar marks the current page", async () => {
    mockFetch({ ...signedInRoutes, "GET /v1/orders": { body: { orders: [] } } });
    renderSignedIn(<AppFrame tab="wallet" build={build}><p>Page body</p></AppFrame>);

    const bar = await screen.findByRole("navigation", { name: "Main" });
    expect(within(bar).getByRole("link", { name: "Wallet" })).toHaveAttribute("aria-current", "page");
    expect(within(bar).getByRole("link", { name: "Services" })).toHaveAttribute("href", "/");
    expect(within(bar).getByRole("link", { name: "Orders" })).toHaveAttribute("href", "/numbers/");
    expect(within(bar).getByRole("link", { name: "Orders" })).not.toHaveAttribute("aria-current");
    expect(within(bar).getByRole("link", { name: "Account" })).toHaveAttribute("href", "/account/");
  });

  it("signed-out visitors get the sign-in sheet with next=/numbers/", async () => {
    mockFetch({});
    renderSignedIn(<AppFrame tab="orders" build={build}><p>Page body</p></AppFrame>, { hint: false });

    expect(await screen.findByRole("dialog", { name: "Sign in" })).toBeInTheDocument();
    const q = new URLSearchParams(window.location.search);
    expect(q.get("sheet")).toBe("sign-in");
    expect(q.get("next")).toBe("/numbers/");
    expect(screen.queryByText("Page body")).not.toBeInTheDocument();
  });
});
