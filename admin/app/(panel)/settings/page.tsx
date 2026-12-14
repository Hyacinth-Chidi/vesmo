"use client";

import { useState } from "react";
import { api, ApiError } from "@/lib/api";
import { useApi } from "@/lib/hooks";
import { formatDate, formatUSD4 } from "@/lib/money";
import type { FieldSpec } from "@/lib/settingsForm";
import type { SecretItem, Settings } from "@/lib/types";
import ConfirmAction from "@/components/ConfirmAction";
import SettingsSection from "@/components/SettingsSection";
import TwoStepSection from "@/components/TwoStepSection";
import { Button, Card, ErrorBanner, Loading, PageHeader } from "@/components/ui";

const SECRET_LABELS: Record<string, string> = {
  "fivesim-api-key": "5SIM API key",
  "korapay-secret-key": "Korapay secret key",
  "google-play-service-account": "Google Play service account (JSON)",
  "firebase-service-account": "Firebase service account (JSON)",
  "google-client-ids": "Google sign-in client IDs",
  "smtp-host": "Email server (SMTP host)",
  "smtp-user": "SMTP username",
  "smtp-pass": "SMTP password",
  "smtp-from": "From address",
};
const JSON_SECRETS = new Set(["google-play-service-account", "firebase-service-account"]);

const PAYMENT_FIELDS: FieldSpec[] = [
  { key: "public_api_url", label: "Public API address", decimals: "text", hint: "e.g. https://api.vesmo.techfamz.com — Korapay sends payment notices here" },
  { key: "owner_alert_email", label: "Owner alert email", decimals: "text", hint: "Where alerts are emailed" },
  { key: "korapay_fee_bp", label: "Korapay fee (%)", decimals: 2 },
  { key: "google_external_fee_bp", label: "Google fee on Korapay sales (%)", decimals: 2, hint: "Billing-choice service fee from Play Console" },
  { key: "play_fee_bp", label: "Google Play fee (%)", decimals: 2 },
  { key: "play_package_name", label: "Play package name", decimals: "text", hint: "e.g. com.techfamz.vesmo" },
  { key: "rtdn_audience", label: "Play notifications audience", decimals: "text", hint: "From the Pub/Sub push subscription" },
  { key: "rtdn_service_account", label: "Play notifications service account", decimals: "text" },
];

const LIMIT_FIELDS: FieldSpec[] = [
  { key: "max_active_orders", label: "Max active orders per customer", decimals: 0 },
  { key: "cancel_limit_per_hour", label: "Cancellations allowed per hour", decimals: 0 },
  { key: "low_balance_usd4", label: "Low 5SIM balance alert ($)", decimals: 4 },
];

