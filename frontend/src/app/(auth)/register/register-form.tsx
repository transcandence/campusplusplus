"use client";

import { useEffect, useState, type SubmitEvent } from "react";
import Link from "next/link";
import {
  UserRound,
  Mail,
  Phone,
  UsersRound,
  CircleAlert,
  CheckCircle2,
  ArrowRight,
  LoaderCircle,
} from "lucide-react";

import { identityApi } from "../../../lib/auth/api";
import styles from "./register-form.module.css";
import { registerSchema } from "../../../lib/validation/register-schema";
import PasswordInput from "@/components/ui/password-input/password-input";
import FormField from "@/components/ui/form-field/form-field";
import Select from "@/components/ui/select/select";
import { getApiErrorMessage } from "@/lib/utils/problem-details";

const RESEND_COOLDOWN_SECONDS = 60;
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
  userType: "student";
  email: string;
  phone?: string;
  gender?: "male" | "female";
  subtypeAttributes?: {
    affiliation: Affiliation;
  };
};

export default function RegisterForm() {

  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");
  const [registeredEmail, setRegisteredEmail] = useState("");
  const [resending, setResending] = useState(false);
  const [resendMessage, setResendMessage] = useState("");
  const [resendError, setResendError] = useState("");
  const [cooldown, setCooldown] = useState(0);

  useEffect(() => {
    if (cooldown <= 0) {
      return;
    }

    const timer = setTimeout(() => setCooldown(cooldown - 1), 1000);

    return () => clearTimeout(timer);
  }, [cooldown]);

  async function handleResendVerification() {
   if (!registeredEmail || resending || cooldown > 0) {
      return;
    }

    setResending(true);
    setResendMessage("");
    setResendError("");

    try {
      await identityApi.resendVerification(registeredEmail);

      setResendMessage("Request received. If your account still needs verification, check your inbox and spam folder.");
      setCooldown(RESEND_COOLDOWN_SECONDS);
    } catch (err) {
      setResendError(getApiErrorMessage(err, "Could not resend the verification email. Please try again."));
    } finally {
      setResending(false);
    }
  }

  async function handleSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();

    setError("");
    setSuccess("");
    setRegisteredEmail("");
    setResendMessage("");
    setResendError("");

    const form = event.currentTarget;
    const formData = new FormData(form);
    const values = {
        ...Object.fromEntries(formData.entries()),
        userType: "student" as const,
    };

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
      userType: "student",
    };

    if (data.phone) {
      payload.phone = data.phone;
    }

    if (data.gender) {
      payload.gender = data.gender;
    }

    if (data.affiliation) {
      payload.subtypeAttributes = {
        affiliation: data.affiliation,
      };
    }

    try {
      setLoading(true);

      await identityApi.register(payload);
      setRegisteredEmail(data.email);
      setCooldown(RESEND_COOLDOWN_SECONDS);
      setSuccess(
      "Registration successful! Please check your email and follow the verification link to activate your account. If you don't receive the email, click the button below to send another verification link."
      );
      // setSuccess("Registration successful! Please check your email and follow the verification link to activate your account.");
      form.reset();
    }
    catch (err) {
    setError(getApiErrorMessage( err,"Registration failed. Please try again."));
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

          {registeredEmail && (
          <div className={styles.resendSection}>
            <button
              type="button"
              onClick={handleResendVerification}
              disabled={resending || cooldown > 0}
              className={styles.submitButton}
            >
              {resending ? (
                <>
                  <LoaderCircle className={styles.spinner} />
                  <span>Sending...</span>
                </>
              ) : (
                 <span>
                  {cooldown > 0
                    ? `Resend available in ${cooldown}s`
                    : "Resend verification email"}
                  </span>
              )}
            </button>

            {resendMessage && (
              <div className={`${styles.successMessage} ${styles.resendFeedback}`}>
                <CheckCircle2 className={styles.messageIcon} />
                <span>{resendMessage}</span>
              </div>
            )}

            {resendError && (
              <div className={`${styles.errorMessage} ${styles.resendFeedback}`}>
                <CircleAlert className={styles.messageIcon} />
                <span>{resendError}</span>
              </div>
            )}
          </div>
          )}

              <FormField
                id="fullName"
                name="fullName"
                label="Full Name"
                type="text"
                placeholder="Enter your full name"
                autoComplete="name"
                icon={UserRound}
                required
              />

                <FormField
                  id="email"
                  name="email"
                  label="Email"
                  type="email"
                  placeholder="Enter your email"
                  autoComplete="email"
                  icon={Mail}
                  required
                />

                <FormField
                  id="phone"
                  name="phone"
                  label="Phone"
                  type="tel"
                  placeholder="Enter your phone number"
                  autoComplete="tel"
                  icon={Phone}
                />

        <div className={styles.formGroup}>
          <label className={styles.label} htmlFor="password">
            Password
          </label>

          <PasswordInput
            id="password"
            name="password"
            placeholder="Enter your password"
            minLength={8}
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
          minLength={8}
          />
        </div>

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
