"use client";

import { useState, type SubmitEvent } from "react";
import Link from "next/link";
import {
  Mail,
  LockKeyhole,
  Eye,
  EyeOff,
  CircleAlert,
  Check,
  ArrowRight,
} from "lucide-react";

import { identityApi } from "../../../lib/auth/api";
import styles from "./login-form.module.css";
import { loginSchema } from "../../../lib/validation/login-schema";
import { z } from "zod";


type LoginPayload = {
  email: string;
  password: string;
};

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
      <LockKeyhole className={styles.fieldIcon} />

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

export default function LoginForm() {
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");

  async function handleSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();

    setError("");
    setSuccess("");

    const form = event.currentTarget;
    const formData = new FormData(form);

    const values = Object.fromEntries(formData.entries());

    const result = loginSchema.safeParse(values);

    if (!result.success) {
      setError(
        result.error.issues[0]?.message ?? "Invalid form data",
      );
      return;
    }

    const data = result.data;

    const payload: LoginPayload = {
      email: data.identifier,
      password: data.password,
    };

    try {
      setLoading(true);

      const loggedUser = await identityApi.login(payload);
      console.log("Logged user:", loggedUser);

      setSuccess("You have logged in successfully!");
      form.reset();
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
        <p className={styles.subtitle}>
          Log in to your Campus++ account
        </p>
      </div>

      <fieldset disabled={loading} className={styles.fields}>
        {error && (
          <div className={styles.errorMessage} role="alert">
            <CircleAlert className={styles.messageIcon} />
            <span>{error}</span>
          </div>
        )}

        {success && (
          <div className={styles.successMessage} role="status">
            <Check className={styles.messageIcon} />
            <span>{success}</span>
          </div>
        )}

        <div className={styles.formGroup}>
          <label className={styles.label} htmlFor="identifier">
            Email
          </label>

          <div className={styles.field}>
            <Mail className={styles.fieldIcon} />

            <input
              id="identifier"
              name="identifier"
              type="email"
              placeholder="Enter your email"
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

          {!loading && <ArrowRight className={styles.submitArrow} />}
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