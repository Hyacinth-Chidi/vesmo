import { clearSession, getSession } from "./session";

/** An error from the admin API (status 0 = the request never got an answer). */
export class ApiError extends Error {
  constructor(message: string, public status: number, public code: string) {
    super(message);
    this.name = "ApiError";
  }
}

const NETWORK = "Could not reach the server. Check your connection and try again.";

/** Indirection so tests can observe full-page redirects. */
export const nav = { assign: (url: string) => window.location.assign(url) };

/** Calls /admin/v1{path}. A 401 (except on /login) signs out and returns to sign-in. */
export async function api<T>(path: string, init: { method?: string; body?: unknown; signal?: AbortSignal } = {}): Promise<T> {
  const headers: Record<string, string> = { Accept: "application/json" };
  const s = getSession();
  if (s) headers.Authorization = `Bearer ${s.token}`;
  if (init.body !== undefined) headers["Content-Type"] = "application/json";
  let res: Response;
  try {
    res = await fetch(`/admin/v1${path}`, {
      method: init.method ?? "GET",
      headers,
      body: init.body === undefined ? undefined : JSON.stringify(init.body),
      signal: init.signal,
      cache: "no-store",
    });
  } catch (e) {
    if ((e as Error)?.name === "AbortError") throw e;
    throw new ApiError(NETWORK, 0, "network");
  }
  const text = await res.text();
  let data: { error?: { message?: string; code?: string } } | undefined;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = undefined;
    }
  }
  if (res.ok) return data as unknown as T;
  const err = new ApiError(data?.error?.message ?? `Request failed (${res.status}).`, res.status, data?.error?.code ?? "error");
  if (res.status === 401 && !path.startsWith("/login")) {
    clearSession();
    nav.assign("/login?next=" + encodeURIComponent(window.location.pathname + window.location.search));
  }
  throw err;
}

/** Only same-site paths are allowed as a post-login destination. */
export function safeNext(next: string | null): string {
  if (!next || !next.startsWith("/") || next.startsWith("//") || next.startsWith("/\\")) return "/";
  return next;
}
