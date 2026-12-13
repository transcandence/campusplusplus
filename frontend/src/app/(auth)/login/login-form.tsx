"use client";

import { useState, type SubmitEvent } from "react";
import Link from "next/link";
import { useRouter,  useSearchParams } from "next/navigation";
import {
  Mail,
  CircleAlert,
  Check,
  ArrowRight,
  LoaderCircle,
} from "lucide-react";

import styles from "./login-form.module.css";
import { loginSchema } from "../../../lib/validation/login-schema";
import { useAuth } from "../../../providers/auth-provider";
import { ApiError } from "@platform/api-client";
import PasswordInput from "@/components/ui/password-input/password-input";
import FormField from "@/components/ui/form-field/form-field";

import { safeNextPath } from "../../../lib/auth/next-path";
import { identityApi } from "../../../lib/auth/api";

type LoginPayload = {
  email: string;
  password: string;
};

export default function LoginForm() {
  const router = useRouter();
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");

  const { login } = useAuth();
  const searchParams = useSearchParams();

  const emailVerified = searchParams.get("verified") === "true";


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

      {emailVerified && (
      <div className={styles.successMessage}>
        <Check className={styles.messageIcon} />
        <span>
          Your email has been verified! You can now log in.
        </span>
      </div>
      )}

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

              <FormField
              id="identifier"
              name="identifier"
              label="Email"
              type="email"
              placeholder="Enter your email"
              autoComplete="username"
              icon={Mail}
              required
            />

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
