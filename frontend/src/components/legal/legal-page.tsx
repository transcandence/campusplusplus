import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import type { ReactNode } from "react";

import AuthHeader from "@/components/auth/login-header/auth-header";
import AuthFooter from "@/components/auth/page-footer/auth-footer";
import styles from "./legal-page.module.css";

export default function LegalPage({
  title,
  lastUpdated,
  children,
}: {
  title: string;
  lastUpdated: string;
  children: ReactNode;
}) {
  return (
    <div className="flex min-h-screen flex-col">
      <AuthHeader />

      <main className={styles.page}>
        <article className={styles.container}>
          <Link href="/" className={styles.backLink}>
            <ArrowLeft size={16} />
            <span>Back to Home</span>
          </Link>

          <header className={styles.header}>
            <h1 className={styles.title}>{title}</h1>
            <p className={styles.meta}>Last updated: {lastUpdated}</p>
          </header>

          <div className={styles.sections}>{children}</div>
        </article>
      </main>

      <AuthFooter />
    </div>
  );
}
