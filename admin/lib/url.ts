/** withQuery("/orders", {review: "1", q: ""}) → "/orders?review=1" (empty values dropped). */
export function withQuery(path: string, params: Record<string, string | undefined | null | false>): string {
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) if (v) q.set(k, v);
  const s = q.toString();
  return s ? `${path}?${s}` : path;
}
