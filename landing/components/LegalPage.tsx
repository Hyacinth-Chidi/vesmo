"use client";

import { Children, isValidElement, useEffect, useState, type ReactNode } from "react";
import Markdown from "react-markdown";
import { site } from "@/lib/site";

type Doc = { doc: string; title: string; body: string; updated_at: string };

/** "What we collect" → "what-we-collect". */
export function slug(text: string): string {
  return text.toLowerCase().replace(/[*_`]/g, "").replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "");
}

function textOf(node: ReactNode): string {
  return Children.toArray(node)
    .map((c) => (typeof c === "string" || typeof c === "number" ? String(c) : isValidElement<{ children?: ReactNode }>(c) ? textOf(c.props.children) : ""))
    .join("");
}

function headings(body: string): string[] {
  return [...body.matchAll(/^##[ \t]+(.+?)[ \t]*#*$/gm)].map((m) => m[1].replace(/[*_`]/g, "").trim());
}

const when = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "long", year: "numeric", timeZone: "UTC" });

/**
 * A legal page (terms, privacy, delete-account): the latest text the owner saved
 * in the admin panel, as Markdown. Raw HTML in the text shows as plain text and
 * unsafe links are dropped (react-markdown defaults). `title` is the headline
 * the built HTML holds; the saved title replaces it once the text loads.
 */
export default function LegalPage({ doc, title }: { doc: "terms" | "privacy" | "delete-account"; title: string }) {
  const [state, setState] = useState<Doc | "failed" | null>(null);

  useEffect(() => {
    let live = true;
    fetch(`/v1/legal/${doc}`, { headers: { Accept: "application/json" } })
      .then((r) => (r.ok ? (r.json() as Promise<Doc>) : Promise.reject(new Error(String(r.status)))))
      .then((d) => live && setState(d))
      .catch(() => live && setState("failed"));
    return () => {
      live = false;
    };
  }, [doc]);

  if (state === null) {
    return (
      <div className="legal wrap" aria-busy="true">
        <div className="doc">
          <h1>{title}</h1>
        </div>
      </div>
    );
  }
  if (state === "failed") {
    return (
      <div className="legal wrap">
        <div className="doc">
          <h1>{title}</h1>
          <p className="legal-fail">
            This page couldn&apos;t load. Please try again in a moment, or email{" "}
            <a href={`mailto:${site.supportEmail}`}>{site.supportEmail}</a>.
          </p>
        </div>
      </div>
    );
  }

  const toc = headings(state.body);
  return (
    <div className="legal wrap">
      {toc.length > 0 && (
        <nav className="toc" aria-label="Contents">
          {toc.map((h) => (
            <a key={h} href={`#${slug(h)}`}>{h}</a>
          ))}
        </nav>
      )}
      <article className="doc">
        <h1>{state.title}</h1>
        <p className="upd">Last updated {when.format(new Date(state.updated_at))}</p>
        <Markdown
          components={{
            h1: ({ children }) => <h2 id={slug(textOf(children))}>{children}</h2>,
            h2: ({ children }) => <h2 id={slug(textOf(children))}>{children}</h2>,
          }}
        >
          {state.body}
        </Markdown>
      </article>
    </div>
  );
}
