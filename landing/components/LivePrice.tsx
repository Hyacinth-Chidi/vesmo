"use client";

import { vc } from "@/lib/api";
import { useLivePrices } from "@/lib/livePrices";

/** An app's or a country's lowest price, "V 9", for pages written at build time:
 *  the build's price until the server gives today's. */
export function LivePrice({ app, country, initial }: { app?: string; country?: string; initial: number }) {
  const live = useLivePrices();
  const today = app ? live?.app(app) : country ? live?.country(country) : undefined;
  return <>{vc(today ?? initial)}</>;
}

/** The country where an app is cheapest today; the build's until the server answers. */
export function CheapestCountry({ app, initial }: { app: string; initial: string }) {
  const live = useLivePrices();
  return <>{live?.cheapestCountry(app) ?? initial}</>;
}
