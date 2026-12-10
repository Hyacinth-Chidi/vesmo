import { formatAmount } from "@/lib/money";

/** The vCredits mark: a brushed-silver coin with a wide V (same as the app). */
export default function VCoin({ size = 16 }: { size?: number }) {
  return (
    <span className="coin" role="img" aria-label="vCredits" style={{ width: size, height: size, fontSize: size * 0.58 }}>V</span>
  );
}

/** A vCredit amount: coin, then the grouped number. */
export function VAmount({ value, size = 16, className = "" }: { value: number; size?: number; className?: string }) {
  return (
    <span className={`inline-flex items-center gap-1.5 ${className}`}>
      <VCoin size={size} />
      <span className="num">{formatAmount(value)}</span>
    </span>
  );
}
