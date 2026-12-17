"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { createContext, useCallback, useContext, useEffect, useRef, useState, useSyncExternalStore, type ReactNode } from "react";
import { SimCard } from "@/components/SimCard";
import { BuyPanel } from "@/components/shop/BuyPanel";
import { toast } from "@/components/Toast";
import type { FrameBuild } from "@/lib/catalog";
import { api } from "@/lib/client";
import { FrameDataProvider, useNames } from "@/lib/frameData";
import { codeOf, formatPhone, isLive, phoneOf, useCountdown, type Order } from "@/lib/orders";
import { openSheet } from "@/lib/sheets";
import { useSession } from "@/lib/session";
import { PhoneTabBar, type Tab } from "./PhoneTabBar";
import { SignedInHeader } from "./SignedInHeader";

const PHONE = "(max-width: 899px)";
function subscribe(cb: () => void) {
  const m = typeof window.matchMedia === "function" ? window.matchMedia(PHONE) : null;
  m?.addEventListener("change", cb);
  return () => m?.removeEventListener("change", cb);
}
const isPhoneNow = () => (typeof window.matchMedia === "function" ? window.matchMedia(PHONE).matches : false);
function useIsPhone() {
  return useSyncExternalStore(subscribe, isPhoneNow, () => false);
}

/** Signs out and goes home with a toast, without the sign-in sheet a lapsed session gets. */
const Leave = createContext<(message?: string) => Promise<void>>(async () => {});

/** The frame's way out: sign out, toast `message` (default "You're signed out."), go home. */
export function useLeave() {
  return useContext(Leave);
}

/** Where to come back to after signing in: this page, without any sheet in the address. */
function here(): string {
  const p = new URLSearchParams(window.location.search);
  p.delete("sheet");
  p.delete("next");
  const q = p.toString();
  return window.location.pathname + (q ? `?${q}` : "");
}

/**
 * Every signed-in page: header with balance and avatar, the buy panel on the
 * left and the page on the right. On phones, the page with the app's bottom
 * menu (and on Services, the buy panel itself). No footer.
 */
export function AppFrame({ children, tab, build }: { children: ReactNode; tab: Tab; build: FrameBuild }) {
  const { status, me, signOut } = useSession();
  const router = useRouter();
  const phone = useIsPhone();
  const leaving = useRef(false);

  useEffect(() => {
    if (status === "signedOut" && !leaving.current) openSheet("sign-in", here());
  }, [status]);

  const leave = useCallback(
    async (message = "You're signed out.") => {
      leaving.current = true;
      await signOut();
      toast(message, "info");
      router.push("/");
    },
    [signOut, router],
  );

  if (status !== "signedIn" || !me) return <FrameSkeleton signedOut={status === "signedOut"} />;

  return (
    <FrameDataProvider value={build}>
      <Leave.Provider value={leave}>
        <div className="af" data-tab={tab}>
          <SignedInHeader me={me} onSignOut={() => void leave()} />
          {phone && tab === "services" ? (
            <main className="af-phone">
              <ActiveStrip />
              <BuyPanel popular={build.popular} countries={build.countries} />
            </main>
          ) : (
            <div className="af-grid">
              <aside className="af-panel">
                <BuyPanel popular={build.popular} countries={build.countries} />
              </aside>
              <main className="af-main">{children}</main>
            </div>
          )}
          <PhoneTabBar tab={tab} />
        </div>
      </Leave.Provider>
    </FrameDataProvider>
  );
}

/** On the phone's Services tab: the number waiting for a code, if there is one. */
function ActiveStrip() {
  const [o, setO] = useState<Order | null>(null);
  const names = useNames();
  const countdown = useCountdown(o?.expires_at ?? null);
  useEffect(() => {
    let live = true;
    void api<{ orders: Order[] }>("/v1/orders?active=1")
      .then((r) => live && setO(r.orders.find(isLive) ?? null))
      .catch(() => {});
    return () => {
      live = false;
    };
  }, []);
  if (!o) return null;
  return (
    <Link href={`/numbers/?id=${encodeURIComponent(o.id)}`} className="af-strip">
      <SimCard compact phone={formatPhone(phoneOf(o))} service={names.service(o.service)} code={codeOf(o)} countdown={countdown} />
    </Link>
  );
}

function FrameSkeleton({ signedOut }: { signedOut: boolean }) {
  return (
    <div className="af" aria-busy={!signedOut}>
      <div className="af-top" aria-hidden>
        <span className="sk" style={{ width: 120, height: 28 }} />
        <span className="sk" style={{ width: 180, height: 42, borderRadius: 21 }} />
      </div>
      {signedOut ? (
        <div className="af-gate">
          <p>Sign in to see this page.</p>
          <button type="button" className="pill" onClick={() => openSheet("sign-in", here())}>
            Sign in
          </button>
        </div>
      ) : (
        <div className="af-grid" aria-hidden>
          <span className="sk" style={{ height: 420, borderRadius: 24 }} />
          <span className="sk" style={{ height: 260, borderRadius: 24 }} />
        </div>
      )}
    </div>
  );
}

export default AppFrame;
