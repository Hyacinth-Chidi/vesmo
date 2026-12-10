import { describe, expect, it } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import PacksPage from "./page";
import { mockFetch } from "@/test/mockFetch";
import { setSession } from "@/lib/session";
import type { Pack } from "@/lib/types";

const pack = (over: Partial<Pack> = {}): Pack => ({
  id: 1, name: "Starter", credits: 500, korapay_kobo: 300000, play_product_id: null, play_kobo: null, badge: "", sort: 0, active: true, ...over,
});

function setup(packs: Pack[] = [pack()], warnings: unknown[] = []) {
  setSession({ token: "t", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
  return mockFetch({
    "GET /admin/v1/packs": { body: { packs, warnings } },
    "GET /admin/v1/settings": { body: { credit_value_kobo: 550 } },
    "POST /admin/v1/packs": ({ body }) => ({ status: 201, body: { pack: { id: 2, sort: 0, ...(body as object) }, warnings: [] } }),
    "PUT /admin/v1/packs/order": { body: { packs, warnings } },
  });
}

async function openNew() {
  const u = userEvent.setup();
  await u.click(await screen.findByRole("button", { name: "New pack" }));
  await u.type(screen.getByLabelText("Name"), "Big");
  await u.type(screen.getByLabelText("Credits"), "2000");
  return u;
}

describe("packs", () => {
  it("packFormRejectsBadPrice", async () => {
    const m = setup();
    render(<PacksPage />);
    const u = await openNew();
    await u.type(screen.getByLabelText("Korapay price (₦)"), "3000.50");
    await u.click(screen.getByRole("button", { name: "Save pack" }));
    expect(screen.getByText("Use whole naira (no kobo)")).toBeInTheDocument();
    expect(m.last("POST /admin/v1/packs")).toBeUndefined();
    await u.clear(screen.getByLabelText("Korapay price (₦)"));
    await u.type(screen.getByLabelText("Korapay price (₦)"), "3,000");
    await u.click(screen.getByRole("button", { name: "Save pack" }));
    await waitFor(() => expect(m.last("POST /admin/v1/packs")?.body).toMatchObject({ name: "Big", credits: 2000, korapay_kobo: 300000 }));
  });

  it("packWarningShown", async () => {
    setup([pack()], [{ pack_id: 1, method: "korapay", net_kobo_per_credit_x100: 52200 }]);
    render(<PacksPage />);
    expect(await screen.findByText(/₦5\.22 per credit/)).toBeInTheDocument();
    expect(screen.getByText(/₦5\.50/)).toBeInTheDocument();
  });

  it("packPlayFieldsTogether", async () => {
    const m = setup();
    render(<PacksPage />);
    const u = await openNew();
    await u.type(screen.getByLabelText("Korapay price (₦)"), "10000");
    await u.click(screen.getByRole("checkbox", { name: "Also sell on Google Play" }));
    await u.type(screen.getByLabelText("Google Play price (₦)"), "11500");
    await u.click(screen.getByRole("button", { name: "Save pack" }));
    expect(screen.getByText("Enter the Play product ID")).toBeInTheDocument();
    expect(m.last("POST /admin/v1/packs")).toBeUndefined();
    await u.click(screen.getByRole("checkbox", { name: "Also sell on Google Play" }));
    await u.click(screen.getByRole("button", { name: "Save pack" }));
    await waitFor(() => expect(m.last("POST /admin/v1/packs")?.body).toMatchObject({ play_product_id: null, play_kobo: null }));
  });

  it("shows API validation messages", async () => {
    setup();
    mockFetch({
      "GET /admin/v1/packs": { body: { packs: [pack()], warnings: [] } },
      "GET /admin/v1/settings": { body: { credit_value_kobo: 550 } },
      "POST /admin/v1/packs": { status: 400, body: { error: { code: "bad_request", message: "Another pack already uses that Google Play product ID." } } },
    });
    render(<PacksPage />);
    const u = await openNew();
    await u.type(screen.getByLabelText("Korapay price (₦)"), "10000");
    await u.click(screen.getByRole("button", { name: "Save pack" }));
    expect(await screen.findByText("Another pack already uses that Google Play product ID.")).toBeInTheDocument();
  });

  it("reorders packs", async () => {
    const m = setup([pack(), pack({ id: 2, name: "Big", credits: 2000, korapay_kobo: 1000000, sort: 1 })]);
    render(<PacksPage />);
    const u = userEvent.setup();
    await u.click(await screen.findByRole("button", { name: "Move Big up" }));
    await u.click(screen.getByRole("button", { name: "Save order" }));
    await waitFor(() => expect(m.last("PUT /admin/v1/packs/order")?.body).toEqual({ ids: [2, 1] }));
  });
});
