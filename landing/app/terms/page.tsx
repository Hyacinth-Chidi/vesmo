import type { Metadata } from "next";
import SiteNav from "@/components/SiteNav";
import SiteFooter from "@/components/SiteFooter";
import LegalPage from "@/components/LegalPage";
import { pageMeta } from "@/lib/seo";

export const metadata: Metadata = pageMeta({ title: "Terms of use | Vesmo", description: "The rules for using Vesmo, vCredits and refunds.", path: "/terms/" });

export default function Page() {
  return (
    <>
      <SiteNav />
      <main>
        <LegalPage doc="terms" title="Terms of use" />
      </main>
      <SiteFooter />
    </>
  );
}
