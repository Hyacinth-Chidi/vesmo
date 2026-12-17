"use client";

import { useCallback, useState } from "react";

/** An app's logo tile from the API (/v1/logos/{slug}), or its initial when it has none. */
export default function AppLogo({ slug, name, size = 36, lazy = false }: { slug: string; name: string; size?: number; lazy?: boolean }) {
  const [failed, setFailed] = useState(false);
  // A server-rendered image can fail before React attaches onError; catch that on mount.
  const settled = useCallback((el: HTMLImageElement | null) => {
    if (el && el.complete && el.currentSrc && el.naturalWidth === 0) setFailed(true);
  }, []);
  const style = { width: size, height: size, borderRadius: size * 0.32 };
  if (failed) {
    return <span className="logo-letter" style={{ ...style, fontSize: size * 0.42 }} aria-hidden>{name.slice(0, 1).toUpperCase()}</span>;
  }
  // eslint-disable-next-line @next/next/no-img-element -- static export; tiles come from the API
  return <img ref={settled} className="logo" src={`/v1/logos/${encodeURIComponent(slug)}`} alt="" width={size} height={size} loading={lazy ? "lazy" : undefined} style={style} onError={() => setFailed(true)} />;
}
