
import { Suspense } from "react";
import type { Metadata } from "next";
import "./globals.css";
import { AuthProvider } from "../providers/auth-provider";
import AuthFooter from "@/components/auth/page-footer/auth-footer";
import AuthHeader from "@/components/auth/login-header/auth-header";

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
    <html lang="en" suppressHydrationWarning>
      <body>
        <AuthProvider>
          <Suspense fallback={null}>
            <AuthHeader />
          </Suspense>
          {children}</AuthProvider>
         <Suspense fallback={null}>
           <AuthFooter />
         </Suspense>
      </body>
    </html>
  );
}
