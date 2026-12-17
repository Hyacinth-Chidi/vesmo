import type { Metadata } from "next";
import SiteNav from "@/components/SiteNav";
import SiteFooter from "@/components/SiteFooter";
import LegalPage from "@/components/LegalPage";
import { pageMeta } from "@/lib/seo";

export const metadata: Metadata = pageMeta({ title: "Delete your account | Vesmo", description: "How to delete your Vesmo account and what we keep.", path: "/delete-account/" });

export default function Page() {
  return (
    <>
      <SiteNav />
      <main>
        <LegalPage doc="delete-account" title="Delete your account" />
      </main>
      <SiteFooter />
    </>
  );
}
