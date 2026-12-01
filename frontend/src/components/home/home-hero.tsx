import Link from "next/link";
import TypedText from "./typed-text";
import styles from "./home-hero.module.css";

export default function HomeHero() {
  return (
    <section className={styles.hero} aria-labelledby="hero-title">
      <div className={styles.content}>
        <h1 id="hero-title" className={styles.title}>
          <TypedText text="Campus Life, Elevated" />
        </h1>

        <p className={styles.subtitle}>
          An ode to the everyday explorer. Unified living, smart mobility, and
          operations across university grounds.
        </p>

        <Link href="/register" className={styles.cta}>
          <span>Register Now</span>
          <svg
            className={styles.ctaIcon}
            fill="none"
            stroke="currentColor"
            viewBox="0 0 24 24"
            aria-hidden="true"
          >
            <path
              strokeLinecap="round"
              strokeLinejoin="round"
              strokeWidth={2}
              d="M14 5l7 7m0 0l-7 7m7-7H3"
            />
          </svg>
        </Link>
      </div>
    </section>
  );
}