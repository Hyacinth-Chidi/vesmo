import { beforeEach, describe, expect, it, vi } from "vitest";
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { mockFetch } from "@/test/mockFetch";
import { setAccessToken } from "@/lib/client";
import { AppFrame } from "@/components/app/AppFrame";
import { AccountView } from "@/components/app/AccountView";
import { build, me, renderSignedIn, signedInRoutes } from "./testkit";

const push = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, replace: push, prefetch: vi.fn() }) }));

function inZone(timeZone: string) {
  vi.spyOn(Intl.DateTimeFormat.prototype, "resolvedOptions").mockReturnValue({
    ...new Intl.DateTimeFormat().resolvedOptions(),
    timeZone,
  });
}

const account = () =>
  renderSignedIn(
    <AppFrame tab="account" build={build}>
      <AccountView />
    </AppFrame>,
  );

beforeEach(() => {
  push.mockReset();
  setAccessToken(null);
  localStorage.clear();
  sessionStorage.clear();
  delete document.documentElement.dataset.session;
  window.history.replaceState(null, "", "/account/");
  inZone("Africa/Lagos");
});

describe("AccountView", () => {
  it("account shows the Verified tick only when verified", async () => {
    mockFetch(signedInRoutes);
    const first = account();
    const card = await screen.findByRole("region", { name: "Ada Obi" });
    expect(within(card).getByText("ada@example.com")).toBeInTheDocument();
    expect(within(card).getByText("Verified")).toBeInTheDocument();
    first.unmount();

    mockFetch({ ...signedInRoutes, "GET /v1/me": { body: { ...me, email_verified: false } } });
    account();
    const unverified = await screen.findByRole("region", { name: "Ada Obi" });
    expect(within(unverified).queryByText("Verified")).not.toBeInTheDocument();
    const user = userEvent.setup();
    await user.click(within(unverified).getByRole("button", { name: "Verify your email" }));
    expect(new URLSearchParams(window.location.search).get("sheet")).toBe("verify-email");
  });

  it("changing the country for prices saves it and toasts", async () => {
    const m = mockFetch({
      ...signedInRoutes,
      "GET /v1/packs": ({ query }) => ({
        body: { currency: query.get("country") === "KE" ? { code: "KES", symbol: "KSh", digits: 2 } : { code: "NGN", symbol: "₦", digits: 2 }, packs: [] },
      }),
    });
    const user = userEvent.setup();
    account();
    const select = await screen.findByRole("combobox", { name: "Country for prices" });
    expect(select).toHaveValue("NG");
    await user.selectOptions(select, "KE");

    expect(localStorage.getItem("vesmo.priceCountry")).toBe("KE");
    expect(await screen.findByText("Prices now in Kenyan Shilling")).toBeInTheDocument();
    expect(m.last("GET /v1/packs")!.query.get("country")).toBe("KE");
  });

  it("the Password row opens the reset sheet with the email filled in", async () => {
    mockFetch(signedInRoutes);
    const user = userEvent.setup();
    account();
    await user.click(await screen.findByRole("button", { name: /Password/ }));
    const sheet = await screen.findByRole("dialog", { name: "Reset your password" });
    expect(within(sheet).getByRole("textbox", { name: "Email" })).toHaveValue("ada@example.com");
  });

  it("help, terms and privacy are linked, and Sign out leaves for the homepage", async () => {
    const m = mockFetch({ ...signedInRoutes, "POST /v1/auth/logout": { status: 204 } });
    const user = userEvent.setup();
    account();
    const main = await screen.findByRole("main");
    expect(within(main).getByRole("link", { name: /Help and support/ })).toHaveAttribute("href", "/support/");
    expect(within(main).getByRole("link", { name: /Terms/ })).toHaveAttribute("href", "/terms/");
    expect(within(main).getByRole("link", { name: /Privacy/ })).toHaveAttribute("href", "/privacy/");

    await user.click(within(main).getByRole("button", { name: "Sign out" }));
    await waitFor(() => expect(push).toHaveBeenCalledWith("/"));
    expect(m.last("POST /v1/auth/logout")).toBeDefined();
    expect(await screen.findByText("You're signed out.")).toBeInTheDocument();
    expect(new URLSearchParams(window.location.search).get("sheet")).toBeNull();
  });

  it("delete account: wrong password shows the message; the right one signs out", async () => {
    const m = mockFetch({
      ...signedInRoutes,
      "POST /v1/auth/logout": { status: 204 },
      "POST /v1/me/delete": ({ body }) =>
        (body as { password: string }).password === "right-password"
          ? { body: { deleted: true } }
          : { status: 403, body: { error: { code: "wrong_password", message: "That password isn't right." } } },
    });
    const user = userEvent.setup();
    account();
    await user.click(await screen.findByRole("button", { name: "Delete account" }));
    const sheet = await screen.findByRole("dialog", { name: "Delete your account?" });
    expect(sheet).toHaveTextContent("1,250");

    const password = within(sheet).getByLabelText("Password");
    await user.type(password, "wrong");
    await user.click(within(sheet).getByRole("button", { name: "Delete my account" }));
    expect(await within(sheet).findByText("That password isn't right.")).toBeInTheDocument();
    expect(push).not.toHaveBeenCalled();

    await user.clear(password);
    await user.type(password, "right-password");
    await user.click(within(sheet).getByRole("button", { name: "Delete my account" }));
    await waitFor(() => expect(push).toHaveBeenCalledWith("/"));
    expect(m.last("POST /v1/me/delete")!.body).toEqual({ password: "right-password", email: "right-password" });
    expect(m.last("POST /v1/auth/logout")).toBeDefined();
    expect(await screen.findByText("Your account is deleted.")).toBeInTheDocument();
    expect(new URLSearchParams(window.location.search).get("sheet")).toBeNull();
  });

  it("delete account with a number still waiting points to it", async () => {
    mockFetch({
      ...signedInRoutes,
      "POST /v1/me/delete": { status: 409, body: { error: { code: "active_orders", message: "Finish or cancel your active numbers first." } } },
    });
    const user = userEvent.setup();
    account();
    await user.click(await screen.findByRole("button", { name: "Delete account" }));
    const sheet = await screen.findByRole("dialog", { name: "Delete your account?" });
    await user.type(within(sheet).getByLabelText("Password"), "right-password");
    await user.click(within(sheet).getByRole("button", { name: "Delete my account" }));
    expect(await within(sheet).findByText("Finish or cancel your active numbers first.")).toBeInTheDocument();
    expect(within(sheet).getByRole("link", { name: "See my numbers" })).toHaveAttribute("href", "/numbers/");
  });
});
