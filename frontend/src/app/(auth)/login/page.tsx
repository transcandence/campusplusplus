import LoginForm from "@/components/auth/login/login-form";
import styles from "./page.module.css";

export default function LoginPage() {
  return (
    <main className={styles.main}>
      <section className={styles.card}>
        <LoginForm />
      </section>
    </main>
  );
}