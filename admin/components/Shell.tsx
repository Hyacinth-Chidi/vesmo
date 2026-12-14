"use client";

import Link from "next/link";
import VesmoMark from "./VesmoMark";
import {
  Bell, CreditCard, FileText, History, LayoutDashboard, MessageCircle, Package, Settings, Smartphone, Tag, Users,
  type LucideIcon,
} from "lucide-react";
import { useEffect, useState, type ReactNode } from "react";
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
            <Link href={n.href} aria-current={cur ? "page" : undefined}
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

  return (
    <div className="min-h-dvh bg-[var(--bg)] md:flex">
      <aside className="hidden md:block w-56 shrink-0 border-r border-[var(--line)] bg-[#0b0b0b] p-4">
        <p className="mb-5 flex items-center gap-2 px-3 text-xl font-extrabold tracking-tight"><VesmoMark size={24} label="Vesmo" />vesmo<span className="text-xs font-medium text-[var(--muted)]">admin</span></p>
        <nav aria-label="Main">{links}</nav>
      </aside>
      <div className="flex-1 min-w-0">
        <header className="sticky top-0 z-10 flex items-center gap-3 border-b border-[var(--line)] bg-[#000000e6] px-4 py-3 backdrop-blur">
          <button type="button" className="btn btn-secondary md:hidden" aria-expanded={open} aria-controls="mobile-nav"
            onClick={() => setOpenOn(open ? null : pathname)}>
            Menu
          </button>
          <span className="flex items-center gap-1.5 font-extrabold tracking-tight md:hidden"><VesmoMark size={20} />vesmo</span>
          <span className="ml-auto truncate text-sm text-[var(--muted)]">{me?.email}</span>
          <button type="button" className="btn btn-secondary shrink-0 whitespace-nowrap" onClick={signOut}>Sign out</button>
        </header>
        {open && (
          <nav id="mobile-nav" aria-label="Main" className="md:hidden border-b border-[var(--line)] bg-[#0b0b0b] p-3">
            {links}
          </nav>
        )}
        <main className="mx-auto w-full max-w-6xl p-4 md:p-6">{children}</main>
      </div>
    </div>
  );
}
