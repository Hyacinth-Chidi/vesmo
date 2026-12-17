"use client";

import Link from "next/link";
import { useId, useState, type FormEvent } from "react";
import { Field, Sheet, SheetError } from "@/components/sheets/Sheet";
import { toast } from "@/components/Toast";
import VCoin from "@/components/VCoin";
import { digits, getPacks } from "@/lib/api";
import { api, ApiError, messageOf } from "@/lib/client";
import { currencyName } from "@/lib/currency";
import { PRICE_COUNTRIES, priceCountry, setPriceCountry } from "@/lib/priceCountry";
import { useSession } from "@/lib/session";
import { openSheet } from "@/lib/sheets";
import { useLeave } from "./AppFrame";
import { initials } from "./AvatarMenu";

function Chevron() {
  return (
    <svg className="acv-chev" viewBox="0 0 16 16" width="14" height="14" aria-hidden>
      <path d="M6 3l5 5-5 5" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  );
}

/** Account: who you are, the country for prices, password, help, legal, sign out and delete. */
export function AccountView() {
  const { me } = useSession();
  const leave = useLeave();
  const selectId = useId();
  const [country, setCountry] = useState(priceCountry);
  const [deleting, setDeleting] = useState(false);
  if (!me) return null;

  function changeCountry(code: string) {
    setCountry(code);
    setPriceCountry(code);
    void getPacks(code).then((list) => {
      if (list?.currency) toast(`Prices now in ${currencyName(list.currency.code)}`, "success");
      else if (list) toast("Top-ups aren't available in that country yet.", "info");
      else toast("Country for prices saved.", "success");
    });
  }

  return (
    <div className="acv">
      <h1 className="sr-only">Account</h1>
      <section className="acv-card" aria-label={me.name || me.email}>
        <span className="acv-av" aria-hidden="true">
          {initials(me)}
        </span>
        <div className="acv-who">
          {me.name && <p className="acv-name">{me.name}</p>}
          <p className="acv-mail">
            <span>{me.email}</span>
            {me.email_verified ? (
              <span className="acv-ok">
                <svg viewBox="0 0 20 20" width="16" height="16" aria-hidden>
                  <circle cx="10" cy="10" r="10" fill="#fff" />
                  <path d="M5.8 10.4l2.8 2.8 5.6-6" fill="none" stroke="#000" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" />
                </svg>
                Verified
              </span>
            ) : (
              <button type="button" className="acv-verify" onClick={() => openSheet("verify-email")}>
                Verify your email
              </button>
            )}
          </p>
        </div>
      </section>

      <ul className="acv-rows">
        <li className="acv-row acv-select">
          <span>
            <label htmlFor={selectId}>Country for prices</label>
            <small id={`${selectId}-hint`}>Packs are priced in this country&apos;s currency</small>
          </span>
          <select id={selectId} aria-describedby={`${selectId}-hint`} value={country} onChange={(e) => changeCountry(e.target.value)}>
            {PRICE_COUNTRIES.map((c) => (
              <option key={c.code} value={c.code}>
                {c.name}
              </option>
            ))}
          </select>
        </li>
        <li>
          <button type="button" className="acv-row" onClick={() => openSheet("reset-password")}>
            <span>
              Password
              <small>Change with an emailed code</small>
            </span>
            <Chevron />
          </button>
        </li>
        <li>
          <Link href="/support/" className="acv-row">
            <span>
              Help and support
              <small>Questions and messages</small>
            </span>
            <Chevron />
          </Link>
        </li>
        <li>
          <Link href="/terms/" className="acv-row">
            <span>Terms</span>
            <Chevron />
          </Link>
        </li>
        <li>
          <Link href="/privacy/" className="acv-row">
            <span>Privacy</span>
            <Chevron />
          </Link>
        </li>
        <li>
          <button type="button" className="acv-row" onClick={() => void leave()}>
            <span>Sign out</span>
          </button>
        </li>
        <li>
          <button type="button" className="acv-row acv-danger" onClick={() => setDeleting(true)}>
            <span>Delete account</span>
          </button>
        </li>
      </ul>

      {deleting && (
        <DeleteSheet balance={me.balance} onClose={() => setDeleting(false)} onDeleted={() => void leave("Your account is deleted.")} />
      )}
    </div>
  );
}

/** Confirms deletion with the password (or, for accounts made with Google, the email). */
function DeleteSheet({ balance, onClose, onDeleted }: { balance: number; onClose: () => void; onDeleted: () => void }) {
  const [confirm, setConfirm] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [waiting, setWaiting] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (!confirm || busy) return;
    setBusy(true);
    setError("");
    setWaiting(false);
    try {
      // The server checks the password, or the email when the account has no password.
      await api("/v1/me/delete", { method: "POST", body: { password: confirm, email: confirm } });
      onDeleted();
    } catch (err) {
      if (err instanceof ApiError && err.code === "wrong_password") setError("That password isn't right.");
      else {
        setError(messageOf(err));
        setWaiting(err instanceof ApiError && err.code === "active_orders");
      }
    } finally {
      setBusy(false);
    }
  }

  return (
    <Sheet title="Delete your account?" onClose={onClose}>
      <ul className="acv-points">
        <li>
          Your <VCoin size={14} /> <strong className="num">{digits(balance)}</strong> are lost. They can&apos;t be paid out.
        </li>
        <li>Your name, email, password, and your numbers&apos; messages and codes are erased.</li>
        <li>We keep payment records the law requires, without your name or email.</li>
      </ul>
      <form className="sheet-form" onSubmit={(e) => void submit(e)}>
        <Field
          label="Password"
          type="password"
          value={confirm}
          onChange={setConfirm}
          autoComplete="current-password"
          hint="Signed up with Google? Type your email address instead."
          autoFocus
        />
        {error && <SheetError text={error} />}
        {waiting && (
          <Link href="/numbers/" className="acv-see">
            See my numbers
          </Link>
        )}
        <button type="submit" className="pill acv-del" disabled={busy || !confirm}>
          Delete my account
        </button>
        <button type="button" className="ghost" onClick={onClose} disabled={busy}>
          Keep my account
        </button>
      </form>
    </Sheet>
  );
}

export default AccountView;
