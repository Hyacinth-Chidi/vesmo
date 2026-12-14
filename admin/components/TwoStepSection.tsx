"use client";

import { useState, type FormEvent } from "react";
import QRCode from "qrcode";
import { api, ApiError } from "@/lib/api";
import { useApi } from "@/lib/hooks";
import type { AdminMe } from "@/lib/types";
import { Badge, Button, Card, Field } from "@/components/ui";
import { FormSkeleton } from "@/components/Skeleton";

type Setup = { key: string; uri: string };

const message = (e: unknown) => (e instanceof ApiError ? e.message : "Something went wrong. Please try again.");

/** "ABCDEFGHIJKL" → "ABCD EFGH IJKL", easier to type into an authenticator app. */
const grouped = (key: string) => key.match(/.{1,4}/g)?.join(" ") ?? key;

async function qrImage(uri: string): Promise<string> {
  try {
    const svg = await QRCode.toString(uri, { type: "svg", margin: 1 });
    return "data:image/svg+xml;charset=utf-8," + encodeURIComponent(svg);
  } catch {
    return ""; // the setup key below still works
  }
}

/** Settings → two-step sign-in: turn the authenticator code on (after a
 *  confirming code) or off (with a current code). */
export default function TwoStepSection() {
  const me = useApi<AdminMe>("/me");
  const [mode, setMode] = useState<"idle" | "turnOn" | "turnOff">("idle");
  const [setup, setSetup] = useState<Setup | null>(null);
  const [qr, setQr] = useState("");
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState("");

  function reset() {
    setMode("idle");
    setSetup(null);
    setQr("");
    setCode("");
  }

  async function startTurnOn() {
    setBusy(true);
    setError("");
    setDone("");
    try {
      const s = await api<Setup>("/me/two-step/setup", { method: "POST" });
      setQr(await qrImage(s.uri));
      setSetup(s);
      setMode("turnOn");
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  }

  function startTurnOff() {
    setError("");
    setDone("");
    setMode("turnOff");
  }

  async function confirm(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    const turningOn = mode === "turnOn";
    setBusy(true);
    setError("");
    try {
      await api(turningOn ? "/me/two-step/enable" : "/me/two-step/disable", { method: "POST", body: { code } });
      reset();
      setDone(turningOn ? "Two-step sign-in is on." : "Two-step sign-in is off.");
      me.reload();
    } catch (err) {
      setError(message(err));
      setCode("");
    } finally {
      setBusy(false);
    }
  }

  const on = me.data?.two_step ?? false;
  return (
    <Card className="lg:col-span-2">
      <div className="flex items-center justify-between gap-2">
        <h2 className="font-semibold">Two-step sign-in</h2>
        {me.data && <Badge tone={on ? "green" : "grey"}>{on ? "On" : "Off"}</Badge>}
      </div>
      <p className="mt-1 text-sm text-[var(--muted)]">
        Ask for a code from your authenticator app, such as Google Authenticator, each time you sign in.
      </p>

      {!me.data ? (
        me.error ? <p role="alert" className="mt-2 text-sm text-[var(--red)]">{me.error.message}</p> : <FormSkeleton fields={1} />
      ) : mode === "idle" ? (
        <div className="mt-3">
          {on
            ? <Button variant="danger" onClick={startTurnOff}>Turn off</Button>
            : <Button variant="primary" busy={busy} onClick={startTurnOn}>Turn on</Button>}
        </div>
      ) : (
        <form onSubmit={confirm} className="mt-3 space-y-3">
          {mode === "turnOn" && setup && (
            <div className="flex flex-wrap items-center gap-4">
              {qr && (
                // A data: URL drawn here; next/image adds nothing for it.
                // eslint-disable-next-line @next/next/no-img-element
                <img src={qr} alt="QR code for your authenticator app" width={168} height={168}
                  className="rounded-lg bg-white p-2" />
              )}
              <div className="text-sm">
                <p>Scan the QR code with your authenticator app, or enter this setup key:</p>
                <p className="mt-1 font-mono tracking-wider select-all">{grouped(setup.key)}</p>
                <p className="mt-2 text-[var(--muted)]">Then type the 6-digit code it shows.</p>
              </div>
            </div>
          )}
          {mode === "turnOff" && (
            <p className="text-sm">Type the 6-digit code your authenticator app shows now.</p>
          )}
          <Field label="6-digit code" error={error || undefined}>
            <input className="input max-w-40 tracking-[0.3em]" inputMode="numeric" autoComplete="one-time-code" required
              pattern="[0-9]{6}" maxLength={6} value={code}
              onChange={(e) => setCode(e.target.value.replace(/\D/g, "").slice(0, 6))} />
          </Field>
          <div className="flex gap-2">
            <Button type="submit" variant={mode === "turnOn" ? "primary" : "danger"} busy={busy} disabled={code.length !== 6}>
              {mode === "turnOn" ? "Confirm" : "Turn off"}
            </Button>
            <Button onClick={() => { reset(); setError(""); }}>Cancel</Button>
          </div>
        </form>
      )}

      {mode === "idle" && error && <p role="alert" className="mt-2 text-sm text-[var(--red)]">{error}</p>}
      {done && <p role="status" className="mt-2 text-sm text-[var(--green)]">{done}</p>}
    </Card>
  );
}
