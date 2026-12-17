// Korapay's own pop-up checkout ("Checkout Standard"), checked against
// developers.korapay.com/docs/checkout-standard on 2026-12-16:
// - The script is KORAPAY_SCRIPT; it defines window.Korapay.
// - Korapay.initialize({key, reference, amount, currency, customer: {name,
//   email}, notification_url, onSuccess, onFailed, onClose, onPending}) opens
//   the pop-up. Korapay's form runs in its own frame, so card details never
//   touch this page.
// - `amount` is in whole units (the docs charge ₦22,000 as 22000), so the
//   server's amount_minor is divided by the currency's digits, as the backend
//   does for Korapay's hosted checkout.
// The browser's outcome is only a hint: credits come from what Korapay confirms
// to the server, so the wallet always asks the server afterwards.
//
// Hosts the script uses (read from the script on 2026-12-17); the website's
// Content-Security-Policy in deploy/nginx/vesmo-landing.conf allows each:
// - korablobstorage.blob.core.windows.net: the script, its font and an icon
// - api.korapay.com: the script starts the charge from the page
// - checkout.korapay.com (live keys) and test-checkout.korapay.com (test keys):
//   the payment frame

export type Popup = {
  key: string;
  reference: string;
  amount_minor: number;
  currency: string;
  customer: { name: string; email: string };
  notification_url: string;
};

export type Outcome = "success" | "failed" | "closed";

export const KORAPAY_SCRIPT = "https://korablobstorage.blob.core.windows.net/modal-bucket/korapay-collections.min.js";

type Korapay = { initialize(options: Record<string, unknown>): void };

declare global {
  interface Window {
    Korapay?: Korapay;
  }
}

let loading: Promise<Korapay> | null = null;

/** Adds Korapay's script the first time it's needed; later calls reuse it. */
function loadKorapay(): Promise<Korapay> {
  if (window.Korapay) return Promise.resolve(window.Korapay);
  if (!loading) {
    loading = new Promise<Korapay>((resolve, reject) => {
      const s = document.createElement("script");
      s.src = KORAPAY_SCRIPT;
      s.async = true;
      s.onload = () => {
        loading = null;
        if (window.Korapay) resolve(window.Korapay);
        else reject(new Error("korapay: script loaded without Korapay"));
      };
      s.onerror = () => {
        loading = null;
        s.remove();
        reject(new Error("korapay: script failed to load"));
      };
      document.head.appendChild(s);
    });
  }
  return loading;
}

/** Opens Korapay's pop-up and settles with how it ended. A success (or a bank
 *  transfer Korapay is still waiting on) settles at once. A failed attempt only
 *  counts when the pop-up closes, because the customer can try again inside it. */
export async function openKorapay(p: Popup, digits: number): Promise<Outcome> {
  const korapay = await loadKorapay();
  return new Promise<Outcome>((resolve) => {
    let failed = false;
    let done = false;
    const finish = (o: Outcome) => {
      if (done) return;
      done = true;
      resolve(o);
    };
    korapay.initialize({
      key: p.key,
      reference: p.reference,
      amount: p.amount_minor / 10 ** digits,
      currency: p.currency,
      customer: { name: p.customer.name, email: p.customer.email },
      notification_url: p.notification_url,
      onSuccess: () => finish("success"),
      onPending: () => finish("success"),
      onFailed: () => {
        failed = true;
      },
      onClose: () => finish(failed ? "failed" : "closed"),
    });
  });
}
