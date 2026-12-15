"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { useRouter , usePathname} from "next/navigation";
import { UserRound } from "lucide-react";

import LightDarkMode from "../light-dark-mode";
import { useAuth } from "../../../providers/auth-provider";
import styles from "./auth-header.module.css";
import Logo from "@/components/ui/logo/logo";
import { getApiErrorMessage } from "@/lib/utils/problem-details";


export default function AuthHeader({
  variant,
}: 
{
  variant?: "solid" | "overlay";
}) {

  const [mounted, setMounted] = useState(false);

    useEffect(() => {
      setMounted(true);
  }, []);
  const router = useRouter();
  const pathname = usePathname();
  const headerVariant = variant ?? (pathname === "/" ? "overlay" : "solid");
  const auth = useAuth();

  const isAuthenticated = auth.isAuthenticated;
  const isLoading = auth.isLoading;
  const logout = auth.logout;

  async function handleLogout() {

    try {
      await logout();
      router.replace("/login");
    } 
    catch (error) {
    console.error( "Logout failed:", getApiErrorMessage(error, "Unable to log out. Please try again."),);
  }
  }

  function handleAccountClick() 
  {
      if (!isAuthenticated) 
      {
        router.push("/login");
        return;
      } 
      const user = auth.user;

      if (!user) {
        router.push("/login");
        return;
      }
      if (user.role === "admin") {
        router.push("/admin");
        return;
      }
      if (user.role === "worker" && user.workerRole === "housing_manager") {
        router.push("/housingmanager");
        return;
      }
      if (user.role === "worker" && user.workerRole === "housekeeper_supervisor") {
        router.push("/housekeeper");
        return;
      }
      if (user.role === "worker" && user.workerRole === "housekeeper_operator") {
        router.push("/housekeeper");
        return;
      }
      if (user.role === "worker" && user.workerRole === "housing_operator") {
        router.push("/housingoperator");
        return;
      }
      if (user.role === "student") {
        router.push("/profile");
        return;
      }
      router.push("/profile");
  }

  let authButton;

  if (!mounted || isLoading) 
  {
    authButton = null;
  } 
  else if (isAuthenticated) {
  authButton = (
    <>
      <Link
        href="/security/sessions"
        className={styles.loginPill}
      >
        Sessions
      </Link>

      <button
        type="button"
        className={styles.loginPill}
        onClick={handleLogout}
      >
        Log Out
      </button>
    </>
  );
  }
  else if (pathname === "/login") {
  authButton = 
    <Link href="/register" className={styles.loginPill}>
      Register
    </Link>
  }
  else 
  {
    authButton =
      <Link href="/login" className={styles.loginPill}>
        Log In
      </Link>;
  }

  return (
    <header
      className={`${styles.header} ${headerVariant === "overlay" ? styles.overlay : ""}`}
    >
      <div className={styles.inner}>
      <Logo />
        <div className={styles.actions}>
          {auth.user?.role !== "admin" && <LightDarkMode />}

          {authButton}

          <button
            type="button"
            className={styles.accountButton}
            onClick={handleAccountClick}
            disabled={isLoading || !mounted}
          >
            <UserRound
              className={styles.accountIcon}
              size={24}
              strokeWidth={2}
            />
          </button>
        </div>
      </div>
    </header>
  );
}
