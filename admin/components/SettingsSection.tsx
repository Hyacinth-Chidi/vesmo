"use client";

import { useState, type FormEvent } from "react";
import { api, ApiError } from "@/lib/api";
import { changedFields, initialValues, type FieldSpec } from "@/lib/settingsForm";
import type { Settings } from "@/lib/types";
import { Button, Card, Field } from "./ui";

/** Settings fields that save only what changed via PUT /settings: a card when
 *  titled, or bare fields inside a settings tab. Typed values survive refetches. */
export default function SettingsSection({ title, intro, specs, settings, saveLabel, onSaved }:
  { title?: string; intro?: string; specs: FieldSpec[]; settings: Settings; saveLabel: string; onSaved: (s: Settings) => void }) {
  const [values, setValues] = useState(() => initialValues(specs, settings));
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  async function save(e: FormEvent) {
    e.preventDefault();
    const { out, errors } = changedFields(specs, values, settings);
    setErrors(errors);
    setMsg(null);
    if (Object.keys(errors).length) return;
    if (Object.keys(out).length === 0) {
      setMsg({ ok: true, text: "Nothing changed." });
      return;
    }
    setBusy(true);
    try {
      const n = await api<Settings>("/settings", { method: "PUT", body: out });
      setMsg({ ok: true, text: "Saved." });
      onSaved(n);
    } catch (err) {
      setMsg({ ok: false, text: (err as ApiError).message });
    } finally {
      setBusy(false);
    }
  }

  const form = (
      <form onSubmit={save} className={`grid gap-4 sm:grid-cols-2 ${title ? "mt-3" : ""}`}>
        {specs.map((f) => (
          <Field key={f.key} label={f.label} hint={f.hint} error={errors[f.key as string]}>
            <input className="input" inputMode={f.decimals === "text" ? undefined : "decimal"} value={values[f.key as string]}
              onChange={(e) => setValues((v) => ({ ...v, [f.key]: e.target.value }))} />
          </Field>
        ))}
        <div className="sm:col-span-2 flex flex-wrap items-center gap-3">
          <Button type="submit" variant="primary" busy={busy}>{saveLabel}</Button>
          {msg && <p role={msg.ok ? "status" : "alert"} className={`text-sm ${msg.ok ? "text-[var(--green)]" : "text-[var(--red)]"}`}>{msg.text}</p>}
        </div>
      </form>
  );
  if (!title) return form;
  return (
    <Card>
      <h2 className="font-semibold">{title}</h2>
      {intro && <p className="mt-1 text-sm text-[var(--muted)]">{intro}</p>}
      {form}
    </Card>
  );
}
