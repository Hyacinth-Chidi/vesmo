"use client";

import Link from "next/link";
import VesmoMark from "./VesmoMark";
import {
  Bell, CreditCard, FileText, History, LayoutDashboard, LogOut, Menu as MenuIcon, MessageCircle, Package, Settings, Smartphone,
  Tag, Users, X, type LucideIcon,
} from "lucide-react";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { usePathname, useRouter } from "next/navigation";
import { api } from "@/lib/api";
import { clearSession } from "@/lib/session";
import { queryClient } from "@/lib/queryClient";
import type { AdminMe, SupportCounts } from "@/lib/types";

export const NAV: { href: string; label: string; icon: LucideIcon }[] = [
  { href: "/", label: "Dashboard", icon: LayoutDashboard },
  { href: "/orders", label: "Orders", icon: Smartphone },
  { href: "/customers", label: "Customers", icon: Users },
  { href: "/payments", label: "Payments", icon: CreditCard },
  { href: "/support", label: "Support", icon: MessageCircle },
  { href: "/pricing", label: "Pricing", icon: Tag },
  { href: "/packs", label: "Packs", icon: Package },
  { href: "/review", label: "Review & alerts", icon: Bell },
  { href: "/settings", label: "Settings", icon: Settings },
  { href: "/legal", label: "Legal pages", icon: FileText },
  { href: "/audit", label: "Audit log", icon: History },
];

function isCurrent(path: string, href: string) {
  const p = path.replace(/\/$/, "") || "/";
  return href === "/" ? p === "/" : p === href || p.startsWith(href + "/");
}

