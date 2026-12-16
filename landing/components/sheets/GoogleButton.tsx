"use client";

import { useEffect, useRef, useState } from "react";
import { messageOf, publicPost, type Me, type SignedIn } from "@/lib/client";

type Gsi = {
  accounts: {
    id: {
      initialize(o: { client_id: string; callback: (r: { credential: string }) => void }): void;
      renderButton(el: HTMLElement, o: Record<string, string>): void;
    };
  };
};
declare global {
  interface Window {
    google?: Gsi;
  }
}

const GSI_SRC = "https://accounts.google.com/gsi/client";
let gsi: Promise<void> | null = null;

/** Loads Google's sign-in script once, and only when a sign-in sheet needs it. */
function loadGsi(): Promise<void> {
  if (window.google?.accounts?.id) return Promise.resolve();
  if (gsi && document.querySelector(`script[src="${GSI_SRC}"]`)) return gsi;
  gsi = new Promise<void>((resolve, reject) => {
    const s = document.createElement("script");
    s.src = GSI_SRC;
    s.async = true;
    s.onload = () => resolve();
    s.onerror = () => {
      gsi = null;
      s.remove();
      reject(new Error("Google sign-in could not load."));
    };
    document.head.appendChild(s);
  });
  return gsi;
}

/** "Continue with Google", shown only once the owner has set a Google web client ID. */
export default function GoogleButton({ onSignedIn, onError }: { onSignedIn: (r: SignedIn & { me: Me }) => void; onError: (msg: string) => void }) {
  const ref = useRef<HTMLDivElement>(null);
  const [clientId, setClientId] = useState<string | null>(null);

  useEffect(() => {
    let live = true;
    fetch("/v1/web-config", { headers: { Accept: "application/json" } })
      .then((r) => (r.ok ? r.json() : null))
      .then((c: { google_client_id?: string | null } | null) => {
        if (live) setClientId(c?.google_client_id ?? null);
      })
      .catch(() => {});
    return () => {
      live = false;
    };
  }, []);

  useEffect(() => {
    if (!clientId) return;
    let live = true;
    loadGsi()
      .then(() => {
        const id = window.google?.accounts.id;
        if (!live || !ref.current || !id) return;
        id.initialize({
          client_id: clientId,
          callback: async ({ credential }) => {
            try {
              onSignedIn(await publicPost<SignedIn & { me: Me }>("/v1/auth/google", { id_token: credential }));
            } catch (e) {
              onError(messageOf(e));
            }
          },
        });
        id.renderButton(ref.current, { theme: "filled_black", size: "large", shape: "pill", text: "continue_with" });
      })
      .catch(() => {});
    return () => {
      live = false;
    };
  }, [clientId, onSignedIn, onError]);

  if (!clientId) return null;
  return (
    <>
      <div className="sheet-or" aria-hidden>
        or
      </div>
      <div className="google-btn" data-testid="google-button" ref={ref} />
    </>
  );
}
