"use client";

import { useState, type SubmitEvent } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import {
  Mail,
  LockKeyhole,
  Eye,
  EyeOff,
  CircleAlert,
  Check,
  ArrowRight,
  LoaderCircle,
} from "lucide-react";

import styles from "./login-form.module.css";
import { loginSchema } from "../../../lib/validation/login-schema";
import { useAuth } from "../../../providers/auth-provider";
import { ApiError } from "@platform/api-client";
import { safeNextPath } from "../../../lib/auth/next-path";
import { identityApi } from "../../../lib/auth/api";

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
  const router = useRouter();
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");

  const { login, } = useAuth();


  async function handleSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();

    setError("");
    setSuccess("");

    const form = event.currentTarget;
    const formData = new FormData(form);
    const values = Object.fromEntries(formData.entries());

    const result = loginSchema.safeParse(values);

    if (!result.success) {
      setError(result.error.issues[0]?.message ?? "Invalid form data");
      return;
    }

    const data = result.data;

    const payload: LoginPayload = {
      email: data.identifier,
      password: data.password,
    };

    try {
      setLoading(true);

      await login(payload);
      setSuccess("You have logged in successfully!");
      form.reset();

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
    }
    catch (err) {
      if (err instanceof ApiError) {
        switch (err.status) {
          case 401:
            setError("Invalid email or password.");
            break;

          case 403:
            setError("Your account is currently unavailable.");
            break;

          case 422:
            setError("Please check your information.");
            break;

          case 429:
            setError("Too many attempts. Please try again later.");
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
        <h1 className={styles.title}>Welcome Back, Explorer</h1>
        <p className={styles.subtitle}>
          Log in to your Campus++ account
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
          className={`${styles.submitButton} ${loading ? styles.submitButtonLoading : ""}`}
        >
          {loading && (
            <LoaderCircle className={styles.spinner} />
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
