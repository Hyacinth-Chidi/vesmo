"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { toast } from "@/components/Toast";
import { api, messageOf } from "@/lib/client";
import { useNames } from "@/lib/frameData";
import type { Order } from "@/lib/orderFormat";
import { useSession } from "@/lib/session";

type OrderRef = { id: string; service: string; country: string; status: string };
type Message = { id: number; author: string; body: string; at: string };
type Thread = {
  id: string;
  topic: string;
  status: string;
  order: OrderRef | null;
  unread: boolean;
  last_message?: Message;
  messages?: Message[];
  created_at: string;
  updated_at: string;
};

/** The backend's support.Topics keys, in the app's words and order. */
const TOPICS: [string, string][] = [
  ["number", "A number or code"],
  ["payment", "Payment or vCredits"],
  ["account", "My account"],
  ["other", "Something else"],
];
const TOPIC: Record<string, string> = Object.fromEntries(TOPICS);
const STATUS: Record<string, string> = { open: "Waiting for us", answered: "Replied", closed: "Closed" };
const ORDER_STATUS: Record<string, string> = { REFUNDED: "refunded", FAILED: "refunded", COMPLETED: "done", ACTIVE: "waiting for a code", CREATED: "waiting for a code" };

type View = { kind: "list" } | { kind: "thread"; id: string } | { kind: "new"; order: string | null };

function viewFromUrl(): View {
  const p = new URLSearchParams(window.location.search);
  if (p.get("new")) return { kind: "new", order: p.get("order") };
  const id = p.get("id");
  return id ? { kind: "thread", id } : { kind: "list" };
}

function urlFor(v: View): string {
  const p = new URLSearchParams(window.location.search);
  p.delete("id");
  p.delete("new");
  p.delete("order");
  if (v.kind === "thread") p.set("id", v.id);
  if (v.kind === "new") {
    p.set("new", "1");
    if (v.order) p.set("order", v.order);
  }
  const q = p.toString();
  return window.location.pathname + (q ? `?${q}` : "");
}

/** "09:20" today, else "2 Dec". */
function when(iso: string): string {
  const d = new Date(iso);
  if (d.toDateString() === new Date().toDateString()) {
    return d.toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });
  }
  return d.toLocaleDateString("en-GB", { day: "numeric", month: "short" });
}

/** Support: your conversations with Vesmo, one open beside the list (on phones, one at a time). */
export function SupportView() {
  const { reloadMe } = useSession();
  const [view, setView] = useState<View>(viewFromUrl);
  const [threads, setThreads] = useState<Thread[] | null | "error">(null);
  const [listAttempt, setListAttempt] = useState(0);
  const [created, setCreated] = useState<Thread | null>(null);

  useEffect(() => {
    const onPop = () => setView(viewFromUrl());
    window.addEventListener("popstate", onPop);
    return () => window.removeEventListener("popstate", onPop);
  }, []);

  useEffect(() => {
    let live = true;
    api<{ threads: Thread[] }>("/v1/support/threads")
      .then((r) => live && setThreads(r.threads))
      .catch(() => live && setThreads("error"));
    return () => {
      live = false;
    };
  }, [listAttempt]);

  const go = (v: View) => {
    window.history.pushState(null, "", urlFor(v));
    setView(v);
  };
  const open = view.kind === "thread" ? view.id : null;

  return (
    <div className="sv" data-open={view.kind === "list" ? undefined : "1"}>
      <div className="sv-side">
        <div className="sv-head">
          <h1>Support</h1>
          <button type="button" className="pill" onClick={() => go({ kind: "new", order: null })}>
            New message
          </button>
        </div>
        {threads === null && (
          <div className="sv-list" aria-hidden="true">
            {[0, 1, 2].map((i) => (
              <div key={i} className="sv-row">
                <span className="sk sk-line" />
              </div>
            ))}
          </div>
        )}
        {threads === "error" && (
          <div className="wv-msg">
            <p>Couldn&apos;t load your conversations.</p>
            <button type="button" className="ghost" onClick={() => setListAttempt((n) => n + 1)}>
              Try again
            </button>
          </div>
        )}
        {Array.isArray(threads) && threads.length === 0 && (
          <p className="wv-empty">No conversations yet. Send us a message and we&apos;ll reply here and by email.</p>
        )}
        {Array.isArray(threads) && threads.length > 0 && (
          <ul className="sv-list" aria-label="Conversations">
            {threads.map((t) => (
              <li key={t.id}>
                <a
                  href={`/support/?id=${encodeURIComponent(t.id)}`}
                  className={t.id === open ? "sv-row on" : "sv-row"}
                  aria-current={t.id === open ? "true" : undefined}
                  onClick={(e) => {
                    e.preventDefault();
                    go({ kind: "thread", id: t.id });
                  }}
                >
                  <span className="nm">
                    {TOPIC[t.topic] ?? "Conversation"}
                    {t.last_message && <span className="sub">{t.last_message.body}</span>}
                  </span>
                  <span className="sv-meta">
                    {t.unread && <span className="sv-dot" aria-label="New reply" />}
                    {STATUS[t.status] ?? t.status}
                    <small>{when(t.updated_at)}</small>
                  </span>
                </a>
              </li>
            ))}
          </ul>
        )}
      </div>
      <div className="sv-main">
        {view.kind === "thread" && (
          <Conversation
            key={view.id}
            id={view.id}
            initial={created?.id === view.id ? created : null}
            onBack={() => go({ kind: "list" })}
            onRead={() => {
              setListAttempt((n) => n + 1);
              void reloadMe().catch(() => {});
            }}
          />
        )}
        {view.kind === "new" && (
          <NewMessage
            orderId={view.order}
            onBack={() => go({ kind: "list" })}
            onCreated={(t) => {
              setCreated(t);
              setListAttempt((n) => n + 1);
              go({ kind: "thread", id: t.id });
            }}
          />
        )}
        {view.kind === "list" && <p className="sv-pick">Pick a conversation, or start a new one.</p>}
      </div>
    </div>
  );
}

