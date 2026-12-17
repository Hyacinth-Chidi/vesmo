import type { Metadata } from "next";
import { AppFrame } from "@/components/app/AppFrame";
import { AccountView } from "@/components/app/AccountView";
import { frameBuild } from "@/lib/catalog";

export const metadata: Metadata = {
  title: "Account | Vesmo",
  robots: { index: false },
};

export default async function AccountPage() {
  return (
    <AppFrame tab="account" build={await frameBuild()}>
      <AccountView />
    </AppFrame>
  );
}
