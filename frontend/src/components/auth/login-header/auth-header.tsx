"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { useRouter , usePathname} from "next/navigation";
import { UserRound } from "lucide-react";

import LightDarkMode from "../light-dark-mode";
import { useAuth } from "../../../providers/auth-provider";
import styles from "./auth-header.module.css";
import Logo from "@/components/ui/logo/logo";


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

  const isHousingManager =
  auth.user?.role === "worker" &&
  auth.user?.workerRole === "housing_manager";

  const isAuthenticated = auth.isAuthenticated;
  const isLoading = auth.isLoading;
  const logout = auth.logout;
  const logoutAll = auth.logoutAll;

  // if (pathname?.startsWith("/admin")) {
  //   return null;
  // }

  async function handleLogout() {
    try {
      await logout();
      router.replace("/login");
    } 
    catch (error) 
    {
      console.error("Logout failed:", error);
    }
  }

  async function handleLogoutAll() {
  try {
    await logoutAll();
    router.replace("/login");
  } catch (error) {
    console.error("Logout from all devices failed:", error);
  }
  }

  function handleAccountClick() 
  {
    if (!isAuthenticated) 
    {
      router.push("/login");
      return;
    } 
    if (isHousingManager) {
      router.push("/housingmanager");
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
      <button
        type="button"
        className={styles.loginPill}
        onClick={handleLogout}
      >
        Log Out
      </button>

      <button
        type="button"
        className={styles.loginPill}
        onClick={handleLogoutAll}
      >
        Log Out All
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
          <LightDarkMode />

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
