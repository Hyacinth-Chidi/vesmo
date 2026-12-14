import type { CSSProperties, ReactNode } from "react";

/** One placeholder block. Hidden from screen readers; its group speaks once. */
export function Skeleton({ className = "", style }: { className?: string; style?: CSSProperties }) {
  return <span aria-hidden="true" className={`skeleton block ${className}`} style={style} />;
}

/** Wraps placeholder blocks as a single "Loading" status for assistive tech. */
export function SkeletonGroup({ label = "Loading", className = "", children }: { label?: string; className?: string; children: ReactNode }) {
  return <div role="status" aria-busy="true" aria-label={label} className={className}>{children}</div>;
}

const COLUMN_WIDTHS = ["w-2/5", "w-1/4", "w-1/5", "w-1/6", "w-1/5"];

/** Rows shaped like a table or list: the first column wide, the rest narrower. */
export function ListSkeleton({ rows = 8, columns = 4 }: { rows?: number; columns?: number }) {
  return (
    <SkeletonGroup className="divide-y divide-[var(--line)]">
      {Array.from({ length: rows }, (_, r) => (
        <div key={r} data-skeleton-row className="flex items-center gap-6 py-3.5">
          {Array.from({ length: columns }, (_, c) => (
            <Skeleton key={c} className={`h-3.5 ${COLUMN_WIDTHS[c % COLUMN_WIDTHS.length]} ${c === 0 ? "" : "opacity-70"}`} />
          ))}
        </div>
      ))}
    </SkeletonGroup>
  );
}

/** A detail page: a title line, then two panels of label/value rows. */
export function DetailSkeleton() {
  return (
    <SkeletonGroup className="space-y-5">
      <Skeleton className="h-7 w-56" />
      <div className="grid gap-5 lg:grid-cols-2">
        {[0, 1].map((p) => (
          <div key={p} className="space-y-3 rounded-2xl p-4 ring-1 ring-[var(--line)]">
            {Array.from({ length: 5 }, (_, i) => (
              <div key={i} className="flex justify-between gap-6">
                <Skeleton className="h-3.5 w-1/4" />
                <Skeleton className="h-3.5 w-1/3 opacity-70" />
              </div>
            ))}
          </div>
        ))}
      </div>
    </SkeletonGroup>
  );
}

/** A form: label and input pairs. */
export function FormSkeleton({ fields = 4 }: { fields?: number }) {
  return (
    <SkeletonGroup className="space-y-5">
      {Array.from({ length: fields }, (_, i) => (
        <div key={i} className="space-y-2">
          <Skeleton className="h-3 w-32" />
          <Skeleton className="h-10 w-full max-w-md rounded-xl" />
        </div>
      ))}
    </SkeletonGroup>
  );
}
