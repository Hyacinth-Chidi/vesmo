import Link from "next/link";
import type { ReactNode } from "react";
import { IconAccount, IconOrders, IconServices, IconWallet } from "./icons";

export type Tab = "services" | "orders" | "wallet" | "account";

const TABS: { tab: Tab; label: string; href: string; icon: ReactNode }[] = [
  { tab: "services", label: "Services", href: "/", icon: <IconServices /> },
  { tab: "orders", label: "Orders", href: "/numbers/", icon: <IconOrders /> },
  { tab: "wallet", label: "Wallet", href: "/wallet/", icon: <IconWallet /> },
  { tab: "account", label: "Account", href: "/account/", icon: <IconAccount /> },
];

/** The app's bottom menu on phones: the open tab grows into the dark capsule with its name. */
export function PhoneTabBar({ tab }: { tab: Tab }) {
  return (
    <nav className="tabbar" aria-label="Main">
      {TABS.map((t) => (
        <Link key={t.tab} href={t.href} className={t.tab === tab ? "on" : undefined} aria-current={t.tab === tab ? "page" : undefined}>
          {t.icon}
          <span className={t.tab === tab ? undefined : "sr-only"}>{t.label}</span>
        </Link>
      ))}
    </nav>
  );
}

export default PhoneTabBar;
