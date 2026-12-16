"use client";

import { useState } from "react";
import { messageOf, publicPost, type Me, type SignedIn } from "@/lib/client";
import { openSheet } from "@/lib/sheets";
import GoogleButton from "./GoogleButton";
import { Field, Sheet, SheetError } from "./Sheet";

export type Finish = (r: SignedIn & { me: Me }) => void;

export default function SignInSheet({ onClose, finish }: { onClose: () => void; finish: Finish }) {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function submit() {
    setBusy(true);
    setError("");
    try {
      finish(await publicPost<SignedIn & { me: Me }>("/v1/auth/login", { email: email.trim(), password }));
    } catch (e) {
      setError(messageOf(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Sheet title="Sign in" intro="Sign in to buy numbers and top up vCredits." onClose={onClose}>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <Field label="Email" type="email" value={email} onChange={setEmail} autoComplete="email" inputMode="email" autoFocus />
        <Field label="Password" type="password" value={password} onChange={setPassword} autoComplete="current-password" />
        <SheetError text={error} />
        <button type="submit" className="btn-primary" disabled={busy}>
          {busy ? "Signing in…" : "Sign in"}
        </button>
      </form>
      <GoogleButton onSignedIn={finish} onError={setError} />
      <div className="sheet-links">
        <button type="button" className="link-btn" onClick={() => openSheet("create-account")}>
          Create an account
        </button>
        <button type="button" className="link-btn" onClick={() => openSheet("reset-password")}>
          Forgot password?
        </button>
      </div>
    </Sheet>
  );
}
