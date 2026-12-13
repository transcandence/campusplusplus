"use client";

import Link from "next/link";
// import { usePathname } from "next/navigation";
import styles from "./auth-footer.module.css";

const FOOTER_LINKS = [
  { href: "/privacy", label: "Privacy Policy" },
  { href: "/terms", label: "Terms of Service" },
];

export default function AuthFooter() {
  // const pathname = usePathname();

  // // The admin panel has its own shell; don't render the public app footer there.
  // if (pathname?.startsWith("/admin")) {
  //   return null;
  // }

  return (
    <footer className={styles.footer}>
      <div className={styles.inner}>
        <div className={styles.brandRow}>
          <span className={styles.brand}>
            Campus<span className={styles.brandAccent}>++</span>
          </span>
          <span>|</span>
          <span>Collegiate Living & Smart Operations Portal</span>
        </div>

        <div className={styles.links}>
          {FOOTER_LINKS.map((link) => 
            <Link key={link.href} href={link.href} className={styles.link}>
              {link.label}
            </Link>
          )}
          <span>© 2026 Campus++ Portal</span>
        </div>
      </div>
    </footer>
  );
}
