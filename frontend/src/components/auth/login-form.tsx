"use client";

import { useState, type SubmitEvent } from "react";
import type { SVGProps } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { identityApi } from "../../lib/auth/api";
import { safeNextPath } from "../../lib/auth/next-path";
import styles from "./login-form.module.css";

type LoginPayload = {
  email: string;
  password: string;
};

function Svg({ d, ...props }: { d: string } & SVGProps<SVGSVGElement>) {
  return (
    <svg
      fill="none"
      stroke="currentColor"
      viewBox="0 0 24 24"
      aria-hidden="true"
      {...props}
    >
      <path
        strokeLinecap="round"
        strokeLinejoin="round"
        strokeWidth={2}
        d={d}
      />
    </svg>
  );
}

const ICON = {
  mail: "M3 8l7.89 5.26a2 2 0 002.22 0L21 8M5 19h14a2 2 0 002-2V7a2 2 0 00-2-2H5a2 2 0 00-2 2v10a2 2 0 002 2z",
  lock: "M12 15v2m-6 4h12a2 2 0 002-2v-6a2 2 0 00-2-2H6a2 2 0 00-2 2v6a2 2 0 002 2zm10-10V7a4 4 0 00-8 0v4h8z",
  eye: "M15 12a3 3 0 11-6 0 3 3 0 016 0zM2.458 12C3.732 7.943 7.523 5 12 5c4.478 0 8.268 2.943 9.542 7-1.274 4.057-5.064 7-9.542 7-4.477 0-8.268-2.943-9.542-7z",
  eyeOff:
    "M13.875 18.825A10.05 10.05 0 0112 19c-4.478 0-8.268-2.943-9.543-7a9.97 9.97 0 011.563-3.029m5.858.908a3 3 0 114.243 4.243M9.878 9.878l4.242 4.242M9.88 9.88l-3.29-3.29m7.532 7.532l3.29 3.29M3 3l3.59 3.59m0 0A9.953 9.953 0 0112 5c4.478 0 8.268 2.943 9.543 7a10.025 10.025 0 01-4.132 5.411m0 0L21 21",
  alert: "M12 8v4m0 4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z",
  check: "M5 13l4 4L19 7",
  arrow: "M14 5l7 7m0 0l-7 7m7-7H3",
};

/* Password input with show/hide toggle (uncontrolled: read through FormData) */

function PasswordInput({
  id,
  name,
  placeholder,
  autoComplete,
}: {
  id: string;
  name: string;
  placeholder: string;
  autoComplete: string;
}) {
  const [show, setShow] = useState(false);

  return (
    <div className={styles.field}>
      <Svg d={ICON.lock} className={styles.fieldIcon} />

      <input
        id={id}
        name={name}
        type={show ? "text" : "password"}
        placeholder={placeholder}
        autoComplete={autoComplete}
        required
        className={styles.input}
      />

      <button
        type="button"
        className={styles.passwordToggle}
        onClick={() => setShow((current) => !current)}
        aria-label={show ? "Hide password" : "Show password"}
        aria-pressed={show}
      >
        <Svg
          d={show ? ICON.eyeOff : ICON.eye}
          className={styles.passwordToggleIcon}
        />
      </button>
    </div>
  );
}

/* Login form */

export default function LoginForm() {
  const router = useRouter();
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");

  async function handleSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();

    setError("");
    setSuccess("");

    const form = event.currentTarget;
    const formData = new FormData(form);

    const email = String(formData.get("identifier") ?? "").trim();
    const password = String(formData.get("password") ?? "");

    if (!email) {
      setError("Please enter your email or phone number");
      return;
    }

    if (!password) {
      setError("Please enter your password");
      return;
    }

    const payload: LoginPayload = {
      email,
      password,
    };

    try {
      setLoading(true);

      await identityApi.login(payload);

      setSuccess("You have logged in successfully!");
      form.reset();

      // Return to an explicit safe target (e.g. /login?next=/admin) when one
      // was provided (Decision 8B). Otherwise land admins on the admin panel
      // and everyone else on the home page.
      const next = new URLSearchParams(window.location.search).get("next");
      if (next) {
        router.replace(safeNextPath(window.location.search));
        return;
      }

      try {
        const me = await identityApi.getMe();
        router.replace(me.role === "admin" ? "/admin" : "/");
      } catch {
        router.replace("/");
      }
    } catch (err) {
      console.error("Login error:", err);

      setError(
        err instanceof Error
          ? err.message
          : "Login failed, please try again.",
      );
    } finally {
      setLoading(false);
    }
  }

  return (
    <form onSubmit={handleSubmit} className={styles.form}>
      <div className={styles.heading}>
        <h1 className={styles.title}>Welcome Back, Explorer</h1>
        <p className={styles.subtitle}>Log in to your Campus++ account</p>
      </div>

      <fieldset disabled={loading} className={styles.fields}>
        {error && (
          <div className={styles.errorMessage} role="alert">
            <Svg d={ICON.alert} className={styles.messageIcon} />
            <span>{error}</span>
          </div>
        )}

        {success && (
          <div className={styles.successMessage} role="status">
            <Svg d={ICON.check} className={styles.messageIcon} />
            <span>{success}</span>
          </div>
        )}

        <div className={styles.formGroup}>
          <label className={styles.label} htmlFor="identifier">
            Email or Phone
          </label>

          <p className={styles.helper}>
            The email or phone number you registered with
          </p>

          <div className={styles.field}>
            <Svg d={ICON.mail} className={styles.fieldIcon} />
            <input
              id="identifier"
              name="identifier"
              type="text"
              placeholder="Email or phone number"
              autoComplete="username"
              required
              className={styles.input}
            />
          </div>
        </div>

        <div className={styles.formGroup}>
          <div className={styles.labelRow}>
            <label className={styles.label} htmlFor="password">
              Password
            </label>

            {/* No forgot-password route exists yet: point this at it when it does. */}
            <Link href="#" className={styles.forgotLink}>
              Forgot password?
            </Link>
          </div>

          <PasswordInput
            id="password"
            name="password"
            placeholder="Enter your password"
            autoComplete="current-password"
          />
        </div>

        <button
          type="submit"
          disabled={loading}
          aria-busy={loading}
          className={styles.submitButton}
        >
          {loading && (
            <svg
              className={styles.spinner}
              viewBox="0 0 24 24"
              fill="none"
              aria-hidden="true"
            >
              <circle
                cx="12"
                cy="12"
                r="9"
                stroke="currentColor"
                strokeWidth="3"
                opacity="0.25"
              />
              <path
                d="M21 12a9 9 0 00-9-9"
                stroke="currentColor"
                strokeWidth="3"
                strokeLinecap="round"
              />
            </svg>
          )}

          <span>{loading ? "Logging in..." : "Log In"}</span>

          {!loading && <Svg d={ICON.arrow} className={styles.submitArrow} />}
        </button>

        <p className={styles.signupPrompt}>
          New to Campus++?{" "}
          <Link href="/register" className={styles.signupLink}>
            Create an account
          </Link>
        </p>
      </fieldset>
    </form>
  );
}