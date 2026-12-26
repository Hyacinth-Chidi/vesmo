// The signed-in API client for the website. The refresh token lives in an
// HttpOnly cookie the page can't read; the short-lived access token lives
// only in this module's memory. localStorage holds just a "signed in" hint,
// so a reload knows whether to try a refresh before showing anything.

export type Me = { id: string; email: string; name: string; email_verified: boolean; balance: number; support_unread: number };
export type SignedIn = { access_token: string; access_expires_at: string; me?: Me };

export class ApiError extends Error {
  status: number;
  code: string;
  extra: Record<string, unknown>;
  constructor(status: number, code: string, message: string, extra: Record<string, unknown> = {}) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.extra = extra;
  }
}

/** Shown when the request never reached the server. */
export const NETWORK_MESSAGE = "Can't reach Vesmo. Check your connection and try again.";

/** Runs in <head> before the page paints, so signed-in visitors never see signed-out buttons flash. */
export const HINT_SCRIPT =
  'try{if(localStorage.getItem("vesmo.signedIn")==="1")document.documentElement.dataset.session="1"}catch(e){}';

const HINT_KEY = "vesmo.signedIn";
/**
 * Shows the signed-out parts of a page again, which the head script hid, and
 * keeps the hint: the visitor may still be signed in, but not right now.
 */
export function showSignedOut(): void {
  delete document.documentElement.dataset.session;
}

/** Set when signing out couldn't reach the server, so the next visit ends the cookie there. */
const SIGN_OUT_KEY = "vesmo.signOutPending";
let accessToken: string | null = null;
let inflight: Promise<SignedIn | null> | null = null;
const listeners = new Set<() => void>();

export function setAccessToken(t: string | null): void {
  accessToken = t;
}

export function hasHint(): boolean {
  try {
    return localStorage.getItem(HINT_KEY) === "1";
  } catch {
    return false;
  }
}

export function setHint(on: boolean): void {
  try {
    if (on) {
      localStorage.setItem(HINT_KEY, "1");
      // A new session: a sign-out still waiting must not end it.
      localStorage.removeItem(SIGN_OUT_KEY);
    } else localStorage.removeItem(HINT_KEY);
  } catch {
    // Private mode: the hint is only a speed-up.
  }
  if (typeof document === "undefined") return;
  if (on) document.documentElement.dataset.session = "1";
  else delete document.documentElement.dataset.session;
}

/** Called when the session ends without the customer signing out (e.g. it expired). */
export function onSignedOut(fn: () => void): () => void {
  listeners.add(fn);
  return () => {
    listeners.delete(fn);
  };
}

function endSession(): void {
  accessToken = null;
  setHint(false);
}

async function errorFrom(res: Response): Promise<ApiError> {
  let body: { error?: Record<string, unknown> } | null = null;
  try {
    body = await res.json();
  } catch {
    body = null;
  }
  const { code, message, ...extra } = body?.error ?? {};
  return new ApiError(
    res.status,
    typeof code === "string" ? code : "error",
    typeof message === "string" ? message : "Something went wrong. Try again.",
    extra,
  );
}

const webHeaders = { "X-Vesmo-Client": "web", "Content-Type": "application/json" };

/** A refresh that hasn't answered by then counts as a network failure, so it can't hold the cross-tab lock forever. */
const REFRESH_TIMEOUT_MS = 15_000;

async function doRefresh(): Promise<SignedIn | null> {
  let res: Response;
  const abort = new AbortController();
  const timer = setTimeout(() => abort.abort(), REFRESH_TIMEOUT_MS);
  try {
    res = await fetch("/v1/auth/refresh", {
      method: "POST",
      credentials: "same-origin",
      headers: webHeaders,
      body: "{}",
      signal: abort.signal,
    });
  } catch {
    throw new ApiError(0, "network", NETWORK_MESSAGE);
  } finally {
    clearTimeout(timer);
  }
  if (res.status === 401 || res.status === 403) {
    endSession();
    return null;
  }
  if (!res.ok) throw await errorFrom(res);
  const r = (await res.json()) as SignedIn;
  accessToken = r.access_token;
  setHint(true);
  return r;
}

