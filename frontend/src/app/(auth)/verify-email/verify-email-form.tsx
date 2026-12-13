"use client";

import { useEffect, useState,useRef, type SubmitEvent } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import {
  CircleAlert,
  CheckCircle2,
  ArrowRight,
  LoaderCircle,
} from "lucide-react";

import { identityApi } from "@/lib/auth/api";
import { ApiError } from "@platform/api-client";
import PasswordInput from "@/components/ui/password-input/password-input";
import styles from "./verify-email-form.module.css";

export default function VerifyEmailForm() {
  const [token, setToken] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState(false);
  const router = useRouter();
  const [isCheckingToken, setIsCheckingToken] = useState(true);
  const hasProcessedToken = useRef(false);

  useEffect(() => {
    if (hasProcessedToken.current) {
        return;
    }
    hasProcessedToken.current = true;
  const params = new URLSearchParams(window.location.hash.slice(1));
  const verificationToken = params.get("token");

  if (!verificationToken) {
        router.replace("/register");
        return;
    }

    setToken(verificationToken);

    window.history.replaceState(
        null,
        "",
        window.location.pathname + window.location.search,
    );

    setIsCheckingToken(false);
    }, [router]);

  async function handleSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();

    setError("");

    if (!token) {
      setError("Verification token is missing or invalid.");
      return;
    }

    const formData = new FormData(event.currentTarget);
    const password = String(formData.get("password") ?? "");

    try {
      setLoading(true);

      await identityApi.verifyEmail(token, password);
      setToken("");
        router.replace("/login?verified=true");
    } 
    catch (err) {
      if (err instanceof ApiError) {
        switch (err.code) {
          case "invalid_verification_token":
            setError(
              "This verification link is invalid, expired, or has already been used.",
            );
            break;

          case "invalid_verification_password":
            setError(
              "The password is incorrect. Please enter the password you used during registration.",
            );
            break;

          default:
            if (err.status === 429) {
              setError("Too many attempts. Please try again later.");
            } else {
              setError(
                err.message || "Email verification failed. Please try again.",
              );
            }
        }
      } else {
        setError("Unable to connect. Please try again.");
      }
    } finally {
      setLoading(false);
    }
  }

  if (isCheckingToken) {
    return null;
    }

  if (success) {
    return (
      <div className={styles.form}>
        <div className={styles.heading}>
          <CheckCircle2 className={styles.successIcon} />
          <h1 className={styles.title}>Email verified!</h1>
          <p className={styles.subtitle}>
            Your account is now active. You can log in to Campus++.
          </p>
        </div>

        <Link href="/login" className={styles.submitButton}>
          <span>Go to login</span>
          <ArrowRight className={styles.submitArrow} />
        </Link>
      </div>
    );
  }

  return (
    <form onSubmit={handleSubmit} className={styles.form}>
      <div className={styles.heading}>
        <h1 className={styles.title}>Verify your email</h1>
        <p className={styles.subtitle}>
          Enter the password you used during registration to activate your
          account.
        </p>
      </div>

      <fieldset disabled={loading} className={styles.fields}>
        {error && (
          <div className={styles.errorMessage}>
            <CircleAlert className={styles.messageIcon} />
            <span>{error}</span>
          </div>
        )}

        <div className={styles.formGroup}>
          <label className={styles.label} htmlFor="password">
            Registration password
          </label>

          <PasswordInput
            id="password"
            name="password"
            placeholder="Enter your registration password"
            minLength={8}
            autoComplete="current-password"
          />
        </div>

        <button
          type="submit"
          disabled={loading || !token}
          className={`${styles.submitButton} ${
            loading ? styles.submitButtonLoading : ""
          }`}
        >
          {loading ? (
            <>
              <LoaderCircle className={styles.spinner} />
              <span>Verifying...</span>
            </>
          ) : (
            <>
              <span>Verify email</span>
              <ArrowRight className={styles.submitArrow} />
            </>
          )}
        </button>

        <p className={styles.loginPrompt}>
          Already verified?{" "}
          <Link href="/login" className={styles.loginLink}>
            Log in
          </Link>
        </p>
      </fieldset>
    </form>
  );
}