import AuthFooter from "@/components/auth/page-footer/auth-footer";
import AuthHeader from "@/components/auth/login-header/auth-header";
import styles from "./layout.module.css";

export default function AuthLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <section className={styles.authLayout}>
      <AuthHeader />
      {children}
      <AuthFooter />
    </section>
  );
}