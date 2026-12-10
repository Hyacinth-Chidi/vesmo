import Link from "next/link";
import SiteNav from "@/components/SiteNav";
import SiteFooter from "@/components/SiteFooter";

export default function NotFound() {
  return (
    <>
      <SiteNav />
      <main className="wrap notfound">
        <h1>This page doesn&apos;t exist</h1>
        <p className="sub">The link may be old, or the address may have a typo.</p>
        <Link className="pill" href="/">Go to the home page</Link>
      </main>
      <SiteFooter />
    </>
  );
}
