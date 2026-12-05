
"use client";

import Link from "next/link";
import { Plus } from "lucide-react";

import AuthHeader from "@/components/auth/login-header/auth-header";
import AuthFooter from "@/components/auth/page-footer/auth-footer";
import { useAuthRedirect } from "@/hooks/use-auth-redirect";

import styles from "./page.module.css";

type CleaningRequestStatus =
  | "pending"
  | "scheduled"
  | "completed"
  | "cancelled";

type CleaningRequest = {
  id: number;
  scheduledDate: string;
  slot: "morning" | "afternoon";
  dormUnitId: string;
  status: CleaningRequestStatus;
};

// Temporary frontend data — no API calls.
const requests: CleaningRequest[] = [
  {
    id: 1,
    scheduledDate: "2026-12-08",
    slot: "morning",
    dormUnitId: "DORM-A-204",
    status: "scheduled",
  },
  {
    id: 2,
    scheduledDate: "2026-12-01",
    slot: "afternoon",
    dormUnitId: "DORM-A-204",
    status: "completed",
  },
  {
    id: 3,
    scheduledDate: "2026-12-15",
    slot: "morning",
    dormUnitId: "DORM-A-204",
    status: "pending",
  },
];

const statusLabels: Record<CleaningRequestStatus, string> = {
  pending: "Pending",
  scheduled: "Scheduled",
  completed: "Completed",
  cancelled: "Cancelled",
};

export default function CleaningRequestsPage() {
 
    const { shouldWait } = useAuthRedirect({
        whenUnauthenticated: "/login",
    });

    if (shouldWait) 
    {
        return <p className={styles.message}>Loading...</p>;
    }

  return (
    <>
      <AuthHeader variant="solid" />

      <main className={styles.container}>
        <div className={styles.header}>
          <div>
            <h1>My Cleaning Requests</h1>
            <p>View and track your cleaning bookings.</p>
          </div>

          <Link href="/cleaning/request" className={styles.newRequestButton}>
            <Plus size={18} />
            Book a Cleaning
          </Link>
        </div>

        {requests.length === 0 ? (
          <section className={styles.emptyState}>
            <h2>No cleaning requests yet</h2>
            <p>
              You haven't booked a cleaning shift. Create your first request
              to get started.
            </p>
            <Link href="/cleaning/request" className={styles.emptyButton}>
              Book a Cleaning
            </Link>
          </section>
        ) : (
          <section className={styles.requests}>
            {requests.map((request) => (
              <article key={request.id} className={styles.card}>
                <div className={styles.cardHeader}>
                  <div>
                    <span className={styles.requestNumber}>
                      Request #{request.id}
                    </span>
                    <h2>Cleaning Service</h2>
                  </div>

                  <span
                    className={`${styles.status} ${styles[request.status]}`}
                  >
                    {statusLabels[request.status]}
                  </span>
                </div>

                <div className={styles.details}>
                  <div className={styles.detail}>
                    <span>Scheduled date</span>
                    <strong>{request.scheduledDate}</strong>
                  </div>

                  <div className={styles.detail}>
                    <span>Time slot</span>
                    <strong>
                      {request.slot === "morning" ? "Morning" : "Afternoon"}
                    </strong>
                  </div>

                  <div className={styles.detail}>
                    <span>Dorm unit</span>
                    <strong>{request.dormUnitId}</strong>
                  </div>
                </div>
              </article>
            ))}
          </section>
        )}
      </main>

      <AuthFooter />
    </>
  );
}
