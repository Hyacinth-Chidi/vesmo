import type { Metadata } from "next";
import SiteNav from "@/components/SiteNav";
import SiteFooter from "@/components/SiteFooter";
import LegalPage from "@/components/LegalPage";

export const metadata: Metadata = { title: "Delete your account | Vesmo", description: "How to delete your Vesmo account and what we keep." };

export default function Page() {
  return (
    <>
      <SiteNav />
      <main>
        <LegalPage doc="delete-account" />
      </main>
      <SiteFooter />
    </>
  );
}
