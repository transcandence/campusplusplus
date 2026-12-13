import Link from "next/link";
import { GraduationCap } from "lucide-react";
import styles from "./logo.module.css";

export default function Logo() {
  return (
    <Link href="/" className={styles.brand} title="Campus++ Home">
      <span className={styles.logo}>
        <GraduationCap
          className={styles.logoIcon}
          size={24}
          strokeWidth={2}
        />
      </span>

      <span className={styles.brandName}>
        Campus<span className={styles.brandAccent}>++</span>
      </span>
    </Link>
  );
}