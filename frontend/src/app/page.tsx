import HomeHero from "@/components/home/home-hero";
import styles from "./page.module.css";
import AboutUs from "@/components/home/about-us";

export default function HomePage() {
  return (
    <div className={styles.page}>
      <main>
        <HomeHero />
        <AboutUs />
      </main>
    </div>
  );
}
