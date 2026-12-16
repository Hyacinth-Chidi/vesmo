import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { mockFetch } from "@/test/mockFetch";
import { setAccessToken } from "@/lib/client";
import { SessionProvider, useSession } from "@/lib/session";
import { closeSheet, onSignedInOnce, openSheet } from "@/lib/sheets";
import { ToastHost } from "@/components/Toast";
import SheetHost from "@/components/sheets/SheetHost";

const push = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, replace: push, prefetch: vi.fn() }) }));

const GSI = 'script[src="https://accounts.google.com/gsi/client"]';
const me = (verified: boolean) => ({ id: "u1", email: "ada@example.com", name: "Ada", email_verified: verified, balance: 0, support_unread: 0 });
const tokens = (verified: boolean) => ({ body: { access_token: "t1", access_expires_at: "2026-12-16T12:00:00Z", me: me(verified) } });

function Status() {
  const { status } = useSession();
  return <p data-testid="status">{status}</p>;
}

function renderHost() {
  return render(
    <SessionProvider>
      <Status />
      <SheetHost />
      <ToastHost />
    </SessionProvider>,
  );
}

function at(url: string) {
  window.history.replaceState(null, "", url);
}

beforeEach(() => {
  push.mockReset();
  setAccessToken(null);
  localStorage.clear();
  document.querySelectorAll(GSI).forEach((s) => s.remove());
  at("/");
});

describe("sheets", () => {
  it("?sheet=sign-in opens the sign-in sheet; closing removes it from the address", async () => {
    at("/?sheet=sign-in&next=/wallet/");
    mockFetch({});
    renderHost();
    expect(await screen.findByRole("dialog", { name: "Sign in" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Close" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(window.location.search).toBe("");
  });

  it("signing in stores the session and goes to next; a wrong password shows the server message", async () => {
    at("/?sheet=sign-in&next=/wallet/");
    const m = mockFetch({
      "POST /v1/auth/login": ({ call }) => (call === 1
        ? { status: 401, body: { error: { code: "bad_credentials", message: "Wrong email or password." } } }
        : tokens(true)),
    });
    const done = vi.fn();
    onSignedInOnce(done);
    renderHost();
    await userEvent.type(await screen.findByLabelText("Email"), "ada@example.com");
    await userEvent.type(screen.getByLabelText("Password"), "wrong-pass");
    await userEvent.click(screen.getByRole("button", { name: "Sign in" }));
    expect(await screen.findByText("Wrong email or password.")).toBeInTheDocument();
    expect(screen.getByTestId("status")).toHaveTextContent("signedOut");

    await userEvent.clear(screen.getByLabelText("Password"));
    await userEvent.type(screen.getByLabelText("Password"), "password123");
    await userEvent.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(screen.getByTestId("status")).toHaveTextContent("signedIn"));
    expect(m.last("POST /v1/auth/login")?.body).toEqual({ email: "ada@example.com", password: "password123" });
    expect(m.last("POST /v1/auth/login")?.headers.get("X-Vesmo-Client")).toBe("web");
    expect(push).toHaveBeenCalledWith("/wallet/");
    expect(done).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("ignores a next address that leaves the site", async () => {
    at("/?sheet=sign-in&next=//evil.example/");
    mockFetch({ "POST /v1/auth/login": tokens(true) });
    renderHost();
    await userEvent.type(await screen.findByLabelText("Email"), "ada@example.com");
    await userEvent.type(screen.getByLabelText("Password"), "password123");
    await userEvent.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(screen.getByTestId("status")).toHaveTextContent("signedIn"));
    expect(push).not.toHaveBeenCalled();
  });

  it("creating an account opens the email code sheet; the code is posted", async () => {
    at("/?sheet=create-account");
    const m = mockFetch({
      "POST /v1/auth/register": { status: 201, ...tokens(false) },
      "POST /v1/auth/verify-email": { status: 204 },
      "GET /v1/me": { body: me(true) },
    });
    renderHost();
    await userEvent.type(await screen.findByLabelText("Name"), "Ada");
    await userEvent.type(screen.getByLabelText("Email"), "ada@example.com");
    await userEvent.type(screen.getByLabelText("Password"), "password123");
    await userEvent.click(screen.getByRole("button", { name: "Create account" }));
    expect(await screen.findByRole("dialog", { name: "Verify your email" })).toBeInTheDocument();
    expect(screen.getByText(/ada@example.com/)).toBeInTheDocument();
    expect(m.last("POST /v1/auth/register")?.body).toEqual({ name: "Ada", email: "ada@example.com", password: "password123" });

    await userEvent.type(screen.getByLabelText("6-digit code"), "123456");
    await userEvent.click(screen.getByRole("button", { name: "Verify" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    const verify = m.last("POST /v1/auth/verify-email")!;
    expect(verify.body).toEqual({ code: "123456" });
    expect(verify.headers.get("Authorization")).toBe("Bearer t1");
    expect(await screen.findByText("Email verified.")).toBeInTheDocument();
  });

  it("reset password: email, then code and new password, then sign in with a toast", async () => {
    at("/?sheet=reset-password");
    const m = mockFetch({
      "POST /v1/auth/forgot-password": { status: 204 },
      "POST /v1/auth/reset-password": { status: 204 },
    });
    renderHost();
    await userEvent.type(await screen.findByLabelText("Email"), "ada@example.com");
    await userEvent.click(screen.getByRole("button", { name: "Send code" }));
    expect(await screen.findByRole("dialog", { name: "Choose a new password" })).toBeInTheDocument();
    expect(m.last("POST /v1/auth/forgot-password")?.body).toEqual({ email: "ada@example.com" });
    await userEvent.type(screen.getByLabelText("6-digit code"), "654321");
    await userEvent.type(screen.getByLabelText("New password"), "newpassword1");
    await userEvent.click(screen.getByRole("button", { name: "Set new password" }));
    expect(await screen.findByRole("dialog", { name: "Sign in" })).toBeInTheDocument();
    expect(m.last("POST /v1/auth/reset-password")?.body).toEqual({ email: "ada@example.com", code: "654321", password: "newpassword1" });
    expect(screen.getByText("Password changed. Sign in with your new password.")).toBeInTheDocument();
  });

  it("the Google button renders nothing without a web client ID", async () => {
    at("/?sheet=sign-in");
    const m = mockFetch({ "GET /v1/web-config": { body: { google_client_id: null } } });
    renderHost();
    await screen.findByRole("dialog", { name: "Sign in" });
    await waitFor(() => expect(m.calls.some((c) => c.path === "/v1/web-config")).toBe(true));
    expect(document.querySelector(GSI)).toBeNull();
    expect(screen.queryByTestId("google-button")).toBeNull();
  });

  it("Google's script loads only after a sign-in sheet opens, and only once", async () => {
    mockFetch({ "GET /v1/web-config": { body: { google_client_id: "123-abc.apps.googleusercontent.com" } } });
    renderHost();
    await new Promise((r) => setTimeout(r, 20));
    expect(document.querySelectorAll(GSI)).toHaveLength(0);
    act(() => openSheet("sign-in"));
    await waitFor(() => expect(document.querySelectorAll(GSI)).toHaveLength(1));
    act(() => closeSheet());
    act(() => openSheet("create-account"));
    await screen.findByRole("dialog", { name: "Create your account" });
    await new Promise((r) => setTimeout(r, 20));
    expect(document.querySelectorAll(GSI)).toHaveLength(1);
  });
});
