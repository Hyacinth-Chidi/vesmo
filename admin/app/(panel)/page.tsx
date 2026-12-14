"use client";

import Link from "next/link";
import { Suspense, type ReactNode } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useApi } from "@/lib/hooks";
import { formatBP, formatDate, formatKobo, formatKoboWhole, formatUSD } from "@/lib/money";
import { formatChange, profitChange } from "@/lib/series";
import { VAmount } from "@/components/VCoin";
import AppLogo from "@/components/AppLogo";
import MoneyChart from "@/components/dashboard/MoneyChart";
import RollingNumber from "@/components/dashboard/RollingNumber";
import DashboardSkeleton from "@/components/dashboard/DashboardSkeleton";
import type { Dashboard as D, Settings } from "@/lib/types";
import { ErrorBanner, PageHeader } from "@/components/ui";

const PERIODS = [
  { id: "today", label: "Today", phrase: "today", before: "the same time yesterday" },
  { id: "7d", label: "7 days", phrase: "last 7 days", before: "the 7 days before" },
  { id: "30d", label: "30 days", phrase: "last 30 days", before: "the 30 days before" },
  { id: "all", label: "All time", phrase: "all time", before: "" },
];

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

/** One figure in the hairline strip under the chart. */
function Stat({ label, tone, children, hint }: { label: string; tone?: "amber"; children: ReactNode; hint?: ReactNode }) {
  return (
    <div data-tile data-tone={tone ?? "none"} className="min-w-0 px-1 py-4 lg:px-5">
      <p className="text-[13px] text-[var(--muted)]">{label}</p>
      <div className={`num mt-1 flex items-center text-2xl ${tone === "amber" ? "text-[var(--amber)]" : ""}`}>{children}</div>
      {hint && <div className="mt-1 text-xs text-[#6f6f6f] [overflow-wrap:anywhere]">{hint}</div>}
    </div>
  );
}

type Need = { text: string; href: string };

/** What needs the owner right now; nothing when all is well. */
function needs(d: D, low: number | undefined): Need[] {
  const out: Need[] = [];
  const bal = d.fivesim_balance_usd4;
  if (bal != null && low != null && bal < low) out.push({ text: "5SIM balance is low", href: "/review" });
  if (d.review_queue > 0) out.push({ text: plural(d.review_queue, "order to review", "orders to review"), href: "/orders?review=1" });
  if (d.open_reconcile > 0) out.push({ text: plural(d.open_reconcile, "thing to check", "things to check"), href: "/review" });
  if (d.open_alerts.length > 0) out.push({ text: plural(d.open_alerts.length, "open alert", "open alerts"), href: "/review" });
  return out;
}

