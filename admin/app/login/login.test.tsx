import { describe, expect, it } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import LoginPage from "./page";
import { mockFetch } from "@/test/mockFetch";
import { navState } from "@/test/nav";
import { getSession } from "@/lib/session";

const ok = { body: { token: "tok", expires_at: new Date(Date.now() + 3600_000).toISOString() } };

async function fill(code = "123456") {
  const u = userEvent.setup();
  await u.type(screen.getByLabelText("Email"), "owner@x.io");
  await u.type(screen.getByLabelText("Password"), "correct horse battery");
  await u.type(screen.getByLabelText("6-digit code"), code);
  return u;
}

describe("login page", () => {
  it("loginSuccessStoresSession", async () => {
    const m = mockFetch({ "POST /admin/v1/login": ok });
    render(<LoginPage />);
    const u = await fill();
    await u.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(navState.replace).toHaveBeenCalledWith("/"));
    expect(m.calls[0].body).toEqual({ email: "owner@x.io", password: "correct horse battery", code: "123456" });
    expect(getSession()?.token).toBe("tok");
  });

  it("loginReturnsToNext", async () => {
    mockFetch({ "POST /admin/v1/login": ok });
    navState.search = "next=" + encodeURIComponent("/orders/view?id=5");
    render(<LoginPage />);
    const u = await fill();
    await u.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(navState.replace).toHaveBeenCalledWith("/orders/view?id=5"));
  });

  it("ignores a next that leaves the site", async () => {
    mockFetch({ "POST /admin/v1/login": ok });
    navState.search = "next=" + encodeURIComponent("https://evil.example");
    render(<LoginPage />);
    const u = await fill();
    await u.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(navState.replace).toHaveBeenCalledWith("/"));
  });

  it("loginShowsErrors", async () => {
    let release!: () => void;
    const gate = new Promise<void>((r) => (release = r));
    mockFetch({
      "POST /admin/v1/login": async ({ call }) => {
        if (call === 1) { await gate; return { status: 401, body: { error: { code: "bad_login", message: "Wrong email, password or code." } } }; }
        if (call === 2) return { status: 423, body: { error: { code: "locked", message: "Too many failed sign-ins. Try again in 15 minutes." } } };
        return { status: 429, body: { error: { code: "rate_limited", message: "Too many attempts. Try again in a minute." } } };
      },
    });
    render(<LoginPage />);
    const u = await fill();
    const btn = screen.getByRole("button", { name: "Sign in" });
    await u.click(btn);
    expect(screen.getByRole("button", { name: /Signing in/ })).toBeDisabled();
    release();
    expect(await screen.findByText("Wrong email, password or code.")).toBeInTheDocument();
    await u.click(screen.getByRole("button", { name: "Sign in" }));
    expect(await screen.findByText("Too many failed sign-ins. Try again in 15 minutes.")).toBeInTheDocument();
    await u.click(screen.getByRole("button", { name: "Sign in" }));
    expect(await screen.findByText("Too many attempts. Try again in a minute.")).toBeInTheDocument();
  });

  it("codeFieldAcceptsOnlySixDigits", async () => {
    render(<LoginPage />);
    const u = userEvent.setup();
    const code = screen.getByLabelText("6-digit code");
    await u.type(code, "12a3456789");
    expect(code).toHaveValue("123456");
    expect(code).toHaveAttribute("inputMode", "numeric");
    expect(code).toHaveAttribute("autoComplete", "one-time-code");
  });
});
