import { beforeEach, describe, expect, it } from "vitest";
import { act, render, screen, waitFor } from "@testing-library/react";
import { mockFetch } from "@/test/mockFetch";
import { hasHint, setAccessToken, setHint } from "@/lib/client";
import { SessionProvider, useSession } from "@/lib/session";

function Probe() {
  const s = useSession();
  return (
    <div>
      <p data-testid="status">{s.status}</p>
      <p data-testid="email">{s.me?.email ?? ""}</p>
      <button onClick={() => void s.signOut()}>Sign out</button>
    </div>
  );
}

const me = { id: "u1", email: "ada@example.com", name: "Ada", email_verified: true, balance: 1250, support_unread: 0 };
const unauthorized = { status: 401, body: { error: { code: "unauthorized", message: "Please sign in again." } } };

beforeEach(() => {
  setAccessToken(null);
  localStorage.clear();
  delete document.documentElement.dataset.session;
});

describe("SessionProvider", () => {
  it("is signed out straight away with no hint, without asking the server", async () => {
    const m = mockFetch({});
    render(<SessionProvider><Probe /></SessionProvider>);
    await waitFor(() => expect(screen.getByTestId("status")).toHaveTextContent("signedOut"));
    expect(m.calls).toHaveLength(0);
  });

  it("a hint without a valid cookie ends signed out and clears the hint", async () => {
    setHint(true);
    mockFetch({ "POST /v1/auth/refresh": unauthorized });
    render(<SessionProvider><Probe /></SessionProvider>);
    await waitFor(() => expect(screen.getByTestId("status")).toHaveTextContent("signedOut"));
    expect(hasHint()).toBe(false);
  });

  it("an eager provider refreshes without a hint and loads /v1/me", async () => {
    const m = mockFetch({
      "POST /v1/auth/refresh": { body: { access_token: "t1", access_expires_at: "2026-12-16T12:00:00Z" } },
      "GET /v1/me": { body: me },
    });
    render(<SessionProvider eager><Probe /></SessionProvider>);
    await waitFor(() => expect(screen.getByTestId("status")).toHaveTextContent("signedIn"));
    expect(screen.getByTestId("email")).toHaveTextContent("ada@example.com");
    expect(m.last("GET /v1/me")?.headers.get("Authorization")).toBe("Bearer t1");
    expect(hasHint()).toBe(true);
  });

  it("signOut posts logout and clears the token and hint", async () => {
    const m = mockFetch({
      "POST /v1/auth/refresh": { body: { access_token: "t1", access_expires_at: "2026-12-16T12:00:00Z" } },
      "GET /v1/me": { body: me },
      "POST /v1/auth/logout": { status: 204 },
    });
    render(<SessionProvider eager><Probe /></SessionProvider>);
    await waitFor(() => expect(screen.getByTestId("status")).toHaveTextContent("signedIn"));
    await act(async () => screen.getByRole("button", { name: "Sign out" }).click());
    await waitFor(() => expect(screen.getByTestId("status")).toHaveTextContent("signedOut"));
    const logout = m.last("POST /v1/auth/logout")!;
    expect(logout.body).toEqual({});
    expect(logout.headers.get("X-Vesmo-Client")).toBe("web");
    expect(hasHint()).toBe(false);
    expect(document.documentElement.dataset.session).toBeUndefined();
  });
});
