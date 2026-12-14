"use client";

import Link from "next/link";
import { useState } from "react";
import { api, ApiError } from "@/lib/api";
import { useApi } from "@/lib/hooks";
import { formatDate } from "@/lib/money";
import type { AlertRow, OrderRow, ReconcileItem } from "@/lib/types";
import ConfirmAction from "@/components/ConfirmAction";
import { Button, Card, ErrorBanner, PageHeader } from "@/components/ui";
import { ListSkeleton } from "@/components/Skeleton";

const KIND_LABELS: Record<string, string> = {
  "payment-review": "Payment needs a look",
  "play-unlinked": "Google Play purchase with no customer",
};

function kindLabel(kind: string): string {
  if (KIND_LABELS[kind]) return KIND_LABELS[kind];
  if (/order|5sim|fivesim|ambiguous|ledger/i.test(kind)) return kind.includes("ledger") ? "Balance doesn't match history" : "5SIM order to check";
  return kind;
}

function Alerts() {
  const [showResolved, setShowResolved] = useState(false);
  const { data, error, reload } = useApi<{ alerts: AlertRow[] }>(showResolved ? "/alerts" : "/alerts?open=1");
  const [busy, setBusy] = useState(0);
  const [err, setErr] = useState<ApiError | undefined>();

  async function resolve(id: number) {
    setBusy(id);
    setErr(undefined);
    try {
      await api(`/alerts/${id}/resolve`, { method: "POST" });
      reload();
    } catch (e) {
      setErr(e as ApiError);
    } finally {
      setBusy(0);
    }
  }

  return (
    <Card>
      <div className="mb-2 flex flex-wrap items-center gap-3">
        <h2 className="mr-auto font-semibold">Alerts</h2>
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" checked={showResolved} onChange={(e) => setShowResolved(e.target.checked)} />
          Show resolved alerts
        </label>
      </div>
      <ErrorBanner error={err ?? error} onRetry={reload} />
      {!data ? <ListSkeleton rows={3} columns={3} /> : data.alerts.length === 0 ? <p className="text-sm text-[var(--muted)]">No alerts.</p> : (
        <ul className="divide-y divide-[var(--line)]">
          {data.alerts.map((a) => (
            <li key={a.id} className="flex flex-wrap items-start gap-3 py-3 text-sm">
              <div className="min-w-0 flex-1">
                <p className={`[overflow-wrap:anywhere] ${a.resolved_at ? "text-[var(--muted)]" : "font-medium"}`}>{a.message}</p>
                <p className="text-xs text-[var(--muted)]">
                  {a.count} {a.count === 1 ? "time" : "times"} · first {formatDate(a.first_at)} · last {formatDate(a.last_at)}
                  {a.resolved_at && ` · resolved ${formatDate(a.resolved_at)}`}
                </p>
              </div>
              {!a.resolved_at && <Button busy={busy === a.id} onClick={() => resolve(a.id)}>Resolve</Button>}
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}

export default function ReviewPage() {
  const items = useApi<{ items: ReconcileItem[] }>("/reconcile?open=1");
  const review = useApi<{ orders: OrderRow[] }>("/orders?review=1&limit=100");
  const waiting = review.data?.orders.length ?? 0;

  return (
    <>
      <PageHeader title="Review & alerts" />
      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <h2 className="mb-2 font-semibold">Orders waiting for review</h2>
          {review.data ? (
            <Link href="/orders?review=1" className="text-[var(--accent)] hover:underline">
              {waiting === 100 ? "100+" : waiting} {waiting === 1 ? "order" : "orders"} waiting for review
            </Link>
          ) : <ListSkeleton rows={3} columns={3} />}
          <p className="mt-1 text-sm text-[var(--muted)]">Customers reported a problem with the SMS. Refund from the order if it wasn&apos;t their code.</p>
        </Card>
        <Alerts />
        <Card className="lg:col-span-2">
          <h2 className="mb-1 font-semibold">Things to check</h2>
          <p className="mb-2 text-sm text-[var(--muted)]">Cases the automatic checks could not settle on their own.</p>
          <ErrorBanner error={items.error} onRetry={items.reload} />
          {!items.data ? <ListSkeleton rows={3} columns={3} /> : items.data.items.length === 0 ? <p className="text-sm text-[var(--muted)]">Nothing to check.</p> : (
            <ul className="divide-y divide-[var(--line)]">
              {items.data.items.map((it) => (
                <li key={it.id} className="flex flex-wrap items-start gap-3 py-3 text-sm">
                  <div className="min-w-0 flex-1">
                    <p className="font-medium">{kindLabel(it.kind)}</p>
                    <p className="[overflow-wrap:anywhere]">{it.detail}</p>
                    <p className="text-xs text-[var(--muted)] [overflow-wrap:anywhere]">{it.ref} · {formatDate(it.created_at)}</p>
                  </div>
                  <ConfirmAction label="Mark handled" title="Mark this as handled?" confirmLabel="Yes, handled" variant="primary"
                    body="It leaves this list. Nothing else changes."
                    onConfirm={async () => { await api(`/reconcile/${it.id}/resolve`, { method: "POST" }); items.reload(); }} />
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>
    </>
  );
}
