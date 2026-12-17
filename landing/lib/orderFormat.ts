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

// Country codes with two digits; 1 and 7 have one, the rest three. Same list as the app.
const TWO_DIGIT_CODES = new Set(
  "20 27 30 31 32 33 34 36 39 40 41 43 44 45 46 47 48 49 51 52 53 54 55 56 57 58 60 61 62 63 64 65 66 81 82 84 86 90 91 92 93 94 95 98".split(" "),
);

/** "+447700900461" → "+44 7700 900461", "+15550001234" → "+1 555 000 1234", as the app shows them. For display only; copy the plain number. */
export function formatPhone(raw: string): string {
  const d = raw.replace(/\D/g, "");
  if (d.length < 7) return raw;
  const ccLen = d[0] === "1" || d[0] === "7" ? 1 : TWO_DIGIT_CODES.has(d.slice(0, 2)) ? 2 : 3;
  const cc = d.slice(0, ccLen);
  const rest = d.slice(ccLen);
  if (ccLen === 1 && rest.length === 10) return `+${cc} ${rest.slice(0, 3)} ${rest.slice(3, 6)} ${rest.slice(6)}`;
  if (rest.length <= 4) return `+${cc} ${rest}`;
  return `+${cc} ${rest.slice(0, 4)} ${rest.slice(4)}`;
}
