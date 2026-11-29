import Link from "next/link";
import styles from "./housing-slide.module.css";

const ICON = {
  bell: "M15 17h5l-1.405-1.405A2.032 2.032 0 0118 14.158V11a6.002 6.002 0 00-4-5.659V5a2 2 0 10-4 0v.341C7.67 6.165 6 8.388 6 11v3.159c0 .538-.214 1.055-.595 1.436L4 17h5m6 0v1a3 3 0 11-6 0v-1m6 0H9",
  calendar:
    "M8 7V3m8 4V3m-9 8h10M5 21h14a2 2 0 002-2V7a2 2 0 00-2-2H5a2 2 0 00-2 2v12a2 2 0 002 2z",
  sun: "M12 3v1m0 16v1m9-9h-1M4 12H3m15.364 6.364l-.707-.707M6.343 6.343l-.707-.707m12.728 0l-.707.707M6.343 17.657l-.707.707M16 12a4 4 0 11-8 0 4 4 0 018 0z",
  moon: "M20.354 15.354A9 9 0 018.646 3.646 9.003 9.003 0 0012 21a9.003 9.003 0 008.354-5.646z",
  arrow: "M14 5l7 7m0 0l-7 7m7-7H3",
};

function Icon({ d, className }: { d: string; className: string }) {
  return (
    <svg
      className={className}
      fill="none"
      stroke="currentColor"
      viewBox="0 0 24 24"
      aria-hidden="true"
    >
      <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d={d} />
    </svg>
  );
}

export default function HousingSlide() {
  return (
    <div className={styles.slide}>
      <h2 className={styles.title}>Your room, your schedule</h2>

      <div className={styles.columns}>
        <div className={styles.box}>
          <span className={styles.tag}>
            <Icon d={ICON.bell} className={styles.tagIcon} />
            The problem
          </span>
          <p className={styles.text}>
            Cleaning visits shouldn&rsquo;t be a surprise. A knock at the wrong
            moment can catch you sleeping, getting dressed, or simply not ready.
          </p>
        </div>

        <div className={`${styles.box} ${styles.solution}`}>
          <span className={styles.tag}>
            <Icon d={ICON.calendar} className={styles.tagIcon} />
            Our solution
          </span>
          <p className={styles.text}>
            Choose the cleaning time that fits your day, so your space stays
            yours.
          </p>

          <ul className={styles.slots} aria-label="Cleaning time options">
            <li className={`${styles.slot} ${styles.slotOn}`}>
              <Icon d={ICON.sun} className={styles.slotIcon} />
              Morning
            </li>
            <li className={styles.slot}>
              <Icon d={ICON.moon} className={styles.slotIcon} />
              Evening
            </li>
          </ul>
        </div>
      </div>

      <div className={styles.footer}>
        <p className={styles.message}>
          A more comfortable campus starts with giving students more control
          over their everyday lives.
        </p>

        <Link href="/register" className={styles.cta}>
          <span>Join Campus++</span>
          <Icon d={ICON.arrow} className={styles.ctaIcon} />
        </Link>
      </div>
    </div>
  );
}