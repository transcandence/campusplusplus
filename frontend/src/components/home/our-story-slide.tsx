import styles from "./our-story-slide.module.css";

export default function OurStorySlide() {
  return (
    <div className={styles.slide}>
      <h2 className={styles.title}>Built by Students, for Students</h2>

      <div className={styles.columns}>
        <p className={styles.text}>
          Campus++ began around a sunlit picnic bench at campus dusk. Having
          lived on university grounds across seasons, a tight-knit cohort of
          student innovators experienced every friction firsthand: fragmented
          housing notifications, unpredictable shuttle arrivals, and siloed
          club bulletin boards.
        </p>

        <p className={styles.text}>
          Rather than accepting daily campus bottlenecks as inevitable, we
          engineered Campus++ to make collegiate living fairer, smoother, and
          completely transparent for every newcomer stepping onto university
          grounds.
        </p>
      </div>

      <span className={styles.heart} aria-hidden="true">
        <svg
          className={styles.heartIcon}
          fill="none"
          stroke="currentColor"
          viewBox="0 0 24 24"
        >
          <path
            strokeLinecap="round"
            strokeLinejoin="round"
            strokeWidth={2}
            d="M4.318 6.318a4.5 4.5 0 000 6.364L12 20.364l7.682-7.682a4.5 4.5 0 00-6.364-6.364L12 7.636l-1.318-1.318a4.5 4.5 0 00-6.364 0z"
          />
        </svg>
      </span>
    </div>
  );
}