function BackButton({ onBack }: { onBack: () => void }) {
  return (
    <button type="button" className="sv-back" onClick={onBack}>
      <svg viewBox="0 0 16 16" width="14" height="14" aria-hidden>
        <path d="M10 3L5 8l5 5" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
      </svg>
      Conversations
    </button>
  );
}

/** One conversation, checked again every 15 s while it's open. */
function Conversation({ id, initial, onBack, onRead }: { id: string; initial: Thread | null; onBack: () => void; onRead: () => void }) {
  const names = useNames();
  const [t, setT] = useState<Thread | null | "error">(initial);
  const [attempt, setAttempt] = useState(0);
  const [text, setText] = useState("");
  const [sending, setSending] = useState(false);
  const read = useRef(false);
  const end = useRef<HTMLOListElement>(null);
  const onReadRef = useRef(onRead);

  useEffect(() => {
    onReadRef.current = onRead;
  }, [onRead]);

  useEffect(() => {
    let live = true;
    const load = () =>
      api<Thread>(`/v1/support/threads/${encodeURIComponent(id)}`)
        .then((r) => {
          if (!live) return;
          setT(r);
          if (!read.current) {
            read.current = true;
            onReadRef.current();
          }
        })
        .catch(() => live && setT((prev) => (prev && prev !== "error" ? prev : "error")));
    void load();
    const h = setInterval(() => void load(), 15000);
    return () => {
      live = false;
      clearInterval(h);
    };
  }, [id, attempt]);

  const count = t && t !== "error" ? (t.messages?.length ?? 0) : 0;
  useEffect(() => {
    const el = end.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [count]);

  async function send(e: FormEvent) {
    e.preventDefault();
    const body = text.trim();
    if (!body || sending) return;
    setSending(true);
    try {
      const m = await api<Message>(`/v1/support/threads/${encodeURIComponent(id)}/messages`, { method: "POST", body: { body } });
      setT((prev) => (prev && prev !== "error" ? { ...prev, status: "open", messages: [...(prev.messages ?? []), m] } : prev));
      setText("");
    } catch (err) {
      toast(messageOf(err), "error");
    } finally {
      setSending(false);
    }
  }

  if (t === null) {
    return (
      <div className="sv-convo" aria-busy="true">
        <BackButton onBack={onBack} />
        <span className="sk" style={{ height: 22, width: 200 }} />
        <span className="sk" style={{ height: 70, borderRadius: 18 }} />
        <span className="sk" style={{ height: 70, borderRadius: 18, width: "70%", justifySelf: "end" }} />
      </div>
    );
  }
  if (t === "error") {
    return (
      <div className="sv-convo">
        <BackButton onBack={onBack} />
        <div className="wv-msg">
          <p>Couldn&apos;t load this conversation.</p>
          <button type="button" className="ghost" onClick={() => setAttempt((n) => n + 1)}>
            Try again
          </button>
        </div>
      </div>
    );
  }

  const title = TOPIC[t.topic] ?? "Conversation";
  return (
    <section className="sv-convo" aria-label={title}>
      <BackButton onBack={onBack} />
      <div className="sv-chead">
        <h2>{title}</h2>
        <span className="sv-status">{STATUS[t.status] ?? t.status}</span>
      </div>
      {t.order && (
        <p className="sv-order">
          {names.service(t.order.service)} number, {names.country(t.order.country).name}
          {ORDER_STATUS[t.order.status] ? `, ${ORDER_STATUS[t.order.status]}` : ""}
        </p>
      )}
      <ol className="sv-msgs" ref={end}>
        {(t.messages ?? []).map((m) => {
          const you = m.author === "customer";
          return (
            <li key={m.id} className="sv-msg" data-author={you ? "you" : "vesmo"}>
              <p>{m.body}</p>
              <span className="sv-at">
                {you ? "You" : "Vesmo support"}, {when(m.at)}
              </span>
            </li>
          );
        })}
      </ol>
      <form className="sv-reply" onSubmit={(e) => void send(e)}>
        <textarea
          aria-label="Write a message"
          placeholder="Write a message"
          value={text}
          onChange={(e) => setText(e.target.value)}
          maxLength={4000}
          rows={2}
        />
        <button type="submit" className="pill" disabled={sending || !text.trim()}>
          Send
        </button>
      </form>
    </section>
  );
}

/** A new conversation: what it's about, the number it's about (optional), and the message. */
function NewMessage({ orderId, onBack, onCreated }: { orderId: string | null; onBack: () => void; onCreated: (t: Thread) => void }) {
  const names = useNames();
  const [topic, setTopic] = useState<string | null>(orderId ? "number" : null);
  const [order, setOrder] = useState(orderId ?? "");
  const [orders, setOrders] = useState<Order[]>([]);
  const [body, setBody] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    let live = true;
    api<{ orders: Order[] }>("/v1/orders")
      .then((r) => live && setOrders(r.orders.slice(0, 20)))
      .catch(() => {});
    return () => {
      live = false;
    };
  }, []);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (!topic || !body.trim() || busy) return;
    setBusy(true);
    setError("");
    try {
      const t = await api<Thread>("/v1/support/threads", {
        method: "POST",
        body: { topic, ...(order ? { order_id: order } : {}), body: body.trim() },
      });
      onCreated(t);
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  }

  const listed = orders.some((o) => o.id === order);
  return (
    <form className="sv-new" aria-label="New message" onSubmit={(e) => void submit(e)}>
      <BackButton onBack={onBack} />
      <h2>Message support</h2>
      <fieldset className="sv-topics">
        <legend>What is it about?</legend>
        {TOPICS.map(([key, label]) => (
          <label key={key} className={topic === key ? "sv-topic on" : "sv-topic"}>
            <input type="radio" name="topic" className="sr-only" checked={topic === key} onChange={() => setTopic(key)} />
            {label}
          </label>
        ))}
      </fieldset>
      <label className="sv-field">
        <span>Which number?</span>
        <select value={order} onChange={(e) => setOrder(e.target.value)}>
          <option value="">None</option>
          {order && !listed && orders.length > 0 && <option value={order}>This number</option>}
          {orders.map((o) => (
            <option key={o.id} value={o.id}>
              {names.service(o.service)} in {names.country(o.country).name}, {when(o.created_at)}
            </option>
          ))}
        </select>
      </label>
      <label className="sv-field">
        <span>Your message</span>
        <textarea value={body} onChange={(e) => setBody(e.target.value)} placeholder="Tell us what happened" maxLength={4000} rows={5} />
      </label>
      {error && (
        <p className="sv-error" role="alert">
          {error}
        </p>
      )}
      <button type="submit" className="pill" disabled={busy || !topic || !body.trim()}>
        Send
      </button>
    </form>
  );
}

export default SupportView;
