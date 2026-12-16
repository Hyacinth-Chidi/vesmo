import type { Metadata } from "next";
import { AppFrame } from "@/components/app/AppFrame";
import { NumbersView } from "@/components/app/NumbersView";
import { frameBuild } from "@/lib/catalog";

export const metadata: Metadata = {
  title: "Your numbers | Vesmo",
  robots: { index: false },
};

export default async function NumbersPage() {
  return (
    <AppFrame tab="orders" build={await frameBuild()}>
      <NumbersView />
    </AppFrame>
  );
}
