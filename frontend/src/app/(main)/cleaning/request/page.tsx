
"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { CheckCircle2, LoaderCircle, ArrowRight } from "lucide-react";

import { useAuthRedirect } from "@/hooks/use-auth-redirect";

import { housingApi } from "@/lib/auth/api";
import { ApiError } from "@platform/api-client";
import { useAuth } from "@/providers/auth-provider";
import { getApiErrorMessage } from "@/lib/utils/problem-details";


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
      
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        switch (err.code) {
          case "cleaning_too_soon":
            setError(
              "This unit was cleaned less than 7 days ago. It becomes bookable again 7 days after its last cleaning.",
            );
            break;

          case "cleaning_already_requested":
            setError("This unit already has a live cleaning request.");
            break;

          default:
            setError(
              getApiErrorMessage(
                err,
                "You already have a cleaning request for your unit this week, or your stay doesn't allow a new booking.",
              ),
            );
        }
      } else if (err instanceof ApiError && err.status === 422) {
        const validationCode = err.validationErrors?.[0]?.code;

        switch (validationCode) {
          case "outside_booking_window":
            setError(
              "Cleaning requests are only accepted between 20:00 and 23:59.",
            );
            break;

          case "sunday_no_living":
            setError(
              "Living units cannot be booked on Sunday (common areas only).",
            );
            break;

          case "not_tomorrow":
            setError("The cleaning must be booked for tomorrow.");
            break;

          default:
            setError(
              getApiErrorMessage(
                err,
                "You need an active stay to book a cleaning request. Please contact the administration.",
              ),
            );
        }
      } else {
        setError(
          getApiErrorMessage(
            err,
            "Unable to submit your cleaning request. Please try again.",
          ),
        );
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
             <ArrowRight size={30} />
             <span>Back to Your Dashboard</span>
            </button>
        </section>
        </main>
    );
    }

  return (
    <>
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
    </>
  );
}