export default function Shell({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const [me, setMe] = useState<AdminMe | null>(null);
  // The phone menu is open for the page it was opened on; navigating closes it.
  const [openOn, setOpenOn] = useState<string | null>(null);
  const open = openOn === pathname;

  const [waiting, setWaiting] = useState(0);
  const menuButton = useRef<HTMLButtonElement>(null);
  const closeButton = useRef<HTMLButtonElement>(null);
  const wasOpen = useRef(false);

  // While the phone sidebar is open: focus starts on its close button, Escape
  // closes it and the page behind can't scroll. Closing hands focus back to Menu.
  useEffect(() => {
    if (!open) {
      if (wasOpen.current) {
        wasOpen.current = false;
        menuButton.current?.focus();
      }
      return;
    }
    wasOpen.current = true;
    closeButton.current?.focus();
    const before = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpenOn(null);
    };
    document.addEventListener("keydown", onKey);
    return () => {
      document.body.style.overflow = before;
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  useEffect(() => {
    api<AdminMe>("/me").then(setMe, () => {});
  }, []);

  // Conversations needing a reply, refreshed on every page change and each minute.
  useEffect(() => {
    let live = true;
    const load = () => api<SupportCounts>("/support/counts").then((c) => live && setWaiting(c.open), () => {});
    load();
    const t = setInterval(load, 60_000);
    return () => {
      live = false;
      clearInterval(t);
    };
  }, [pathname]);

  async function signOut() {
    try {
      await api("/logout", { method: "POST" });
    } catch {
      // signing out locally is what matters
    }
    clearSession();
    queryClient.clear();
    router.replace("/login");
  }

  const links = (
    <ul className="space-y-1">
      {NAV.map((n) => {
        const cur = isCurrent(pathname, n.href);
        return (
          <li key={n.href}>
            <Link href={n.href} aria-current={cur ? "page" : undefined} onClick={() => setOpenOn(null)}
              className={`block rounded-xl px-3 py-2 text-sm ${cur ? "bg-[var(--raised)] font-semibold text-[var(--text)] ring-1 ring-[var(--line)]" : "text-[#bdbdbd] hover:bg-[var(--hover)] hover:text-[var(--text)]"}`}>
              <span className="flex items-center gap-3">
                <n.icon aria-hidden="true" size={18} strokeWidth={2}
                  className={cur ? "shrink-0 text-[#e8e8e8]" : "shrink-0 text-[#6f6f6f]"} />
                <span className="flex-1">{n.label}</span>
                {n.href === "/support" && waiting > 0 && (
                  <span className="num rounded-full bg-[var(--green)] px-2 text-xs text-black">{waiting}</span>
                )}
              </span>
            </Link>
          </li>
        );
      })}
    </ul>
  );

  // Who is signed in, with Sign out: the foot of the sidebar (and of the phone menu).
  const profile = me && (
    <div role="group" aria-label={`Signed in as ${me.email}`}
      className="flex items-center gap-3 rounded-2xl bg-[#111] p-2 pl-2.5 ring-1 ring-[var(--line)]">
      <span aria-hidden="true"
        className="grid size-9 shrink-0 place-items-center rounded-full bg-[image:var(--silver)] text-sm font-bold text-[#141414]">
        {me.email.slice(0, 1).toUpperCase()}
      </span>
      <span className="min-w-0 flex-1 truncate text-sm text-[#cfcfcf]" title={me.email}>{me.email}</span>
      <button type="button" aria-label="Sign out" title="Sign out" onClick={signOut}
        className="grid size-9 shrink-0 place-items-center rounded-full text-[var(--muted)] hover:bg-[var(--hover)] hover:text-[var(--text)]">
        <LogOut aria-hidden="true" size={17} />
      </button>
    </div>
  );

  const brand = (
    <p className="flex items-center gap-2 px-3 text-xl font-extrabold tracking-tight">
      <VesmoMark size={24} label="Vesmo" />vesmo<span className="text-xs font-medium text-[var(--muted)]">admin</span>
    </p>
  );

  return (
    <div className="min-h-dvh bg-[var(--bg)]">
      {/* Fixed to the window, so it never moves while the page scrolls: brand, menu, then the profile at the foot. */}
      <aside className="hidden md:flex md:flex-col fixed left-0 top-0 z-20 h-dvh w-60 border-r border-[var(--line)] bg-[#0b0b0b] p-4">
        <div className="mb-5">{brand}</div>
        <nav aria-label="Main" className="-mx-1 min-h-0 flex-1 overflow-y-auto px-1">{links}</nav>
        <div className="mt-4">{profile}</div>
      </aside>

      {/* Phones: the same sidebar slides in from the left over a dimmed page. */}
      <div className="md:hidden">
        <div data-testid="menu-backdrop" aria-hidden="true" onClick={() => setOpenOn(null)}
          className={`fixed inset-0 z-30 bg-black/60 backdrop-blur-[2px] transition-opacity duration-300 motion-reduce:transition-none ${open ? "opacity-100" : "pointer-events-none opacity-0"}`} />
        <div id="mobile-nav" role="dialog" aria-modal="true" aria-label="Menu" aria-hidden={!open} inert={!open}
          className={`fixed left-0 top-0 z-40 flex h-dvh w-72 max-w-[85vw] flex-col border-r border-[var(--line)] bg-[#0b0b0b] p-4 shadow-[8px_0_40px_#000a] transition-transform duration-300 ease-[cubic-bezier(0.32,0.72,0,1)] motion-reduce:transition-none ${open ? "translate-x-0" : "-translate-x-full"}`}>
          <div className="mb-5 flex items-center justify-between">
            {brand}
            <button ref={closeButton} type="button" aria-label="Close menu" onClick={() => setOpenOn(null)}
              className="grid size-9 place-items-center rounded-full text-[var(--muted)] hover:bg-[var(--hover)] hover:text-[var(--text)]">
              <X aria-hidden="true" size={18} />
            </button>
          </div>
          <nav aria-label="Main" className="-mx-1 min-h-0 flex-1 overflow-y-auto px-1">{links}</nav>
          <div className="mt-4">{profile}</div>
        </div>
      </div>

      <div className="min-w-0 md:pl-60">
        <header className="sticky top-0 z-10 flex items-center gap-2 border-b border-[var(--line)] bg-[#000000e6] px-3 py-2.5 backdrop-blur md:hidden">
          <button ref={menuButton} type="button" aria-label="Menu" aria-expanded={open} aria-controls="mobile-nav"
            onClick={() => setOpenOn(open ? null : pathname)}
            className="grid size-10 place-items-center rounded-full text-[var(--text)] hover:bg-[var(--hover)]">
            <MenuIcon aria-hidden="true" size={20} />
          </button>
          <span className="flex items-center gap-1.5 font-extrabold tracking-tight"><VesmoMark size={20} />vesmo</span>
        </header>
        <main className="mx-auto w-full max-w-6xl p-4 md:p-6">{children}</main>
      </div>
    </div>
  );
}
