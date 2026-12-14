"use client";

import { usePaged } from "@/lib/hooks";
import { formatDate } from "@/lib/money";
import type { AuditEntry } from "@/lib/types";
import { Button, ErrorBanner, PageHeader } from "@/components/ui";
import { ListSkeleton } from "@/components/Skeleton";

const ACTIONS: Record<string, string> = {
  "admin.login": "Signed in",
  "admin.logout": "Signed out",
  "settings.update": "Changed settings",
  "markup.set": "Set a service markup",
  "markup.clear": "Removed a service markup",
  "popular.set": "Changed popular services",
  "secret.set": "Replaced a credential",
  "secret.delete": "Removed a credential",
  "pack.create": "Created a pack",
  "pack.update": "Changed a pack",
  "pack.reorder": "Reordered packs",
  "order.refund": "Refunded an order",
  "order.recheck": "Checked an order with 5SIM",
  "order.resolve": "Marked an order reviewed",
  "user.adjust": "Adjusted credits",
  "user.block": "Blocked a customer",
  "user.unblock": "Unblocked a customer",
  "payment.recheck": "Checked a payment again",
  "payment.reverse": "Reversed a payment",
  "reconcile.resolve": "Marked a check handled",
  "alert.resolve": "Resolved an alert",
};

export default function AuditPage() {
  const list = usePaged<AuditEntry>("/audit", "entries");
  return (
    <>
      <PageHeader title="Audit log" />
      <ErrorBanner error={list.error} onRetry={list.reload} />
      {list.firstLoad ? <ListSkeleton /> : (
        <ul className="space-y-2">
          {list.items.map((e) => {
            const detail = e.detail && JSON.stringify(e.detail) !== "{}" ? JSON.stringify(e.detail, null, 2) : "";
            return (
              <li key={e.id} className="rounded-xl bg-[var(--card)] p-3 text-sm ring-1 ring-[var(--line)]">
                <div className="flex flex-wrap gap-x-3 gap-y-1">
                  <b>{ACTIONS[e.action] ?? e.action}</b>
                  {e.target && <span className="text-[var(--muted)] [overflow-wrap:anywhere]">#{e.target}</span>}
                  <span className="ml-auto text-[var(--muted)]">{formatDate(e.at)}</span>
                </div>
                <p className="text-xs text-[var(--muted)] [overflow-wrap:anywhere]"><span>{e.admin_email ?? "System"}</span>{e.ip && <span> · {e.ip}</span>}</p>
                {detail && (
                  <details className="mt-1">
                    <summary className="cursor-pointer text-xs text-[var(--muted)]">Details</summary>
                    <pre className="mt-1 whitespace-pre-wrap text-xs [overflow-wrap:anywhere]">{detail}</pre>
                  </details>
                )}
              </li>
            );
          })}
          {!list.loading && list.items.length === 0 && <li className="py-8 text-center text-sm text-[var(--muted)]">Nothing recorded yet.</li>}
        </ul>
      )}
      {list.hasMore && (
        <div className="mt-4 text-center"><Button busy={list.loading} onClick={list.loadMore}>Load more</Button></div>
      )}
    </>
  );
}