function DashboardView() {
  const router = useRouter();
  const params = useSearchParams();
  const period = PERIODS.find((p) => p.id === params.get("period")) ?? PERIODS[2];
  const { data, error, firstLoad, loading, reload } = useApi<D>(`/dashboard?period=${period.id}`, { keepPrevious: true });
  const settings = useApi<Settings>("/settings");
  const low = settings.data?.low_balance_usd4;

  const balance = data?.fivesim_balance_usd4;
  const balanceLow = balance != null && low != null && balance < low;
  const change = data ? profitChange(data.est_profit_kobo, data.previous) : null;
  const attention = data ? needs(data, low) : [];
  const maxOrders = Math.max(1, ...(data?.top_services.map((s) => s.orders) ?? [1]));

  return (
    <>
      <PageHeader
        title="Dashboard"
        actions={
          <div className="flex rounded-full bg-[#111] p-1 ring-1 ring-[#1f1f1f]" role="group" aria-label="Period">
            {PERIODS.map((p) => (
              <button key={p.id} type="button" aria-pressed={p.id === period.id}
                onClick={() => router.replace(`/?period=${p.id}`)}
                className={`rounded-full px-3.5 py-1.5 text-sm transition-colors ${p.id === period.id ? "bg-[image:var(--silver)] font-semibold text-[#141414]" : "text-[var(--muted)] hover:text-[var(--text)]"}`}>
                {p.label}
              </button>
            ))}
          </div>
        }
      />
      <ErrorBanner error={error} onRetry={reload} />
      {firstLoad && <DashboardSkeleton />}
      {data && (
        <div aria-busy={loading} className={`space-y-7 transition-opacity duration-300 ${loading ? "opacity-80" : ""}`}>
          {attention.length > 0 && (
            <section aria-label="Needs your attention"
              className="flex flex-wrap items-center gap-2.5 rounded-2xl bg-[rgba(245,165,36,0.08)] px-4 py-2.5 text-sm">
              <span aria-hidden="true" className="size-2 rounded-full bg-[var(--amber)] shadow-[0_0_0_4px_rgba(245,165,36,0.18)]" />
              <b className="mr-1 font-semibold text-[var(--amber)]">Needs your attention</b>
              {attention.map((n) => (
                <Link key={n.text} href={n.href} className="rounded-full bg-[#161616] px-3 py-1 text-[#e6e6e6] hover:bg-[#1e1e1e]">{n.text}</Link>
              ))}
            </section>
          )}

          <div className="flex flex-wrap items-end gap-x-12 gap-y-5">
            <div className="w-full min-w-0 sm:w-auto sm:flex-1">
              <p className="text-[13px] text-[var(--muted)]">Profit, {period.phrase}</p>
              <p className="num silver-text mt-1 text-[clamp(2.5rem,6vw,3.6rem)] leading-none tracking-tight">
                <RollingNumber value={data.est_profit_kobo} format={formatKoboWhole} />
              </p>
              {change !== null && period.before && (
                <p className={`mt-2 text-sm font-semibold ${change >= 0 ? "text-[var(--green)]" : "text-[#c98b8b]"}`}>
                  {formatChange(change)} vs {period.before}
                </p>
              )}
            </div>
            <div>
              <p className="text-[13px] text-[var(--muted)]">Money in</p>
              <p className="num mt-1 text-2xl"><RollingNumber value={data.cash_in_kobo} format={formatKoboWhole} /></p>
            </div>
            <div>
              <p className="text-[13px] text-[var(--muted)]">Money out</p>
              <p className="num mt-1 text-2xl"><RollingNumber value={data.cash_out_kobo} format={formatKoboWhole} /></p>
            </div>
          </div>

          <MoneyChart series={data.series} />

          <div className="grid grid-cols-2 divide-[var(--line)] border-y border-[var(--line)] lg:grid-cols-4 lg:divide-x">
            {balance == null ? (
              <Stat label="5SIM balance" tone="amber" hint={data.fivesim_error}>Unavailable</Stat>
            ) : (
              <Stat label="5SIM balance" tone={balanceLow ? "amber" : undefined}
                hint={balanceLow ? `Top up soon. The alert is below ${formatUSD(low!)}.` : "Paid to 5SIM for numbers"}>
                {formatUSD(balance)}
              </Stat>
            )}
            <Stat label="Credits customers hold" hint={data.negative_accounts > 0 ? (
              <span data-tone="red" className="text-[var(--red)]">{plural(data.negative_accounts, "account", "accounts")} below zero</span>
            ) : "None below zero"}>
              <VAmount value={data.credits_held} size={20} />
            </Stat>
            <Stat label="Active orders" hint="Waiting for codes">{data.active_orders}</Stat>
            <Stat label="Success rate" hint="Orders that got a code">{formatBP(data.success_rate_bp)}</Stat>
          </div>

          <div className="grid gap-10 lg:grid-cols-[1.25fr_1fr]">
            <section aria-label="Best services">
              <h2 className="mb-3 font-semibold">Best services</h2>
              {data.top_services.length === 0 ? (
                <p className="text-sm text-[var(--muted)]">No completed orders in this period.</p>
              ) : (
                <table className="w-full text-sm">
                  <thead>
                    <tr className="text-left text-xs text-[#5c5c5c]">
                      <th className="pb-2 font-medium">Service</th><th className="hidden pb-2 font-medium sm:table-cell">Share</th>
                      <th className="pb-2 text-right font-medium">Orders</th><th className="pb-2 text-right font-medium">Profit</th>
                    </tr>
                  </thead>
                  <tbody>
                    {data.top_services.map((s) => (
                      <tr key={s.product} className="border-t border-[#161616]">
                        <td className="py-2.5"><span className="flex items-center gap-2.5"><AppLogo slug={s.product} size={24} />{s.product}</span></td>
                        <td className="hidden w-[38%] py-2.5 pr-4 sm:table-cell">
                          <span className="block h-1.5 overflow-hidden rounded-full bg-[#161616]">
                            <span className="block h-full rounded-full bg-[image:var(--silver)]" style={{ width: `${(s.orders / maxOrders) * 100}%` }} />
                          </span>
                        </td>
                        <td className="num py-2.5 pl-3 text-right text-[13px] font-semibold">{s.orders}</td>
                        <td className="num py-2.5 pl-4 text-right text-[13px] font-semibold">{formatKobo(s.est_profit_kobo)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </section>
            <section aria-label="Needs attention">
              <h2 className="mb-3 font-semibold">Needs attention</h2>
              <ul className="text-sm">
                <li className="border-t border-[#161616]">
                  <Link href="/orders?review=1" className="flex justify-between py-2.5 hover:text-white">
                    <span>Orders to review</span><b className="num text-[13px]">{data.review_queue}</b>
                  </Link>
                </li>
                <li className="border-t border-[#161616]">
                  <Link href="/review" className="flex justify-between py-2.5 hover:text-white">
                    <span>Things to check</span><b className="num text-[13px]">{data.open_reconcile}</b>
                  </Link>
                </li>
                {data.open_alerts.map((a) => (
                  <li key={a.id} className="flex gap-3 border-t border-[#161616] py-2.5">
                    <span aria-hidden="true" className="mt-1.5 size-2 shrink-0 rounded-full bg-[var(--amber)]" />
                    <Link href="/review" className="min-w-0 flex-1 text-[var(--amber)] hover:underline [overflow-wrap:anywhere]">{a.message}</Link>
                    <span className="shrink-0 text-xs text-[var(--muted)]">{formatDate(a.last_at)}</span>
                  </li>
                ))}
                {data.open_alerts.length === 0 && <li className="border-t border-[#161616] py-2.5 text-[var(--muted)]">No open alerts.</li>}
              </ul>
            </section>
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
