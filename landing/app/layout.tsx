import type { Metadata, Viewport } from "next";
import type { ReactNode } from "react";
import { ToastHost } from "@/components/Toast";
import SheetHost from "@/components/sheets/SheetHost";
import { HINT_SCRIPT } from "@/lib/client";
import { SessionProvider } from "@/lib/session";
import "./globals.css";

export const metadata: Metadata = {
  title: "Vesmo: a number for every app that needs to text you",
  description: "Get SMS verification codes for WhatsApp, Telegram and 1,600 more apps. Pay in your own currency; if no code comes, your vCredits come back.",
  metadataBase: new URL("https://vesmo.techfamz.com"),
  // Google Search Console's proof that the site is ours.
  verification: { google: "4FYKO26HyOrmUSDInaXUqfoLgq_jR5fVgnyfGQZSHhY" },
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
      <body>
        <SessionProvider>
          {children}
          <SheetHost />
          <ToastHost />
        </SessionProvider>
      </body>
    </html>
  );
}
