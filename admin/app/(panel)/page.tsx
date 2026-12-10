"use client";

import Link from "next/link";
import { Suspense, type ReactNode } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useApi } from "@/lib/hooks";
import { formatBP, formatDate, formatKobo, formatUSD4 } from "@/lib/money";
import { VAmount } from "@/components/VCoin";
import type { Dashboard as D, Settings } from "@/lib/types";
import { Card, ErrorBanner, Loading, PageHeader, type Tone } from "@/components/ui";

const PERIODS = [
  { id: "today", label: "Today" },
  { id: "7d", label: "7 days" },
  { id: "30d", label: "30 days" },
  { id: "all", label: "All time" },
];

function Tile({ label, value, hint, tone }: { label: string; value: ReactNode; hint?: ReactNode; tone?: Tone }) {
  const color = tone === "amber" ? "text-[var(--amber)]" : tone === "red" ? "text-[var(--red)]" : "";
  return (
    <div data-tile data-tone={tone ?? "none"} className="rounded-xl bg-[var(--card)] p-4 ring-1 ring-[var(--line)]">
      <p className="text-xs text-[var(--muted)]">{label}</p>
      <p className={`mt-1 text-xl font-semibold ${color}`}>{value}</p>
      {hint && <div className="mt-1 text-xs text-[var(--muted)] [overflow-wrap:anywhere]">{hint}</div>}
    </div>
  );
}

function DashboardView() {
  const router = useRouter();
  const params = useSearchParams();
  const period = PERIODS.some((p) => p.id === params.get("period")) ? params.get("period")! : "30d";
  const { data, error, loading, reload } = useApi<D>(`/dashboard?period=${period}`);
  const settings = useApi<Settings>("/settings");
  const low = settings.data?.low_balance_usd4;

  const balance = data?.fivesim_balance_usd4;
  const balanceLow = balance != null && low != null && balance < low;

  return (
    <>
      <PageHeader
        title="Dashboard"
        actions={
          <div className="flex rounded-lg bg-[var(--card)] p-1 ring-1 ring-[var(--line)]" role="group" aria-label="Period">
            {PERIODS.map((p) => (
              <button key={p.id} type="button" aria-pressed={p.id === period}
                onClick={() => router.replace(`/?period=${p.id}`)}
                className={`rounded-full px-3 py-1 text-sm ${p.id === period ? "bg-white font-semibold text-black" : "text-[var(--muted)] hover:bg-[var(--hover)]"}`}>
                {p.label}
              </button>
            ))}
          </div>
        }
      />
      <ErrorBanner error={error} onRetry={reload} />
      {!data && loading && <Loading />}
      {data && (
        <div className="space-y-4">
          <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
            {balance == null ? (
              <Tile label="5SIM balance" tone="amber" value="5SIM balance unavailable" hint={data.fivesim_error} />
            ) : (
              <Tile label="5SIM balance" tone={balanceLow ? "amber" : undefined} value={formatUSD4(balance)}
                hint={balanceLow ? `Low — top up soon (alert below ${formatUSD4(low!)})` : undefined} />
            )}
            <Tile label="Money in" value={formatKobo(data.cash_in_kobo)} hint="Received after payment fees" />
            <Tile label="Money out" value={formatKobo(data.cash_out_kobo)} hint="Paid to 5SIM" />
            <Tile label="Estimated profit" value={formatKobo(data.est_profit_kobo)} hint="Values credits at the credit value for pricing" />
            <Tile label="Credits customers hold" value={<VAmount value={data.credits_held} size={20} />}
              hint={data.negative_accounts > 0 ? (
                <span data-tone="red" className="text-[var(--red)]">
                  {data.negative_accounts} {data.negative_accounts === 1 ? "account" : "accounts"} below zero
                </span>
              ) : undefined} />
            <Tile label="Active orders" value={data.active_orders} />
            <Tile label="Success rate" value={formatBP(data.success_rate_bp)} hint="Orders that got a code" />
          </div>

          <div className="grid gap-4 lg:grid-cols-2">
            <Card>
              <h2 className="mb-2 font-semibold">Needs attention</h2>
              <ul className="space-y-2 text-sm">
                <li>
                  <Link href="/orders?review=1" className="flex justify-between hover:underline">
                    <span>Orders to review</span><b>{data.review_queue}</b>
                  </Link>
                </li>
                <li>
                  <Link href="/review" className="flex justify-between hover:underline">
                    <span>Things to check</span><b>{data.open_reconcile}</b>
                  </Link>
                </li>
                {data.open_alerts.map((a) => (
                  <li key={a.id} className="flex gap-3">
                    <Link href="/review" className="min-w-0 flex-1 text-[var(--amber)] hover:underline [overflow-wrap:anywhere]">{a.message}</Link>
                    <span className="shrink-0 text-xs text-[var(--muted)]">{formatDate(a.last_at)}</span>
                  </li>
                ))}
                {data.open_alerts.length === 0 && <li className="text-[var(--muted)]">No open alerts.</li>}
              </ul>
            </Card>
            <Card>
              <h2 className="mb-2 font-semibold">Best services</h2>
              {data.top_services.length === 0 ? (
                <p className="text-sm text-[var(--muted)]">No completed orders in this period.</p>
              ) : (
                <table className="w-full text-sm">
                  <thead>
                    <tr className="text-left text-[var(--muted)]"><th className="py-1 font-medium">Service</th><th className="py-1 font-medium">Orders</th><th className="py-1 text-right font-medium">Est. profit</th></tr>
                  </thead>
                  <tbody>
                    {data.top_services.map((s) => (
                      <tr key={s.product} className="border-t border-[var(--line)]">
                        <td className="py-1">{s.product}</td><td className="py-1">{s.orders}</td>
                        <td className="py-1 text-right">{formatKobo(s.est_profit_kobo)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </Card>
          </div>
        </div>
      )}
    </>
  );
}

export default function Dashboard() {
  return (
    <Suspense>
      <DashboardView />
    </Suspense>
  );
}
