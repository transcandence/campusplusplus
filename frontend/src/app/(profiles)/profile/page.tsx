"use client";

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

      <main className={styles.main}>
        <StudentProfile />
      </main>

    </div>
  );
}

