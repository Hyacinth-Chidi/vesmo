import Link from "next/link";
import type { FrameBuild } from "@/lib/catalog";
import { site } from "@/lib/site";
import BrandPill from "./BrandPill";

export type FooterLink = { name: string; href: string };

/** How many links the footer's Popular column holds. */
const POPULAR_LINKS = 4;

/** The footer's Popular column: the top two apps and the two countries with the most numbers. */
export function footerPopular(build: FrameBuild): FooterLink[] {
  const apps = build.popular.slice(0, 2).map((a) => ({ name: `${a.name} number`, href: `/virtual-number/${a.slug}/` }));
  const countries = [...build.countries]
    .sort((a, b) => b.stock - a.stock || a.name.localeCompare(b.name))
    .slice(0, POPULAR_LINKS - apps.length)
    .map((c) => ({ name: `${c.name} number`, href: `/virtual-number/${c.slug}/` }));
  return [...apps, ...countries];
}

/** The landing footer. Pages built from the catalog pass `popular`; the legal pages don't. */
export default function SiteFooter({ popular = [], playUrl = site.playUrl }: { popular?: FooterLink[]; playUrl?: string }) {
  return (
    <footer className="foot wrap">
      <div className="foot-cols">
        <div className="foot-brand">
          <BrandPill />
          <p>Virtual phone numbers for SMS verification. Run by {site.operator}.</p>
        </div>
        <nav aria-label="Vesmo">
          <span className="foot-h" aria-hidden>Vesmo</span>
          <Link href="/#buy">Buy a number</Link>
          <Link href="/#how">How it works</Link>
          <Link href="/#prices">Prices</Link>
          <Link href="/#questions">Questions</Link>
          {playUrl && <a href={playUrl} rel="noopener">Android app</a>}
        </nav>
        {popular.length > 0 && (
          <nav aria-label="Popular">
            <span className="foot-h" aria-hidden>Popular</span>
            {popular.map((l) => (
              <Link key={l.href} href={l.href}>{l.name}</Link>
            ))}
          </nav>
        )}
        <nav aria-label="Legal">
          <span className="foot-h" aria-hidden>Legal</span>
          <Link href="/terms/">Terms</Link>
          <Link href="/privacy/">Privacy</Link>
          <Link href="/delete-account/">Delete account</Link>
        </nav>
        <nav aria-label="Support">
          <span className="foot-h" aria-hidden>Support</span>
          <a href={`mailto:${site.supportEmail}`}>{site.supportEmail}</a>
        </nav>
      </div>
      <div className="foot-base">
        <span>© {new Date().getFullYear()} {site.operator}. Vesmo is a {site.operator} product.</span>
        <span>Payments by Korapay</span>
      </div>
    </footer>
  );
}
