"use client";

import Link from "next/link";
import { Suspense, useState } from "react";
import { useSearchParams } from "next/navigation";
import { api } from "@/lib/api";
import { useApi } from "@/lib/hooks";
import { formatCredits, formatDate, formatKobo } from "@/lib/money";
import { VAmount } from "@/components/VCoin";
import type { UserDetail } from "@/lib/types";
import ConfirmAction from "@/components/ConfirmAction";
import { Badge, Button, Card, DetailRow, Empty, ErrorBanner, Field, PageHeader, statusTone } from "@/components/ui";
import { DetailSkeleton } from "@/components/Skeleton";

/** "-50" → -50; anything that is not a whole number → null. */
function parseWholeCredits(s: string): number | null {
  const t = s.trim().replaceAll(",", "");
  if (!/^-?\d{1,9}$/.test(t)) return null;
  return Number(t);
}

function AdjustCredits({ user, onDone }: { user: UserDetail; onDone: () => void }) {
  const [amount, setAmount] = useState("");
  const n = parseWholeCredits(amount);
  const invalid = amount.trim() !== "" && (n === null || n === 0);
  const title = n && n > 0
    ? `Add ${formatCredits(n)} to ${user.email}?`
    : `Remove ${formatCredits(Math.abs(n ?? 0))} from ${user.email}?`;
  return (
    <Card>
      <h2 className="mb-2 font-semibold">Adjust credits</h2>
      <Field label="Credits to add or remove" hint="Use a minus sign to remove, e.g. -50" error={invalid ? "Whole credits only" : undefined}>
        <input className="input" inputMode="numeric" value={amount} onChange={(e) => setAmount(e.target.value)} />
      </Field>
      <div className="mt-3">
        {n && !invalid ? (
          <ConfirmAction label="Adjust credits" title={title} confirmLabel="Confirm" variant="primary" requireReason reasonLabel="Reason"
            body="Recorded in the customer's credit history with your name and reason."
            onConfirm={async (reason) => {
              await api(`/users/${user.id}/adjust`, { method: "POST", body: { credits: n, reason } });
              setAmount("");
              onDone();
            }} />
        ) : (
          <Button disabled>Adjust credits</Button>
        )}
      </div>
    </Card>
  );
}

function CustomerViewInner() {
  const id = useSearchParams().get("id");
  const { data: u, error, loading, reload } = useApi<UserDetail>(id ? `/users/${encodeURIComponent(id)}` : null);

  if (!id || error?.status === 404) return <><PageHeader title="Customer" /><Empty>This customer doesn&apos;t exist.</Empty></>;
  if (!u) return <><PageHeader title="Customer" /><ErrorBanner error={error} onRetry={reload} />{loading && <DetailSkeleton />}</>;

  return (
    <>
      <PageHeader
        title={u.email}
        actions={u.blocked ? (
          <ConfirmAction label="Unblock" title={`Unblock ${u.email}?`} confirmLabel="Yes, unblock" variant="primary"
            body="They can sign in and buy again."
            onConfirm={async () => { await api(`/users/${u.id}/unblock`, { method: "POST" }); reload(); }} />
        ) : (
          <ConfirmAction label="Block" title={`Block ${u.email}?`} confirmLabel="Yes, block"
            body="This signs them out everywhere and stops all purchases and payments until you unblock them."
            onConfirm={async () => { await api(`/users/${u.id}/block`, { method: "POST" }); reload(); }} />
        )}
      />
      <ErrorBanner error={error} onRetry={reload} />
      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <dl>
            <DetailRow label="Name">{u.name || "—"}</DetailRow>
            <DetailRow label="Balance">
              <span data-tone={u.balance < 0 ? "red" : undefined} className={`font-semibold ${u.balance < 0 ? "text-[var(--red)]" : ""}`}><VAmount value={u.balance} /></span>
            </DetailRow>
            <DetailRow label="Email">{u.email_verified ? <Badge tone="green">verified</Badge> : <Badge tone="grey">not verified</Badge>}</DetailRow>
            <DetailRow label="Account">{u.blocked ? <Badge tone="red">blocked</Badge> : <Badge tone="green">active</Badge>}</DetailRow>
            <DetailRow label="Joined">{formatDate(u.created_at)}</DetailRow>
            <DetailRow label="Customer id">{u.public_id}</DetailRow>
          </dl>
        </Card>
        <AdjustCredits user={u} onDone={reload} />
        <Card>
          <h2 className="mb-2 font-semibold">Credit history</h2>
          {u.ledger.length === 0 ? <p className="text-sm text-[var(--muted)]">No credit movements yet.</p> : (
            <ul className="space-y-1 text-sm">
              {u.ledger.map((l) => (
                <li key={l.id} className="flex gap-3">
                  <span className={`w-20 shrink-0 font-medium ${l.amount < 0 ? "text-[var(--red)]" : "text-[var(--green)]"}`}>{l.amount > 0 ? "+" : ""}{l.amount}</span>
                  <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">{l.kind}{l.reason ? ` — ${l.reason}` : ""}</span>
                  <span className="shrink-0 text-xs text-[var(--muted)]">{formatDate(l.created_at)}</span>
                </li>
              ))}
            </ul>
          )}
        </Card>
        <Card>
          <h2 className="mb-2 font-semibold">Recent orders</h2>
          {u.orders.length === 0 ? <p className="text-sm text-[var(--muted)]">No orders.</p> : (
            <ul className="space-y-1 text-sm">
              {u.orders.map((o) => (
                <li key={o.id} className="flex gap-2">
                  <Link href={`/orders/view?id=${o.id}`} className="min-w-0 flex-1 text-[var(--accent)] hover:underline">{o.product} · {o.country}</Link>
                  <Badge tone={statusTone(o.status)}>{o.status.toLowerCase()}</Badge>
                </li>
              ))}
            </ul>
          )}
          <h2 className="mb-2 mt-4 font-semibold">Recent payments</h2>
          {u.payments.length === 0 ? <p className="text-sm text-[var(--muted)]">No payments.</p> : (
            <ul className="space-y-1 text-sm">
              {u.payments.map((p) => (
                <li key={p.id} className="flex gap-2">
                  <Link href={`/payments/view?id=${p.id}`} className="min-w-0 flex-1 text-[var(--accent)] hover:underline [overflow-wrap:anywhere]">{p.reference}</Link>
                  <span>{p.paid_kobo != null ? formatKobo(p.paid_kobo) : formatKobo(p.expected_kobo)}</span>
                  <Badge tone={statusTone(p.status)}>{p.status}</Badge>
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>
    </>
  );
}

export default function CustomerView() {
  return <Suspense><CustomerViewInner /></Suspense>;
}
