"use client";

import { useEffect, useId, useState, type ReactNode } from "react";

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
  const [shown, setShown] = useState(false);
  const secret = type === "password";
  const input = (
    <input
      id={id}
      type={secret && shown ? "text" : type}
      value={value}
      onChange={(e) => onChange(e.target.value)}
      autoComplete={autoComplete}
      inputMode={inputMode}
      maxLength={maxLength}
      aria-describedby={hint ? `${id}-hint` : undefined}
      autoFocus={autoFocus}
      required
    />
  );
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      {secret ? (
        <div className="field-pw">
          {input}
          <button type="button" className="field-eye" aria-label={shown ? "Hide password" : "Show password"} onClick={() => setShown((v) => !v)}>
            <EyeIcon off={shown} />
          </button>
        </div>
      ) : (
        input
      )}
      {hint && <small id={`${id}-hint`}>{hint}</small>}
    </div>
  );
}

/** An open eye (show the password) or a struck-through one (hide it). */
function EyeIcon({ off }: { off: boolean }) {
  return (
    <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
      {off ? (
        <>
          <path d="M10.7 5.1A10.7 10.7 0 0 1 21.9 11.7a1 1 0 0 1 0 .7 10.7 10.7 0 0 1-1.4 2.5" />
          <path d="M14.1 14.2a3 3 0 0 1-4.2-4.2" />
          <path d="M17.5 17.5A10.8 10.8 0 0 1 2.1 12.3a1 1 0 0 1 0-.7 10.8 10.8 0 0 1 4.4-5.1" />
          <path d="M2 2l20 20" />
        </>
      ) : (
        <>
          <path d="M2.1 12.3a1 1 0 0 1 0-.7 10.8 10.8 0 0 1 19.8 0 1 1 0 0 1 0 .7 10.8 10.8 0 0 1-19.8 0" />
          <circle cx="12" cy="12" r="3" />
        </>
      )}
    </svg>
  );
}

export function SheetError({ text }: { text: string }) {
  return text ? (
    <p className="sheet-error" role="alert">
      {text}
    </p>
  ) : null;
}
