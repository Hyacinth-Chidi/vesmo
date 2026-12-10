import type { Metadata } from "next";
import SiteNav from "@/components/SiteNav";
import SiteFooter from "@/components/SiteFooter";
import LegalPage from "@/components/LegalPage";

export const metadata: Metadata = { title: "Terms of use | Vesmo", description: "The rules for using Vesmo, vCredits and refunds." };

export default function Page() {
  return (
    <>
      <SiteNav />
      <main>
        <LegalPage doc="terms" />
      </main>
      <SiteFooter />
    </>
  );
}
