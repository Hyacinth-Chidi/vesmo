"use client";

import { Suspense, useState, type FormEvent } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { usePaged } from "@/lib/hooks";
import { formatDate, formatIn, formatMicros, formatUSD4Money } from "@/lib/money";
import { VAmount } from "@/components/VCoin";
import { withQuery } from "@/lib/url";
import type { PaymentRow } from "@/lib/types";
import ListView from "@/components/ListView";
import { Badge, Button, ErrorBanner, PageHeader, statusTone } from "@/components/ui";
import { ListSkeleton } from "@/components/Skeleton";

const PROVIDERS = [{ id: "", label: "All providers" }, { id: "korapay", label: "Korapay" }, { id: "play", label: "Google Play" }];
const STATUSES = [
  { id: "", label: "All statuses" }, { id: "pending", label: "Pending" }, { id: "succeeded", label: "Succeeded" },
  { id: "failed", label: "Failed" }, { id: "expired", label: "Expired" }, { id: "reversed", label: "Reversed" },
];

const providerName = (p: string) => (p === "play" ? "Google Play" : p === "korapay" ? "Korapay" : p);

function PaymentsView() {
  const router = useRouter();
  const params = useSearchParams();
  const q = params.get("q") ?? "";
  const provider = params.get("provider") ?? "";
  const status = params.get("status") ?? "";
  const unreported = params.get("unreported") === "1";
  const [text, setText] = useState(q);
  const go = (n: { q?: string; provider?: string; status?: string; unreported?: boolean }) =>
    router.replace(withQuery("/payments", {
      q: n.q ?? q, provider: n.provider ?? provider, status: n.status ?? status,
      unreported: (n.unreported ?? unreported) ? "1" : "",
    }));
  const list = usePaged<PaymentRow>(withQuery("/payments", { q, provider, status, unreported: unreported ? "1" : "" }), "payments");

  function search(e: FormEvent) {
    e.preventDefault();
    go({ q: text.trim() });
  }

  const n = list.items.length;
  return (
    <>
      <PageHeader title="Payments" />
      <div className="mb-4 flex flex-wrap items-end gap-3">
        <form onSubmit={search} className="flex min-w-0 flex-1 gap-2">
          <input type="search" className="input min-w-0" placeholder="Reference, email or provider reference" aria-label="Search payments"
            value={text} onChange={(e) => setText(e.target.value)} />
          <Button type="submit">Search</Button>
        </form>
        <select className="input w-auto" aria-label="Provider" value={provider} onChange={(e) => go({ provider: e.target.value })}>
          {PROVIDERS.map((p) => <option key={p.id} value={p.id}>{p.label}</option>)}
        </select>
        <select className="input w-auto" aria-label="Status" value={status} onChange={(e) => go({ status: e.target.value })}>
          {STATUSES.map((s) => <option key={s.id} value={s.id}>{s.label}</option>)}
        </select>
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" checked={unreported} onChange={(e) => go({ unreported: e.target.checked })} />
          Not yet reported to Google
        </label>
      </div>
      {unreported && n > 0 && (
        <p className="mb-4 rounded-xl bg-[#2e2210] p-3 text-sm text-[var(--amber)] ring-1 ring-[#4d3a17]">
          {n}{list.hasMore ? "+" : ""} Korapay {n === 1 ? "purchase" : "purchases"} not yet reported to Google
        </p>
      )}
      <ErrorBanner error={list.error} onRetry={list.reload} />
      {list.firstLoad ? <ListSkeleton columns={5} /> : (
        <ListView<PaymentRow>
          rows={list.items}
          empty="No payments match."
          href={(p) => `/payments/view?id=${p.id}`}
          columns={[
            { header: "Reference", primary: true, cell: (p) => p.reference },
            { header: "Customer", cell: (p) => p.email },
            { header: "Provider", cell: (p) => providerName(p.provider) },
            { header: "Status", cell: (p) => <Badge tone={statusTone(p.status)}>{p.status}</Badge> },
            { header: "Paid", cell: (p) => (p.play_currency && p.play_total_micros != null
              ? formatMicros(p.play_total_micros, p.play_currency)
              : p.paid_kobo != null ? formatIn(p.paid_kobo, p.currency) : "—") },
            { header: "In dollars", cell: (p) => (p.paid_usd4 != null ? formatUSD4Money(p.paid_usd4) : "—") },
            { header: "vCredits", cell: (p) => (p.credits_granted != null ? <VAmount value={p.credits_granted} /> : "—") },
            { header: "Created", cell: (p) => formatDate(p.created_at) },
          ]}
        />
      )}
      {list.hasMore && (
        <div className="mt-4 text-center"><Button busy={list.loading} onClick={list.loadMore}>Load more</Button></div>
      )}
    </>
  );
}

export default function PaymentsPage() {
  return <Suspense><PaymentsView /></Suspense>;
}
