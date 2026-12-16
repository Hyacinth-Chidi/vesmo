"use client";

import { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { toast } from "@/components/Toast";
import { digits } from "@/lib/api";
import { ApiError, api, messageOf } from "@/lib/client";
import { useSession } from "@/lib/session";
import { onSignedInOnce, openSheet, type SheetName } from "@/lib/sheets";

export type Buy = { service: string; country: string; credits: number };
type Pending = Buy & { key: string };

/** A purchase waiting for sign-in or email verification. Session storage, so it survives a reload but not a new tab. */
const PENDING = "vesmo.pendingBuy";

function hold(p: Pending): void {
  try {
    sessionStorage.setItem(PENDING, JSON.stringify(p));
  } catch {
    // Private mode: the customer taps Buy again after signing in.
  }
}

/** Removes the pending buy before returning it, so it can only be bought once. */
function take(): Pending | null {
  try {
    const raw = sessionStorage.getItem(PENDING);
    sessionStorage.removeItem(PENDING);
    const p = raw ? (JSON.parse(raw) as Partial<Pending>) : null;
    return p && typeof p.service === "string" && typeof p.country === "string" && Number.isFinite(p.credits) && typeof p.key === "string"
      ? (p as Pending)
      : null;
  } catch {
    return null;
  }
}

function newKey(): string {
  return typeof crypto !== "undefined" && typeof crypto.randomUUID === "function"
    ? crypto.randomUUID()
    : `${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`;
}

/**
 * Buys a number. Signed out, the purchase waits in session storage while the
 * sign-in sheet is open and goes through once the customer is signed in.
 * onPriceChange hears the new price when the price moved since it was shown.
 */
export function useBuy(onPriceChange?: (b: Buy) => void): { buy(b: Buy): Promise<void>; busy: boolean } {
  const { status } = useSession();
  const router = useRouter();
  const [busy, setBusy] = useState(false);
  const deps = useRef({ router, onPriceChange });
  const resumeRef = useRef<() => void>(() => {});
  const waitingForSession = useRef(false);

  async function post(p: Pending): Promise<void> {
    setBusy(true);
    try {
      const o = await api<{ id: string }>("/v1/orders", {
        method: "POST",
        body: { service: p.service, country: p.country, credits: p.credits, idempotency_key: p.key },
      });
      toast("Number ready", "success");
      deps.current.router.push(`/numbers/?id=${encodeURIComponent(o.id)}`);
    } catch (e) {
      const code = e instanceof ApiError ? e.code : "";
      if (code === "price_changed") {
        const credits = Number((e as ApiError).extra.current_credits);
        deps.current.onPriceChange?.({ service: p.service, country: p.country, credits });
        toast(`The price changed to V ${digits(credits)}. Tap Buy again.`, "info");
      } else if (code === "insufficient_credits") {
        toast("Not enough vCredits", "error");
        deps.current.router.push("/wallet/");
      } else if (code === "email_unverified") {
        wait(p, "verify-email");
      } else if (e instanceof ApiError && e.status === 401) {
        wait(p, "sign-in");
      } else {
        toast(messageOf(e), "error");
      }
    } finally {
      setBusy(false);
    }
  }

  function resume(): void {
    const p = take();
    if (p) void post(p);
  }

  function wait(p: Pending, sheet: SheetName | null): void {
    hold(p);
    onSignedInOnce(resume);
    if (sheet) openSheet(sheet);
  }

  useEffect(() => {
    deps.current = { router, onPriceChange };
    resumeRef.current = resume;
  });

  // Signed in (now, or on a reload with a purchase waiting): buy it.
  useEffect(() => {
    if (status === "signedIn") {
      resumeRef.current();
    } else if (status === "signedOut" && waitingForSession.current) {
      waitingForSession.current = false;
      openSheet("sign-in");
    }
  }, [status]);

  async function buy(b: Buy): Promise<void> {
    const p = { ...b, key: newKey() };
    if (status === "signedIn") return post(p);
    if (status === "loading") {
      // The session is still being checked: wait for it rather than ask to sign in.
      waitingForSession.current = true;
      return wait(p, null);
    }
    wait(p, "sign-in");
  }

  return { buy, busy };
}
