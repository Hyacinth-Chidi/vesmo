import Link from "next/link";
import VCoin from "@/components/VCoin";
import VesmoMark from "@/components/VesmoMark";
import { digits } from "@/lib/api";
import type { Me } from "@/lib/client";
import { AvatarMenu } from "./AvatarMenu";

/** Logo, the balance pill with Top up, and the avatar menu. */
export function SignedInHeader({ me, onSignOut }: { me: Me; onSignOut: () => void }) {
  return (
    <header className="af-top">
      <Link href="/" className="af-brand">
        <VesmoMark size={28} />
        Vesmo
      </Link>
      <div className="af-right">
        <div className="af-bal">
          <VCoin size={28} />
          <span className="num" aria-label={`Balance ${digits(me.balance)} vCredits`}>
            {digits(me.balance)}
          </span>
          <Link href="/wallet/" className="af-topup">
            Top up
          </Link>
        </div>
        <AvatarMenu me={me} onSignOut={onSignOut} />
      </div>
    </header>
  );
}

export default SignedInHeader;
