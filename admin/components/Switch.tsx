/** An on/off switch with a spring; its label is read out, not shown. */
export default function Switch({ on, label, busy, onToggle }: { on: boolean; label: string; busy: boolean; onToggle: () => void }) {
  return (
    <button type="button" role="switch" aria-checked={on} aria-label={label} disabled={busy} onClick={onToggle}
      className={`relative h-6 w-10 shrink-0 rounded-full transition-colors duration-200 disabled:opacity-60 ${on ? "bg-[#e8e8e8]" : "bg-[#2a2a2a]"}`}>
      <span aria-hidden="true"
        className={`absolute top-0.5 left-0.5 size-5 rounded-full transition-transform duration-300 ease-[cubic-bezier(0.34,1.36,0.64,1)] motion-reduce:transition-none ${on ? "translate-x-4 bg-[#0d0d0d]" : "translate-x-0 bg-[#777]"}`} />
    </button>
  );
}
