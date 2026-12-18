// Shapes of the /admin/v1 API responses (backend/internal/httpapi/admin*.go).

export type AdminMe = { id: number; email: string; two_step: boolean };

export type ServiceProfit = { product: string; orders: number; earnings_usd4: number };

export type AlertRow = {
  id: number; key: string; message: string; count: number;
  first_at: string; last_at: string; resolved_at: string | null;
};

/** Money in USD4 ($0.0001). Earnings are the markup on delivered numbers; top-ups are customers' money, never earnings. */
export type Dashboard = {
  fivesim_balance_usd4: number | null; fivesim_error?: string;
  earnings_usd4: number; topups_usd4: number; spend_usd4: number;
  top_services: ServiceProfit[]; credits_held: number; balances_usd4: number;
  /** Today's naira rate (kobo per $1 × 10⁴) for the ≈ ₦ figures; 0 when there is none. */
  ngn_rate_e4: number; negative_accounts: number;
  active_orders: number; success_rate_bp: number; review_queue: number; open_reconcile: number;
  open_alerts: AlertRow[];
  series: Series;
  previous: Totals | null;
};

export type Totals = { earnings_usd4: number; topups_usd4: number; spend_usd4: number };
export type SeriesPoint = Totals & { at: string };
export type Series = { bucket: "hour" | "day" | "week" | "month"; points: SeriesPoint[] };

export type LedgerEntry = {
  id: number; user_id: number; kind: string; amount: number; order_id: number | null;
  payment_id: number | null; admin_id: number | null; reason: string; created_at: string;
};

export type OrderRow = {
  id: number; public_id: string; user_id: number; email: string; product: string; country: string;
  status: string; credits: number; cost_usd4: number | null; phone: string | null; needs_review: boolean; created_at: string;
};

export type SMSRow = { sender: string | null; text: string; code: string | null; received_at: string };
export type EventRow = { from: string | null; to: string; note: string; at: string };

export type OrderDetail = OrderRow & {
  fivesim_id: number | null; operator: string | null; max_cost_usd4: number; credit_value_usd6: number;
  expires_at: string | null; problem_note: string | null;
  sms: SMSRow[]; events: EventRow[]; ledger: LedgerEntry[];
};

export type PaymentRow = {
  id: number; public_id: string; reference: string; user_id: number; email: string;
  provider: "korapay" | "play"; status: string; pack_credits: number;
  /** The *_kobo amounts are in this currency's minor unit; the *_usd4 values are set once settled. */
  currency: string; expected_kobo: number; paid_kobo: number | null; provider_fee_kobo: number; google_fee_kobo: number;
  paid_usd4: number | null; fees_usd4: number | null; credits_granted: number | null;
  /** What a Google Play buyer paid, in their currency (micros), once Google reports the order. */
  play_currency: string | null; play_total_micros: number | null;
  provider_ref: string | null; has_billing_choice_token: boolean; google_reported_at: string | null;
  google_report_error: string | null; google_refund_reported_at: string | null; note: string;
  created_at: string; settled_at: string | null;
};

export type UserRow = {
  id: number; public_id: string; email: string; name: string; balance: number;
  email_verified: boolean; blocked: boolean; created_at: string;
};

export type UserDetail = UserRow & { ledger: LedgerEntry[]; orders: OrderRow[]; payments: PaymentRow[] };

/** usd_cents is the base price; fixed the owner's fixed prices and prices what customers pay today, by currency code. */
export type Pack = {
  id: number; name: string; credits: number; usd_cents: number; fixed: Record<string, number>; prices: Record<string, number>;
  korapay_kobo: number; play_product_id: string | null; badge: string; sort: number; active: boolean;
};

/** A pack's lowest price that still covers a payment method's fees, in one currency. */
export type Floor = { pack_id: number; method: "korapay"; currency: string; floor_minor: number; price_minor: number; below: boolean };

export type Settings = {
  fx_kobo_per_usd: number; default_markup_bp: number; credit_value_kobo: number; credit_value_usd6: number; min_price_credits: number;
  min_success_rate_bp: number; max_active_orders: number; cancel_limit_per_hour: number; low_balance_usd4: number;
  public_api_url: string; website_url: string; google_web_client_id: string; korapay_public_key: string; korapay_in_app: boolean;
  play_package_name: string; rtdn_audience: string; rtdn_service_account: string;
  owner_alert_email: string; korapay_fee_bp: number; google_external_fee_bp: number; play_fee_bp: number;
  updated_at: string; configured: boolean; floors: Floor[]; warning_credits_bought_cheaper?: number;
};

/** A currency customers can pay in. rate_e4: minor units per $1 × 10⁴. */
export type CurrencyRow = {
  code: string; symbol: string; digits: number; enabled: boolean; rate_e4: number; rate_at: string | null;
  pinned_rate_e4: number | null; margin_bp: number; step_minor: number; min_minor: number; stale: boolean;
};
export type Currencies = { currencies: CurrencyRow[]; source: { name: string; url: string } };
export type Markup = { product: string; markup_bp: number };

export type ServiceItem = {
  slug: string; name: string; popular_rank: number | null; in_stock: boolean; country_count: number;
  logo_source?: "upload" | "bundled" | null;
};

export type SecretItem = { name: string; set: boolean; masked?: string; updated_at?: string };

export type ReconcileItem = { id: number; kind: string; ref: string; detail: string; created_at: string; resolved_at: string | null };

export type AuditEntry = {
  id: number; admin_id: number | null; admin_email: string | null; action: string; target: string;
  detail: unknown; ip: string; at: string;
};

export type SupportStatus = "open" | "answered" | "closed";
export type SupportRow = {
  id: string; topic: string; status: SupportStatus; user_id: number; email: string;
  preview: string; last_author: "customer" | "support"; last_message_at: string; created_at: string;
};
export type SupportMessage = { id: number; author: "customer" | "support"; body: string; at: string; admin_id: number | null };
export type SupportDetail = {
  id: string; topic: string; status: SupportStatus; created_at: string; messages: SupportMessage[];
  customer: { id: number; email: string; name: string; balance: number };
  order: { id: number; public_id: string; service: string; country: string; status: string; credits: number; phone: string } | null;
};
export type SupportCounts = Record<SupportStatus, number>;
