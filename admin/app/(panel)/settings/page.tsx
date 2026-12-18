"use client";

import { Suspense, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { Banknote, CreditCard, LogIn, Mail, Play, ShieldCheck, Smartphone, type LucideIcon } from "lucide-react";
import { api, ApiError } from "@/lib/api";
import { useApi } from "@/lib/hooks";
import { formatDate, formatUSD4 } from "@/lib/money";
import type { FieldSpec } from "@/lib/settingsForm";
import type { AdminMe, Currencies, SecretItem, Settings } from "@/lib/types";
import { TABS, tabFromQuery, tabStatus, type TabId, type TabStatus } from "@/lib/settingsTabs";
import { FormSkeleton } from "@/components/Skeleton";
import ConfirmAction from "@/components/ConfirmAction";
import CurrenciesSection from "@/components/CurrenciesSection";
import SettingsSection from "@/components/SettingsSection";
import Switch from "@/components/Switch";
import TwoStepSection from "@/components/TwoStepSection";
import { Button, ErrorBanner, PageHeader, PasswordInput } from "@/components/ui";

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

/** Every editable setting, by key. Each tab picks its own (lib/settingsTabs). */
const FIELD_SPECS: Partial<Record<keyof Settings, FieldSpec>> = Object.fromEntries(([
  { key: "public_api_url", label: "Public API address", decimals: "text", hint: "e.g. https://api.vesmo.techfamz.com. Korapay sends payment notices here." },
  { key: "korapay_public_key", label: "Korapay public key", decimals: "text", hint: "Starts with pk_live_. Opens Korapay's checkout on the website." },
  { key: "website_url", label: "Website address", decimals: "text", hint: "Your website's address. Website sign-ins only work from here." },
  { key: "google_web_client_id", label: "Google web client ID", decimals: "text", hint: "From Google Cloud → Credentials → Web application. Lets customers sign in with Google on the website." },
  { key: "korapay_fee_bp", label: "Korapay fee (%)", decimals: 2 },
  { key: "google_external_fee_bp", label: "Google fee on Korapay sales (%)", decimals: 2, hint: "Billing-choice service fee from Play Console" },
  { key: "play_package_name", label: "Play package name", decimals: "text", hint: "e.g. com.techfamz.vesmo" },
  { key: "play_fee_bp", label: "Google Play fee (%)", decimals: 2 },
  { key: "rtdn_audience", label: "Play notifications audience", decimals: "text", hint: "From the Pub/Sub push subscription" },
  { key: "rtdn_service_account", label: "Play notifications service account", decimals: "text" },
  { key: "owner_alert_email", label: "Owner alert email", decimals: "text", hint: "Where alerts are emailed" },
  { key: "max_active_orders", label: "Max active orders per customer", decimals: 0 },
  { key: "cancel_limit_per_hour", label: "Cancellations allowed per hour", decimals: 0 },
  { key: "low_balance_usd4", label: "Low 5SIM balance alert ($)", decimals: 4 },
] as FieldSpec[]).map((f) => [f.key, f]));

const TAB_ICONS: Record<TabId, LucideIcon> = {
  "5sim": Smartphone, korapay: CreditCard, currencies: Banknote, "google-play": Play, "app-sign-in": LogIn, email: Mail, security: ShieldCheck,
};

const DOT: Record<TabStatus["tone"], string> = { green: "bg-[var(--green)]", amber: "bg-[var(--amber)]", grey: "bg-[#555]" };
const CHIP: Record<TabStatus["tone"], string> = {
  green: "bg-[rgba(61,214,140,0.1)] text-[var(--green)]",
  amber: "bg-[rgba(245,165,36,0.1)] text-[var(--amber)]",
  grey: "bg-[#161616] text-[#9a9a9a]",
};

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
            : <PasswordInput {...inputProps} onChange={(e) => setValue(e.target.value)} />}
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

