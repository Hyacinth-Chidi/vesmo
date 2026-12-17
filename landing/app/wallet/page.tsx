import type { Metadata } from "next";
import { AppFrame } from "@/components/app/AppFrame";
import { WalletView } from "@/components/app/WalletView";
import { frameBuild } from "@/lib/catalog";

export const metadata: Metadata = {
  title: "Wallet | Vesmo",
  robots: { index: false },
};

export default async function WalletPage() {
  return (
    <AppFrame tab="wallet" build={await frameBuild()}>
      <WalletView />
    </AppFrame>
  );
}
