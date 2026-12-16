"use client";

import { useState } from "react";

/** A round country flag (flag-icons, copied to /flags at build), or the country code if there's none. */
export default function CountryFlag({ iso, size = 24 }: { iso: string; size?: number }) {
  const [failed, setFailed] = useState(false);
  const code = iso.toLowerCase();
  if (failed || !/^[a-z]{2}$/.test(code)) {
    return (
      <span className="flag-fallback" style={{ width: size, height: size, fontSize: size * 0.36 }} aria-hidden>
        {code.toUpperCase()}
      </span>
    );
  }
  // eslint-disable-next-line @next/next/no-img-element -- static export; flags are plain SVG files
  return <img className="flag-img" src={`/flags/${code}.svg`} alt="" width={size} height={size} onError={() => setFailed(true)} />;
}
