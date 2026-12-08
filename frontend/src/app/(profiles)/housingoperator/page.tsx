
"use client";

import { useState } from "react";
import { housingApi } from "@/lib/auth/api";

import { type HousingUserLookup, type Stay } from "@platform/api-client";
import { getApiErrorMessage } from "@/lib/utils/problem-details";
import AuthHeader from "@/components/auth/login-header/auth-header";
import AuthFooter from "@/components/auth/page-footer/auth-footer";
import styles from "./page.module.css";

const MOCK_STAY = {
  startDate: "2026-12-10",
  endDate: "2027-06-10",
  createdAt: "2026-12-01T10:00:00Z",
  status: "planned",
};

const MOCK_STUDENT = {
  email: "sara.benali@campus.ma",
  firstName: "Sara",
  lastName: "Benali",
  gender: "female",
  role: "student",
  status: "active",
};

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

  let displayedStudent = MOCK_STUDENT;
  let displayedStay: Stay | null | typeof MOCK_STAY = MOCK_STAY;

  if (student) {
    displayedStudent = student;
    displayedStay = stay;
  }

  function resetStudentData() {
    setStudent(null);
    setStay(null);
    setActionError("");
    setStayError("");
    setActionError("");
  }

  async function findStudent() {
    resetStudentData();
    
    if (!email.trim()) {
      setError("Please enter a student email.");
      return;
    }

    try {
      setLoading(true);

      const user = await housingApi.lookupHousingUser({
        email: email.trim(),
      });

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

        const currentStay = stays.find(
            (item) => item.status === "planned" || item.status === "active",
        );

        setStay(currentStay ?? null);
        } 
        catch (error) {
        setActionError(
            getApiErrorMessage(error, "Could not retrieve the student's stay."),
        );
        } finally {
        setStayLoading(false);
    }

    } 
    catch (error) {
      setError(getApiErrorMessage(error,
          "Student not found. Please check the email.",
        ),
      );
    } finally {
      setLoading(false);
    }
  }

  async function handleStayAction() {
    if (!stay) return;

    setError("");

    try {
      setActionLoading(true);

      const updatedStay =
        stay.status === "planned"
          ? await housingApi.checkInStay(stay.id)
          : await housingApi.checkOutStay(stay.id);

      setStay(updatedStay);
    } catch (error) {
      setError(getApiErrorMessage(error, "Could not update the stay."));
    } finally {
      setActionLoading(false);
    }
  }

  return (
    <section className={styles.layout}>
      <AuthHeader variant="solid" />

      <main className={styles.page}>
        <div className={styles.container}>
          <h1 className={styles.title}>Housing Operator</h1>

          <p className={styles.description}>
            Find a student and manage their stay.
          </p>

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
              <strong>{displayedStudent.firstName}</strong>
            </div>

            <div className={styles.infoRow}>
              <span className={styles.fieldLabel}>Last name</span>
              <strong>{displayedStudent.lastName}</strong>
            </div>

            <div className={styles.infoRow}>
              <span className={styles.fieldLabel}>Gender</span>
              <strong>{displayedStudent.gender}</strong>
            </div>
          </section>

          <section className={styles.card}>
            <h2 className={styles.sectionTitle}>Stay information</h2>

            {stayError ? (
            <p className={styles.error} role="alert">
                {stayError}
            </p>
            ) : actionError ? (
            <p className={styles.error} role="alert">
                {actionError}
            </p>
            ) : stayLoading ? (
            <p className={styles.description}>
                Loading stay information...
                </p>
            ): displayedStay ? (
            <>
                <div className={styles.infoRow}>
                <span className={styles.fieldLabel}>Start date</span>
                <strong>{displayedStay.startDate}</strong>
                </div>

                <div className={styles.infoRow}>
                <span className={styles.fieldLabel}>End date</span>
                <strong>{displayedStay.endDate}</strong>
                </div>

                <div className={styles.infoRow}>
                <span className={styles.fieldLabel}>Status</span>
                <strong>{displayedStay.status}</strong>
                </div>

                <div className={styles.infoRow}>
                <span className={styles.fieldLabel}>Created at</span>
                <strong>{displayedStay.createdAt}</strong>
                </div>

                {stay?.checkedInAt && (
                <div className={styles.infoRow}>
                    <span className={styles.fieldLabel}>Checked in at</span>
                    <strong>{stay.checkedInAt}</strong>
                </div>
                )}

                {stay?.checkedOutAt && (
                <div className={styles.infoRow}>
                    <span className={styles.fieldLabel}>Checked out at</span>
                    <strong>{stay.checkedOutAt}</strong>
                </div>
                )}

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
            </>
            ) : (
            <p className={styles.description}>
                This student has no planned or active stay.
            </p>
            )}          
        </section>
        </div>
      </main>

      <AuthFooter />
    </section>
  );
}
