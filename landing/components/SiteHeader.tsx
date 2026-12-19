"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { useSession } from "@/lib/session";
import { openSheet } from "@/lib/sheets";
import BrandPill from "./BrandPill";

/**
 * The landing header: the logo pill, How it works, Prices, Apps, Questions,
 * Sign in, Create account.
 * On phones: logo, Sign in and a menu button that holds the rest. The links
 * point at the homepage's sections so they work from every landing page. A
 * signed-in customer gets one "My numbers" link back to the shop instead.
 */
export function SiteHeader({ variant = "landing" }: { variant?: "landing" }) {
  const { status } = useSession();
  const signedIn = status === "signedIn";
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const away = (e: PointerEvent) => {
      if (box.current && !box.current.contains(e.target as Node)) setOpen(false);
    };
    const esc = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    document.addEventListener("pointerdown", away);
    document.addEventListener("keydown", esc);
    return () => {
      document.removeEventListener("pointerdown", away);
      document.removeEventListener("keydown", esc);
    };
  }, [open]);

  return (
    <header className={`sh sh-${variant} wrap`}>
      <Link href="/" className="brand" aria-label="Vesmo home">
        <BrandPill />
      </Link>
      <nav className="sh-links" aria-label="Main">
        <Link href="/#how">How it works</Link>
        <Link href="/#prices">Prices</Link>
        <Link href="/#apps">Apps</Link>
        <Link href="/#questions">Questions</Link>
      </nav>
      <div className="sh-actions" ref={box}>
        {signedIn ? (
          <Link href="/" className="sh-signin">
            My numbers
          </Link>
        ) : (
          <>
          <button type="button" className="sh-signin" onClick={() => openSheet("sign-in")}>
            Sign in
          </button>
          <button type="button" className="sh-create" onClick={() => openSheet("create-account")}>
            Create account
          </button>
          <button type="button" className="sh-menu-btn" aria-label="Menu" aria-expanded={open} onClick={() => setOpen((v) => !v)}>
            <svg viewBox="0 0 24 24" width="20" height="20" aria-hidden>
              <path d="M4 7h16M4 12h16M4 17h16" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
            </svg>
          </button>
          {open && (
            <div className="sh-menu">
              <Link href="/#how" onClick={() => setOpen(false)}>How it works</Link>
              <Link href="/#prices" onClick={() => setOpen(false)}>Prices</Link>
              <Link href="/#apps" onClick={() => setOpen(false)}>Apps</Link>
              <Link href="/#questions" onClick={() => setOpen(false)}>Questions</Link>
              <button
                type="button"
                onClick={() => {
                  setOpen(false);
                  openSheet("create-account");
                }}
              >
                Create account
              </button>
            </div>
          )}
          </>
        )}
      </div>
    </header>
  );
}

export default SiteHeader;
