export type Totals = { countries: number; apps: number; stock: number };

const en = new Intl.NumberFormat("en-US");
const compact = new Intl.NumberFormat("en-US", { notation: "compact", maximumFractionDigits: 1 });

/** 152 → "150+"; small numbers stay exact so a young catalog never reads "0+". */
function roundDown(n: number, step: number): string {
  return n >= step ? `${en.format(Math.floor(n / step) * step)}+` : en.format(n);
}

/** The line under the H1, from the live catalog at build time. */
export function homeLead(t: Totals): string {
  const countries = t.countries >= 10 ? roundDown(t.countries, 10) : en.format(t.countries);
  const others = t.apps - 3;
  const apps =
    others >= 1
      ? `WhatsApp, Telegram, Google and ${others >= 100 ? en.format(Math.floor(others / 100) * 100) : en.format(others)} other apps`
      : "WhatsApp, Telegram and Google";
  return `Receive SMS online with a virtual phone number from ${countries} countries. Verify ${apps} without giving out your own number.`;
}

/** The three figures under the lead. No delivery times: Vesmo doesn't measure them yet. */
export function homeFigures(t: Totals): { value: string; label: string }[] {
  return [
    { value: roundDown(t.countries, 10), label: "countries" },
    { value: roundDown(t.apps, 100), label: "apps and websites" },
    { value: compact.format(t.stock), label: "numbers in stock" },
  ];
}
