"use client";

import { useEffect, useState } from "react";
import styles from "./typed-text.module.css";

/**
 * Types `text` out one character at a time with a blinking caret.
 * The full text stays in the layout (invisible) so nothing jumps while typing,
 * and a screen-reader copy is always available. With reduced motion the
 * full text appears immediately.
 */
export default function TypedText({
  text,
  speed = 70,
  startDelay = 350,
}: {
  text: string;
  speed?: number;
  startDelay?: number;
}) {
  const [count, setCount] = useState(0);

  useEffect(() => {
    const reduceMotion = window.matchMedia(
      "(prefers-reduced-motion: reduce)",
    ).matches;

    if (reduceMotion) {
      const id = setTimeout(() => setCount(text.length), 0);
      return () => clearTimeout(id);
    }

    let index = 0;
    let timer: ReturnType<typeof setTimeout>;

    const tick = () => {
      index += 1;
      setCount(index);
      if (index < text.length) timer = setTimeout(tick, speed);
    };

    timer = setTimeout(tick, startDelay);

    return () => clearTimeout(timer);
  }, [text, speed, startDelay]);

  return (
    <>
      <span className={styles.srOnly}>{text}</span>

      <span className={styles.stack} aria-hidden="true">
        <span className={styles.sizer}>{text}</span>
        <span className={styles.typed}>
          {text.slice(0, count)}
          <span className={styles.caret} />
        </span>
      </span>
    </>
  );
}