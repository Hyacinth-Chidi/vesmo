"use client";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import AppLogo from "@/components/AppLogo";
import VCoin from "@/components/VCoin";
import { toast } from "@/components/Toast";
import { digits, getPacks, type Pack, type PackList } from "@/lib/api";
import { api, ApiError, messageOf } from "@/lib/client";
import { formatMinor, formatPaid } from "@/lib/currency";
import { useNames } from "@/lib/frameData";
import { openKorapay, type Outcome, type Popup } from "@/lib/korapay";
import { codeOf, type Order } from "@/lib/orderFormat";
import { priceCountry } from "@/lib/priceCountry";
import { useSession } from "@/lib/session";
import { openSheet } from "@/lib/sheets";

type Payment = { payment_id: string; status: string; credits_granted: number | null };
type Started = Payment & { popup: Popup };
type Entry = {
  id: number;
  kind: string;
  amount: number;
  created_at: string;
  order_id: string | null;
  paid: { minor: number; currency: string } | null;
};

const FAILED = "The payment didn't go through.";
const PROCESSING = "Your payment is still processing. Your vCredits arrive as soon as Korapay confirms.";

function currencyName(code: string): string {
  try {
    return new Intl.DisplayNames(["en"], { type: "currency" }).of(code) ?? code;
  } catch {
    return code;
  }
}

/** The pack that starts selected: the one with a badge, else the first. */
function startPack(packs: Pack[]): number | null {
  return (packs.find((p) => p.badge) ?? packs[0])?.id ?? null;
}

/** "today 10:14" for today, else "14 Dec" (with the year when it isn't this year). */
function when(iso: string): string {
  const d = new Date(iso);
  const now = new Date();
  if (d.toDateString() === now.toDateString()) {
    return "today " + d.toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });
  }
  return d.toLocaleDateString("en-GB", {
    day: "numeric",
    month: "short",
    ...(d.getFullYear() === now.getFullYear() ? {} : { year: "numeric" }),
  });
}

const reducedMotion = () =>
  typeof window.matchMedia === "function" && window.matchMedia("(prefers-reduced-motion: reduce)").matches;

/** The balance, rolling to its new value when it changes. Screen readers get the value itself. */
function RollingBalance({ value }: { value: number }) {
  const [shown, setShown] = useState(value);
  const from = useRef(value);
  useEffect(() => {
    const start = from.current;
    from.current = value;
    if (start === value) return;
    if (reducedMotion() || typeof window.requestAnimationFrame !== "function") {
      const t = setTimeout(() => setShown(value), 0);
      return () => clearTimeout(t);
    }
    const t0 = performance.now();
    let raf = 0;
    const step = (t: number) => {
      const k = Math.min(1, (t - t0) / 600);
      setShown(Math.round(start + (value - start) * (1 - (1 - k) ** 3)));
      if (k < 1) raf = requestAnimationFrame(step);
    };
    raf = requestAnimationFrame(step);
    return () => cancelAnimationFrame(raf);
  }, [value]);
  return (
    <>
      <span className="sr-only">{digits(value)} vCredits</span>
      <span className="wv-num num" aria-hidden="true">
        {digits(shown)}
      </span>
    </>
  );
}

