import { describe, expect, it } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import TwoStepSection from "./TwoStepSection";
import { mockFetch } from "@/test/mockFetch";
import { getSession, setSession } from "@/lib/session";

const KEY = "ABCDEFGHIJKLMNOP";
const setup = { body: { key: KEY, uri: `otpauth://totp/Vesmo:owner@x.io?secret=${KEY}&issuer=Vesmo&digits=6&period=30` } };
const me = (twoStep: boolean) => ({ body: { id: 1, email: "owner@x.io", two_step: twoStep } });
const badCode = { status: 400, body: { error: { code: "bad_code", message: "That code didn't match. Use the newest code in your authenticator app." } } };

function signedIn() {
  setSession({ token: "t", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
}

describe("two-step sign-in section", () => {
  it("turns on only after a confirming code", async () => {
    signedIn();
    let on = false;
    const m = mockFetch({
      "GET /admin/v1/me": () => me(on),
      "POST /admin/v1/me/two-step/setup": setup,
      "POST /admin/v1/me/two-step/enable": () => { on = true; return { body: { ok: true } }; },
    });
    render(<TwoStepSection />);
    expect(await screen.findByText("Off")).toBeInTheDocument();
    const u = userEvent.setup();
    await u.click(screen.getByRole("button", { name: "Turn on" }));
    const qr = await screen.findByRole("img", { name: "QR code for your authenticator app" });
    expect(qr.getAttribute("src")).toMatch(/^data:image\/svg\+xml/);
    expect(screen.getByText("ABCD EFGH IJKL MNOP")).toBeInTheDocument();
    await u.type(screen.getByLabelText("6-digit code"), "123456");
    await u.click(screen.getByRole("button", { name: "Confirm" }));
    expect(await screen.findByText("On")).toBeInTheDocument();
    expect(screen.getByRole("status")).toHaveTextContent("Two-step sign-in is on.");
    expect(m.last("POST /admin/v1/me/two-step/enable")?.body).toEqual({ code: "123456" });
    expect(screen.queryByRole("img", { name: "QR code for your authenticator app" })).not.toBeInTheDocument();
  });

  it("a wrong code shows why and keeps you signed in", async () => {
    signedIn();
    mockFetch({
      "GET /admin/v1/me": me(false),
      "POST /admin/v1/me/two-step/setup": setup,
      "POST /admin/v1/me/two-step/enable": badCode,
    });
    render(<TwoStepSection />);
    const u = userEvent.setup();
    await u.click(await screen.findByRole("button", { name: "Turn on" }));
    await u.type(await screen.findByLabelText("6-digit code"), "000000");
    await u.click(screen.getByRole("button", { name: "Confirm" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("That code didn't match.");
    expect(screen.getByLabelText("6-digit code")).toHaveValue("");
    expect(screen.getByText("Off")).toBeInTheDocument();
    expect(getSession()?.token).toBe("t");
  });

  it("cancel leaves it off", async () => {
    signedIn();
    const m = mockFetch({ "GET /admin/v1/me": me(false), "POST /admin/v1/me/two-step/setup": setup });
    render(<TwoStepSection />);
    const u = userEvent.setup();
    await u.click(await screen.findByRole("button", { name: "Turn on" }));
    await u.click(await screen.findByRole("button", { name: "Cancel" }));
    expect(screen.getByRole("button", { name: "Turn on" })).toBeInTheDocument();
    expect(screen.queryByText("ABCD EFGH IJKL MNOP")).not.toBeInTheDocument();
    expect(m.calls.some((c) => c.path.endsWith("/enable"))).toBe(false);
  });

  it("turning off needs a current code", async () => {
    signedIn();
    let on = true;
    const m = mockFetch({
      "GET /admin/v1/me": () => me(on),
      "POST /admin/v1/me/two-step/disable": ({ call }) => {
        if (call === 1) return badCode;
        on = false;
        return { body: { ok: true } };
      },
    });
    render(<TwoStepSection />);
    expect(await screen.findByText("On")).toBeInTheDocument();
    const u = userEvent.setup();
    await u.click(screen.getByRole("button", { name: "Turn off" }));
    const code = await screen.findByLabelText("6-digit code");
    await u.type(code, "000000");
    await u.click(screen.getByRole("button", { name: "Turn off" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("That code didn't match.");
    await u.type(screen.getByLabelText("6-digit code"), "654321");
    await u.click(screen.getByRole("button", { name: "Turn off" }));
    await waitFor(() => expect(screen.getByText("Off")).toBeInTheDocument());
    expect(screen.getByRole("status")).toHaveTextContent("Two-step sign-in is off.");
    expect(m.last("POST /admin/v1/me/two-step/disable")?.body).toEqual({ code: "654321" });
  });
});
