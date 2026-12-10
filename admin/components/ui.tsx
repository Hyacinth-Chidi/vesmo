"use client";

import { cloneElement, useId, type ButtonHTMLAttributes, type ReactElement, type ReactNode } from "react";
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
  green: "bg-green-50 text-[var(--green)] ring-green-200",
  amber: "bg-amber-50 text-[var(--amber)] ring-amber-200",
  red: "bg-red-50 text-[var(--red)] ring-red-200",
  grey: "bg-gray-50 text-[var(--grey)] ring-gray-200",
  blue: "bg-blue-50 text-[var(--blue)] ring-blue-200",
};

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
  return <section className={`rounded-xl bg-[var(--card)] p-4 ring-1 ring-[var(--line)] ${className}`}>{children}</section>;
}

export function PageHeader({ title, actions }: { title: string; actions?: ReactNode }) {
  return (
    <div className="mb-4 flex flex-wrap items-center gap-3">
      <h1 className="mr-auto min-w-0 text-xl font-semibold [overflow-wrap:anywhere]">{title}</h1>
      {actions}
    </div>
  );
}

export function ErrorBanner({ error, onRetry }: { error?: ApiError | Error; onRetry?: () => void }) {
  if (!error) return null;
  return (
    <div role="alert" className="mb-4 flex flex-wrap items-center gap-3 rounded-lg bg-red-50 p-3 text-sm text-[var(--red)] ring-1 ring-red-200">
      <span className="mr-auto [overflow-wrap:anywhere]">{error.message}</span>
      {onRetry && <Button onClick={onRetry}>Retry</Button>}
    </div>
  );
}

export function Empty({ children }: { children: ReactNode }) {
  return <p className="py-8 text-center text-sm text-[var(--muted)]">{children}</p>;
}

export function Loading() {
  return <p className="py-8 text-center text-sm text-[var(--muted)]">Loading…</p>;
}

export function DetailRow({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex gap-3 py-1 text-sm">
      <dt className="w-36 shrink-0 text-[var(--muted)]">{label}</dt>
      <dd className="min-w-0 [overflow-wrap:anywhere]">{children}</dd>
    </div>
  );
}
