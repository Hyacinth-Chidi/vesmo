"use client";

import { useRef } from "react";
import Markdown from "react-markdown";
import { applyFormat, type Format } from "@/lib/markdownFormat";

const tools: { f: Format; label: string; show: string }[] = [
  { f: "heading", label: "Heading", show: "H" },
  { f: "bold", label: "Bold", show: "B" },
  { f: "italic", label: "Italic", show: "I" },
  { f: "list", label: "List", show: "•" },
  { f: "link", label: "Link", show: "Link" },
];

/**
 * A plain-text (Markdown) editor with formatting buttons and a live preview.
 * The preview renders like the public site: raw HTML shows as text.
 */
export default function MarkdownEditor({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const ref = useRef<HTMLTextAreaElement>(null);

  function format(f: Format) {
    const ta = ref.current;
    if (!ta) return;
    const e = applyFormat(ta.value, ta.selectionStart, ta.selectionEnd, f);
    onChange(e.value);
    requestAnimationFrame(() => {
      ta.focus();
      ta.setSelectionRange(e.start, e.end);
    });
  }

  return (
    <div className="grid gap-4 lg:grid-cols-2">
      <div>
        <div role="toolbar" aria-label="Formatting" className="mb-2 flex flex-wrap gap-1">
          {tools.map((t) => (
            <button key={t.f} type="button" aria-label={t.label} title={t.label} onClick={() => format(t.f)}
              className={`btn btn-secondary min-w-9 px-2 ${t.f === "bold" ? "font-bold" : t.f === "italic" ? "italic" : ""}`}>
              {t.show}
            </button>
          ))}
        </div>
        <label htmlFor="legal-text" className="sr-only">Text</label>
        <textarea id="legal-text" ref={ref} value={value} onChange={(e) => onChange(e.target.value)} spellCheck
          className="input min-h-[28rem] font-mono text-sm leading-6" />
        <p className="mt-1 text-xs text-[var(--muted)]">## starts a section, **bold**, _italic_, - list item, [text](https://link).</p>
      </div>
      <section aria-label="Preview" className="md-preview rounded-2xl p-4 ring-1 ring-[var(--line)]">
        <Markdown>{value}</Markdown>
      </section>
    </div>
  );
}
