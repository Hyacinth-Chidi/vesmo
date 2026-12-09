"use client";

import Link from "next/link";
import { Suspense, useState, type ReactNode } from "react";
import { useSearchParams } from "next/navigation";
import { api, ApiError } from "@/lib/api";
import { useApi } from "@/lib/hooks";
import { formatCredits, formatDate, formatKobo, formatUSD4, orderProfitKobo } from "@/lib/money";
import type { OrderDetail } from "@/lib/types";
import ConfirmAction from "@/components/ConfirmAction";
import { Badge, Button, Card, Empty, ErrorBanner, Loading, PageHeader, statusTone } from "@/components/ui";

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex gap-3 py-1 text-sm">
      <dt className="w-36 shrink-0 text-[var(--muted)]">{label}</dt>
      <dd className="min-w-0 [overflow-wrap:anywhere]">{children}</dd>
    </div>
  );
}

function OrderViewInner() {
  const id = useSearchParams().get("id");
  const { data: o, error, loading, reload } = useApi<OrderDetail>(id ? `/orders/${encodeURIComponent(id)}` : null);
  const [recheck, setRecheck] = useState<{ changed: boolean; remote: unknown } | null>(null);
  const [recheckErr, setRecheckErr] = useState<ApiError | undefined>();
  const [busy, setBusy] = useState("");

  if (!id || error?.status === 404) return <><PageHeader title="Order" /><Empty>This order doesn&apos;t exist.</Empty></>;
  if (!o) return <><PageHeader title="Order" /><ErrorBanner error={error} onRetry={reload} />{loading && <Loading />}</>;

  async function doRecheck() {
    setBusy("recheck");
    setRecheckErr(undefined);
    try {
      setRecheck(await api<{ changed: boolean; remote: unknown }>(`/orders/${o!.id}/recheck`, { method: "POST" }));
      reload();
    } catch (e) {
      setRecheckErr(e as ApiError);
    } finally {
      setBusy("");
    }
  }

  async function resolve() {
    setBusy("resolve");
    try {
      await api(`/orders/${o!.id}/resolve`, { method: "POST" });
      reload();
    } catch (e) {
      setRecheckErr(e as ApiError);
    } finally {
      setBusy("");
    }
  }

  return (
    <>
      <PageHeader
        title={`${o.product} · ${o.country}`}
        actions={
          <div className="flex flex-wrap gap-2">
            {o.fivesim_id && <Button busy={busy === "recheck"} onClick={doRecheck}>Check with 5SIM</Button>}
            {o.needs_review && <Button busy={busy === "resolve"} onClick={resolve}>Mark reviewed</Button>}
            {o.status === "COMPLETED" && (
              <ConfirmAction label="Refund" title="Refund this order?" confirmLabel={`Refund ${formatCredits(o.credits)}`}
                requireReason reasonLabel="Reason"
                body={`Gives ${o.email} back ${formatCredits(o.credits)}. Use this when the SMS was not their code.`}
                onConfirm={async (reason) => { await api(`/orders/${o.id}/refund`, { method: "POST", body: { reason } }); reload(); }} />
            )}
          </div>
        }
      />
      <ErrorBanner error={error ?? recheckErr} onRetry={error ? reload : undefined} />
      {recheck && (
        <Card className="mb-4">
          <p className="text-sm font-medium">{recheck.changed ? "Updated from 5SIM." : "No change — 5SIM agrees with Vesmo."}</p>
          <details className="mt-2 text-xs">
            <summary className="cursor-pointer text-[var(--muted)]">5SIM&apos;s reply</summary>
            <pre className="mt-2 overflow-x-auto whitespace-pre-wrap [overflow-wrap:anywhere]">{JSON.stringify(recheck.remote, null, 2)}</pre>
          </details>
        </Card>
      )}
      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <dl>
            <Row label="Status"><span className="inline-flex gap-1"><Badge tone={statusTone(o.status)}>{o.status.toLowerCase()}</Badge>{o.needs_review && <Badge tone="amber">needs review</Badge>}</span></Row>
            <Row label="Phone">{o.phone ?? "—"}</Row>
            <Row label="Customer"><Link className="text-[var(--accent)] hover:underline" href={`/customers/view?id=${o.user_id}`}>{o.email}</Link></Row>
            <Row label="Price">{formatCredits(o.credits)}</Row>
            <Row label="5SIM cost">{o.cost_usd4 == null ? "—" : formatUSD4(o.cost_usd4)} (cap {formatUSD4(o.max_cost_usd4)})</Row>
            <Row label="Exchange rate">{formatKobo(o.fx_kobo_per_usd)} per $1</Row>
            <Row label="Credit value">{formatKobo(o.credit_value_kobo)} per credit</Row>
            <Row label="Estimated profit">{formatKobo(orderProfitKobo(o))}</Row>
            <Row label="5SIM order">{o.fivesim_id ?? "—"}{o.operator ? ` (${o.operator})` : ""}</Row>
            <Row label="Expires">{o.expires_at ? formatDate(o.expires_at) : "—"}</Row>
            <Row label="Created">{formatDate(o.created_at)}</Row>
            {o.problem_note && <Row label="Customer's report">{o.problem_note}</Row>}
          </dl>
        </Card>
        <Card>
          <h2 className="mb-2 font-semibold">SMS received</h2>
          {o.sms.length === 0 ? <p className="text-sm text-[var(--muted)]">No SMS yet.</p> : (
            <ul className="space-y-3">
              {o.sms.map((s, i) => (
                <li key={i} className="text-sm">
                  {s.code && <p className="text-lg font-semibold tracking-wider">{s.code}</p>}
                  <p className="[overflow-wrap:anywhere]">{s.text}</p>
                  <p className="text-xs text-[var(--muted)]">{s.sender ?? "Unknown sender"} · {formatDate(s.received_at)}</p>
                </li>
              ))}
            </ul>
          )}
        </Card>
        <Card>
          <h2 className="mb-2 font-semibold">Timeline</h2>
          <ol className="space-y-1 text-sm">
            {o.events.map((ev, i) => (
              <li key={i} className="flex gap-3">
                <span className="w-36 shrink-0 text-[var(--muted)]">{formatDate(ev.at)}</span>
                <span className="[overflow-wrap:anywhere]">{ev.from ? `${ev.from} → ` : ""}{ev.to}{ev.note ? ` — ${ev.note}` : ""}</span>
              </li>
            ))}
          </ol>
        </Card>
        <Card>
          <h2 className="mb-2 font-semibold">Credits</h2>
          <ul className="space-y-1 text-sm">
            {o.ledger.map((l) => (
              <li key={l.id} className="flex gap-3">
                <span className={`w-28 shrink-0 font-medium ${l.amount < 0 ? "text-[var(--red)]" : "text-[var(--green)]"}`}>{l.amount > 0 ? "+" : ""}{l.amount}</span>
                <span className="[overflow-wrap:anywhere]">{l.kind}{l.reason ? ` — ${l.reason}` : ""}</span>
              </li>
            ))}
          </ul>
        </Card>
      </div>
    </>
  );
}

export default function OrderView() {
  return <Suspense><OrderViewInner /></Suspense>;
}
