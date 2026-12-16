"use client";

import { createContext, useContext } from "react";
import type { CountryRow, FrameBuild } from "@/lib/catalog";

const FrameData = createContext<FrameBuild>({ popular: [], countries: [], names: {} });

export const FrameDataProvider = FrameData.Provider;

const KNOWN: Record<string, string> = {
  whatsapp: "WhatsApp", tiktok: "TikTok", openai: "OpenAI", linkedin: "LinkedIn", paypal: "PayPal", youtube: "YouTube",
  wechat: "WeChat", icq: "ICQ", twitter: "X", usa: "United States", england: "United Kingdom", uae: "UAE",
};

/** "south_africa" → "South Africa", for slugs the build doesn't name (as the app does). */
export function prettyName(slug: string): string {
  const known = KNOWN[slug.toLowerCase()];
  if (known) return known;
  return slug
    .split(/[_\-\s]+/)
    .filter(Boolean)
    .map((w) => w[0].toUpperCase() + w.slice(1))
    .join(" ");
}

/** Display names for the slugs an order carries. */
export function useNames() {
  const data = useContext(FrameData);
  return {
    service: (slug: string) => data.names[slug] ?? data.popular.find((a) => a.apiSlug === slug)?.name ?? prettyName(slug),
    country: (slug: string): Pick<CountryRow, "name" | "iso"> => {
      const c = data.countries.find((k) => k.apiSlug === slug);
      return c ? { name: c.name, iso: c.iso } : { name: prettyName(slug), iso: "" };
    },
  };
}

export function useFrameData(): FrameBuild {
  return useContext(FrameData);
}
