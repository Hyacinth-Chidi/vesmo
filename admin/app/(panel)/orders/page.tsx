"use client";

import { Suspense, useState, type FormEvent } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { usePaged } from "@/lib/hooks";
import { formatDate } from "@/lib/money";
import AppLogo from "@/components/AppLogo";
import { VAmount } from "@/components/VCoin";
import { withQuery } from "@/lib/url";
import type { OrderRow } from "@/lib/types";
import ListView from "@/components/ListView";
import { Badge, Button, ErrorBanner, PageHeader, statusTone } from "@/components/ui";
import { ListSkeleton } from "@/components/Skeleton";

const STATUSES = [
  { id: "", label: "All" }, { id: "ACTIVE", label: "Active" }, { id: "COMPLETED", label: "Completed" },
  { id: "REFUNDED", label: "Refunded" }, { id: "FAILED", label: "Failed" },
];

function OrdersView() {
  const router = useRouter();
  const params = useSearchParams();
  const q = params.get("q") ?? "";
  const status = params.get("status") ?? "";
  const review = params.get("review") === "1";
  const [text, setText] = useState(q);
  const go = (next: { q?: string; status?: string; review?: boolean }) =>
    router.replace(withQuery("/orders", {
      q: next.q ?? q, status: next.status ?? status, review: (next.review ?? review) ? "1" : "",
    }));
  const list = usePaged<OrderRow>(withQuery("/orders", { q, status, review: review ? "1" : "" }), "orders");

  function search(e: FormEvent) {
    e.preventDefault();
    go({ q: text.trim() });
  }

  return (
    <>
      <PageHeader title="Orders" />
      <div className="mb-4 flex flex-wrap items-end gap-3">
        <form onSubmit={search} className="flex min-w-0 flex-1 gap-2">
          <input type="search" className="input min-w-0" placeholder="Order id, phone, service or email" aria-label="Search orders"
            value={text} onChange={(e) => setText(e.target.value)} />
          <Button type="submit">Search</Button>
        </form>
        <select className="input w-auto" aria-label="Status" value={status} onChange={(e) => go({ status: e.target.value })}>
          {STATUSES.map((s) => <option key={s.id} value={s.id}>{s.label}</option>)}
        </select>
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" checked={review} onChange={(e) => go({ review: e.target.checked })} />
          Needs review
        </label>
      </div>
      <ErrorBanner error={list.error} onRetry={list.reload} />
      {list.firstLoad ? <ListSkeleton columns={5} /> : (
        <ListView<OrderRow>
          rows={list.items}
          empty="No orders match."
          href={(o) => `/orders/view?id=${o.id}`}
          columns={[
            { header: "Order", primary: true, cell: (o) => <span className="inline-flex items-center gap-2"><AppLogo slug={o.product} />{`${o.product} · ${o.country}`}</span> },
            { header: "Customer", cell: (o) => o.email },
            { header: "Price", cell: (o) => <VAmount value={o.credits} /> },
            { header: "Status", cell: (o) => (
              <span className="inline-flex gap-1">
                <Badge tone={statusTone(o.status)}>{o.status.toLowerCase()}</Badge>
                {o.needs_review && <Badge tone="amber">review</Badge>}
              </span>
            ) },
            { header: "Created", cell: (o) => formatDate(o.created_at) },
          ]}
        />
      )}
      {list.hasMore && (
        <div className="mt-4 text-center"><Button busy={list.loading} onClick={list.loadMore}>Load more</Button></div>
      )}
    </>
  );
}

export default function OrdersPage() {
  return <Suspense><OrdersView /></Suspense>;
}
