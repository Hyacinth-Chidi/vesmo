import type { Metadata } from "next";
import { AppFrame } from "@/components/app/AppFrame";
import { SupportView } from "@/components/app/SupportView";
import { frameBuild } from "@/lib/catalog";

export const metadata: Metadata = {
  title: "Support | Vesmo",
  robots: { index: false },
};

export default async function SupportPage() {
  return (
    <AppFrame tab="account" build={await frameBuild()}>
      <SupportView />
    </AppFrame>
  );
}
