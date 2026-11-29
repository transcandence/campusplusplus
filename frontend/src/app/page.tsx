import AuthHeader from "@/components/auth/auth-header";
import AuthFooter from "@/components/auth/auth-footer";
import HomeHero from "@/components/home/home-hero";
import styles from "./page.module.css";

export default function HomePage() {
  return (
    <div className={styles.page}>
      <AuthHeader variant="overlay" />

      <main>
        <HomeHero />
      </main>

      <AuthFooter />
    </div>
  );
}