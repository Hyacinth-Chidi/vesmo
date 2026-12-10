import { useId } from "react";

/** The Vesmo mark (brand/vesmo-mark.svg): the split silver V with the SIM-card corner. */
export default function VesmoMark({ size = 24, label }: { size?: number; label?: string }) {
  const id = useId().replace(/:/g, "");
  return (
    <svg width={size} height={size} viewBox="0 0 100 100" role={label ? "img" : undefined} aria-label={label} aria-hidden={label ? undefined : true} style={{ flex: "none" }}>
      <defs>
        <linearGradient id={`vs${id}`} x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="#CFCFCF" />
          <stop offset=".38" stopColor="#F4F4F4" />
          <stop offset=".66" stopColor="#BDBDBD" />
          <stop offset="1" stopColor="#E8E8E8" />
        </linearGradient>
      </defs>
      <path d="M6 16H31L44 50L50 72L56 50L69 16H80L94 30L63 86H37Z" fill={`url(#vs${id})`} />
    </svg>
  );
}
