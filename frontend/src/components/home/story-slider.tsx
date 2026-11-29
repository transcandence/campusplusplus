"use client";

import {
  useEffect,
  useId,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import styles from "./story-slider.module.css";

export type StorySlide = {
  id: string; // also the URL hash: /#housing, /#our-story
  label: string;
  content: ReactNode;
};

const CHEVRON_LEFT = "M15 19l-7-7 7-7";
const CHEVRON_RIGHT = "M9 5l7 7-7 7";

export default function StorySlider({ slides }: { slides: StorySlide[] }) {
  const [active, setActive] = useState(0);
  const uid = useId();
  const tabRefs = useRef<Array<HTMLButtonElement | null>>([]);

  /* The header links (/#housing, /#our-story) select the matching tab, both
     on first load and when clicked while already on the home page. */
  useEffect(() => {
    const selectFromHash = (hash: string) => {
      const index = slides.findIndex((slide) => `#${slide.id}` === hash);
      if (index >= 0) setActive(index);
    };

    const initial = setTimeout(
      () => selectFromHash(window.location.hash),
      0,
    );

    const onHashChange = () => selectFromHash(window.location.hash);

    const onClick = (event: MouseEvent) => {
      const link = (event.target as Element | null)?.closest?.("a");
      if (!link) return;

      const url = new URL(link.href, window.location.href);
      if (url.pathname === window.location.pathname) selectFromHash(url.hash);
    };

    window.addEventListener("hashchange", onHashChange);
    document.addEventListener("click", onClick);

    return () => {
      clearTimeout(initial);
      window.removeEventListener("hashchange", onHashChange);
      document.removeEventListener("click", onClick);
    };
  }, [slides]);

  function go(index: number, focus = false) {
    const next = (index + slides.length) % slides.length;
    setActive(next);
    if (focus) tabRefs.current[next]?.focus();
  }

  function onTabKeyDown(event: KeyboardEvent<HTMLButtonElement>) {
    switch (event.key) {
      case "ArrowRight":
        event.preventDefault();
        go(active + 1, true);
        break;
      case "ArrowLeft":
        event.preventDefault();
        go(active - 1, true);
        break;
      case "Home":
        event.preventDefault();
        go(0, true);
        break;
      case "End":
        event.preventDefault();
        go(slides.length - 1, true);
        break;
    }
  }

  return (
    <section className={styles.section} aria-label="About Campus++">
      {/* Scroll targets for the header links (always present, even when their tab is hidden). */}
      {slides.map((slide) => (
        <span key={slide.id} id={slide.id} className={styles.anchor} />
      ))}

      <div className={styles.tabs} role="tablist" aria-label="Campus++ topics">
        {slides.map((slide, index) => (
          <button
            key={slide.id}
            ref={(element) => {
              tabRefs.current[index] = element;
            }}
            type="button"
            role="tab"
            id={`${uid}-tab-${index}`}
            aria-selected={index === active}
            aria-controls={`${uid}-panel-${index}`}
            tabIndex={index === active ? 0 : -1}
            onClick={() => setActive(index)}
            onKeyDown={onTabKeyDown}
            className={styles.tab}
          >
            {slide.label}
          </button>
        ))}
      </div>

      <div className={styles.card}>
        {slides.map((slide, index) => (
          <div
            key={slide.id}
            role="tabpanel"
            id={`${uid}-panel-${index}`}
            aria-labelledby={`${uid}-tab-${index}`}
            hidden={index !== active}
            className={styles.panel}
          >
            {slide.content}
          </div>
        ))}

        <div className={styles.controls}>
          <button
            type="button"
            className={styles.arrow}
            onClick={() => go(active - 1)}
            aria-label="Previous topic"
          >
            <svg
              className={styles.arrowIcon}
              fill="none"
              stroke="currentColor"
              viewBox="0 0 24 24"
              aria-hidden="true"
            >
              <path
                strokeLinecap="round"
                strokeLinejoin="round"
                strokeWidth={2}
                d={CHEVRON_LEFT}
              />
            </svg>
          </button>

          <div className={styles.bars} aria-hidden="true">
            {slides.map((slide, index) => (
              <span
                key={slide.id}
                className={`${styles.bar} ${index === active ? styles.barOn : ""}`}
              />
            ))}
          </div>

          <button
            type="button"
            className={styles.arrow}
            onClick={() => go(active + 1)}
            aria-label="Next topic"
          >
            <svg
              className={styles.arrowIcon}
              fill="none"
              stroke="currentColor"
              viewBox="0 0 24 24"
              aria-hidden="true"
            >
              <path
                strokeLinecap="round"
                strokeLinejoin="round"
                strokeWidth={2}
                d={CHEVRON_RIGHT}
              />
            </svg>
          </button>
        </div>
      </div>
    </section>
  );
}