"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";

import AuthHeader from "@/components/auth/login-header/auth-header";
import AuthFooter from "@/components/auth/page-footer/auth-footer";
import { useAuth } from "@/providers/auth-provider";

import styles from "./page.module.css";

export default function AccommodationPage() {
  const router = useRouter();
  const { isAuthenticated, isLoading } = useAuth();

  useEffect(() => {
    if (!isLoading && !isAuthenticated) {
      router.replace("/login");
    }
  }, [isLoading, isAuthenticated, router]);

  if (isLoading) {
    return <p className={styles.message}>Loading...</p>;
  }

  if (!isAuthenticated) return null;

  // Temporary frontend data
  const stay = {
    status: "Active",
    dormUnitId: "DORM-A-204",
    startDate: "2026-09-01",
    endDate: "2027-06-30",
  };

  return (
    <>
      <AuthHeader variant="solid" />

      <main className={styles.container}>
        <div className={styles.header}>
          <h1>My Accommodation</h1>
          <p>Here are the details of your current stay.</p>
        </div>

        <section className={styles.card}>
          <div className={styles.cardHeader}>
            <h2>Accommodation Details</h2>
            <span className={styles.status}>{stay.status}</span>
          </div>

          <div className={styles.details}>
            <div>
              <span>Unit ID</span>
              <strong>{stay.dormUnitId}</strong>
            </div>

            <div>
              <span>Start Date</span>
              <strong>{stay.startDate}</strong>
            </div>

            <div>
              <span>End Date</span>
              <strong>{stay.endDate}</strong>
            </div>
          </div>
        </section>
      </main>

      <AuthFooter />
    </>
  );
}
