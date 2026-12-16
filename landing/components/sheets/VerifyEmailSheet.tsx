"use client";

import { useEffect, useState } from "react";
import { toast } from "@/components/Toast";
import { api, messageOf } from "@/lib/client";
import { useSession } from "@/lib/session";
import { openSheet } from "@/lib/sheets";
import { Field, Sheet, SheetError } from "./Sheet";

export default function VerifyEmailSheet({ onClose, complete }: { onClose: () => void; complete: () => void }) {
  const { status, me, reloadMe } = useSession();
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  // The code is checked against the signed-in account, so sign in first.
  useEffect(() => {
    if (status === "signedOut") openSheet("sign-in");
  }, [status]);

  async function submit() {
    setBusy(true);
    setError("");
    try {
      await api("/v1/auth/verify-email", { method: "POST", body: { code: code.trim() } });
      await reloadMe();
      toast("Email verified.", "success");
      complete();
    } catch (e) {
      setError(messageOf(e));
    } finally {
      setBusy(false);
    }
  }

  async function resend() {
    setError("");
    try {
      await api("/v1/auth/verify-email/resend", { method: "POST", body: {} });
      toast("We sent a new code.", "info");
    } catch (e) {
      setError(messageOf(e));
    }
  }

  return (
    <Sheet title="Verify your email" intro={`Enter the 6-digit code we sent to ${me?.email ?? "your email"}.`} onClose={onClose}>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <Field label="6-digit code" value={code} onChange={setCode} autoComplete="one-time-code" inputMode="numeric" maxLength={6} autoFocus />
        <SheetError text={error} />
        <button type="submit" className="btn-primary" disabled={busy}>
          {busy ? "Checking…" : "Verify"}
        </button>
      </form>
      <div className="sheet-links">
        <button type="button" className="link-btn" onClick={() => void resend()}>
          Send a new code
        </button>
      </div>
    </Sheet>
  );
}
