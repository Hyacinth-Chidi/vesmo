"use client";

import Link from "next/link";
import { Suspense, useState } from "react";
import { useSearchParams } from "next/navigation";
import { api, ApiError } from "@/lib/api";
import { useApi } from "@/lib/hooks";
import { formatCredits, formatDate, formatIn, formatMicros, formatUSD4Money } from "@/lib/money";
import type { PaymentRow } from "@/lib/types";
import ConfirmAction from "@/components/ConfirmAction";
import { Badge, Button, Card, DetailRow, Empty, ErrorBanner, PageHeader, statusTone } from "@/components/ui";
import { DetailSkeleton } from "@/components/Skeleton";

const providerName = (p: string) => (p === "play" ? "Google Play" : "Korapay");

function PaymentViewInner() {
  const id = useSearchParams().get("id");
  const { data: p, error, loading, reload } = useApi<PaymentRow>(id ? `/payments/${encodeURIComponent(id)}` : null);
  const [actionErr, setActionErr] = useState<ApiError | undefined>();
  const [busy, setBusy] = useState(false);

  if (!id || error?.status === 404) return <><PageHeader title="Payment" /><Empty>This payment doesn&apos;t exist.</Empty></>;
  if (!p) return <><PageHeader title="Payment" /><ErrorBanner error={error} onRetry={reload} />{loading && <DetailSkeleton />}</>;

  async function recheck() {
    setBusy(true);
    setActionErr(undefined);
    try {
      await api(`/payments/${p!.id}/recheck`, { method: "POST" });
      reload();
    } catch (e) {
      setActionErr(e as ApiError);
    } finally {
      setBusy(false);
    }
  }

  const fees = p.provider_fee_kobo + p.google_fee_kobo;
  const money = (minor: number) => formatIn(minor, p.currency);
  const granted = p.credits_granted ?? 0;
  return (
    <>
      <PageHeader
        title={p.reference}
        actions={
          <div className="flex flex-wrap gap-2">
            {p.status === "pending" && <Button busy={busy} onClick={recheck}>Check again</Button>}
            {p.status === "succeeded" && (
              <ConfirmAction label="Reverse" title="Reverse this payment?" confirmLabel="Reverse payment" requireReason reasonLabel="Reason"
                body={`Takes back ${formatCredits(granted)} from ${p.email}. The balance can go below zero. Use this for refunds and chargebacks.`}
                onConfirm={async (reason) => { await api(`/payments/${p.id}/reverse`, { method: "POST", body: { reason } }); reload(); }} />
            )}
          </div>
        }
      />
      <ErrorBanner error={actionErr ?? error} onRetry={error ? reload : undefined} />
      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <dl>
            <DetailRow label="Status"><Badge tone={statusTone(p.status)}>{p.status}</Badge></DetailRow>
            <DetailRow label="Customer"><Link className="text-[var(--accent)] hover:underline" href={`/customers/view?id=${p.user_id}`}>{p.email}</Link></DetailRow>
            <DetailRow label="Provider">{providerName(p.provider)}</DetailRow>
            <DetailRow label="Provider reference">{p.provider_ref ?? "—"}</DetailRow>
            <DetailRow label="Pack">{formatCredits(p.pack_credits)}</DetailRow>
            <DetailRow label="Credits granted">{p.credits_granted != null ? formatCredits(p.credits_granted) : "—"}</DetailRow>
            <DetailRow label="Created">{formatDate(p.created_at)}</DetailRow>
            <DetailRow label="Settled">{p.settled_at ? formatDate(p.settled_at) : "—"}</DetailRow>
            {p.note && <DetailRow label="Note">{p.note}</DetailRow>}
          </dl>
        </Card>
        <Card>
          <h2 className="mb-2 font-semibold">Money</h2>
          <dl>
            <DetailRow label="Expected">{money(p.expected_kobo)}</DetailRow>
            <DetailRow label="Paid">{p.play_currency && p.play_total_micros != null
              ? formatMicros(p.play_total_micros, p.play_currency)
              : p.paid_kobo != null ? money(p.paid_kobo) : "—"}</DetailRow>
            <DetailRow label={p.provider === "play" ? "Play fee" : "Korapay fee"}>{money(p.provider_fee_kobo)}</DetailRow>
            <DetailRow label="Google fee">{money(p.google_fee_kobo)}</DetailRow>
            <DetailRow label="You receive">{p.paid_kobo != null ? <b>{money(p.paid_kobo - fees)}</b> : "—"}</DetailRow>
            {p.paid_usd4 != null && (
              <>
                <DetailRow label="Paid in dollars">{formatUSD4Money(p.paid_usd4)}</DetailRow>
                <DetailRow label="You receive in dollars"><b>{formatUSD4Money(p.paid_usd4 - (p.fees_usd4 ?? 0))}</b></DetailRow>
              </>
            )}
          </dl>
          {p.provider === "korapay" && p.has_billing_choice_token && (
            <>
              <h2 className="mb-2 mt-4 font-semibold">Reported to Google</h2>
              <dl>
                <DetailRow label="Sale">{p.google_reported_at ? formatDate(p.google_reported_at) : <span className="text-[var(--amber)]">Not reported yet</span>}</DetailRow>
                {p.google_report_error && <DetailRow label="Last error"><span className="text-[var(--red)]">{p.google_report_error}</span></DetailRow>}
                {p.status === "reversed" && (
                  <DetailRow label="Refund">{p.google_refund_reported_at ? formatDate(p.google_refund_reported_at) : <span className="text-[var(--amber)]">Not reported yet</span>}</DetailRow>
                )}
              </dl>
            </>
          )}
        </Card>
      </div>
    </>
  );
}

export default function PaymentView() {
  return <Suspense><PaymentViewInner /></Suspense>;
}
