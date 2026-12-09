"use client";

import RegisterForm from "@/app/(auth)/register/register-form";
import { useAuthRedirect } from "@/hooks/use-auth-redirect";
import styles from "./page.module.css";


export default function RegisterPage()
 {
  const { shouldWait } = useAuthRedirect({ whenAuthenticated: "/profile" });

  if (shouldWait) {
    return null;
  }

  return (
    <main className={styles.main}>
      <section className={styles.card}>
        <RegisterForm />
      </section>
    </main>
  );
}
