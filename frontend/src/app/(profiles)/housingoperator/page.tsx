
"use client";

import { useState, useRef } from "react";
import { housingApi } from "@/lib/auth/api";

import { type HousingUserLookup, type Stay } from "@platform/api-client";
import { getApiErrorMessage } from "@/lib/utils/problem-details";
import styles from "./page.module.css";
import { useAuthRedirect } from "@/hooks/use-auth-redirect";
import AccessDenied from "@/components/auth/access-denied/access-denied";


export default function HousingOperatorPage() {
  const [email, setEmail] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [student, setStudent] = useState<HousingUserLookup | null>(null);
  const [stay, setStay] = useState<Stay | null>(null);
  const [actionLoading, setActionLoading] = useState(false);
  const [stayError, setStayError] = useState("");
  const [stayLoading, setStayLoading] = useState(false);
  const [actionError, setActionError] = useState("");
  const [successMessage, setSuccessMessage] = useState("");
  const searchRequestId = useRef(0);

  const { shouldWait , isUnauthorized} = useAuthRedirect({
  requiredWorkerRole: "housing_operator",
  whenUnauthenticated: "/login?returnTo=%2Fhousingoperator",
  });

  const displayedStudent = student;
  const displayedStay = stay;

  function resetStudentData() {
    setSuccessMessage("");
    setStudent(null);
    setStay(null);
    setError("");
    setStayError("");
    setActionError("");
    setStayLoading(false);
    setLoading(false);
   }

  async function findStudent() {
    resetStudentData();

    const requestId = ++searchRequestId.current;
    
    if (!email.trim()) {
      setError("Please enter a student email.");
      return;
    }

    try {
      setLoading(true);

      const user = await housingApi.lookupHousingUser({
        email: email.trim(),
      });

       if (requestId !== searchRequestId.current) {
        return;
      }

      if (user.role !== "student") {
        setError("This user is not a student.");
        return;
      }

      if (user.status !== "active") {
        setError("This student is not active.");
        return;
      }
       setStudent(user);


      try {
        setStayLoading(true);

        const stays = await housingApi.listStays({
            studentId: user.id,
        });

        if (requestId !== searchRequestId.current) {
          return;
        }

        const currentStay = stays.find(
            (item) => item.status === "planned" || item.status === "active",
        );

        setStay(currentStay ?? null);
        } 
        catch (error) {
        if (requestId === searchRequestId.current)
        { 
          setStayError(getApiErrorMessage(error, "Could not retrieve the student's stay."),);
        }
        } 
        finally {
        if (requestId === searchRequestId.current) {
          setStayLoading(false);
        }
      }

      } 
      catch (error) {
        if (requestId === searchRequestId.current) {
        setError(getApiErrorMessage(error,
            "Student not found. Please check the email.",
          ),
        );
      }
      } 
      finally {
        if (requestId === searchRequestId.current) {
        setLoading(false);
      }
    }
  }

  async function handleStayAction() {
    if (!stay) 
        return;

    setActionError("");
    setSuccessMessage("");

    try {
      setActionLoading(true);

      const updatedStay =
        stay.status === "planned"
          ? await housingApi.checkInStay(stay.id)
          : await housingApi.checkOutStay(stay.id);

      setStay(updatedStay);
    } catch (error) {
      setActionError(getApiErrorMessage(error, "Could not update the stay."));
    } finally {
      setActionLoading(false);
    }
  }

    if (shouldWait) {
        return null;
    }

    if (isUnauthorized) {
      return <AccessDenied />;
    }

  return (
    <section className={styles.layout}>
      <main className={styles.page}>
        <div className={styles.container}>
          <h1 className={styles.title}>Housing Operator</h1>

          <p className={styles.description}>
            Find a student and manage their stay.
          </p>

          {successMessage && (
            <p className={styles.success} role="status">
                {successMessage}
            </p>    
            )}

          <section className={styles.card}>
            <h2 className={styles.sectionTitle}>Find a student</h2>

            <label className={styles.fieldLabel} htmlFor="student-email">
              Student email
            </label>

            <input
              className={styles.input}
              id="student-email"
              type="email"
              placeholder="Enter the student's email"
              value={email}
              onChange={(event) => setEmail(event.target.value)}
            />

            <button
              className={styles.button}
              type="button"
              onClick={findStudent}
              disabled={loading || actionLoading}
            >
              {loading ? "Searching..." : "Find student"}
            </button>

            {error && (
              <p className={styles.error} role="alert">
                {error}
              </p>
            )}
          </section>

          <section className={styles.card}>
            <h2 className={styles.sectionTitle}>Student information</h2>

            <div className={styles.infoRow}>
              <span className={styles.fieldLabel}>First name</span>
              <strong>{displayedStudent?.firstName || "—"}</strong>
            </div>

            <div className={styles.infoRow}>
              <span className={styles.fieldLabel}>Last name</span>
              <strong>{displayedStudent?.lastName || "—"}</strong>
            </div>

             <div className={styles.infoRow}>
            <span className={styles.fieldLabel}>Email</span>
                <strong>{displayedStudent?.email || "—"}</strong>
            </div>

            <div className={styles.infoRow}>
              <span className={styles.fieldLabel}>Gender</span>
              <strong>{displayedStudent?.gender || "—"}</strong>
            </div>

            <div className={styles.infoRow}>
            <span className={styles.fieldLabel}>Status</span>
            <strong>{displayedStudent?.status || "—"}</strong>
            </div>
          </section>

          <section className={styles.card}>
            <h2 className={styles.sectionTitle}>Stay information</h2>

            {stayError && (
            <p className={styles.error} role="alert">
                {stayError}
            </p>
            )}

            {stayLoading && (
            <p className={styles.description}>
            Loading stay information...
            </p>
            )}

            {!stayLoading && student && !stay && !stayError && (
            <p className={styles.noStay} role="status">
                No planned or active stay was found for this student.
            </p>
            )}
                <div className={styles.infoRow}>
                <span className={styles.fieldLabel}>Start date</span>
                <strong>{displayedStay?.startDate || "—"}</strong>
                </div>

                <div className={styles.infoRow}>
                <span className={styles.fieldLabel}>End date</span>
                <strong>{displayedStay?.endDate || "—"}</strong>
                </div>

                <div className={styles.infoRow}>
                <span className={styles.fieldLabel}>Status</span>
                <strong>{displayedStay?.status || "—"}</strong>
                </div>

                <div className={styles.infoRow}>
                <span className={styles.fieldLabel}>Created at</span>
                <strong>{displayedStay?.createdAt || "—"}</strong>
                </div>

                <div className={styles.infoRow}>
                    <span className={styles.fieldLabel}>Checked in at</span>
                    <strong>{stay?.checkedInAt || "—"}</strong>
                </div>

                <div className={styles.infoRow}>
                    <span className={styles.fieldLabel}>Checked out at</span>
                    <strong>{stay?.checkedOutAt || "—"}</strong>
                </div>

                {stay?.status === "planned" && (
                <button
                    className={styles.button}
                    type="button"
                    onClick={handleStayAction}
                    disabled={actionLoading}
                >
                    {actionLoading ? "Checking in..." : "Check in"}
                </button>
                )}

                {stay?.status === "active" && (
                <button
                    className={styles.button}
                    type="button"
                    onClick={handleStayAction}
                    disabled={actionLoading}
                >
                    {actionLoading ? "Checking out..." : "Check out"}
                </button>
                )}
            
                 {actionError && (
                <p className={styles.error} role="alert">
                    {actionError}
                </p>
                )}                      
        </section>
        </div>
      </main>
    </section>
  );
}
