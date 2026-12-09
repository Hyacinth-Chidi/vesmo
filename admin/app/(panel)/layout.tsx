"use client";

import { useEffect, useSyncExternalStore, type ReactNode } from "react";
import { useRouter } from "next/navigation";
import Shell from "@/components/Shell";
import { getSession } from "@/lib/session";

const noSubscribe = () => () => {};

/** Every signed-in page: no session → sign-in, coming back here afterwards. */
export default function PanelLayout({ children }: { children: ReactNode }) {
  const router = useRouter();
  // false on the server (static export) and while hydrating, then the real value.
  const signedIn = useSyncExternalStore(noSubscribe, () => getSession() !== null, () => false);

  useEffect(() => {
    if (!getSession()) {
      router.replace("/login?next=" + encodeURIComponent(window.location.pathname + window.location.search));
    }
  }, [router]);

  if (!signedIn) return null;
  return <Shell>{children}</Shell>;
}
