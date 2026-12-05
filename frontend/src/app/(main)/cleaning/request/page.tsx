
"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";

import AuthHeader from "@/components/auth/login-header/auth-header";
import AuthFooter from "@/components/auth/page-footer/auth-footer";
import { useAuth } from "@/providers/auth-provider";

import styles from "./page.module.css";

type CleaningSlot = "morning" | "afternoon";

export default function CleaningRequestPage() {
  const [slot, setSlot] = useState<CleaningSlot>("morning");

  const router = useRouter();
  const { isAuthenticated, isLoading } = useAuth();

  useEffect(() => {
    if (!isLoading && !isAuthenticated) {
      router.replace("/login");
    }
  }, [isLoading, isAuthenticated, router]);

  if (isLoading) {
    return <main className={styles.container}>Loading...</main>;
  }

  if (!isAuthenticated) {
    return null;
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
          <h2>Select a cleaning slot</h2>

          <div className={styles.slots}>
            <button
              type="button"
              className={`${styles.slot} ${
                slot === "morning" ? styles.selected : ""
              }`}
              onClick={() => setSlot("morning")}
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
            >
              <span>Afternoon</span>
              <small>Afternoon cleaning slot</small>
            </button>
          </div>

          <button type="button" className={styles.submitButton}>
            Submit Request
          </button>
        </section>
      </main>

      <AuthFooter />
    </>
  );
}
