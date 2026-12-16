// The sign-in sheets live in the address (?sheet=sign-in&next=/wallet/), so
// email links and the back button work, and a purchase carries on afterwards.
import { useSyncExternalStore } from "react";

export type SheetName = "sign-in" | "create-account" | "verify-email" | "reset-password";

const NAMES: readonly string[] = ["sign-in", "create-account", "verify-email", "reset-password"];
const CHANGED = "vesmo:location";

function editParams(edit: (p: URLSearchParams) => void): void {
  const url = new URL(window.location.href);
  edit(url.searchParams);
  // Keep the router's own history state, so Next's back/forward still work.
  window.history.replaceState(window.history.state, "", url.pathname + url.search + url.hash);
  window.dispatchEvent(new Event(CHANGED));
}

/** Opens a sheet. next, when given, is where to go once signed in; otherwise any current next is kept. */
export function openSheet(name: SheetName, next?: string): void {
  editParams((p) => {
    p.set("sheet", name);
    if (next !== undefined) p.set("next", next);
  });
}

export function closeSheet(): void {
  editParams((p) => {
    p.delete("sheet");
    p.delete("next");
  });
}

export function sheetParam(key: "sheet" | "next"): string | null {
  return new URLSearchParams(window.location.search).get(key);
}

function subscribe(fn: () => void): () => void {
  window.addEventListener("popstate", fn);
  window.addEventListener(CHANGED, fn);
  return () => {
    window.removeEventListener("popstate", fn);
    window.removeEventListener(CHANGED, fn);
  };
}

/** The open sheet, or null. Nothing is open while the page pre-renders. */
export function useSheet(): SheetName | null {
  const v = useSyncExternalStore(subscribe, () => sheetParam("sheet"), () => null);
  return v !== null && NAMES.includes(v) ? (v as SheetName) : null;
}

const waiting = new Set<() => void>();

/** Runs fn once, the next time a sheet finishes signing someone in (e.g. to resume a purchase). */
export function onSignedInOnce(fn: () => void): () => void {
  waiting.add(fn);
  return () => {
    waiting.delete(fn);
  };
}

export function fireSignedIn(): void {
  const fns = [...waiting];
  waiting.clear();
  fns.forEach((fn) => fn());
}

/** Only addresses on this site: "/wallet/" yes, "//evil.example" or "https://…" no. */
export function safeNext(next: string | null): string | null {
  return next && next.startsWith("/") && !next.startsWith("//") && !next.startsWith("/\\") ? next : null;
}
