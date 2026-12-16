/** Order shapes and formatting with no React in them, safe for server-rendered pages. */

/** One SMS on a number, as the backend sends it (smsJSON in backend/internal/httpapi/orders.go). */
export type Sms = { sender: string; text: string; code: string; received_at: string };

export type Order = {
  id: string;
  service: string; // app slug
  country: string; // country slug
  credits: number;
  status: string; // CREATED, ACTIVE, COMPLETED, REFUNDED, FAILED
  phone: string;
  expires_at: string | null;
  created_at: string;
  needs_review: boolean;
  can_cancel: boolean;
  sms: Sms[];
};

/** Still waiting on 5SIM or for a code: worth polling and showing as a SIM card. */
export const isLive = (o: Order) => o.status === "ACTIVE" || o.status === "CREATED";

/** The newest code on the order, if one came. */
export function codeOf(o: Order): string | undefined {
  for (let i = o.sms.length - 1; i >= 0; i--) if (o.sms[i].code) return o.sms[i].code;
  return undefined;
}

/** "482913" → "482 913", "12345678" → "1234 5678"; anything else as it came. */
export function formatCode(code: string): string {
  if (/^\d{6}$/.test(code)) return `${code.slice(0, 3)} ${code.slice(3)}`;
  if (/^\d{8}$/.test(code)) return `${code.slice(0, 4)} ${code.slice(4)}`;
  return code;
}

export const phoneOf = (o: Pick<Order, "phone">) => (o.phone.startsWith("+") ? o.phone : `+${o.phone}`);