function SettingsTabs() {
  const router = useRouter();
  const params = useSearchParams();
  const [active, setActive] = useState<TabId>(() => tabFromQuery(params.get("tab")));
  const settings = useApi<Settings>("/settings");
  const secrets = useApi<{ secrets: SecretItem[] }>("/secrets");
  const me = useApi<AdminMe>("/me");
  const cur = useApi<Currencies>("/currencies");
  const s = settings.data;
  const list = secrets.data?.secrets;
  const status = (id: TabId): TabStatus | null => {
    if (!s || !list || !me.data) return null;
    if (id === "currencies" && !cur.data) return null;
    return tabStatus(id, list, s, me.data.two_step, cur.data?.currencies);
  };
  const tab = TABS.find((t) => t.id === active)!;
  const Icon = TAB_ICONS[tab.id];
  const st = status(tab.id);

  function open(id: TabId) {
    setActive(id);
    router.replace(`/settings?tab=${id}`);
  }

  return (
    <>
      <PageHeader title="Settings" />
      <ErrorBanner error={settings.error ?? secrets.error} onRetry={() => { settings.reload(); secrets.reload(); }} />
      <div role="tablist" aria-label="Settings sections"
        className="-mx-4 mb-6 flex gap-1 overflow-x-auto border-b border-[var(--line)] px-4 md:mx-0 md:px-0">
        {TABS.map((t) => {
          const TIcon = TAB_ICONS[t.id];
          const ts = status(t.id);
          const on = t.id === active;
          return (
            <button key={t.id} type="button" role="tab" id={`tab-${t.id}`} aria-controls="settings-panel" aria-selected={on}
              aria-label={ts ? `${t.label}, ${ts.text}` : t.label} onClick={() => open(t.id)}
              className={`-mb-px flex shrink-0 items-center gap-2 whitespace-nowrap border-b-2 px-3.5 py-2.5 text-sm transition-colors ${on ? "border-[#e8e8e8] font-semibold text-[var(--text)]" : "border-transparent text-[var(--muted)] hover:text-[var(--text)]"}`}>
              <TIcon aria-hidden="true" size={15} />
              {t.label}
              {ts && <span aria-hidden="true" className={`size-[7px] rounded-full ${DOT[ts.tone]}`} />}
            </button>
          );
        })}
      </div>

      <section role="tabpanel" id="settings-panel" aria-labelledby={`tab-${tab.id}`} className="max-w-3xl">
        <div className="mb-2 flex items-center gap-3.5">
          <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-[#121212] text-[#cfcfcf]"><Icon aria-hidden="true" size={20} /></span>
          <div className="min-w-0 flex-1">
            <h2 className="text-lg font-semibold">{tab.label}</h2>
            <p className="text-sm text-[var(--muted)]">{tab.blurb}</p>
          </div>
          {st && <span className={`shrink-0 rounded-full px-2.5 py-1 text-xs font-semibold ${CHIP[st.tone]}`}>{st.text}</span>}
        </div>

        {tab.id === "security" ? (
          <div className="mt-5"><TwoStepSection /></div>
        ) : tab.id === "currencies" ? (
          <div className="mt-5"><CurrenciesSection /></div>
        ) : (
          <>
            {tab.secrets.length > 0 && (
              <div className="border-b border-[var(--line)] py-5">
                <h3 className="text-sm font-semibold">{tab.secrets.length === 1 ? "Key" : "Keys"}</h3>
                <p className="mt-1 text-xs text-[#6f6f6f]">Stored encrypted. Only the last 4 characters are ever shown. Changes apply within 30 seconds.</p>
                {!list ? <div className="mt-3"><FormSkeleton fields={tab.secrets.length} /></div> : (
                  <ul className="mt-2">
                    {tab.secrets.map((name) => {
                      const item = list.find((x) => x.name === name) ?? { name, set: false };
                      return <SecretRow key={name} item={item} onChange={secrets.reload} />;
                    })}
                  </ul>
                )}
              </div>
            )}
            {tab.id === "korapay" && s && (
              <KorapayInAppRow key={String(s.korapay_in_app)} on={s.korapay_in_app !== false} onSaved={settings.reload} />
            )}
            {tab.fields.length > 0 && (
              <div className="py-5">
                {!s ? <FormSkeleton fields={tab.fields.length} /> : (
                  <SettingsSection key={tab.id} specs={tab.fields.map((k) => FIELD_SPECS[k]!)} settings={s}
                    saveLabel={`Save ${tab.label} settings`} onSaved={settings.reload} />
                )}
              </div>
            )}
          </>
        )}
      </section>
    </>
  );
}

/** Korapay in the app: off hides it in the Android app; the website keeps it. */
function KorapayInAppRow({ on, onSaved }: { on: boolean; onSaved: () => void }) {
  const [shown, setShown] = useState(on);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  async function toggle() {
    setBusy(true);
    setErr(null);
    try {
      const n = await api<Settings>("/settings", { method: "PUT", body: { korapay_in_app: !shown } });
      setShown(n.korapay_in_app);
      onSaved();
    } catch (e) {
      setErr((e as ApiError).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="flex items-start justify-between gap-4 border-b border-[var(--line)] py-5">
      <div>
        <h3 className="text-sm font-semibold">Korapay in the app</h3>
        <p className="mt-1 text-xs text-[#6f6f6f]">Off hides Korapay in the Android app. The website keeps it.</p>
        {err && <p role="alert" className="mt-2 text-sm text-[var(--red)]">{err}</p>}
      </div>
      <Switch on={shown} label="Korapay in the app" busy={busy} onToggle={toggle} />
    </div>
  );
}

export default function SettingsPage() {
  return (
    <Suspense>
      <SettingsTabs />
    </Suspense>
  );
}
