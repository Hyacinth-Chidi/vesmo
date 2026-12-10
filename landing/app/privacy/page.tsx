import type { Metadata } from "next";
import SiteNav from "@/components/SiteNav";
import SiteFooter from "@/components/SiteFooter";
import LegalPage from "@/components/LegalPage";

export const metadata: Metadata = { title: "Privacy policy | Vesmo", description: "What Vesmo collects, why, who sees it and your rights." };

export default function Page() {
  return (
    <>
      <SiteNav />
      <main>
        <LegalPage doc="privacy" />
      </main>
      <SiteFooter />
    </>
  );
}
