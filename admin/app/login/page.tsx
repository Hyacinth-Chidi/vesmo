"use client";

import { Suspense, useState, type FormEvent } from "react";
import VesmoMark from "@/components/VesmoMark";
import { PasswordInput } from "@/components/ui";
import { useRouter, useSearchParams } from "next/navigation";
import { api, ApiError, safeNext } from "@/lib/api";
import { setSession } from "@/lib/session";
import { queryClient } from "@/lib/queryClient";

const CODE_PROMPT = "Enter the 6-digit code from your authenticator app.";

function LoginForm() {
  const router = useRouter();
  const params = useSearchParams();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  // "code" once the API says this admin has two-step sign-in on.
  const [step, setStep] = useState<"password" | "code">("password");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      const body = step === "code" ? { email: email.trim(), password, code } : { email: email.trim(), password };
      const r = await api<{ token: string; expires_at: string }>("/login", { method: "POST", body });
      queryClient.clear(); // nothing from an earlier session in this tab
      setSession({ token: r.token, expiresAt: r.expires_at });
      router.replace(safeNext(params.get("next")));
    } catch (err) {
      if (err instanceof ApiError && err.code === "code_required") {
        setStep("code");
      } else {
        setError(err instanceof ApiError ? err.message : "Something went wrong. Please try again.");
        setCode("");
      }
      setBusy(false);
    }
  }

  function back() {
    setStep("password");
    setCode("");
    setError("");
  }

  return (
    <main className="min-h-dvh grid place-items-center bg-[var(--bg)] px-4">
      <form onSubmit={submit} className="w-full max-w-sm rounded-2xl bg-[var(--card)] p-6 shadow-sm ring-1 ring-[var(--line)] space-y-4">
        <div>
          <h1 className="flex items-center gap-2 text-xl font-semibold"><VesmoMark size={26} label="Vesmo" />Vesmo admin</h1>
          <p className="text-sm text-[var(--muted)]">
            {step === "password" ? "Sign in with your email and password." : CODE_PROMPT}
          </p>
        </div>
        {step === "password" ? (
          <>
            <label className="block text-sm font-medium">
              Email
              <input className="input mt-1" type="email" autoComplete="username" required value={email}
                onChange={(e) => setEmail(e.target.value)} />
            </label>
            <label className="block text-sm font-medium">
              Password
              <PasswordInput className="input mt-1" autoComplete="current-password" required value={password}
                onChange={(e) => setPassword(e.target.value)} />
            </label>
          </>
        ) : (
          <label className="block text-sm font-medium">
            6-digit code
            <input className="input mt-1 tracking-[0.3em]" inputMode="numeric" autoComplete="one-time-code" required autoFocus
              pattern="[0-9]{6}" maxLength={6} value={code}
              onChange={(e) => setCode(e.target.value.replace(/\D/g, "").slice(0, 6))} />
          </label>
        )}
        {error && <p role="alert" className="text-sm text-[var(--red)]">{error}</p>}
        <button type="submit" disabled={busy} className="btn btn-primary w-full">
          {step === "password" ? (busy ? "Signing in…" : "Sign in") : (busy ? "Checking…" : "Verify")}
        </button>
        {step === "code" && (
          <button type="button" onClick={back} className="btn btn-secondary w-full">Back</button>
        )}
      </form>
    </main>
  );
}

export default function LoginPage() {
  return (
    <Suspense>
      <LoginForm />
    </Suspense>
  );
}
