
"use client";

import { useState } from "react";
import { Sun, Moon } from "lucide-react";
import styles from "./light-dark-mode.module.css";

export default function LightDarkMode() {
  const [dark, setDark] = useState(false);

  function toggle() {
    const next = !dark;

    setDark(next);
    document.documentElement.classList.toggle("dark", next);
    document.documentElement.style.colorScheme = next ? "dark" : "light";

    localStorage.setItem("theme", next ? "dark" : "light");
  }

  return (
    <button
      type="button"
      onClick={toggle}
      className={styles.button}
    >
      {dark ? <Sun className={styles.icon} /> : <Moon className={styles.icon} />}
    </button>
  );
}
