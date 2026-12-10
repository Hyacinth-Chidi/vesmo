"use client";

import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { ApiError } from "@/lib/api";

type Props = {
  label: string;
  title: string;
  body?: ReactNode;
  confirmLabel: string;
  variant?: "primary" | "secondary" | "danger";
  requireReason?: boolean;
  reasonLabel?: string;
  onConfirm: (reason: string) => Promise<void>;
};

/** A button that asks before acting; the confirm button cannot be pressed twice. */
export default function ConfirmAction({ label, title, body, confirmLabel, variant = "danger", requireReason, reasonLabel = "Reason", onConfirm }: Props) {
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const pending = useRef(false);
  const titleId = useId();
  const reasonId = useId();

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !pending.current) setOpen(false);
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [open]);

  const trimmed = reason.trim();
  const canConfirm = !busy && (!requireReason || trimmed !== "");

  async function confirm() {
    if (pending.current || !canConfirm) return;
    pending.current = true;
    setBusy(true);
    setError("");
    try {
      await onConfirm(trimmed);
      setOpen(false);
      setReason("");
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Something went wrong. Please try again.");
    } finally {
      pending.current = false;
      setBusy(false);
    }
  }

  return (
    <>
      <button type="button" className={`btn btn-${variant === "danger" ? "secondary" : variant}`} onClick={() => { setError(""); setOpen(true); }}>
        {label}
      </button>
      {open && (
        <div className="fixed inset-0 z-50 grid place-items-center bg-black/70 p-4">
          <div role="dialog" aria-modal="true" aria-labelledby={titleId}
            className="w-full max-w-md space-y-4 rounded-2xl bg-[var(--card)] p-5 shadow-xl ring-1 ring-[var(--line)]">
            <h2 id={titleId} className="text-lg font-semibold">{title}</h2>
            {body && <div className="text-sm text-[var(--muted)] [overflow-wrap:anywhere]">{body}</div>}
            {requireReason && (
              <label htmlFor={reasonId} className="block text-sm font-medium">
                {reasonLabel}
                <textarea id={reasonId} autoFocus rows={2} className="input mt-1" value={reason}
                  onChange={(e) => setReason(e.target.value)} />
              </label>
            )}
            {error && <p role="alert" className="text-sm text-[var(--red)]">{error}</p>}
            <div className="flex justify-end gap-2">
              <button type="button" className="btn btn-secondary" disabled={busy} onClick={() => setOpen(false)}>Cancel</button>
              <button type="button" autoFocus={!requireReason} className={`btn btn-${variant}`} disabled={!canConfirm} onClick={confirm}>
                {confirmLabel}
              </button>
            </div>
          </div>
        </div>
      )}
    </>
  );
}
