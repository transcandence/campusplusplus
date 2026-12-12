
"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { CheckCircle2, LoaderCircle, ArrowRight } from "lucide-react";

import AuthHeader from "@/components/auth/login-header/auth-header";
import AuthFooter from "@/components/auth/page-footer/auth-footer";
import { useAuthRedirect } from "@/hooks/use-auth-redirect";

import { housingApi } from "@/lib/auth/api";
import { ApiError } from "@platform/api-client";
import { useAuth } from "@/providers/auth-provider";


import styles from "./page.module.css";

type CleaningSlot = "morning" | "afternoon";

export default function CleaningRequestPage() {
    
    
  const { user, isLoading } = useAuth();
  const [slot, setSlot] = useState<CleaningSlot>("morning");
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [isSubmitted, setIsSubmitted] = useState(false);
  const [error, setError] = useState("");

  const router = useRouter();

  const { shouldWait } = useAuthRedirect({
        whenUnauthenticated: "/login",
    });

  async function handleSubmit() {
    if (isSubmitting) 
        return
    setIsSubmitting(true);
    setError("");

    try {
      await housingApi.createCleaningRequest({ slot });

      setIsSubmitted(true);
      
    }catch (err) {
        if (err instanceof ApiError) {
        switch (err.status) {
            case 401:
                setError("Your session has expired. Please log in again.");
                break;

            case 403:
                setError("You don't have permission to submit this request.");
                break;

            case 409:
                if (err.code === "cleaning_too_soon") {
                    setError(
                        "This unit was cleaned less than 7 days ago. It becomes bookable again 7 days after its last cleaning."
                    );
                } else if (err.code === "cleaning_already_requested") {
                    setError("This unit already has a live cleaning request.");
                } else {
                    setError(
                        "You already have a cleaning request for your unit this week, or your stay doesn't allow a new booking."
                    );
                }
                break;

            case 422: {
                 const validationCode = err.validationErrors?.[0]?.code;
                 if (validationCode === "outside_booking_window") {
                     setError("Cleaning requests are only accepted between 20:00 and 23:59.");
                 } else if (validationCode === "sunday_no_living") {
                     setError("Living units cannot be booked on Sunday (common areas only).");
                 } else if (validationCode === "not_tomorrow") {
                     setError("The cleaning must be booked for tomorrow.");
                 } else {
                     setError("You need an active stay to book a cleaning request. Please contact the administration.");
                 }
                 break;
            }
            default:
                setError("Unable to submit your cleaning request. Please try again.");
                break;
        }
        } else {
        setError("Unable to connect to the server. Please try again.");
        }
    }
    finally {
      setIsSubmitting(false);
    }
  }

    if (shouldWait || isLoading) {
        return <main className={styles.container}>Loading...</main>;
    }
  
    if (!user) {
            return null;
    }

    if (user.role !== "student") {
    return (
        <main className={styles.container}>
        <section className={styles.card}>
            <h1>Access Denied</h1>
            <p>Only students can submit cleaning requests.</p>

            <button
            type="button"
            className={styles.submitButton}
            onClick={() => {
                if (user.role === "worker") {
                switch (user.workerRole) {
                    case "housing_manager":
                        router.push("/housingmanager");
                    break;
                    case "housing_operator":
                        router.push("/housingoperator");
                    break;
                    case "housekeeper_supervisor":
                        router.push("/housekeepersupervisor");
                    break;
                    case "housekeeper_operator":
                        router.push("/housekeeper");
                    break;
                    default:
                    router.push("/login");
                }
                } else {
                router.push("/login");
                }
            }}
            >
            Back to Your Dashboard
            </button>
        </section>
        </main>
    );
    }

  return (
    <>
      <AuthHeader variant="solid" />

      <main className={styles.container}>
        <div className={styles.header}>
          <h1>Request Cleaning</h1>
          <p>Choose your preferred cleaning time for tomorrow.</p>
        </div>

        <section className={styles.card}>
          {isSubmitted ? (
            <div className={styles.successState}>
              <CheckCircle2 size={48} />

              <h2>Request Submitted!</h2>

              <p>
                Your cleaning request has been successfully submitted.
                You can now view its status in your cleaning requests.
              </p>

              <button
                type="button"
                className={styles.submitButton}
                onClick={() => router.push("/cleaning/requests")}
              >
                View My Requests
                <ArrowRight size={18} />
              </button>
            </div>
          ) : (
            <>
              <h2>Select a cleaning slot</h2>

              <div className={styles.slots}>
                <button
                  type="button"
                  className={`${styles.slot} ${
                    slot === "morning" ? styles.selected : ""
                  }`}
                  onClick={() => setSlot("morning")}
                  disabled={isSubmitting}
                >
                  <span>Morning</span>
                  <small>Morning cleaning slot</small>
                </button>

                <button
                  type="button"
                  className={`${styles.slot} ${
                    slot === "afternoon" ? styles.selected : ""
                  }`}
                  onClick={() => setSlot("afternoon")}
                  disabled={isSubmitting}
                >
                  <span>Afternoon</span>
                  <small>Afternoon cleaning slot</small>
                </button>
              </div>

              {error && (
                <p role="alert" className={styles.error}>
                  {error}
                </p>
              )}

              <button
                type="button"
                className={styles.submitButton}
                onClick={handleSubmit}
                disabled={isSubmitting}
              >
                {isSubmitting ? (
                  <>
                    <LoaderCircle size={18} className={styles.spinner} />
                    Submitting...
                  </>
                ) : (
                  "Submit Request"
                )}
              </button>
            </>
          )}
        </section>
      </main>

      <AuthFooter />
    </>
  );
}
