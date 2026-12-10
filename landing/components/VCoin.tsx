/** The vCredits mark: a brushed-silver coin with a wide V (same as the app). */
export default function VCoin({ size = 16 }: { size?: number }) {
  return (
    <span className="coin" role="img" aria-label="vCredits" style={{ width: size, height: size, fontSize: size * 0.58 }}>
      V
    </span>
  );
}
