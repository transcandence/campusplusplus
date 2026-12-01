import styles from "./auth-footer.module.css";

const FOOTER_LINKS = [
  { href: "#", label: "Privacy Policy" },
  { href: "#", label: "Campus Security" },
  { href: "#", label: "Help Desk" },
];

export default function AuthFooter() {
  return (
    <footer className={styles.footer}>
      <div className={styles.inner}>
        <div className={styles.brandRow}>
          <span className={styles.brand}>
            Campus<span className={styles.brandAccent}>++</span>
          </span>
          <span aria-hidden="true">|</span>
          <span>Collegiate Living &amp; Smart Operations Portal</span>
        </div>

        <div className={styles.links}>
          {FOOTER_LINKS.map((link) => (
            <a key={link.label} href={link.href} className={styles.link}>
              {link.label}
            </a>
          ))}
          <span>&copy; 2026 Campus++ Portal</span>
        </div>
      </div>
    </footer>
  );
}
