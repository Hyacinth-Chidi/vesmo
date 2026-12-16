import type { Metadata, Viewport } from "next";
import type { ReactNode } from "react";
import { HINT_SCRIPT } from "@/lib/client";
import "./globals.css";

export const metadata: Metadata = {
  title: "Vesmo: a number for every app that needs to text you",
  description: "Get SMS verification codes for WhatsApp, Telegram and 1,600 more apps. Pay in your own currency; if no code comes, your vCredits come back.",
  metadataBase: new URL("https://vesmo.techfamz.com"),
};

export const viewport: Viewport = { themeColor: "#000000", colorScheme: "dark" };

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    // The head script sets data-session before React loads, so the html
    // element's attributes differ from the server's on purpose.
    <html lang="en" suppressHydrationWarning>
      <head>
        <script dangerouslySetInnerHTML={{ __html: HINT_SCRIPT }} />
      </head>
      <body>{children}</body>
    </html>
  );
}
