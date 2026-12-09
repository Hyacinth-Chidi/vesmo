import Link from "next/link";
import type { ReactNode } from "react";

export type Column<T> = { header: string; cell: (r: T) => ReactNode; primary?: boolean };

/** A table from md up, cards on phones. Long text wraps inside its cell/card. */
export default function ListView<T extends { id: number | string }>({ rows, columns, href, empty }:
  { rows: T[]; columns: Column<T>[]; href?: (r: T) => string; empty: string }) {
  if (rows.length === 0) {
    return <p className="py-8 text-center text-sm text-[var(--muted)]">{empty}</p>;
  }
  return (
    <>
      <table className="hidden md:table w-full text-sm">
        <thead>
          <tr className="border-b border-[var(--line)] text-left text-[var(--muted)]">
            {columns.map((c) => <th key={c.header} className="px-3 py-2 font-medium">{c.header}</th>)}
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.id} className="border-b border-[var(--line)] last:border-0 hover:bg-[var(--hover)]">
              {columns.map((c, i) => (
                <td key={c.header} className="px-3 py-2 align-top break-words [overflow-wrap:anywhere]">
                  {i === 0 && href ? <Link href={href(r)} className="font-medium text-[var(--accent)] hover:underline">{c.cell(r)}</Link> : c.cell(r)}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
      <ul className="md:hidden space-y-2">
        {rows.map((r) => {
          const body = (
            <dl className="space-y-1 text-sm">
              {columns.map((c) => (
                <div key={c.header} className={c.primary ? "font-medium" : "flex gap-2"}>
                  {!c.primary && <dt className="shrink-0 text-[var(--muted)]">{c.header}:</dt>}
                  <dd className="min-w-0 break-words [overflow-wrap:anywhere]">{c.cell(r)}</dd>
                </div>
              ))}
            </dl>
          );
          return (
            <li key={r.id} className="rounded-xl bg-[var(--card)] p-3 ring-1 ring-[var(--line)] break-words [overflow-wrap:anywhere]">
              {href ? <Link href={href(r)} className="block">{body}</Link> : body}
            </li>
          );
        })}
      </ul>
    </>
  );
}
