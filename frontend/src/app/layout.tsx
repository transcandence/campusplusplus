
import type { Metadata } from "next";
import "./globals.css";
import { AuthProvider } from "../providers/auth-provider";

export const metadata: Metadata = {
  title: "Campus++",
  description: "Campus++ authentication",
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="en" suppressHydrationWarning className="h-full antialiased">
      <body className="min-h-full flex flex-col">
        <AuthProvider>{children}</AuthProvider>
      </body>
    </html>
  );
}
