"use client";

import { useRouter } from "next/navigation";
import { ArrowRight } from "lucide-react";

import { useAuth } from "@/providers/auth-provider";
import styles from "./access-denied.module.css";

function getDashboardPath(role: string, workerRole?: string): string {
  if (role === "admin") {
    return "/admin";
  }

  if (role === "student") {
    return "/profile";
  }

  if (role === "worker") {
    switch (workerRole) {
      case "housing_manager":
        return "/housingmanager";

      case "housing_operator":
        return "/housingoperator";

      case "housekeeper_supervisor":
        return "/housekeepersupervisor";

      case "housekeeper_operator":
        return "/housekeeper";

      default:
        return "/login";
    }
  }

  return "/login";
}

export default function AccessDenied() {
  const router = useRouter();
  const { user } = useAuth();

  function handleGoBack() {
    if (!user) {
      router.push("/login");
      return;
    }

    router.push(getDashboardPath(user.role, user.workerRole));
  }

  return (
    <div className={styles.page}>
      <div className={styles.container}>
        <section className={styles.card}>
          <h1>Access Denied</h1>

          <p>You don't have permission to access this page.</p>

          <button
            type="button"
            onClick={handleGoBack}
            className={styles.button}
          >
            <ArrowRight size={20} />
            <span>Back to Your Dashboard</span>
          </button>
        </section>
      </div>
    </div>
  );
}
