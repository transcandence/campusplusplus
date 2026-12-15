
"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import {
  Monitor,
  Smartphone,
  LogOut,
  RefreshCw,
  CircleAlert,
} from "lucide-react";

import { useAuthRedirect } from "@/hooks/use-auth-redirect";
import { useAuth } from "@/providers/auth-provider";
import { identityApi } from "@/lib/auth/api";
import type { SessionSummary } from "@platform/api-client";

import StatusBadge from "@/components/ui/status-badge/status-badge";
import styles from "./page.module.css";
import { getApiErrorMessage } from "@/lib/utils/problem-details";


export default function SessionsPage() {
  const { shouldWait } = useAuthRedirect({
    whenUnauthenticated: "/login",
  });

  const router = useRouter();
  const { logout, logoutAll } = useAuth();

  const [sessions, setSessions] = useState<SessionSummary[]>([]);

  const [isLoading, setIsLoading] = useState(true);
  const [isRefreshing, setIsRefreshing] = useState(false);
  const [error, setError] = useState("");

  const [revokingId, setRevokingId] = useState<number | null>(null);

  const [isLoggingOutAll, setIsLoggingOutAll] = useState(false);

  async function loadSessions() {
    setIsLoading(true);
    setError("");

    try {
      const data = await identityApi.listSessions();
      setSessions(data);
    }catch (error) {
        setError(getApiErrorMessage(error, "Could not load your active sessions."));
    }finally {
      setIsLoading(false);
    }
  }

  useEffect(() => {
    if (shouldWait) 
        return;
    loadSessions();
  }, [shouldWait]);

  async function handleRefresh() {
    setIsRefreshing(true);
    setError("");

    try {
      const data = await identityApi.listSessions();
      setSessions(data);
    } 
    catch (error) {
    setError(getApiErrorMessage(error, "Could not refresh your active sessions."));
    } finally {
      setIsRefreshing(false);
    }
  }

  async function handleRevoke(sessionId: number) {
    setRevokingId(sessionId);
    setError("");

    try {
        await identityApi.revokeSession(sessionId);

        const revokedSession = sessions.find(
        (session) => session.id === sessionId
        );

        if (revokedSession?.current) {
        await logout();
        router.replace("/login");
        return;
        }

        setSessions((previous) => previous.filter((session) => session.id !== sessionId),);
    } catch (error) {
      
      setError( getApiErrorMessage( error, "Could not revoke this session."));
    }
    finally {
        setRevokingId(null);
    }
    }

  
  async function handleLogoutAll() {
    setIsLoggingOutAll(true);
    setError("");

    try {
      await logoutAll();
      router.replace("/login");
    } catch (error) {
    setError(getApiErrorMessage(error,"Could not log out from all sessions.",),);
    } finally {
        setIsLoggingOutAll(false);
    }
  }

  if (shouldWait) {
    return (
        <main className={styles.page}>
            <p className={styles.loading}>Checking authentication...</p>
        </main>
    );
    }

  if (isLoading) {
    return (
      <main className={styles.page}>
        <p className={styles.loading}>Loading sessions...</p>
      </main>
    );
  }

  return (
    <main className={styles.page}>
      <header className={styles.header}>
        <div>
          <h1 className={styles.title}>Active sessions</h1>

          <p className={styles.description}>
            Manage the devices currently signed in to your account.
          </p>
        </div>

        <button
          type="button"
          onClick={handleRefresh}
          disabled={isLoading || isRefreshing || isLoggingOutAll|| revokingId !== null }
          className={styles.refreshButton}
        >
          <RefreshCw size={16} />
          {isRefreshing ? "Refreshing..." : "Refresh"}
        </button>
      </header>

      {error && (
        <div className={styles.errorMessage}>
          <CircleAlert size={18} />
          <p>{error}</p>
        </div>
      )}

      <section className={styles.section}>
        <h2 className={styles.sectionTitle}>Your devices</h2>

        {sessions.length === 0 && !error ?  (
          <p className={styles.emptyState}>
            No active sessions found.
          </p>
        ) : sessions.length > 0 ? (
          <div className={styles.sessionList}>
            {sessions.map((session) => (
              <article
                key={session.id}
                className={styles.sessionCard}
              >
                <div className={styles.sessionInfo}>
                  <div className={styles.deviceIcon}>
                    {session.userAgent?.toLowerCase().includes("mobile") ? (
                      <Smartphone size={20} />
                    ) : (
                      <Monitor size={20} />
                    )}
                  </div>

                  <div className={styles.sessionDetails}>
                    <div className={styles.sessionHeading}>
                      <h3 className={styles.deviceName}>
                        {session.userAgent || "Unknown device"}
                      </h3>

                      <StatusBadge status="active" showDot />

                      {session.current && (
                        <span className={styles.currentBadge}>
                          Current session
                        </span>
                      )}
                    </div>

                    <p className={styles.metadata}>
                      IP address: {session.ipAddress || "Unknown"}
                    </p>

                    <p className={styles.metadata}>
                      Created:{" "}
                      {new Date(session.createdAt).toLocaleString()}
                    </p>

                    <p className={styles.metadata}>
                      Last active:{" "}
                      {session.lastUsedAt
                        ? new Date(session.lastUsedAt).toLocaleString()
                        : "Not available"}
                    </p>

                    <p className={styles.metadata}>
                      Expires:{" "}
                      {new Date(session.expiresAt).toLocaleString()}
                    </p>
                  </div>
                </div>

                  <button
                    type="button"
                    onClick={() => handleRevoke(session.id)}
                    disabled={revokingId !== null || isLoggingOutAll}
                    className={styles.revokeButton}
                  >
                    <LogOut size={16} />

                    {revokingId === session.id ? "Revoking..." : "Revoke"}
                  </button>
              </article>
            ))}
          </div>
        ) : null}
      </section>

      <section className={styles.dangerSection}>
        <h2 className={styles.sectionTitle}>
          Sign out everywhere
        </h2>

        <p className={styles.description}>
          End all sessions associated with your account, including
          your current device. You will need to log in again.
        </p>

        <button
            type="button"
            onClick={handleLogoutAll}
            disabled={isLoggingOutAll || revokingId !== null}
            className={styles.logoutAllButton}
            >
            <LogOut size={16} />
            {isLoggingOutAll ? "Signing out..." : "Log out from all devices"}
        </button>
    </section>
    </main>
  );
}
