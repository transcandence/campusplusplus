
"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { Plus, CircleAlert } from "lucide-react";

import AuthHeader from "@/components/auth/login-header/auth-header";
import AuthFooter from "@/components/auth/page-footer/auth-footer";
import { useAuthRedirect } from "@/hooks/use-auth-redirect";
import { housingApi } from "@/lib/auth/api";
import { ApiError } from "@platform/api-client";
import { useAuth } from "@/providers/auth-provider";
import { useRouter } from "next/navigation";


import styles from "./page.module.css";

type CleaningRequest = Awaited<ReturnType<typeof housingApi.listMyCleaningRequests>>[number];


export default function CleaningRequestsPage() {
 
    const { user, isLoading } = useAuth();
    const [requests, setRequests] = useState<CleaningRequest[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState("");
    const router = useRouter();

    const { shouldWait } = useAuthRedirect({
        whenUnauthenticated: "/login",
    });
    
    useEffect(() => {
    if (shouldWait || isLoading || !user || user.role !== "student") 
        return;

    let cancelled = false;

    async function fetchRequests() {
        try {
        const data = await housingApi.listMyCleaningRequests();

        if (!cancelled) {
            setRequests(data);
        }
        } catch(error) {
            if (!cancelled) {   
                if (error instanceof ApiError) {
                    switch (error.status) {
                        case 401:
                            setError("Your session has expired. Please log in again.");
                            break;

                        case 403:
                            setError("You don't have permission to view these requests.");
                            break;

                        default:
                            setError("Unable to load your cleaning requests. Please try again.");
             }
            } 
            else {
            setError("Unable to connect to the server. Please try again.");
            }
        }
        }
         finally {
        if (!cancelled) {
            setLoading(false);
        }
        }
    }

    fetchRequests();

    return () => {
        cancelled = true;
    };
    }, [shouldWait, isLoading, user]);

    if (shouldWait || isLoading) 
    {
        return <p className={styles.message}>Loading...</p>;
    }

    if (!user) {
        return null;
    }

    if (user.role !== "student") {
    return (
        <main className={styles.container}>
        <section className={styles.emptyState}>
            <h1>Access Denied</h1>
            <p>Only students can view their cleaning requests.</p>
            <button
            type="button"
            className={styles.emptyButton}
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
        {error && (
            <div className={styles.errorMessage}>
            <CircleAlert size={20} />
                <p>{error}</p>
            </div>
        )}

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

        {!error && ( requests.length === 0 ? (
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
        ) 
        : (
          <section className={styles.requests}>
            {requests.map((request) => (
                <article key={request.id} className={styles.card}>
                <div className={styles.cardHeader}>
                    <h2>Cleaning Service</h2>
                    <span className={`${styles.status} ${styles[request.status]}`}>
                        {request.status}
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
                </div>
                </article>
            ))}
          </section>
        ))}
      </main>

      <AuthFooter />
    </>
  );
}
