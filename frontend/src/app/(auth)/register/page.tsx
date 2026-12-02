import RegisterForm from "@/components/auth/register/register-form";
import styles from "./page.module.css";

export default function RegisterPage() {
  return (
    <main className={styles.main}>
      <section className={styles.card}>
        <RegisterForm />
      </section>
    </main>
  );
}