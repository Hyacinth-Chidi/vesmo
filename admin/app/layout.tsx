import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "Vesmo admin",
  description: "Vesmo admin panel",
  robots: { index: false, follow: false },
};

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html lang="en">
      <body>{children}</body>
    </html>
  );
}
