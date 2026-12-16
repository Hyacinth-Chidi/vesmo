"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { api, type Me } from "@/lib/client";
import { isLive, type Order } from "@/lib/orders";
import { IconAccount, IconOrders, IconSignOut, IconSupport, IconWallet } from "./icons";

export function initials(me: Pick<Me, "name" | "email">): string {
  const words = me.name.trim().split(/\s+/).filter(Boolean);
  if (words.length >= 2) return (words[0][0] + words[words.length - 1][0]).toUpperCase();
  if (words.length === 1) return words[0].slice(0, 2).toUpperCase();
  return me.email.slice(0, 1).toUpperCase();
}

/** The avatar and its menu: who you are, your pages, and Sign out. */
export function AvatarMenu({ me, onSignOut }: { me: Me; onSignOut: () => void }) {
  const [open, setOpen] = useState(false);
  const [count, setCount] = useState<number | null>(null);
  const box = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    let live = true;
    void api<{ orders: Order[] }>("/v1/orders?active=1")
      .then((r) => live && setCount(r.orders.filter(isLive).length))
      .catch(() => {});
    const away = (e: PointerEvent) => {
      if (box.current && !box.current.contains(e.target as Node)) setOpen(false);
    };
    const esc = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    document.addEventListener("pointerdown", away);
    document.addEventListener("keydown", esc);
    return () => {
      live = false;
      document.removeEventListener("pointerdown", away);
      document.removeEventListener("keydown", esc);
    };
  }, [open]);

  const close = () => setOpen(false);
  return (
    <div className="am" ref={box}>
      <button type="button" className="am-avatar" aria-label="Account menu" aria-expanded={open} onClick={() => setOpen((v) => !v)}>
        {initials(me)}
      </button>
      {open && (
        <nav className="am-menu" aria-label="Account menu">
          <div className="am-who">
            <div className="am-name">{me.name || me.email}</div>
            {me.name && <div className="am-email">{me.email}</div>}
          </div>
          <Link href="/numbers/" onClick={close}>
            <IconOrders />
            <span>Your numbers</span>
            {count !== null && count > 0 && <span className="am-count num">{count}</span>}
          </Link>
          <Link href="/wallet/" onClick={close}>
            <IconWallet />
            <span>Wallet</span>
          </Link>
          <Link href="/support/" onClick={close}>
            <IconSupport />
            <span>Support</span>
            {me.support_unread > 0 && <span className="am-count num">{me.support_unread}</span>}
          </Link>
          <Link href="/account/" onClick={close}>
            <IconAccount />
            <span>Account</span>
          </Link>
          <button
            type="button"
            className="am-out"
            onClick={() => {
              close();
              onSignOut();
            }}
          >
            <IconSignOut />
            <span>Sign out</span>
          </button>
        </nav>
      )}
    </div>
  );
}

export default AvatarMenu;
