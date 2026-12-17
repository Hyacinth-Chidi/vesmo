"use client";

import { cloneElement, useId, useState, type ButtonHTMLAttributes, type InputHTMLAttributes, type ReactElement, type ReactNode } from "react";
import { Eye, EyeOff } from "lucide-react";
import { ApiError } from "@/lib/api";

type Variant = "primary" | "secondary" | "danger";

export function Button({ variant = "secondary", busy, disabled, children, className = "", ...rest }:
  { variant?: Variant; busy?: boolean } & ButtonHTMLAttributes<HTMLButtonElement>) {
  return (
    <button type="button" {...rest} disabled={disabled || busy} className={`btn btn-${variant} ${className}`}>
      {busy ? "Working…" : children}
    </button>
  );
}

export function Field({ label, hint, error, children }: { label: string; hint?: string; error?: string; children: ReactElement<{ id?: string; "aria-describedby"?: string; "aria-invalid"?: boolean }> }) {
  const auto = useId();
  const id = children.props.id ?? auto;
  const noteId = `${id}-note`;
  const note = error ?? hint;
  return (
    <div className="text-sm">
      <label htmlFor={id} className="block font-medium">{label}</label>
      <div className="mt-1">
        {cloneElement(children, { id, "aria-describedby": note ? noteId : undefined, "aria-invalid": error ? true : undefined })}
      </div>
      {note && (
        <span id={noteId} role={error ? "alert" : undefined}
          className={`mt-1 block text-xs ${error ? "text-[var(--red)]" : "text-[var(--muted)]"}`}>{note}</span>
      )}
    </div>
  );
}

export type Tone = "green" | "amber" | "red" | "grey" | "blue";

const toneClass: Record<Tone, string> = {
  green: "bg-[#10291c] text-[var(--green)] ring-[#1d4a33]",
  amber: "bg-[#2e2210] text-[var(--amber)] ring-[#4d3a17]",
  red: "bg-[#2c1414] text-[var(--red)] ring-[#4d2224]",
  grey: "bg-[#1e1e1e] text-[var(--grey)] ring-[#2a2a2a]",
  blue: "bg-[#10213a] text-[var(--blue)] ring-[#1d3a5c]",
};

/** A password or secret input with an eye button that shows what was typed. */
export function PasswordInput({ className = "", ...rest }: Omit<InputHTMLAttributes<HTMLInputElement>, "type">) {
  const [shown, setShown] = useState(false);
  return (
    <span className="relative block">
      <input {...rest} type={shown ? "text" : "password"} className={`${className} pr-11`} />
      <button type="button" aria-label={shown ? "Hide password" : "Show password"} onClick={() => setShown((v) => !v)}
        className="absolute inset-y-0 right-1 my-auto grid h-9 w-9 place-items-center rounded-lg text-[var(--muted)] hover:text-[var(--text)]">
        {shown ? <EyeOff size={18} aria-hidden /> : <Eye size={18} aria-hidden />}
      </button>
    </span>
  );
}

export function Badge({ tone, children }: { tone: Tone; children: ReactNode }) {
  return <span data-tone={tone} className={`inline-block rounded-full px-2 py-0.5 text-xs font-medium ring-1 ${toneClass[tone]}`}>{children}</span>;
}

export function statusTone(status: string): Tone {
  switch (status) {
    case "COMPLETED": case "succeeded": return "green";
    case "ACTIVE": case "CREATED": case "pending": return "blue";
    case "FAILED": case "failed": return "red";
    default: return "grey";
  }
}

export function Card({ children, className = "" }: { children: ReactNode; className?: string }) {
  return <section className={`rounded-2xl bg-[var(--card)] p-4 ring-1 ring-[var(--line)] ${className}`}>{children}</section>;
}

export function PageHeader({ title, actions }: { title: string; actions?: ReactNode }) {
  return (
    <div className="mb-4 flex flex-wrap items-center gap-3">
      <h1 className="mr-auto min-w-0 text-2xl font-medium tracking-tight [overflow-wrap:anywhere]">{title}</h1>
      {actions}
    </div>
  );
}

export function ErrorBanner({ error, onRetry }: { error?: ApiError | Error; onRetry?: () => void }) {
  if (!error) return null;
  return (
    <div role="alert" className="mb-4 flex flex-wrap items-center gap-3 rounded-xl bg-[#2c1414] p-3 text-sm text-[var(--red)] ring-1 ring-[#4d2224]">
      <span className="mr-auto [overflow-wrap:anywhere]">{error.message}</span>
      {onRetry && <Button onClick={onRetry}>Retry</Button>}
    </div>
  );
}

export function Empty({ children }: { children: ReactNode }) {
  return <p className="py-8 text-center text-sm text-[var(--muted)]">{children}</p>;
}


export function DetailRow({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex gap-3 py-1 text-sm">
      <dt className="w-36 shrink-0 text-[var(--muted)]">{label}</dt>
      <dd className="min-w-0 [overflow-wrap:anywhere]">{children}</dd>
    </div>
  );
}
