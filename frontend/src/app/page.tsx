import AuthHeader from "@/components/auth/login-header/auth-header";
import AuthFooter from "@/components/auth/page-footer/auth-footer";
import HomeHero from "@/components/home/home-hero";
import styles from "./page.module.css";
import AboutUs from "@/components/home/about-us";

export default function HomePage() {
  return (
    <div className={styles.page}>
      <AuthHeader variant="overlay" />

      <main>
        <HomeHero />
        <AboutUs />
      </main>

      <AuthFooter />
    </div>
  );
}
