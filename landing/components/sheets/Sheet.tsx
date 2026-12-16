"use client";

import { useEffect, useId, type ReactNode } from "react";

/** The panel every sign-in sheet sits in: slides up on phones, centred on desktop. */
export function Sheet({ title, intro, onClose, children }: { title: string; intro?: ReactNode; onClose: () => void; children: ReactNode }) {
  const id = useId();
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    const overflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      window.removeEventListener("keydown", onKey);
      document.body.style.overflow = overflow;
    };
  }, [onClose]);

  return (
    <div className="sheet-layer">
      <div className="sheet-backdrop" onClick={onClose} aria-hidden />
      <section className="sheet" role="dialog" aria-modal="true" aria-labelledby={id}>
        <button type="button" className="sheet-close" aria-label="Close" onClick={onClose}>
          <svg viewBox="0 0 16 16" width="14" height="14" aria-hidden>
            <path d="M3 3l10 10M13 3L3 13" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" />
          </svg>
        </button>
        <h2 id={id}>{title}</h2>
        {intro && <p className="sheet-intro">{intro}</p>}
        {children}
      </section>
    </div>
  );
}

type FieldProps = {
  label: string;
  value: string;
  onChange: (v: string) => void;
  type?: string;
  autoComplete?: string;
  hint?: string;
  inputMode?: "numeric" | "email" | "text";
  maxLength?: number;
  autoFocus?: boolean;
};

export function Field({ label, value, onChange, type = "text", autoComplete, hint, inputMode, maxLength, autoFocus }: FieldProps) {
  const id = useId();
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      <input
        id={id}
        type={type}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        autoComplete={autoComplete}
        inputMode={inputMode}
        maxLength={maxLength}
        aria-describedby={hint ? `${id}-hint` : undefined}
        autoFocus={autoFocus}
        required
      />
      {hint && <small id={`${id}-hint`}>{hint}</small>}
    </div>
  );
}

export function SheetError({ text }: { text: string }) {
  return text ? (
    <p className="sheet-error" role="alert">
      {text}
    </p>
  ) : null;
}
