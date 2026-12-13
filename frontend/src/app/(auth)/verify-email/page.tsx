import VerifyEmailForm from "./verify-email-form";
import styles from "./page.module.css";

export default function VerifyEmailPage() {
  return (
    <main className={styles.main}>
      <section className={styles.card}>
        <VerifyEmailForm />
      </section>
    </main>
  );
}