import { describe, expect, it } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import LoginPage from "./page";
import { mockFetch } from "@/test/mockFetch";
import { navState } from "@/test/nav";
import { getSession } from "@/lib/session";
import { queryClient } from "@/lib/queryClient";

const ok = { body: { token: "tok", expires_at: new Date(Date.now() + 3600_000).toISOString() } };
const codeRequired = { status: 401, body: { error: { code: "code_required", message: "Enter the 6-digit code from your authenticator app." } } };

async function fill() {
  const u = userEvent.setup();
  await u.type(screen.getByLabelText("Email"), "owner@x.io");
  await u.type(screen.getByLabelText("Password"), "correct horse battery");
  return u;
}

describe("login page", () => {
  it("signs in with email and password only", async () => {
    const m = mockFetch({ "POST /admin/v1/login": ok });
    render(<LoginPage />);
    expect(screen.queryByLabelText("6-digit code")).not.toBeInTheDocument();
    const u = await fill();
    await u.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(navState.replace).toHaveBeenCalledWith("/"));
    expect(m.calls[0].body).toEqual({ email: "owner@x.io", password: "correct horse battery" });
    expect(getSession()?.token).toBe("tok");
  });

  it("signing in starts from an empty cache", async () => {
    // A session that expired in this tab left its data cached; the next sign-in must not see it.
    queryClient.setQueryData(["api", "/dashboard?period=30d"], { est_profit_kobo: 1 });
    mockFetch({ "POST /admin/v1/login": ok });
    render(<LoginPage />);
    const u = await fill();
    await u.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(navState.replace).toHaveBeenCalledWith("/"));
    expect(queryClient.getQueryCache().getAll()).toHaveLength(0);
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

  it("asks for the code when two-step sign-in is on", async () => {
    const m = mockFetch({ "POST /admin/v1/login": ({ call }) => (call === 1 ? codeRequired : ok) });
    render(<LoginPage />);
    const u = await fill();
    await u.click(screen.getByRole("button", { name: "Sign in" }));
    const code = await screen.findByLabelText("6-digit code");
    expect(screen.getByText("Enter the 6-digit code from your authenticator app.")).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    await u.type(code, "123456");
    await u.click(screen.getByRole("button", { name: "Verify" }));
    await waitFor(() => expect(navState.replace).toHaveBeenCalledWith("/"));
    expect(m.calls[1].body).toEqual({ email: "owner@x.io", password: "correct horse battery", code: "123456" });
  });

  it("a wrong code keeps the code step and clears the box", async () => {
    mockFetch({
      "POST /admin/v1/login": ({ call }) => (call === 1 ? codeRequired
        : { status: 401, body: { error: { code: "bad_login", message: "Wrong email, password or code." } } }),
    });
    render(<LoginPage />);
    const u = await fill();
    await u.click(screen.getByRole("button", { name: "Sign in" }));
    await u.type(await screen.findByLabelText("6-digit code"), "000000");
    await u.click(screen.getByRole("button", { name: "Verify" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Wrong email, password or code.");
    expect(screen.getByLabelText("6-digit code")).toHaveValue("");
  });

  it("goes back to email and password", async () => {
    mockFetch({ "POST /admin/v1/login": codeRequired });
    render(<LoginPage />);
    const u = await fill();
    await u.click(screen.getByRole("button", { name: "Sign in" }));
    await u.click(await screen.findByRole("button", { name: "Back" }));
    expect(screen.getByLabelText("Password")).toBeInTheDocument();
    expect(screen.queryByLabelText("6-digit code")).not.toBeInTheDocument();
  });

  it("codeFieldAcceptsOnlySixDigits", async () => {
    mockFetch({ "POST /admin/v1/login": codeRequired });
    render(<LoginPage />);
    const u = await fill();
    await u.click(screen.getByRole("button", { name: "Sign in" }));
    const code = await screen.findByLabelText("6-digit code");
    await u.type(code, "12a3456789");
    expect(code).toHaveValue("123456");
    expect(code).toHaveAttribute("inputMode", "numeric");
    expect(code).toHaveAttribute("autoComplete", "one-time-code");
  });
});
