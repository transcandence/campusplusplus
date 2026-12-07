"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";

import { useAuth } from "@/providers/auth-provider";

type UseAuthRedirectOptions = {
  whenAuthenticated?: string;
  whenUnauthenticated?: string;
  requiredWorkerRole?: "housing_manager";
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

  useEffect(() => {
    if (isLoading) 
      return;

    if (requiredWorkerRole &&
      isAuthenticated &&
      (user?.role !== "worker" ||
        user.workerRole !== requiredWorkerRole)
    ) {
      if (whenUnauthorized) {
        router.replace(whenUnauthorized);
      }
      return;
    }

    if (whenAuthenticated && isAuthenticated)
    {
      router.replace(whenAuthenticated);
    }
    else if
     (whenUnauthenticated && !isAuthenticated) 
    {
      router.replace(whenUnauthenticated);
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
    isLoading || (Boolean(whenAuthenticated) && isAuthenticated) ||
    (Boolean(whenUnauthenticated) && !isAuthenticated) ||
    (isUnauthorized && Boolean(whenUnauthorized));
  return { isLoading, isAuthenticated, shouldWait };
}
