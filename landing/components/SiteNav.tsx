import Link from "next/link";

export default function SiteNav() {
  return (
    <header className="nav wrap">
      <Link href="/" className="brand" aria-label="Vesmo home">vesmo</Link>
      <nav aria-label="Main">
        <Link href="/#how">How it works</Link>
        <Link href="/#prices">Prices</Link>
        <Link href="/#questions">Questions</Link>
        <a href="mailto:support@techfamz.com">Support</a>
      </nav>
    </header>
  );
}
