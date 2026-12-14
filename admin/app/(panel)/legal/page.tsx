"use client";

import { useEffect, useRef, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { useApi } from "@/lib/hooks";
import MarkdownEditor from "@/components/MarkdownEditor";
import { Button, Card, ErrorBanner, Field, PageHeader } from "@/components/ui";
import { FormSkeleton } from "@/components/Skeleton";

type LegalDoc = { doc: string; title: string; body: string; updated_at: string; edited: boolean };

const when = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "long", year: "numeric", timeZone: "UTC" });

function Editor({ doc, onSaved, onDirty }: { doc: LegalDoc; onSaved: (d: LegalDoc) => void; onDirty: (dirty: boolean) => void }) {
  const [title, setTitle] = useState(doc.title);
  const [body, setBody] = useState(doc.body);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const dirty = title !== doc.title || body !== doc.body;
  useEffect(() => onDirty(dirty), [dirty, onDirty]);

  async function save() {
    setBusy(true);
    setMsg(null);
    try {
      const d = await api<LegalDoc>(`/legal/${doc.doc}`, { method: "PUT", body: { title, body } });
      onSaved(d);
      setMsg({ ok: true, text: "Saved. The site shows it within 5 minutes." });
    } catch (e) {
      setMsg({ ok: false, text: (e as ApiError).message });
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card>
      <div className="mb-4 grid gap-3 sm:grid-cols-[1fr_auto] sm:items-end">
        <Field label="Page title">
          <input className="input" value={title} onChange={(e) => setTitle(e.target.value)} />
        </Field>
        <p className="text-sm text-[var(--muted)]">
          {doc.edited ? "Last saved" : "Shipped draft, never saved"} · {when.format(new Date(doc.updated_at))} ·{" "}
          <a className="underline" href={`https://vesmo.techfamz.com/${doc.doc}/`} target="_blank" rel="noreferrer">View on site</a>
        </p>
      </div>
      <MarkdownEditor value={body} onChange={setBody} />
      <div className="mt-4 flex flex-wrap items-center gap-3">
        <Button variant="primary" busy={busy} onClick={save}>Save</Button>
        {msg && <p role="status" className={`text-sm ${msg.ok ? "text-[var(--green)]" : "text-[var(--red)]"}`}>{msg.text}</p>}
      </div>
    </Card>
  );
}

export default function LegalPagesPage() {
  const { data, error, loading, reload } = useApi<{ docs: LegalDoc[] }>("/legal");
  const [current, setCurrent] = useState(0);
  const [saved, setSaved] = useState<Record<string, LegalDoc>>({});
  const unsaved = useRef(false);
  const [onDirty] = useState(() => (d: boolean) => { unsaved.current = d; });

  function pick(i: number) {
    if (i === current) return;
    if (unsaved.current && !window.confirm("You have unsaved changes on this page. Leave without saving?")) return;
    unsaved.current = false;
    setCurrent(i);
  }

  const docs = data?.docs.map((d) => saved[d.doc] ?? d) ?? [];
  const doc = docs[current];

  return (
    <>
      <PageHeader title="Legal pages" />
      <p className="mb-4 max-w-2xl text-sm text-[var(--muted)]">
        These are the Terms, Privacy and Delete account pages on vesmo.techfamz.com. Replace the
        [registered business name] and [business address] placeholders, and have a lawyer read them before launch.
      </p>
      <ErrorBanner error={error} onRetry={reload} />
      {!data ? loading && <FormSkeleton fields={3} /> : (
        <>
          <div role="tablist" aria-label="Pages" className="mb-4 flex flex-wrap gap-2">
            {docs.map((d, i) => (
              <button key={d.doc} role="tab" type="button" aria-selected={i === current} onClick={() => pick(i)}
                className={`btn ${i === current ? "btn-primary" : "btn-secondary"}`}>
                {d.title}
              </button>
            ))}
          </div>
          {doc && <Editor key={doc.doc} doc={doc} onDirty={onDirty} onSaved={(d) => setSaved((s) => ({ ...s, [d.doc]: d }))} />}
        </>
      )}
    </>
  );
}
