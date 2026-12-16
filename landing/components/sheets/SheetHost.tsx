"use client";

import { useCallback } from "react";
import { useRouter } from "next/navigation";
import type { Me, SignedIn } from "@/lib/client";
import { useSession } from "@/lib/session";
import { closeSheet, fireSignedIn, openSheet, safeNext, sheetParam, useSheet } from "@/lib/sheets";
import CreateAccountSheet from "./CreateAccountSheet";
import ResetPasswordSheet from "./ResetPasswordSheet";
import SignInSheet from "./SignInSheet";
import VerifyEmailSheet from "./VerifyEmailSheet";

/** Shows whichever sign-in sheet the address names. Mount once per page. */
export function SheetHost() {
  const name = useSheet();
  const { signedIn } = useSession();
  const router = useRouter();

  // Signed in and verified: close, resume whatever was waiting, then go on.
  const complete = useCallback(() => {
    const next = safeNext(sheetParam("next"));
    closeSheet();
    fireSignedIn();
    if (next) router.push(next);
  }, [router]);

  const finish = useCallback(
    (r: SignedIn & { me: Me }) => {
      signedIn(r);
      if (r.me.email_verified) complete();
      else openSheet("verify-email");
    },
    [signedIn, complete],
  );

  switch (name) {
    case "sign-in":
      return <SignInSheet onClose={closeSheet} finish={finish} />;
    case "create-account":
      return <CreateAccountSheet onClose={closeSheet} finish={finish} />;
    case "verify-email":
      return <VerifyEmailSheet onClose={closeSheet} complete={complete} />;
    case "reset-password":
      return <ResetPasswordSheet onClose={closeSheet} />;
    default:
      return null;
  }
}

export default SheetHost;
