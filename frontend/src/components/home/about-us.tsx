import styles from "./about-us.module.css";

export default function AboutUs() {
  return (
    <section className={styles.about} id="about-us">
      <div className={styles.content}>
        <span className={styles.eyebrow}>ABOUT CAMPUS++</span>

        <h2 className={styles.title}>
          Making campus life <span>simpler.</span>
        </h2>

        <p className={styles.description}>
          We make room cleaning easier by letting you book a cleaning
          session at a time that suits your schedule. Know when cleaning
          staff are expected, enjoy a tidy living space, and have your
          privacy respected every step of the way.
        </p>

        <p className={styles.quote}>
          Your space, your time, your comfort.
        </p>
      </div>
    </section>
  );
}
