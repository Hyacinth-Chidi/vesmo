import { clearSession, getSession } from "./session";
import { queryClient } from "./queryClient";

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

type Init = { method?: string; body?: unknown; file?: Blob; signal?: AbortSignal };

async function send(path: string, init: Init, accept: string): Promise<Response> {
  const headers: Record<string, string> = { Accept: accept };
  const s = getSession();
  if (s) headers.Authorization = `Bearer ${s.token}`;
  if (init.file) headers["Content-Type"] = init.file.type;
  else if (init.body !== undefined) headers["Content-Type"] = "application/json";
  try {
    return await fetch(`/admin/v1${path}`, {
      method: init.method ?? "GET",
      headers,
      body: init.file ?? (init.body === undefined ? undefined : JSON.stringify(init.body)),
      signal: init.signal,
      cache: "no-store",
    });
  } catch (e) {
    if ((e as Error)?.name === "AbortError") throw e;
    throw new ApiError(NETWORK, 0, "network");
  }
}

/** Calls /admin/v1{path}. A 401 (except on /login) signs out and returns to sign-in.
 * Pass `file` to send a raw upload with the file's own content type. */
export async function api<T>(path: string, init: Init = {}): Promise<T> {
  const res = await send(path, init, "application/json");
  return (await read(res, path)) as T;
}

/** Downloads an image from /admin/v1{path}; null when the API answers 404. */
export async function apiBlob(path: string, init: Init = {}): Promise<Blob | null> {
  const res = await send(path, init, "image/*");
  if (res.status === 404) return null;
  if (res.ok) return res.blob();
  return (await read(res, path)) as never;
}

async function read(res: Response, path: string): Promise<unknown> {
  const text = await res.text();
  let data: { error?: { message?: string; code?: string } } | undefined;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = undefined;
    }
  }
  if (res.ok) return data;
  const err = new ApiError(data?.error?.message ?? `Request failed (${res.status}).`, res.status, data?.error?.code ?? "error");
  if (res.status === 401 && !path.startsWith("/login")) {
    clearSession();
    queryClient.clear(); // nothing cached may outlive the session
    nav.assign("/login?next=" + encodeURIComponent(window.location.pathname + window.location.search));
  }
  throw err;
}

/** Only same-site paths are allowed as a post-login destination. */
export function safeNext(next: string | null): string {
  if (!next || !next.startsWith("/") || next.startsWith("//") || next.startsWith("/\\")) return "/";
  return next;
}
