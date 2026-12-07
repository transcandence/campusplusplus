"use client";

import { useState, useEffect, useRef, type SubmitEvent } from "react";
import Link from "next/link";
import {
  UserRound,
  Mail,
  Phone,
  LockKeyhole,
  Eye,
  EyeOff,
  IdCard,
  UsersRound,
  ChevronDown,
  Check,
  CircleAlert,
  CheckCircle2,
  ArrowRight,
  LoaderCircle,
  type LucideIcon,
} from "lucide-react";

import { identityApi } from "../../../lib/auth/api";
import styles from "./register-form.module.css";
import { registerSchema } from "../../../lib/validation/register-schema";
import { ApiError } from "@platform/api-client";


type Affiliation =
  | "1337"
  | "ABS"
  | "FGSES"
  | "SHBM"
  | "SAS"
  | "CC"
  | "AEM"
  | "um6p";

type RegisterPayload = {
  fullName: string;
  password: string;
  userType: "student" | "guest";
  email: string;
  phone?: string;
  gender?: "male" | "female" | "other";
  subtypeAttributes?: {
    affiliation: Affiliation;
  };
};

type SelectOption = {
  value: string;
  label: string;
};

function PasswordInput({
  id,
  name,
  placeholder,
}: {
  id: string;
  name: string;
  placeholder: string;
}) {
  const [show, setShow] = useState(false);

  return (
    <div className={styles.field}>
      <LockKeyhole className={styles.fieldIcon} />

      <input
        id={id}
        name={name}
        type={show ? "text" : "password"}
        placeholder={placeholder}
        minLength={8}
        required
        className={styles.input}
      />

      <button
        type="button"
        className={styles.passwordToggle}
        onClick={() => setShow((current) => !current)}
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

function Select({
  id,
  name,
  placeholder,
  icon: Icon,
  options,
  onChange,
}: {
  id: string;
  name: string;
  placeholder: string;
  icon: LucideIcon;
  options: SelectOption[];
  onChange?: (value: string) => void;
}) {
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
      >
        <Icon className={styles.fieldIcon} />

        <span
          className={`${styles.selectText} ${selected
              ? styles.selectTextSelected
              : styles.selectTextPlaceholder
            }`}
        >
          {selectedOption?.label ?? placeholder}
        </span>

        <ChevronDown
          className={`${styles.chevron} ${open ? styles.chevronOpen : ""
            }`}
        />
      </button>

      {open && (
        <ul className={styles.optionsList}>
          {options.map((option) => (
            <li
              key={option.value}
              className={`${styles.option} ${selected === option.value ? styles.optionSelected : ""
                }`}
              onClick={() => handleSelect(option.value)}
            >
              {option.label}

              {selected === option.value && (
                <Check className={styles.optionCheck} />
              )}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

export default function RegisterForm() {

  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");
  const [userType, setUserType] = useState("");

  async function handleSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();

    setError("");
    setSuccess("");

    const form = event.currentTarget;
    const formData = new FormData(form);
    const values = Object.fromEntries(formData.entries());

    const result = registerSchema.safeParse(values);

    if (!result.success) {
      setError(
        result.error.issues[0]?.message ?? "Invalid form data",
      );
      return;
    }

    const data = result.data;

    const payload: RegisterPayload = {
      fullName: data.fullName,
      email: data.email,
      password: data.password,
      userType: data.userType,
    };

    if (data.phone) {
      payload.phone = data.phone;
    }

    if (data.gender) {
      payload.gender = data.gender;
    }

    if (data.userType === "student" && data.affiliation) {
      payload.subtypeAttributes = {
        affiliation: data.affiliation,
      };
    }

    try {
      setLoading(true);

      await identityApi.register(payload);
      setSuccess("Account created successfully.");
      form.reset();
      setUserType("");
    }
    catch (err) {
    if (err instanceof ApiError) {
    const problem = err.data as {
      code?: string;
      detail?: string;
      errors?: {
        field: string;
        code: string;
        message?: string;
      }[];
    };

    switch (err.status) {
      case 409:
        setError("An account with this email or phone already exists.");
        break;

      case 422:
        if (problem.code === "invalid_role") {
          setError("This account type cannot be registered here.");
        } else {
          setError(
            problem.errors?.[0]?.message ??
            problem.detail ??
            "Please check your registration information."
          );
        }
        break;

      case 429:
        setError("Too many attempts. Please try again later.");
        break;

      case 400:
        setError("The registration request could not be processed.");
        break;

      default:
        setError("Something went wrong. Please try again.");
    }
  } else {
    setError("Unable to connect. Please try again.");
  }
  } finally {
      setLoading(false);
    }
  }

  return (
    <form onSubmit={handleSubmit} className={styles.form}>
      <div className={styles.heading}>
        <h1 className={styles.title}>Create an Account</h1>
        <p className={styles.subtitle}>
          Join the Campus++ community
        </p>
      </div>

      <fieldset disabled={loading} className={styles.fields}>
        {error && (
          <div className={styles.errorMessage}>
            <CircleAlert className={styles.messageIcon} />
            <span>{error}</span>
          </div>
        )}

        {success && (
          <div className={styles.successMessage}>
            <CheckCircle2 className={styles.messageIcon} />
            <span>{success}</span>
          </div>
        )}

        <div className={styles.formGroup}>
          <label className={styles.label} htmlFor="fullName">
            Full Name
          </label>

          <div className={styles.field}>
            <UserRound className={styles.fieldIcon} />
            <input
              id="fullName"
              name="fullName"
              type="text"
              placeholder="Enter your full name"
              autoComplete="name"
              required
              className={styles.input}
            />
          </div>
        </div>

        <div className={styles.formGroup}>
          <label className={styles.label} htmlFor="email">
            Email
          </label>

          <div className={styles.field}>
            <Mail className={styles.fieldIcon} />
            <input
              id="email"
              name="email"
              type="email"
              placeholder="Enter your email"
              autoComplete="email"
              required
              className={styles.input}
            />
          </div>
        </div>

        <div className={styles.formGroup}>
          <label className={styles.label} htmlFor="phone">
            Phone <span className={styles.optional}>(optional)</span>
          </label>

          <div className={styles.field}>
            <Phone className={styles.fieldIcon} />
            <input
              id="phone"
              name="phone"
              type="tel"
              placeholder="Enter your phone number"
              autoComplete="tel"
              className={styles.input}
            />
          </div>
        </div>

        <div className={styles.formGroup}>
          <label className={styles.label} htmlFor="password">
            Password
          </label>

          <PasswordInput
            id="password"
            name="password"
            placeholder="Enter your password"
          />
        </div>

        <div className={styles.formGroup}>
          <label className={styles.label} htmlFor="confirmPassword">
            Confirm Password
          </label>

          <PasswordInput
            id="confirmPassword"
            name="confirmPassword"
            placeholder="Confirm your password"
          />
        </div>

        <div className={styles.formGroup}>
          <label className={styles.label} htmlFor="userType">
            User Type
          </label>

          <Select
            id="userType"
            name="userType"
            placeholder="Select User Type"
            icon={IdCard}
            onChange={setUserType}
            options={[
              { value: "student", label: "Student" },
              { value: "guest", label: "Guest" },
            ]}
          />
        </div>

        {userType === "student" && (
          <div className={styles.formGroup}>
            <label className={styles.label} htmlFor="affiliation">
              Affiliation (Optional)
            </label>

            <Select
              id="affiliation"
              name="affiliation"
              placeholder="Select your affiliation"
              icon={UsersRound}
              options={[
                { value: "1337", label: "1337" },
                { value: "ABS", label: "ABS" },
                { value: "FGSES", label: "FGSES" },
                { value: "SHBM", label: "SHBM" },
                { value: "SAS", label: "SAS" },
                { value: "CC", label: "CC" },
                { value: "AEM", label: "AEM" },
                { value: "um6p", label: "UM6P" },
              ]}
            />
          </div>
        )}

        <div className={styles.formGroup}>
          <label className={styles.label} htmlFor="gender">
            Gender
          </label>

          <Select
            id="gender"
            name="gender"
            placeholder="Prefer not to say"
            icon={UsersRound}
            options={[
              { value: "male", label: "Male" },
              { value: "female", label: "Female" },
              { value: "other", label: "Other" },
            ]}
          />
        </div>

        <button
          type="submit"
          disabled={loading}
          className={`${styles.submitButton} ${loading ? styles.submitButtonLoading : ""}`}
        >
          {loading ? (
            <>
              <LoaderCircle className={styles.spinner} />
              <span>Creating account...</span>
            </>
          ) : (
            <>
              <span>Register</span>
              <ArrowRight className={styles.submitArrow} />
            </>
          )}
        </button>

        <p className={styles.loginPrompt}>
          Already have an account?{" "}
          <Link href="/login" className={styles.loginLink}>
            Log in
          </Link>
        </p>
      </fieldset>
    </form>
  );
}
