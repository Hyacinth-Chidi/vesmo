import Link from "next/link";
import { site } from "@/lib/site";

export default function SiteFooter() {
  return (
    <footer className="foot wrap">
      <span>© {new Date().getFullYear()} {site.operator}. Vesmo is a {site.operator} product.</span>
      <nav aria-label="Legal">
        <Link href="/terms/">Terms</Link>
        <Link href="/privacy/">Privacy</Link>
        <Link href="/delete-account/">Delete account</Link>
        <a href={`mailto:${site.supportEmail}`}>{site.supportEmail}</a>
      </nav>
    </footer>
  );
}
