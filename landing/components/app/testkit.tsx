import type { ReactNode } from "react";
import { render } from "@testing-library/react";
import fixture from "@/test/fixtures/catalog.json";
import { buildIndex, frameBuildFrom, type CatalogExport } from "@/lib/catalog";
import { setHint } from "@/lib/client";
import { SessionProvider } from "@/lib/session";
import { ToastHost } from "@/components/Toast";
import SheetHost from "@/components/sheets/SheetHost";
import type { Order } from "@/lib/orders";

export const build = frameBuildFrom(buildIndex(fixture as CatalogExport));
export const me = { id: "u1", email: "ada@example.com", name: "Ada Obi", email_verified: true, balance: 1250, support_unread: 0 };
export const refreshed = { body: { access_token: "t1", access_expires_at: "2026-12-16T12:00:00Z" } };

/** Routes a signed-in visitor needs: a cookie refresh and their profile. */
export const signedInRoutes = { "POST /v1/auth/refresh": refreshed, "GET /v1/me": { body: me } };

export function order(over: Partial<Order> = {}): Order {
  return {
    id: "o1", service: "telegram", country: "england", credits: 120, status: "ACTIVE", phone: "+447700900412",
    expires_at: new Date(Date.now() + 18 * 60_000 + 42_000).toISOString(), created_at: "2026-12-16T09:00:00Z",
    needs_review: false, can_cancel: true, sms: [], ...over,
  };
}

export function renderSignedIn(ui: ReactNode, { hint = true }: { hint?: boolean } = {}) {
  if (hint) setHint(true);
  return render(
    <SessionProvider>
      {ui}
      <SheetHost />
      <ToastHost />
    </SessionProvider>,
  );
}
