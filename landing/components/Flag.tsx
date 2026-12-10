/** The two round flags the steps section shows (no flag library on the site). */
export default function Flag({ iso, size = 26 }: { iso: "gb" | "ng"; size?: number }) {
  return (
    <svg className="flag" width={size} height={size} viewBox="0 0 26 26" aria-hidden>
      <defs><clipPath id={`fc-${iso}`}><circle cx="13" cy="13" r="13" /></clipPath></defs>
      <g clipPath={`url(#fc-${iso})`}>
        {iso === "ng" ? (
          <>
            <rect width="26" height="26" fill="#fff" />
            <rect width="8.67" height="26" fill="#008751" />
            <rect x="17.33" width="8.67" height="26" fill="#008751" />
          </>
        ) : (
          <>
            <rect width="26" height="26" fill="#012169" />
            <path d="M0 0 26 26M26 0 0 26" stroke="#fff" strokeWidth="5" />
            <path d="M0 0 26 26M26 0 0 26" stroke="#C8102E" strokeWidth="2" />
            <path d="M13 0v26M0 13h26" stroke="#fff" strokeWidth="8" />
            <path d="M13 0v26M0 13h26" stroke="#C8102E" strokeWidth="5" />
          </>
        )}
      </g>
      <circle cx="13" cy="13" r="12.5" fill="none" stroke="rgba(255,255,255,.12)" />
    </svg>
  );
}
