import type { Metadata } from "next";
import SiteNav from "@/components/SiteNav";
import SiteFooter from "@/components/SiteFooter";
import LegalPage from "@/components/LegalPage";
import { pageMeta } from "@/lib/seo";

export const metadata: Metadata = pageMeta({ title: "Privacy policy | Vesmo", description: "What Vesmo collects, why, who sees it and your rights.", path: "/privacy/" });

export default function Page() {
  return (
    <>
      <SiteNav />
      <main>
        <LegalPage doc="privacy" title="Privacy policy" />
      </main>
      <SiteFooter />
    </>
  );
}
