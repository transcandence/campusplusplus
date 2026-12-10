"use client";

import { useState } from "react";

import { housingApi } from "@/lib/auth/api";
import type { HousingUserLookup, Residence } from "@platform/api-client";
import { useAuthRedirect } from "@/hooks/use-auth-redirect";
import AuthHeader from "@/components/auth/login-header/auth-header";
import AuthFooter from "@/components/auth/page-footer/auth-footer";
import { getApiErrorMessage } from "@/lib/utils/problem-details";

import styles from "./page.module.css";

export default function HousekeeperSupervisorPage() {
  const { shouldWait } = useAuthRedirect({
    whenUnauthenticated: "/login?returnTo=%2Fhousekeepersupervisor",
    requiredWorkerRole: "housekeeper_supervisor",
    whenUnauthorized: "/",
  });

  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [email, setEmail] = useState("");

  const [housekeeper, setHousekeeper] = useState<HousingUserLookup | null>(null);
  const [residences, setResidences] = useState<Residence[]>([]);
  const [selectedResidence, setSelectedResidence] = useState<Residence | null>(null);

  if (shouldWait) {
    return <p>Checking access permission...</p>;
  }

  async function findHousekeeper() {
    setError("");
    setHousekeeper(null);
    setResidences([]);
    setSelectedResidence(null);

    if (!email.trim()) {
      setError("Please enter a housekeeper email.");
      return;
    }

    try {
      setLoading(true);

      const user = await housingApi.lookupHousingUser({
        email: email.trim(),
      });

      if (user.role !== "worker") {
        setError("This user is not a worker.");
        return;
      }

      if (user.workerRole !== "housekeeper_operator") {
        setError("This user is not a housekeeper operator.");
        return;
      }

      if (user.status !== "active") {
        setError("This housekeeper is not active.");
        return;
      }

      setHousekeeper(user);

      try {
        const data = await housingApi.listResidences();

        setResidences(data);

        if (data.length === 0) {
          setError("No residences are currently available.");
        }
      } catch (residenceError) {
        setError(
          getApiErrorMessage(
            residenceError,
            "Housekeeper found, but failed to load residences.",
          ),
        );
      }
    } catch (error) {
      setError(
        getApiErrorMessage(
          error,
          "Housekeeper not found. Please check the email.",
        ),
      );
    } finally {
      setLoading(false);
    }
  }

  return (
    <section className={styles.layout}>
      <div className={styles.navbar}>
        <AuthHeader variant="solid" />
      </div>

      <main className={styles.page}>
        <div className={styles.container}>
          <header className={styles.header}>
            <h1 className={styles.title}>Housekeeper Management</h1>

            <p className={styles.description}>
              Find a housekeeper, select a residence, and manage their shifts.
            </p>
          </header>

          <section className={styles.card}>
            <h2 className={styles.sectionTitle}>
              1. Find a housekeeper
            </h2>

            <label
              className={styles.fieldLabel}
              htmlFor="housekeeper-email"
            >
              Housekeeper email
            </label>

            <input
              className={styles.input}
              id="housekeeper-email"
              type="email"
              placeholder="Enter the housekeeper's email"
              value={email}
              onChange={(event) => setEmail(event.target.value)}
              disabled={loading}
            />

            <div className={styles.actionRow}>
              <button
                className={styles.button}
                type="button"
                onClick={findHousekeeper}
                disabled={loading}
              >
                {loading ? "Searching..." : "Find housekeeper"}
              </button>

              {error && (
                <div
                  className={`${styles.message} ${styles.error}`}
                  role="alert"
                >
                  {error}
                </div>
              )}
            </div>

            {housekeeper && (
              <div className={styles.housekeeperDetails}>
                <h3>Housekeeper found</h3>

                <p className={styles.description}>
                  Name:{" "}
                  <strong>
                    {housekeeper.firstName} {housekeeper.lastName}
                  </strong>
                </p>

                <p className={styles.description}>
                  Email: <strong>{housekeeper.email}</strong>
                </p>

                <p className={styles.description}>
                  Status: <strong>{housekeeper.status}</strong>
                </p>

                <p className={styles.description}>
                  Campus ID: <strong>{housekeeper.campusId}</strong>
                </p>
              </div>
            )}
          </section>

          {housekeeper && (
            <section className={styles.card}>
              <h2 className={styles.sectionTitle}>
                2. Select a residence
              </h2>

              <p className={styles.description}>
                Choose the residence where you want to manage shifts for this
                housekeeper.
              </p>

              {residences.length === 0 ? (
                <p className={styles.description}>
                  No residences to display.
                </p>
              ) : (
                <div className={styles.actionRow}>
                  {residences.map((residence) => (
                    <button
                      key={residence.id}
                      type="button"
                      className={`${styles.button} ${
                        selectedResidence?.id === residence.id
                          ? styles.selected
                          : ""
                      }`}
                      onClick={() => setSelectedResidence(residence)}
                    >
                      {residence.name}
                    </button>
                  ))}
                </div>
              )}

              {selectedResidence && (
                <p className={styles.description}>
                  Selected residence:{" "}
                  <strong>{selectedResidence.name}</strong>
                </p>
              )}
            </section>
          )}
        </div>
      </main>

      <AuthFooter />
    </section>
  );
}
