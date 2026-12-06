"use client";

import AuthHeader from "../../../components/auth/login-header/auth-header";
import AuthFooter from "../../../components/auth/page-footer/auth-footer";
import StudentProfile from "./student-profile";
import { useAuthRedirect } from "@/hooks/use-auth-redirect";

export default function ProfilePage() {
  const { shouldWait } = useAuthRedirect({ whenUnauthenticated: "/login" });

  if (shouldWait) {
    return null;
  }

  return (
    <div className="flex min-h-screen flex-col">
      <AuthHeader variant="solid" />

      <main className="flex-1">
        <StudentProfile />
      </main>

      <AuthFooter />
    </div>
  );
}

