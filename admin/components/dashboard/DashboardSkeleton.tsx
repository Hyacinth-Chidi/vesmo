import { Skeleton, SkeletonGroup } from "@/components/Skeleton";

/** The dashboard's shape while its first answer loads: headline, chart,
 *  the stat strip and the two lists. */
export default function DashboardSkeleton() {
  return (
    <SkeletonGroup className="space-y-6">
      <div className="flex flex-wrap items-end gap-8">
        <div className="flex-1 space-y-3">
          <Skeleton className="h-3.5 w-36" />
          <Skeleton className="h-12 w-64 rounded-xl" />
          <Skeleton className="h-3.5 w-48 opacity-70" />
        </div>
        {[0, 1].map((i) => (
          <div key={i} className="space-y-2">
            <Skeleton className="h-3 w-20" />
            <Skeleton className="h-7 w-32 rounded-lg" />
          </div>
        ))}
      </div>
      <Skeleton className="h-[220px] w-full rounded-2xl opacity-80" />
      <div className="grid grid-cols-2 gap-px border-y border-[var(--line)] lg:grid-cols-4">
        {[0, 1, 2, 3].map((i) => (
          <div key={i} className="space-y-2 px-1 py-4 lg:px-4">
            <Skeleton className="h-3 w-24" />
            <Skeleton className="h-6 w-20 rounded-lg" />
          </div>
        ))}
      </div>
      <div className="grid gap-8 lg:grid-cols-[1.25fr_1fr]">
        {[5, 3].map((rows, c) => (
          <div key={c} className="space-y-3">
            <Skeleton className="h-4 w-32" />
            {Array.from({ length: rows }, (_, i) => <Skeleton key={i} className="h-6 w-full opacity-70" />)}
          </div>
        ))}
      </div>
    </SkeletonGroup>
  );
}
