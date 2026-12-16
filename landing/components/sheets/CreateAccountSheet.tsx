"use client";

import { useState } from "react";
import { messageOf, publicPost, type Me, type SignedIn } from "@/lib/client";
import { openSheet } from "@/lib/sheets";
import GoogleButton from "./GoogleButton";
import { Field, Sheet, SheetError } from "./Sheet";
import type { Finish } from "./SignInSheet";

export default function CreateAccountSheet({ onClose, finish }: { onClose: () => void; finish: Finish }) {
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function submit() {
    setBusy(true);
    setError("");
    try {
      finish(await publicPost<SignedIn & { me: Me }>("/v1/auth/register", { name: name.trim(), email: email.trim(), password }));
    } catch (e) {
      setError(messageOf(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Sheet title="Create your account" intro="We'll email you a code to confirm your address." onClose={onClose}>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <Field label="Name" value={name} onChange={setName} autoComplete="name" autoFocus />
        <Field label="Email" type="email" value={email} onChange={setEmail} autoComplete="email" inputMode="email" />
        <Field label="Password" type="password" value={password} onChange={setPassword} autoComplete="new-password" hint="8 to 72 characters" />
        <SheetError text={error} />
        <button type="submit" className="btn-primary" disabled={busy}>
          {busy ? "Creating account…" : "Create account"}
        </button>
      </form>
      <GoogleButton onSignedIn={finish} onError={setError} />
      <div className="sheet-links">
        <button type="button" className="link-btn" onClick={() => openSheet("sign-in")}>
          I have an account
        </button>
      </div>
    </Sheet>
  );
}
