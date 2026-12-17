"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import AppLogo from "@/components/AppLogo";
import { SimCard } from "@/components/SimCard";
import { toast } from "@/components/Toast";
import { digits } from "@/lib/api";
import { api, messageOf } from "@/lib/client";
import { useNames } from "@/lib/frameData";
import { codeOf, formatCode, formatPhone, isLive, phoneOf, useCountdown, usePolledOrder, type Order } from "@/lib/orders";
import { useSession } from "@/lib/session";

type List = { orders: Order[] };

/** The customer's numbers: live ones as SIM cards, then the earlier ones with their codes. */
export function NumbersView({ focus }: { focus?: string }) {
  const { status } = useSession();
  const [active, setActive] = useState<Order[] | null>(null);
  const [history, setHistory] = useState<Order[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [focused] = useState<string | null>(
    () => focus ?? (typeof window === "undefined" ? null : new URLSearchParams(window.location.search).get("id")),
  );

  const [attempt, setAttempt] = useState(0);
  const reload = useCallback(async () => setAttempt((n) => n + 1), []);

  useEffect(() => {
    if (status !== "signedIn") return;
    let live = true;
    Promise.all([api<List>("/v1/orders?active=1"), api<List>("/v1/orders")]).then(
      ([a, h]) => {
        if (!live) return;
        setActive(a.orders.filter(isLive));
        setHistory(h.orders.filter((o) => !isLive(o)));
        setFailed(false);
      },
      () => {
        if (live) setFailed(true);
      },
    );
    return () => {
      live = false;
    };
  }, [status, attempt]);

  if (failed && active === null) {
    return (
      <section className="nv" aria-label="Your numbers">
        <h1 className="nv-h">Your numbers</h1>
        <p className="nv-empty">
          Couldn&apos;t load your numbers.{" "}
          <button type="button" className="link-btn" onClick={() => void reload()}>
            Try again
          </button>
        </p>
      </section>
    );
  }

  return (
    <section className="nv" aria-label="Your numbers">
      <h1 className="nv-h">Your numbers</h1>
      {active === null ? (
        <NumbersSkeleton />
      ) : active.length === 0 ? (
        <p className="nv-empty">
          No active numbers. Pick an app to get one: the code shows up here.
        </p>
      ) : (
        active.map((o) => <ActiveOrder key={o.id} initial={o} focused={o.id === focused} onSettled={reload} />)
      )}
      {history !== null && history.length > 0 && (
        <>
          <div className="nv-label">Earlier</div>
          <ul className="nv-list">
            {history.map((o) => (
              <EarlierRow key={o.id} o={o} focused={o.id === focused} />
            ))}
          </ul>
        </>
      )}
    </section>
  );
}

function ActiveOrder({ initial, focused, onSettled }: { initial: Order; focused: boolean; onSettled: () => Promise<void> }) {
  const { order, replace } = usePolledOrder(initial.id, initial);
  const o = order ?? initial;
  const names = useNames();
  const { reloadMe } = useSession();
  const service = names.service(o.service);
  const country = names.country(o.country);
  const code = codeOf(o);
  const countdown = useCountdown(o.expires_at);
  const [confirm, setConfirm] = useState<null | "cancel" | "used">(null);
  const [busy, setBusy] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  const live = isLive(o);

  useEffect(() => {
    if (focused) ref.current?.scrollIntoView?.({ block: "center", behavior: "smooth" });
  }, [focused]);

  // Once it finishes (here or on the server), it moves to Earlier.
  useEffect(() => {
    if (!live) void onSettled();
  }, [live, onSettled]);

  async function act(kind: "cancel" | "used" | "done") {
    setBusy(true);
    try {
      const r = await api<Order>(`/v1/orders/${encodeURIComponent(o.id)}/${kind}`, { method: "POST" });
      if (kind === "cancel") toast(`Number cancelled. V ${digits(o.credits)} are back in your balance.`, "success");
      if (kind === "used") toast(`Thanks for telling us. V ${digits(o.credits)} are back in your balance.`, "success");
      if (kind !== "done") void reloadMe().catch(() => {});
      replace(r);
    } catch (e) {
      toast(messageOf(e), "error");
    } finally {
      setBusy(false);
      setConfirm(null);
    }
  }

  async function copy(text: string, what: string) {
    try {
      await navigator.clipboard.writeText(text);
      toast(`${what} copied`, "success");
    } catch {
      toast(`Couldn't copy. Select the ${what.toLowerCase()} and copy it yourself.`, "error");
    }
  }

  const sms = o.sms[o.sms.length - 1];
  return (
    <div className={`nv-active${focused ? " focus" : ""}`} ref={ref}>
      <SimCard phone={formatPhone(phoneOf(o))} service={service} code={code} countdown={countdown} country={country} />
      <div className="nv-side">
        {code ? (
          <>
            <p className="nv-say">Use this code in {service}.</p>
            {sms?.text && <p className="nv-msg">{sms.text}</p>}
          </>
        ) : (
          <p className="nv-say">Use this number in {service}. The code appears here the moment it arrives.</p>
        )}
        {confirm ? (
          <div className="nv-confirm">
            <p>
              {confirm === "cancel"
                ? `Cancel this number? Your V ${digits(o.credits)} come back.`
                : `Does ${service} say this number is already used? Your V ${digits(o.credits)} come back.`}
            </p>
            <div className="nv-actions">
              <button type="button" className="pill" disabled={busy} onClick={() => void act(confirm)}>
                {confirm === "cancel" ? "Yes, cancel" : "Yes, refund me"}
              </button>
              <button type="button" className="ghost" disabled={busy} onClick={() => setConfirm(null)}>
                Keep it
              </button>
            </div>
          </div>
        ) : code ? (
          <div className="nv-actions">
            <button type="button" className="pill" onClick={() => void copy(code, "Code")}>
              Copy code
            </button>
            <button type="button" className="ghost" disabled={busy || !live} onClick={() => void act("done")}>
              Done
            </button>
            <a className="ghost" href={`/support/?new=1&order=${encodeURIComponent(o.id)}`}>
              Code didn&apos;t work
            </a>
          </div>
        ) : (
          <div className="nv-actions">
            <button type="button" className="pill" onClick={() => void copy(phoneOf(o), "Number")}>
              Copy number
            </button>
            {o.can_cancel && (
              <button type="button" className="ghost" disabled={busy} onClick={() => setConfirm("cancel")}>
                Cancel and refund
              </button>
            )}
            {live && (
              <button type="button" className="ghost" disabled={busy} onClick={() => setConfirm("used")}>
                Number already used
              </button>
            )}
          </div>
        )}
      </div>
    </div>
  );
}

function EarlierRow({ o, focused }: { o: Order; focused: boolean }) {
  const names = useNames();
  const service = names.service(o.service);
  const code = codeOf(o);
  const tag = o.status === "COMPLETED" ? (o.needs_review ? "Under review" : "Done") : "Refunded";
  return (
    <li className={`nv-row${focused ? " focus" : ""}`}>
      <AppLogo slug={o.service} name={service} size={32} />
      <span className="nm">
        {service}
        <span className="sub">{formatPhone(phoneOf(o))}</span>
      </span>
      {code ? <span className="num nv-code">{formatCode(code)}</span> : o.status !== "COMPLETED" && <span className="nv-none">No code came</span>}
      <span className="nv-tag">{tag}</span>
    </li>
  );
}

function NumbersSkeleton() {
  return (
    <div className="nv-active" aria-hidden>
      <span className="sk simcard-sk" />
      <div className="nv-side">
        <span className="sk sk-line" />
        <span className="sk sk-line" />
      </div>
    </div>
  );
}

export default NumbersView;