/** Wallet: the balance, packs in the customer's currency paid through Korapay's pop-up, and history. */
export function WalletView() {
  const { me, reloadMe } = useSession();
  const names = useNames();
  const [country] = useState(priceCountry);
  const [list, setList] = useState<PackList | null | "error">(null);
  const [packsAttempt, setPacksAttempt] = useState(0);
  const [selected, setSelected] = useState<number | null>(null);
  const [busy, setBusy] = useState(false);
  const paying = useRef(false);
  const [entries, setEntries] = useState<Entry[] | null | "error">(null);
  const [orders, setOrders] = useState<Record<string, Order>>({});
  const [historyAttempt, setHistoryAttempt] = useState(0);

  useEffect(() => {
    let live = true;
    void getPacks(country).then((p) => {
      if (!live) return;
      setList(p ?? "error");
      if (p) setSelected((id) => (id !== null && p.packs.some((k) => k.id === id) ? id : startPack(p.packs)));
    });
    return () => {
      live = false;
    };
  }, [country, packsAttempt]);

  useEffect(() => {
    let live = true;
    api<{ entries: Entry[] }>("/v1/me/ledger")
      .then((r) => live && setEntries(r.entries))
      .catch(() => live && setEntries("error"));
    api<{ orders: Order[] }>("/v1/orders")
      .then((r) => live && setOrders(Object.fromEntries(r.orders.map((o) => [o.id, o]))))
      .catch(() => {});
    return () => {
      live = false;
    };
  }, [historyAttempt]);

  const ready = list !== null && list !== "error" ? list : null;
  const currency = ready?.currency ?? null;
  const pack = ready?.packs.find((p) => p.id === selected) ?? null;

  const credited = useCallback(
    async (p: Payment) => {
      toast(`${digits(p.credits_granted ?? 0)} vCredits added`, "success");
      setHistoryAttempt((n) => n + 1);
      await reloadMe().catch(() => {});
    },
    [reloadMe],
  );

  /** After the pop-up: ask the server once, and say what happened. A closed
   *  pop-up only speaks up if the money arrived anyway. */
  const settle = useCallback(
    async (id: string, outcome: Outcome) => {
      if (outcome === "failed") {
        toast(FAILED, "error");
        return;
      }
      let p: Payment;
      try {
        p = await api<Payment>(`/v1/payments/${id}/check`, { method: "POST" });
      } catch {
        if (outcome === "success") toast(PROCESSING, "info");
        return;
      }
      if (p.status === "succeeded") await credited(p);
      else if (outcome === "success") toast(p.status === "failed" ? FAILED : PROCESSING, p.status === "failed" ? "error" : "info");
    },
    [credited],
  );

  async function pay() {
    if (!pack || !currency || paying.current) return;
    paying.current = true;
    setBusy(true);
    try {
      const r = await api<Started>("/v1/payments/korapay", {
        method: "POST",
        body: { pack_id: pack.id, currency: currency.code, amount_minor: pack.price_minor, checkout: "popup" },
      });
      let outcome: Outcome;
      try {
        outcome = await openKorapay(r.popup, currency.digits);
      } catch {
        toast("Couldn't open Korapay's checkout. Check your connection and try again.", "error");
        return;
      }
      await settle(r.payment_id, outcome);
    } catch (e) {
      if (e instanceof ApiError && e.code === "email_unverified") openSheet("verify-email", "/wallet/");
      else if (e instanceof ApiError && e.code === "price_changed") {
        setPacksAttempt((n) => n + 1);
        toast("Prices just updated. Check the new price and pay again.", "info");
      } else if (e instanceof ApiError && e.code === "currency_unavailable") {
        setPacksAttempt((n) => n + 1);
        toast(e.message, "error");
      } else if (!(e instanceof ApiError && e.status === 401)) toast(messageOf(e), "error");
    } finally {
      paying.current = false;
      setBusy(false);
    }
  }

  // Worth: the balance at the smallest pack's price per vCredit, in whole units.
  let worth: string | null = null;
  if (me && currency && ready && ready.packs.length > 0) {
    const small = ready.packs.reduce((a, b) => (b.credits < a.credits ? b : a));
    const unit = 10 ** currency.digits;
    const minor = Math.floor((me.balance * small.price_minor) / small.credits);
    worth = formatMinor(Math.floor(minor / unit) * unit, currency);
  }

  return (
    <div className="wv">
      <h1 className="sr-only">Wallet</h1>
      <div className="wv-bal">
        <VCoin size={64} />
        <div>
          {me && <RollingBalance value={me.balance} />}
          {worth && <p className="wv-worth">vCredits, worth about {worth}</p>}
        </div>
      </div>

      <section className="wv-sec" aria-labelledby="wv-top">
        <div className="wv-head">
          <h2 id="wv-top">Top up</h2>
          {currency && ready && ready.packs.length > 0 && <span className="wv-cur">Prices in {currencyName(currency.code)}</span>}
        </div>
        {list === null && (
          <div className="wv-packs" aria-hidden="true">
            {[0, 1, 2].map((i) => (
              <span key={i} className="sk wv-sk" />
            ))}
          </div>
        )}
        {list === "error" && (
          <div className="wv-msg">
            <p>Couldn&apos;t load prices.</p>
            <button type="button" className="ghost" onClick={() => setPacksAttempt((n) => n + 1)}>
              Try again
            </button>
          </div>
        )}
        {ready && !currency && (
          <div className="wv-msg">
            <p>Top-ups aren&apos;t available in your country yet.</p>
            <Link href="/account/">Change the country for prices</Link>
          </div>
        )}
        {ready && currency && ready.packs.length === 0 && (
          <div className="wv-msg">
            <p>No packs are on sale right now. Check back soon.</p>
          </div>
        )}
        {ready && currency && ready.packs.length > 0 && (
          <>
            <div className="wv-packs" role="radiogroup" aria-label="vCredit packs">
              {ready.packs.map((p) => {
                const price = formatMinor(p.price_minor, currency);
                return (
                  <label key={p.id} className={p.id === selected ? "wv-pack on" : "wv-pack"}>
                    <input
                      type="radio"
                      name="pack"
                      className="sr-only"
                      checked={p.id === selected}
                      onChange={() => setSelected(p.id)}
                      aria-label={`${digits(p.credits)} vCredits for ${price}${p.badge ? `, ${p.badge}` : ""}`}
                    />
                    {p.badge && <span className="wv-badge">{p.badge}</span>}
                    <span className="wv-v" aria-hidden="true">
                      <VCoin size={22} />
                      <span className="num">{digits(p.credits)}</span>
                    </span>
                    <span className="wv-price num" aria-hidden="true">
                      {price}
                    </span>
                  </label>
                );
              })}
            </div>
            {pack && (
              <div className="wv-paybar">
                <button type="button" className="pill wv-pay" onClick={() => void pay()} disabled={busy} aria-busy={busy}>
                  Pay {formatMinor(pack.price_minor, currency)}
                </button>
                <p>Card, bank transfer or mobile money, through Korapay</p>
              </div>
            )}
          </>
        )}
      </section>

      <section className="wv-sec" aria-labelledby="wv-history">
        <h2 id="wv-history">History</h2>
        {entries === null && (
          <div className="wv-list" aria-hidden="true">
            {[0, 1, 2].map((i) => (
              <div key={i} className="wv-row">
                <span className="sk sk-dot" />
                <span className="sk sk-line" />
              </div>
            ))}
          </div>
        )}
        {entries === "error" && (
          <div className="wv-msg">
            <p>Couldn&apos;t load your history.</p>
            <button type="button" className="ghost" onClick={() => setHistoryAttempt((n) => n + 1)}>
              Try again
            </button>
          </div>
        )}
        {Array.isArray(entries) && entries.length === 0 && (
          <p className="wv-empty">Nothing here yet. Top-ups, numbers and refunds show up here.</p>
        )}
        {Array.isArray(entries) && entries.length > 0 && (
          <ul className="wv-list" aria-label="History">
            {entries.map((e) => (
              <HistoryRow key={e.id} e={e} order={e.order_id ? orders[e.order_id] : undefined} names={names} />
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}

function HistoryRow({ e, order, names }: { e: Entry; order: Order | undefined; names: ReturnType<typeof useNames> }) {
  const service = order ? names.service(order.service) : null;
  const country = order ? names.country(order.country).name : null;
  let title: string;
  let sub: string;
  switch (e.kind) {
    case "topup":
      title = "Top up";
      sub = e.paid ? `Paid ${formatPaid(e.paid.minor, e.paid.currency)}, ${when(e.created_at)}` : when(e.created_at);
      break;
    case "purchase":
      title = service ? `${service} number` : "Number bought";
      sub = country ? `${country}, ${when(e.created_at)}` : when(e.created_at);
      break;
    case "refund":
      title = !order ? "Refund" : codeOf(order) ? "Refund, code didn't work" : "Refund, no code came";
      sub = service && country ? `${service}, ${country}, ${when(e.created_at)}` : when(e.created_at);
      break;
    case "bonus":
      title = "Bonus";
      sub = when(e.created_at);
      break;
    case "reversal":
      title = "Payment reversed";
      sub = when(e.created_at);
      break;
    default:
      title = "Adjustment";
      sub = when(e.created_at);
  }
  const amount = e.amount > 0 ? `+${digits(e.amount)}` : `−${digits(Math.abs(e.amount))}`;
  return (
    <li className="wv-row">
      {order ? <AppLogo slug={order.service} name={service ?? order.service} size={32} /> : <VCoin size={32} />}
      <span className="nm">
        {title}
        <span className="sub">{sub}</span>
      </span>
      <span className={e.amount > 0 ? "wv-amt num in" : "wv-amt num"}>{amount}</span>
    </li>
  );
}

export default WalletView;
