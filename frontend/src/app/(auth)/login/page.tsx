"use client";

import LoginForm from "@/app/(auth)/login/login-form";
import { useAuthRedirect } from "@/hooks/use-auth-redirect";
import styles from "./page.module.css";

export default function LoginPage() {
  
  const { shouldWait } = useAuthRedirect({ whenAuthenticated: "/profile" });

  if (shouldWait) {
    return null;
  }

  return (
    <main className={styles.main}>
      <section className={styles.card}>
        <LoginForm />
      </section>
    </main>
  );
}