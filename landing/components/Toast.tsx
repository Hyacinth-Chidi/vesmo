"use client";

import { useEffect, useRef, useSyncExternalStore } from "react";

type Kind = "success" | "error" | "info";
type Toast = { id: number; text: string; kind: Kind };

let current: Toast | null = null;
let seq = 0;
const subs = new Set<() => void>();
const emit = () => subs.forEach((fn) => fn());

/** Shows a toast at the top of the screen, replacing any toast already showing. */
export function toast(text: string, kind: Kind = "info"): void {
  current = { id: ++seq, text, kind };
  emit();
}

function dismiss(id: number) {
  if (current?.id !== id) return;
  current = null;
  emit();
}

function subscribe(fn: () => void) {
  subs.add(fn);
  return () => {
    subs.delete(fn);
  };
}

function Icon({ kind }: { kind: Kind }) {
  if (kind === "success") {
    return (
      <span className="toast-icon" aria-hidden>
        <svg viewBox="0 0 20 20" width="20" height="20">
          <circle cx="10" cy="10" r="10" fill="#fff" />
          <path d="M5.8 10.4l2.8 2.8 5.6-6" fill="none" stroke="#000" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
      </span>
    );
  }
  return (
    <span className={`toast-icon toast-icon-${kind}`} aria-hidden>
      {kind === "error" ? "!" : "i"}
    </span>
  );
}

/** Toast A: drops from the top, leaves after about 3 s, flick it up to dismiss sooner. */
export function ToastHost() {
  const t = useSyncExternalStore(subscribe, () => current, () => null);
  const startY = useRef<number | null>(null);

  // A toast belongs to the page that showed it: when the host goes, so does it.
  useEffect(
    () => () => {
      current = null;
    },
    [],
  );

  useEffect(() => {
    if (!t) return;
    const h = setTimeout(() => dismiss(t.id), 3000);
    return () => clearTimeout(h);
  }, [t]);

  return (
    <div className="toast-layer" role="status" aria-live="polite">
      {t && (
        <div
          key={t.id}
          className="toast"
          onPointerDown={(e) => {
            startY.current = e.clientY;
          }}
          onPointerUp={(e) => {
            if (startY.current !== null && e.clientY - startY.current < -24) dismiss(t.id);
            startY.current = null;
          }}
        >
          <Icon kind={t.kind} />
          <span>{t.text}</span>
        </div>
      )}
    </div>
  );
}
