import Link from "next/link";
import LightDarkMode from "../light-dark-mode";
import styles from "./auth-header.module.css";

const NAV_LINKS = [
  { href: "/#housing", label: "Housing & Facilities" },
  { href: "/#our-story", label: "Our Story" },
];

export default function AuthHeader({
  variant = "solid",
}: {
  variant?: "solid" | "overlay";
}) {
  return (
    <header
      className={`${styles.header} ${variant === "overlay" ? styles.overlay : ""}`}
    >
      <div className={styles.inner}>
        <Link href="/" className={styles.brand} title="Campus++ Home">
          <span className={styles.logo}>
            <svg
              className={styles.logoIcon}
              fill="none"
              stroke="currentColor"
              viewBox="0 0 24 24"
              aria-hidden="true"
            >
              <path
                strokeLinecap="round"
                strokeLinejoin="round"
                strokeWidth={2}
                d="M12 14l9-5-9-5-9 5 9 5z"
              />
              <path
                strokeLinecap="round"
                strokeLinejoin="round"
                strokeWidth={2}
                d="M12 14l6.16-3.422a12.083 12.083 0 01.665 6.479A11.952 11.952 0 0012 20.055a11.952 11.952 0 00-6.824-2.998 12.078 12.078 0 01.665-6.479L12 14z"
              />
            </svg>
          </span>
          <span className={styles.brandName}>
            Campus<span className={styles.brandAccent}>++</span>
          </span>
        </Link>

        <nav className={styles.nav} aria-label="Sections">
          {NAV_LINKS.map((link) => (
            <Link key={link.href} href={link.href} className={styles.navLink}>
              {link.label}
            </Link>
          ))}
        </nav>

        <div className={styles.actions}>
          <LightDarkMode />

          <Link href="/login" className={styles.loginPill}>
            Log In
          </Link>

          <button
            type="button"
            className={styles.accountButton}
            aria-label="Account"
          >
            <svg
              className={styles.accountIcon}
              fill="none"
              stroke="currentColor"
              viewBox="0 0 24 24"
              aria-hidden="true"
            >
              <path
                strokeLinecap="round"
                strokeLinejoin="round"
                strokeWidth={2}
                d="M16 7a4 4 0 11-8 0 4 4 0 018 0zM12 14a7 7 0 00-7 7h14a7 7 0 00-7-7z"
              />
            </svg>
          </button>
        </div>
      </div>
    </header>
  );
}