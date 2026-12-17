"use client";

import { useState } from "react";
import { useSession } from "@/lib/session";
import { toast } from "@/components/Toast";
import { messageOf, publicPost } from "@/lib/client";
import { openSheet } from "@/lib/sheets";
import { Field, Sheet, SheetError } from "./Sheet";

export default function ResetPasswordSheet({ onClose }: { onClose: () => void }) {
  const [step, setStep] = useState<"email" | "code">("email");
  const { me } = useSession();
  const [email, setEmail] = useState(me?.email ?? "");
  const [code, setCode] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function run(fn: () => Promise<void>) {
    setBusy(true);
    setError("");
    try {
      await fn();
    } catch (e) {
      setError(messageOf(e));
    } finally {
      setBusy(false);
    }
  }

  if (step === "email") {
    return (
      <Sheet title="Reset your password" intro="We'll email you a code if there's an account for this address." onClose={onClose}>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            void run(async () => {
              await publicPost("/v1/auth/forgot-password", { email: email.trim() });
              setStep("code");
            });
          }}
        >
          <Field label="Email" type="email" value={email} onChange={setEmail} autoComplete="email" inputMode="email" autoFocus />
          <SheetError text={error} />
          <button type="submit" className="btn-primary" disabled={busy}>
            {busy ? "Sending…" : "Send code"}
          </button>
        </form>
        <div className="sheet-links">
          <button type="button" className="link-btn" onClick={() => openSheet("sign-in")}>
            Back to sign in
          </button>
        </div>
      </Sheet>
    );
  }

  return (
    <Sheet title="Choose a new password" intro={`Enter the code we sent to ${email.trim()} and your new password.`} onClose={onClose}>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void run(async () => {
            await publicPost("/v1/auth/reset-password", { email: email.trim(), code: code.trim(), password });
            toast("Password changed. Sign in with your new password.", "success");
            openSheet("sign-in");
          });
        }}
      >
        <Field label="6-digit code" value={code} onChange={setCode} autoComplete="one-time-code" inputMode="numeric" maxLength={6} autoFocus />
        <Field label="New password" type="password" value={password} onChange={setPassword} autoComplete="new-password" hint="8 to 72 characters" />
        <SheetError text={error} />
        <button type="submit" className="btn-primary" disabled={busy}>
          {busy ? "Saving…" : "Set new password"}
        </button>
      </form>
      <div className="sheet-links">
        <button type="button" className="link-btn" onClick={() => setStep("email")}>
          Use a different email
        </button>
      </div>
    </Sheet>
  );
}
