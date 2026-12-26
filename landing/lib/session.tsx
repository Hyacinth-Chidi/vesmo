"use client";

import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { api, finishPendingSignOut, hasHint, logout, onSignedOut, refreshSession, setAccessToken, setHint, showSignedOut, type Me, type SignedIn } from "@/lib/client";

export type SessionStatus = "loading" | "signedOut" | "signedIn";

type Session = {
  status: SessionStatus;
  me: Me | null;
  signedIn(r: SignedIn & { me: Me }): void;
  signOut(): Promise<void>;
  reloadMe(): Promise<void>;
};

const SessionContext = createContext<Session | null>(null);

/**
 * Knows whether the visitor is signed in. With no hint, signed-out pages skip
 * the server entirely; eager pages (account pages) always try the cookie.
 */
export function SessionProvider({ children, eager = false }: { children: ReactNode; eager?: boolean }) {
  const [status, setStatus] = useState<SessionStatus>("loading");
  const [me, setMe] = useState<Me | null>(null);

  useEffect(() => {
    let live = true;
    (async () => {
      await finishPendingSignOut();
      if (!eager && !hasHint()) {
        if (live) setStatus("signedOut");
        return;
      }
      try {
        const r = await refreshSession();
        if (!r) {
          if (live) setStatus("signedOut");
          return;
        }
        const m = r.me ?? (await api<Me>("/v1/me"));
        if (live) {
          setMe(m);
          setStatus("signedIn");
        }
      } catch {
        // Offline or the server is down: show signed out, but keep the hint
        // so the next visit tries again.
        if (!live) return;
        showSignedOut();
        setStatus("signedOut");
      }
    })();
    return () => {
      live = false;
    };
  }, [eager]);

  useEffect(
    () =>
      onSignedOut(() => {
        setMe(null);
        setStatus("signedOut");
      }),
    [],
  );

  const signedIn = useCallback((r: SignedIn & { me: Me }) => {
    setAccessToken(r.access_token);
    setHint(true);
    setMe(r.me);
    setStatus("signedIn");
  }, []);

  const signOut = useCallback(async () => {
    await logout();
    setMe(null);
    setStatus("signedOut");
  }, []);

  const reloadMe = useCallback(async () => {
    setMe(await api<Me>("/v1/me"));
  }, []);

  const value = useMemo(() => ({ status, me, signedIn, signOut, reloadMe }), [status, me, signedIn, signOut, reloadMe]);
  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>;
}

export function useSession(): Session {
  const s = useContext(SessionContext);
  if (!s) throw new Error("useSession must be used inside SessionProvider");
  return s;
}
