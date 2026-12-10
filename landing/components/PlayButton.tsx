import { site } from "@/lib/site";

function PlayMark() {
  return (
    <svg width="18" height="20" viewBox="0 0 24 26" aria-hidden>
      <path fill="currentColor" d="M1 1.5v23l12-11.5L1 1.5zm13.4 10.1 3.3-3.2L4 .9l10.4 10.7zm0 2.8L4 25.1l13.7-7.5-3.3-3.2zm7.3-4.5-3-1.6-3.5 3.4 3.5 3.4 3-1.7c1-.6 1-2.9 0-3.5z" />
    </svg>
  );
}

/** Google Play button: a link once the listing exists, a quiet "Coming soon" until then. */
export default function PlayButton({ url = site.playUrl }: { url?: string }) {
  if (!url) {
    return (
      <span className="pill pill-static">
        <PlayMark />
        <span className="pill-two"><span>Coming soon</span><small>on Google Play</small></span>
      </span>
    );
  }
  return (
    <a className="pill" href={url} rel="noopener">
      <PlayMark />
      <span className="pill-two"><span>Get it on</span><small>Google Play</small></span>
      <span className="sr-only">Get it on Google Play</span>
    </a>
  );
}
