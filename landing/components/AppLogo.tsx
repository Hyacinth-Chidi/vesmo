"use client";

import { useState } from "react";

/** An app's logo tile from the API (/v1/logos/{slug}), or its initial when it has none. */
export default function AppLogo({ slug, name, size = 36 }: { slug: string; name: string; size?: number }) {
  const [failed, setFailed] = useState(false);
  const style = { width: size, height: size, borderRadius: size * 0.32 };
  if (failed) {
    return <span className="logo-letter" style={{ ...style, fontSize: size * 0.42 }} aria-hidden>{name.slice(0, 1).toUpperCase()}</span>;
  }
  // eslint-disable-next-line @next/next/no-img-element -- static export; tiles come from the API
  return <img className="logo" src={`/v1/logos/${encodeURIComponent(slug)}`} alt="" width={size} height={size} style={style} onError={() => setFailed(true)} />;
}
