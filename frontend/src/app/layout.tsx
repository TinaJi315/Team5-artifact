import type { Metadata } from "next";
import Nav from "@/components/Nav";
import { DEFAULT_STORE_NAME } from "@/lib/brand";
import { MeProvider } from "@/lib/me";
import "./globals.css";

// The store name comes from the API (settings.store_name); the page title is updated by MeProvider once it loads.
export const metadata: Metadata = {
  title: { default: DEFAULT_STORE_NAME, template: "%s" },
  description: "Tested second-hand PCs and new PCs built from new parts.",
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="en-CA">
      <body>
        <MeProvider>
          <Nav />
          <main>{children}</main>
        </MeProvider>
      </body>
    </html>
  );
}
