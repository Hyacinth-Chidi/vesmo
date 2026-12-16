"use client";

import { useSyncExternalStore, type ReactNode } from "react";
import { AppFrame } from "@/components/app/AppFrame";
import { NumbersView } from "@/components/app/NumbersView";
import type { FrameBuild } from "@/lib/catalog";
import { hasHint } from "@/lib/client";
import { useSession } from "@/lib/session";

const never = () => () => {};

/**
 * The homepage is the landing page for visitors and the shop for customers.
 * The landing tree is what the static HTML holds (for search engines and a
 * fast first paint); a signed-in customer gets the app frame instead. The head
 * script hides the landing tree before React loads when a session is likely.
 */
export function HomeShell({ build, children }: { build: FrameBuild; children: ReactNode }) {
  const { status } = useSession();
  const hinted = useSyncExternalStore(never, hasHint, () => false);
  const frame = status === "signedIn" || (status === "loading" && hinted);
  return (
    <>
      {frame && (
        <AppFrame tab="services" build={build}>
          <NumbersView />
        </AppFrame>
      )}
      {status !== "signedIn" && <div className="signed-out-only">{children}</div>}
    </>
  );
}

export default HomeShell;
