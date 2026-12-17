import CountryFlag from "@/components/CountryFlag";
import { formatCode } from "@/lib/orderFormat";

/**
 * The brushed-silver SIM card: the number while it waits, the code once it
 * arrives. Cut corner top right, chip with the split V, as on the mockups.
 */

/** The same card with no number on it yet: home always shows a SIM card. */
export function EmptySimCard() {
  return (
    <div className="simcard empty" role="group" aria-label="No active number">
      <Chip />
      <div className="simcard-no">No active number</div>
      <div className="simcard-meta">
        <span>Pick an app to get one</span>
      </div>
      <div className="simcard-st">
        <span>Your code shows up here</span>
      </div>
    </div>
  );
}

function Chip() {
  return (
    <div className="simcard-chip" aria-hidden>
      <svg viewBox="34 46 31 24" width="22" height="18">
        <path d="M34.79 46.04H43.29L47.71 57.6L49.75 65.08L51.79 57.6L56.21 46.04H59.95L64.71 50.8L54.17 69.84H45.33Z" fill="#111" />
      </svg>
    </div>
  );
}

export function SimCard({
  phone, service, code, countdown, tilt, country, compact, caption, status = "Waiting for the code",
}: {
  phone: string;
  service: string;
  code?: string;
  countdown?: string;
  tilt?: boolean;
  country?: { name: string; iso: string };
  compact?: boolean;
  /** Above the code instead of "Your {service} code", e.g. "Code arrived". */
  caption?: string;
  /** Bottom line while there is no code. */
  status?: string;
}) {
  const cls = ["simcard", tilt ? "tilt" : "", compact ? "compact" : ""].filter(Boolean).join(" ");
  return (
    <div className={cls} role="group" aria-label={`${service} number ${phone}`}>
      <Chip />
      {code ? (
        <>
          {caption && <div className="simcard-cap">{caption}</div>}
          <div className="simcard-no num code">{formatCode(code)}</div>
          {!caption && <div className="simcard-meta">Your {service} code</div>}
          <div className="simcard-st">
            <span>{caption ? `${service}, ${phone}` : phone}</span>
          </div>
        </>
      ) : (
        <>
          <div className="simcard-no num">{phone}</div>
          <div className="simcard-meta">
            <span>{service}</span>
            {country && (
              <>
                {country.iso && <CountryFlag iso={country.iso} size={16} />}
                <span>{country.name}</span>
              </>
            )}
          </div>
          <div className="simcard-st">
            <span>{status}</span>
            {countdown && <span className="num">{countdown}</span>}
          </div>
        </>
      )}
    </div>
  );
}

export default SimCard;
