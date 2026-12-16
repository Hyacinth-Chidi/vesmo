import CountryFlag from "@/components/CountryFlag";
import { formatCode } from "@/lib/orders";

/**
 * The brushed-silver SIM card: the number while it waits, the code once it
 * arrives. Cut corner top right, chip with the split V, as on the mockups.
 */
export function SimCard({
  phone, service, code, countdown, tilt, country, compact,
}: {
  phone: string;
  service: string;
  code?: string;
  countdown?: string;
  tilt?: boolean;
  country?: { name: string; iso: string };
  compact?: boolean;
}) {
  const cls = ["simcard", tilt ? "tilt" : "", compact ? "compact" : ""].filter(Boolean).join(" ");
  return (
    <div className={cls} role="group" aria-label={`${service} number ${phone}`}>
      <div className="simcard-chip" aria-hidden>
        <svg viewBox="34 46 31 24" width="22" height="18">
          <path d="M34.79 46.04H43.29L47.71 57.6L49.75 65.08L51.79 57.6L56.21 46.04H59.95L64.71 50.8L54.17 69.84H45.33Z" fill="#111" />
        </svg>
      </div>
      {code ? (
        <>
          <div className="simcard-no num code">{formatCode(code)}</div>
          <div className="simcard-meta">Your {service} code</div>
          <div className="simcard-st">
            <span>{phone}</span>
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
            <span>Waiting for the code</span>
            {countdown && <span className="num">{countdown}</span>}
          </div>
        </>
      )}
    </div>
  );
}

export default SimCard;
