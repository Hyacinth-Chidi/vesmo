import VesmoMark from "./VesmoMark";

/**
 * The logo pill (owner, 2026-12-19): a white pill holding the ink mark and an
 * inner black pill with "Vesmo" in white. It has the same height and radius as
 * the header's buttons, so the header row reads as one set. `small` is the
 * size used inside the homepage's device mockups.
 */
export default function BrandPill({ small = false }: { small?: boolean }) {
  return (
    <span className={small ? "bpill sm" : "bpill"}>
      <VesmoMark tone="ink" size={small ? 18 : 24} />
      <span className="bpill-name">Vesmo</span>
    </span>
  );
}
