import type { Metadata, Viewport } from "next";
import type { ReactNode } from "react";
import "./globals.css";

export const metadata: Metadata = {
  title: "Vesmo: a number for every app that needs to text you",
  description: "Get SMS verification codes for WhatsApp, Telegram and 1,600 more apps. Pay in your own currency; if no code comes, your vCredits come back.",
  metadataBase: new URL("https://vesmo.techfamz.com"),
};

export const viewport: Viewport = { themeColor: "#000000", colorScheme: "dark" };

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en">
      <body>{children}</body>
    </html>
  );
}