/**
 * Swaps the cookie for a fresh access token. One refresh runs at a time: in
 * this tab through a shared promise, and across tabs through a Web Lock, so
 * two tabs never present the same cookie (which the server treats as theft).
 */
export function refreshSession(): Promise<SignedIn | null> {
  inflight ??= (async () => {
    try {
      const locks = typeof navigator === "undefined" ? undefined : (navigator as Navigator & { locks?: LockManager }).locks;
      return locks ? await locks.request("vesmo-refresh", () => doRefresh()) : await doRefresh();
    } finally {
      inflight = null;
    }
  })();
  return inflight;
}

/** Ends the session on the server and here. Never throws. */
export async function logout(): Promise<void> {
  const ended = await postLogout();
  endSession();
  if (!ended) {
    try {
      localStorage.setItem(SIGN_OUT_KEY, "1");
    } catch {
      // Private mode: the cookie expires on its own.
    }
  }
}

/** True once the server has ended the cookie, or it was no longer valid. */
async function postLogout(): Promise<boolean> {
  try {
    const res = await fetch("/v1/auth/logout", { method: "POST", credentials: "same-origin", headers: webHeaders, body: "{}" });
    return res.ok || res.status === 401 || res.status === 403;
  } catch {
    return false;
  }
}

/** Finishes a sign-out that couldn't reach the server last time. Never throws. */
export async function finishPendingSignOut(): Promise<void> {
  let pending = false;
  try {
    pending = localStorage.getItem(SIGN_OUT_KEY) === "1";
  } catch {
    return;
  }
  if (!pending || !(await postLogout())) return;
  try {
    localStorage.removeItem(SIGN_OUT_KEY);
  } catch {
    // Nothing to do.
  }
}

/**
 * Posts to a sign-in endpoint (log in, register, Google, password reset). It
 * never tries a refresh: a 401 here means wrong details, not an expired session.
 */
export async function publicPost<T>(path: string, body: unknown): Promise<T> {
  let res: Response;
  try {
    res = await fetch(path, {
      method: "POST",
      credentials: "same-origin",
      headers: { ...webHeaders, Accept: "application/json" },
      body: JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, "network", NETWORK_MESSAGE);
  }
  if (!res.ok) throw await errorFrom(res);
  const text = res.status === 204 ? "" : await res.text();
  return (text ? JSON.parse(text) : undefined) as T;
}

/** The message to show for any failure. */
export function messageOf(e: unknown): string {
  return e instanceof ApiError ? e.message : "Something went wrong. Try again.";
}

/** Calls the API as the signed-in customer, renewing the access token once if it has expired. */
export async function api<T>(path: string, init: { method?: string; body?: unknown; signal?: AbortSignal } = {}): Promise<T> {
  const send = async () => {
    const headers: Record<string, string> = { "X-Vesmo-Client": "web", Accept: "application/json" };
    if (accessToken) headers.Authorization = `Bearer ${accessToken}`;
    if (init.body !== undefined) headers["Content-Type"] = "application/json";
    try {
      return await fetch(path, {
        method: init.method ?? "GET",
        headers,
        body: init.body === undefined ? undefined : JSON.stringify(init.body),
        signal: init.signal,
        credentials: "same-origin",
      });
    } catch (e) {
      if (e instanceof DOMException && e.name === "AbortError") throw e;
      throw new ApiError(0, "network", NETWORK_MESSAGE);
    }
  };
  let res = await send();
  if (res.status === 401) {
    const renewed = await refreshSession();
    if (renewed) res = await send();
    if (!renewed || res.status === 401) {
      endSession();
      listeners.forEach((fn) => fn());
      throw new ApiError(401, "unauthorized", "Please sign in again.");
    }
  }
  if (!res.ok) throw await errorFrom(res);
  const text = res.status === 204 ? "" : await res.text();
  return (text ? JSON.parse(text) : undefined) as T;
}
