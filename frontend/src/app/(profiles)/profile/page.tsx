"use client";

import AuthHeader from "../../../components/auth/login-header/auth-header";
import AuthFooter from "../../../components/auth/page-footer/auth-footer";
import StudentProfile from "./student-profile";
import { useAuthRedirect } from "@/hooks/use-auth-redirect";
import styles from "./page.module.css";

export default function ProfilePage() {
  const { shouldWait } = useAuthRedirect({ whenUnauthenticated: "/login" });

  if (shouldWait) {
    return null;
  }

  return (
    <div className={styles.profileLayout}>
      <AuthHeader variant="solid" />

      <main className={styles.main}>
        <StudentProfile />
      </main>

      <AuthFooter />
    </div>
  );
}