function SecretRow({ item, onChange }: { item: SecretItem; onChange: () => void }) {
  const label = SECRET_LABELS[item.name] ?? item.name;
  const [editing, setEditing] = useState(false);
  const [value, setValue] = useState("");
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [test, setTest] = useState<{ ok: boolean; text: string } | null>(null);
  const isJSON = JSON_SECRETS.has(item.name);

  async function save() {
    if (!value.trim()) return;
    setBusy(true);
    setMsg(null);
    try {
      await api(`/secrets/${item.name}`, { method: "PUT", body: { value } });
      setValue("");
      setEditing(false);
      setMsg({ ok: true, text: "Saved." });
      onChange();
    } catch (e) {
      setMsg({ ok: false, text: (e as ApiError).message });
    } finally {
      setBusy(false);
    }
  }

  async function testConnection() {
    setTest(null);
    try {
      const r = await api<{ ok: boolean; balance_usd4?: number; rating?: number; error?: string }>("/secrets/fivesim-api-key/test", { method: "POST" });
      setTest(r.ok
        ? { ok: true, text: `Connected — balance ${formatUSD4(r.balance_usd4 ?? 0)}, rating ${r.rating ?? "?"}` }
        : { ok: false, text: r.error ?? "Could not connect." });
    } catch (e) {
      setTest({ ok: false, text: (e as ApiError).message });
    }
  }

  const inputProps = {
    "aria-label": `New value for ${label}`, autoComplete: "off", spellCheck: false, value,
    className: "input font-mono text-sm",
  };
  return (
    <li data-secret={item.name} className="border-b border-[var(--line)] py-3 last:border-0">
      <div className="flex flex-wrap items-center gap-2">
        <div className="mr-auto min-w-0">
          <p className="font-medium">{label}</p>
          <p className="text-sm text-[var(--muted)] [overflow-wrap:anywhere]">
            {item.set ? `Set · ${item.masked ?? ""} · updated ${item.updated_at ? formatDate(item.updated_at) : "?"}` : "Not set"}
          </p>
        </div>
        {item.name === "fivesim-api-key" && item.set && <Button onClick={testConnection}>Test connection</Button>}
        <Button aria-label={`${item.set ? "Replace" : "Set"} ${label}`} onClick={() => { setEditing((x) => !x); setValue(""); setMsg(null); }}>
          {item.set ? "Replace" : "Set"}
        </Button>
        {item.set && (
          <ConfirmAction label="Remove" title={`Remove the ${label}?`} confirmLabel="Remove"
            body="Anything that needs it stops working until you set it again."
            onConfirm={async () => { await api(`/secrets/${item.name}`, { method: "DELETE" }); onChange(); }} />
        )}
      </div>
      {test && <p role="status" className={`mt-2 text-sm ${test.ok ? "text-[var(--green)]" : "text-[var(--red)]"}`}>{test.text}</p>}
      {editing && (
        <div className="mt-2 space-y-2">
          {isJSON
            ? <textarea rows={6} {...inputProps} placeholder="Paste the whole JSON key file" onChange={(e) => setValue(e.target.value)} />
            : <input type="password" {...inputProps} onChange={(e) => setValue(e.target.value)} />}
          <div className="flex gap-2">
            <Button variant="primary" busy={busy} disabled={!value.trim()} aria-label={`Save ${label}`} onClick={save}>Save</Button>
            <Button onClick={() => { setEditing(false); setValue(""); }}>Cancel</Button>
          </div>
        </div>
      )}
      {msg && <p role={msg.ok ? "status" : "alert"} className={`mt-2 text-sm ${msg.ok ? "text-[var(--green)]" : "text-[var(--red)]"}`}>{msg.text}</p>}
    </li>
  );
}

export default function SettingsPage() {
  const settings = useApi<Settings>("/settings");
  const secrets = useApi<{ secrets: SecretItem[] }>("/secrets");
  const s = settings.data;
  return (
    <>
      <PageHeader title="Settings" />
      <ErrorBanner error={settings.error ?? secrets.error} onRetry={() => { settings.reload(); secrets.reload(); }} />
      <div className="grid gap-4 lg:grid-cols-2">
        <Card className="lg:col-span-2">
          <h2 className="font-semibold">Credentials</h2>
          <p className="mt-1 text-sm text-[var(--muted)]">Stored encrypted. Only the last 4 characters are ever shown. Changes apply within 30 seconds.</p>
          {!secrets.data ? <Loading /> : (
            <ul className="mt-2">
              {secrets.data.secrets.map((it) => <SecretRow key={it.name} item={it} onChange={secrets.reload} />)}
            </ul>
          )}
        </Card>
        <TwoStepSection />
        {!s ? <Loading /> : (
          <>
            <SettingsSection title="Payments and Google" specs={PAYMENT_FIELDS} settings={s}
              saveLabel="Save payment settings" onSaved={settings.reload} />
            <SettingsSection title="Limits" intro="Protect your 5SIM account and balance."
              specs={LIMIT_FIELDS} settings={s} saveLabel="Save limits" onSaved={settings.reload} />
          </>
        )}
      </div>
    </>
  );
}
