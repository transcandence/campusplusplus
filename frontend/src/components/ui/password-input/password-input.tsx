"use client";

import { useState } from "react";
import { LockKeyhole, Eye, EyeOff } from "lucide-react";
import styles from "./password-input.module.css";

type PasswordInputProps = {
  id: string;
  name: string;
  placeholder: string;
  autoComplete?: string;
  minLength?: number;
};

export default function PasswordInput({
  id,
  name,
  placeholder,
  autoComplete,
  minLength,
}: PasswordInputProps) {
  const [show, setShow] = useState(false);

  return (
    <div className={styles.field}>
      <LockKeyhole className={styles.fieldIcon} />

      <input
        id={id}
        name={name}
        type={show ? "text" : "password"}
        placeholder={placeholder}
        autoComplete={autoComplete}
        minLength={minLength}
        required
        className={styles.input}
      />

      <button
        type="button"
        className={styles.passwordToggle}
        onClick={() => setShow((current) => !current)}
        aria-label={show ? "Hide password" : "Show password"}
        aria-controls={id}
      >
        {show ? (
          <EyeOff className={styles.passwordToggleIcon} />
        ) : (
          <Eye className={styles.passwordToggleIcon} />
        )}
      </button>
    </div>
  );
}