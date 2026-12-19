import { useId } from "react";

/**
 * The Vesmo mark (brand/vesmo-mark.svg): a brushed-silver M31 14H58.5Q60.5 14 62 15.5L76.5 30Q78 31.5 78 33.5V77Q78 86 69 86H31Q22 86 22 77V23Q22 14 31 14Z card whose chip
 * frame holds the split V. `tone="ink"` draws the same shapes in black with a
 * white chip frame and V, for the white logo pill.
 */
export default function VesmoMark({ size = 24, label, tone = "silver" }: { size?: number; label?: string; tone?: "silver" | "ink" }) {
  const id = useId().replace(/:/g, "");
  const ink = tone === "ink";
  return (
    <svg width={size} height={size} viewBox="14 14 72 72" role={label ? "img" : undefined} aria-label={label} aria-hidden={label ? undefined : true} style={{ flex: "none" }}>
      {!ink && (
        <defs>
          <linearGradient id={`vs${id}`} x1="0" y1="0" x2="1" y2="1">
            <stop offset="0" stopColor="#CFCFCF" />
            <stop offset=".38" stopColor="#F4F4F4" />
            <stop offset=".66" stopColor="#BDBDBD" />
            <stop offset="1" stopColor="#E8E8E8" />
          </linearGradient>
        </defs>
      )}
      <path d="M31 14H58.5Q60.5 14 62 15.5L76.5 30Q78 31.5 78 33.5V77Q78 86 69 86H31Q22 86 22 77V23Q22 14 31 14Z" fill={ink ? "#000" : `url(#vs${id})`} />
      <rect x="29.6" y="37" width="40.3" height="41.8" rx="7.5" fill="none" stroke={ink ? "#fff" : "#000"} strokeWidth="3.6" />
      <path d="M34.79 46.04H43.29L47.71 57.6L49.75 65.08L51.79 57.6L56.21 46.04H59.95L64.71 50.8L54.17 69.84H45.33Z" fill={ink ? "#fff" : "#000"} />
    </svg>
  );
}
