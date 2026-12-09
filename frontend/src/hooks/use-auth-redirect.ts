"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";

import { useAuth } from "@/providers/auth-provider";

type UseAuthRedirectOptions = {
  whenAuthenticated?: string;
  whenUnauthenticated?: string;
  requiredWorkerRole?: "housing_manager" | "housing_operator";
  whenUnauthorized?: string;
};

export function useAuthRedirect({
  whenAuthenticated,
  whenUnauthenticated,
  requiredWorkerRole,
  whenUnauthorized,
}: UseAuthRedirectOptions) {
  const router = useRouter();
  const { user, isAuthenticated, isLoading } = useAuth();

  console.log("AUTH DEBUG:", {
  isLoading,
  isAuthenticated,
  user,
  role: user?.role,
  workerRole: user?.workerRole,
  });
  useEffect(() => {
    if (isLoading) 
      return;

    if (!isAuthenticated) {
    if (whenUnauthenticated) {
      router.replace(whenUnauthenticated);
    }
    return;
  }

    if (requiredWorkerRole &&
      (user?.role !== "worker" ||
        user.workerRole !== requiredWorkerRole)
    ) {
      if (whenUnauthorized) {
        router.replace(whenUnauthorized);
      }
      return;
    }

    if (whenAuthenticated) {
      router.replace(whenAuthenticated);
    }
  }, [
    isLoading,
    isAuthenticated,
    user,
    whenAuthenticated,
    whenUnauthenticated,
    requiredWorkerRole,
    whenUnauthorized,
    router,
  ]);

  const isUnauthorized =
  Boolean(requiredWorkerRole) &&
  isAuthenticated &&
  (user?.role !== "worker" ||
    user.workerRole !== requiredWorkerRole);

  const shouldWait =
    isLoading || 
    (Boolean(whenUnauthenticated) && !isAuthenticated) ||
    (Boolean(whenAuthenticated) && isAuthenticated && !isUnauthorized)||
    (isUnauthorized && Boolean(whenUnauthorized));
  return { isLoading, isAuthenticated, shouldWait };
}
