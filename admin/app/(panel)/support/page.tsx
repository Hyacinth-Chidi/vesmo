"use client";

import Link from "next/link";
import { Suspense, useState } from "react";
import { useSearchParams } from "next/navigation";
import { api, ApiError } from "@/lib/api";
import { useApi } from "@/lib/hooks";
import { formatDate } from "@/lib/money";
import type { SupportCounts, SupportDetail, SupportRow, SupportStatus } from "@/lib/types";
import AppLogo from "@/components/AppLogo";
import { VAmount } from "@/components/VCoin";
import { Badge, Button, Empty, ErrorBanner, PageHeader, statusTone } from "@/components/ui";
import { DetailSkeleton, ListSkeleton } from "@/components/Skeleton";

export const TOPICS: Record<string, string> = {
  number: "A number or code",
  payment: "Payment or vCredits",
  account: "My account",
  other: "Something else",
};

const FILTERS: { status: SupportStatus; label: string }[] = [
  { status: "open", label: "Needs reply" },
  { status: "answered", label: "Waiting" },
  { status: "closed", label: "Closed" },
];

const title = (s: string) => s.replace(/(^|[-_ ])(\w)/g, (_, p, c: string) => (p ? " " : "") + c.toUpperCase());

function Inbox({ status, current, counts }: { status: SupportStatus; current: string | null; counts?: SupportCounts }) {
  const { data, error, loading, reload } = useApi<{ threads: SupportRow[] }>(`/support?status=${status}`);
  return (
    <div className="min-w-0">
      <div className="mb-3 flex flex-wrap gap-2">
        {FILTERS.map((f) => (
          <Link key={f.status} href={`/support?status=${f.status}`} aria-current={f.status === status ? "page" : undefined}
            className={`btn ${f.status === status ? "btn-primary" : "btn-secondary"}`}>
            {f.label}
            {counts && <span className="num text-xs opacity-70">{counts[f.status]}</span>}
          </Link>
        ))}
      </div>
      <ErrorBanner error={error} onRetry={reload} />
      {!data ? loading && <ListSkeleton rows={6} columns={3} /> : data.threads.length === 0 ? <Empty>Nothing here.</Empty> : (
        <ul aria-label="Conversations" className="overflow-hidden rounded-2xl ring-1 ring-[var(--line)]">
          {data.threads.map((t) => (
            <li key={t.id} className="border-t border-[#1c1c1c] first:border-t-0">
              <Link href={`/support?status=${status}&id=${t.id}`} aria-current={t.id === current ? "true" : undefined}
                className={`block px-4 py-3 text-sm hover:bg-[var(--hover)] ${t.id === current ? "bg-[var(--card)]" : ""}`}>
                <span className="flex justify-between gap-3">
                  <b className="truncate font-semibold">{t.email}</b>
                  <span className="shrink-0 text-xs text-[var(--muted)]">{formatDate(t.last_message_at)}</span>
                </span>
                <span className="mt-1 block truncate text-[var(--muted)]">{t.last_author === "support" ? "You: " : ""}{t.preview}</span>
                <span className="mt-2 inline-block rounded-full bg-[var(--raised)] px-2 py-0.5 text-xs text-[#a3a3a3]">{TOPICS[t.topic] ?? t.topic}</span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function Conversation({ id, onChanged }: { id: string; onChanged: () => void }) {
  const { data: d, error, loading, reload } = useApi<SupportDetail>(`/support/${encodeURIComponent(id)}`);
  const [reply, setReply] = useState("");
  const [busy, setBusy] = useState("");
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  if (error?.status === 404) return <Empty>This conversation doesn&apos;t exist.</Empty>;
  if (!d) return <><ErrorBanner error={error} onRetry={reload} />{loading && <DetailSkeleton />}</>;

  async function run(what: string, path: string, body?: unknown, ok?: string) {
    setBusy(what);
    setMsg(null);
    try {
      await api(path, { method: "POST", body });
      if (what === "reply") setReply("");
      if (ok) setMsg({ ok: true, text: ok });
      reload();
      onChanged();
    } catch (e) {
      setMsg({ ok: false, text: (e as ApiError).message });
    } finally {
      setBusy("");
    }
  }

  const base = `/support/${encodeURIComponent(d.id)}`;
  return (
    <div className="grid min-w-0 gap-4 xl:grid-cols-[minmax(0,1fr)_240px]">
      <section aria-label="Conversation" className="flex min-w-0 flex-col rounded-2xl bg-[#050505] ring-1 ring-[var(--line)]">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--line)] px-4 py-3">
          <div className="min-w-0">
            <p className="font-semibold">{TOPICS[d.topic] ?? d.topic}</p>
            <p className="truncate text-xs text-[var(--muted)]">{d.customer.email} · opened {formatDate(d.created_at)}</p>
          </div>
          {d.status === "closed"
            ? <Button busy={busy === "reopen"} onClick={() => run("reopen", `${base}/reopen`)}>Reopen</Button>
            : <Button busy={busy === "close"} onClick={() => run("close", `${base}/close`)}>Close conversation</Button>}
        </div>
        <ol className="flex flex-1 flex-col gap-3 px-4 py-4">
          {d.messages.map((m) => (
            <li key={m.id} className={`max-w-[80%] ${m.author === "support" ? "self-end" : "self-start"}`}>
              <div className={`whitespace-pre-wrap rounded-2xl px-3 py-2 text-sm [overflow-wrap:anywhere] ${m.author === "support" ? "bg-white text-black" : "bg-[var(--card)] ring-1 ring-[var(--line)]"}`}>
                {m.author === "customer" && <span className="mb-1 block text-xs font-semibold text-[var(--muted)]">Customer</span>}
                {m.body}
              </div>
              <p className={`mt-1 text-xs text-[var(--muted)] ${m.author === "support" ? "text-right" : ""}`}>{formatDate(m.at)}</p>
            </li>
          ))}
        </ol>
        <form className="m-4 mt-0 rounded-xl bg-[#0d0d0d] p-3 ring-1 ring-[var(--line)]"
          onSubmit={(e) => { e.preventDefault(); if (reply.trim()) run("reply", `${base}/messages`, { body: reply.trim() }, "Reply sent. The customer gets an email."); }}>
          <label htmlFor="support-reply" className="sr-only">Reply</label>
          <textarea id="support-reply" className="input min-h-20 resize-y" placeholder="Write a reply…" maxLength={4000}
            value={reply} onChange={(e) => setReply(e.target.value)} />
          <div className="mt-2 flex flex-wrap items-center justify-between gap-3">
            {msg ? <p role="status" className={`text-sm ${msg.ok ? "text-[var(--green)]" : "text-[var(--red)]"}`}>{msg.text}</p>
              : <p className="text-xs text-[var(--muted)]">The customer sees it in the app and gets an email.</p>}
            <Button type="submit" variant="primary" busy={busy === "reply"} disabled={!reply.trim()}>Send reply</Button>
          </div>
        </form>
      </section>
      <aside aria-label="Customer and number" className="space-y-3 text-sm">
        <div className="rounded-2xl bg-[var(--card)] p-3 ring-1 ring-[var(--line)]">
          <p className="mb-2 text-xs text-[var(--muted)]">Customer</p>
          {d.customer.name && <p className="font-semibold">{d.customer.name}</p>}
          <p className="truncate text-[var(--muted)]">{d.customer.email}</p>
          <p className="mt-1 flex items-center gap-2 text-[var(--muted)]">Balance <VAmount value={d.customer.balance} /></p>
          <Link className="mt-2 inline-block underline" href={`/customers/view?id=${d.customer.id}`}>Open customer</Link>
        </div>
        {d.order && (
          <div className="rounded-2xl bg-[var(--card)] p-3 ring-1 ring-[var(--line)]">
            <p className="mb-2 text-xs text-[var(--muted)]">The number</p>
            <p className="flex items-center gap-2 font-semibold"><AppLogo slug={d.order.service} />{title(d.order.service)} in {title(d.order.country)}</p>
            <p className="mt-1 text-[var(--muted)]">{d.order.phone || "No number issued"}</p>
            <p className="mt-1 flex items-center gap-2"><VAmount value={d.order.credits} /><Badge tone={statusTone(d.order.status)}>{d.order.status.toLowerCase()}</Badge></p>
            <Link className="mt-2 inline-block underline" href={`/orders/view?id=${d.order.id}`}>Open order</Link>
          </div>
        )}
      </aside>
    </div>
  );
}

function SupportInner() {
  const params = useSearchParams();
  const status = (FILTERS.some((f) => f.status === params.get("status")) ? params.get("status") : "open") as SupportStatus;
  const id = params.get("id");
  const counts = useApi<SupportCounts>("/support/counts");
  const [version, setVersion] = useState(0);
  return (
    <>
      <PageHeader title="Support" />
      <div className="grid gap-4 lg:grid-cols-[320px_minmax(0,1fr)]">
        <div className={id ? "hidden lg:block" : ""}>
          <Inbox key={`${status}-${version}`} status={status} current={id} counts={counts.data} />
        </div>
        {id ? (
          <div className="min-w-0">
            <Link href={`/support?status=${status}`} className="mb-3 inline-block text-sm text-[var(--muted)] lg:hidden">← All conversations</Link>
            <Conversation key={id} id={id} onChanged={() => { counts.reload(); setVersion((v) => v + 1); }} />
          </div>
        ) : (
          <div className="hidden lg:block"><Empty>Pick a conversation to read and answer it.</Empty></div>
        )}
      </div>
    </>
  );
}

export default function SupportPage() {
  return <Suspense fallback={<ListSkeleton rows={6} columns={3} />}><SupportInner /></Suspense>;
}
