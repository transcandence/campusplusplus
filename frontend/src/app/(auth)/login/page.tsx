"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { safeNextPath } from "@/lib/auth/next-path";
import LoginForm from "@/app/(auth)/login/login-form";
import { useAuth } from "@/providers/auth-provider";
import styles from "./page.module.css";

export default function LoginPage() {
  const router = useRouter();
  const { user, isAuthenticated, isLoading } = useAuth();

  useEffect(() => {
    
    if (isLoading || !isAuthenticated || !user) {
      return;
    }

    const returnTo = safeNextPath(window.location.search, "returnTo");
    if (returnTo !== "/"){
      router.replace(returnTo);
      return;
    }

    if (user.role === "admin") {
       router.replace("/admin");
      return;
    }

    if (user.role === "worker")
    {
      if (user.workerRole === "housing_manager"){
          router.replace("/housingmanager");
      } 
      else if (user.workerRole === "housing_operator") {
        router.replace("/housingoperator");
      } 
      else if (user.workerRole === "housekeeper_supervisor") {
        router.replace("/housekeepersupervisor");
      }
      else if (user.workerRole === "housekeeper_operator") {
        router.replace("/housekeeper");
      }
      else {
      router.replace("/profile");
      }
    }
    else {
      router.replace("/profile");
    }

  }, [isLoading, isAuthenticated, user, router]);

  if (isLoading || isAuthenticated) {
    return null;
  }

  return (
    <main className={styles.main}>
      <section className={styles.card}>
        <LoginForm />
      </section>
    </main>
  );
}
