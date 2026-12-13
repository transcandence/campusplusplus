
import type { LucideIcon } from "lucide-react";
import styles from "./form-field.module.css";

type FormFieldProps = {
  id: string;
  name: string;
  label: string;
  placeholder: string;
  type: "text" | "email" | "tel";
  icon: LucideIcon;
  autoComplete?: string;
  required?: boolean;
};

export default function FormField({
  id,
  name,
  label,
  placeholder,
  type,
  icon: Icon,
  autoComplete,
  required = false,
}: FormFieldProps) {
  return (
    <div className={styles.formGroup}>
      <label className={styles.label} htmlFor={id}>
        {label}
      </label>

      <div className={styles.field}>
        <Icon className={styles.fieldIcon} aria-hidden="true" />

        <input
          id={id}
          name={name}
          type={type}
          placeholder={placeholder}
          autoComplete={autoComplete}
          required={required}
          className={styles.input}
        />
      </div>
    </div>
  );
}
