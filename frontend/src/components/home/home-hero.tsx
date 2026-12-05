import Link from "next/link";
import { ArrowRight } from "lucide-react";

import styles from "./home-hero.module.css";

export default function HomeHero() {
  return (
    <section className={styles.hero}>
      <div className={styles.content}>
        <h1 id="hero-title" className={styles.title}>
                  Campus Life, Elevated
        </h1>

        <p className={styles.subtitle}>
          Your space, your time, your comfort. A better campus life starts with the little things
        </p>

        <Link href="/register" className={styles.cta}>
          <span>Register Now</span>
          <ArrowRight className={styles.ctaIcon}/>
        </Link>
      </div>
    </section>
  );
}