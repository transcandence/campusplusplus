"use client";

import { useEffect, useRef, useState } from "react";
import { Check, ChevronDown, type LucideIcon } from "lucide-react";
import styles from "./select.module.css";

export type SelectOption = {
  value: string;
  label: string;
};

type SelectProps = {
  id: string;
  name: string;
  placeholder: string;
  icon: LucideIcon;
  options: SelectOption[];
  onChange?: (value: string) => void;
};

export default function Select({
  id,
  name,
  placeholder,
  icon: Icon,
  options,
  onChange,
}: SelectProps) {
  const [selected, setSelected] = useState("");
  const [open, setOpen] = useState(false);
  const wrapperRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    function handleReset() {
      setSelected("");
      setOpen(false);
      onChange?.("");
    }

    const form = wrapperRef.current?.closest("form");
    form?.addEventListener("reset", handleReset);

    return () => form?.removeEventListener("reset", handleReset);
  }, [onChange]);

  const selectedOption = options.find(
    (option) => option.value === selected,
  );

  function handleSelect(value: string) {
    setSelected(value);
    setOpen(false);
    onChange?.(value);
  }

  return (
    <div className={styles.selectWrapper} ref={wrapperRef}>
      <input type="hidden" id={id} name={name} value={selected} />

      <button
        type="button"
        className={styles.selectButton}
        onClick={() => setOpen((current) => !current)}
        aria-expanded={open}
        aria-haspopup="listbox"
      >
        <Icon className={styles.fieldIcon} aria-hidden="true" />

        <span
          className={`${styles.selectText} ${
            selected
              ? styles.selectTextSelected
              : styles.selectTextPlaceholder
          }`}
        >
          {selectedOption?.label ?? placeholder}
        </span>

        <ChevronDown
          className={`${styles.chevron} ${
            open ? styles.chevronOpen : ""
          }`}
          aria-hidden="true"
        />
      </button>

      {open && (
        <ul className={styles.optionsList} role="listbox">
          {options.map((option) => (
            <li
              key={option.value}
              className={`${styles.option} ${
                selected === option.value ? styles.optionSelected : ""
              }`}
              onClick={() => handleSelect(option.value)}
              role="option"
              aria-selected={selected === option.value}
            >
              {option.label}

              {selected === option.value && (
                <Check
                  className={styles.optionCheck}
                  aria-hidden="true"
                />
              )}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}