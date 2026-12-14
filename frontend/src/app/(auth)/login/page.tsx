"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";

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

    const params = new URLSearchParams(window.location.search);
    const returnTo = params.get("returnTo");

    if (
      returnTo &&
      !/[\u0000-\u001F\u007F]/.test(returnTo) &&
      returnTo.startsWith("/") &&
      !returnTo.startsWith("//") &&
      !returnTo.includes("\\")
    ) {
      const url = new URL(returnTo, window.location.origin);

      if (url.origin === window.location.origin) {
        router.replace(url.pathname + url.search + url.hash);
        return;
      }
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
