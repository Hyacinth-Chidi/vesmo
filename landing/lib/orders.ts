"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { api } from "@/lib/client";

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

const VISIBLE_MS = 3000;
const HIDDEN_MS = 15000;
const hidden = () => typeof document !== "undefined" && document.visibilityState === "hidden";

/**
 * Keeps one order fresh while it is live: every 3 s while the tab is visible,
 * every 15 s while it is hidden, at once when the tab comes back, and not at
 * all once the order has finished. With `initial`, the first check waits one
 * interval instead of going out at once.
 */
export function usePolledOrder(id: string | null, initial?: Order) {
  const [order, setOrder] = useState<Order | null>(initial ?? null);
  const first = useRef(initial);
  const kick = useRef<() => Promise<void>>(async () => {});

  useEffect(() => {
    if (!id) return;
    let finished = first.current ? !isLive(first.current) : false;
    let unmounted = false;
    let busy = false;
    let timer: ReturnType<typeof setTimeout> | undefined;

    const schedule = (ms: number) => {
      clearTimeout(timer);
      if (!finished && !unmounted) timer = setTimeout(() => void tick(), ms);
    };
    const tick = async () => {
      if (busy || unmounted) return;
      busy = true;
      try {
        const o = await api<Order>(`/v1/orders/${encodeURIComponent(id)}`);
        if (unmounted) return;
        setOrder(o);
        finished = !isLive(o);
      } catch {
        // A dropped connection is not the end of the order: try again on the next beat.
      } finally {
        busy = false;
      }
      schedule(hidden() ? HIDDEN_MS : VISIBLE_MS);
    };
    const onVisibility = () => {
      if (finished || unmounted) return;
      if (hidden()) schedule(HIDDEN_MS);
      else {
        clearTimeout(timer);
        void tick();
      }
    };

    kick.current = async () => {
      clearTimeout(timer);
      finished = false;
      await tick();
    };
    if (first.current) schedule(hidden() ? HIDDEN_MS : VISIBLE_MS);
    else void tick();
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      unmounted = true;
      clearTimeout(timer);
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [id]);

  const reload = useCallback(() => kick.current(), []);
  return { order, reload, replace: setOrder };
}

/** "18:42" until expires_at (h:mm:ss past an hour), ticking every second; "0:00" once it has passed. */
export function useCountdown(expiresAt: string | null): string | undefined {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!expiresAt) return;
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, [expiresAt]);
  if (!expiresAt) return undefined;
  const left = Math.max(0, Math.floor((Date.parse(expiresAt) - now) / 1000));
  const h = Math.floor(left / 3600);
  const m = Math.floor((left % 3600) / 60);
  const s = String(left % 60).padStart(2, "0");
  return h > 0 ? `${h}:${String(m).padStart(2, "0")}:${s}` : `${m}:${s}`;
}
