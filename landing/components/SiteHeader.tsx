"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { openSheet } from "@/lib/sheets";
import VesmoMark from "./VesmoMark";

/**
 * The signed-out header: logo, How it works, Prices, Sign in, Create account.
 * On phones: logo, Sign in and a menu button that holds the rest.
 */
export function SiteHeader({ variant = "landing" }: { variant?: "landing" }) {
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
        <VesmoMark size={28} />
        Vesmo
      </Link>
      <nav className="sh-links" aria-label="Main">
        <a href="#how">How it works</a>
        <a href="#prices">Prices</a>
      </nav>
      <div className="sh-actions" ref={box}>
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
            <a href="#how" onClick={() => setOpen(false)}>How it works</a>
            <a href="#prices" onClick={() => setOpen(false)}>Prices</a>
            <a href="#questions" onClick={() => setOpen(false)}>Questions</a>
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
      </div>
    </header>
  );
}

export default SiteHeader;
