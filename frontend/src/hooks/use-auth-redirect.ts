"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";

import { useAuth } from "@/providers/auth-provider";

type UseAuthRedirectOptions = {
  whenAuthenticated?: string;
  whenUnauthenticated?: string;
};

export function useAuthRedirect({
  whenAuthenticated,
  whenUnauthenticated,
}: UseAuthRedirectOptions) {
  const router = useRouter();
  const { isAuthenticated, isLoading } = useAuth();

  useEffect(() => {
    if (isLoading) 
      return;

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
    whenAuthenticated,
    whenUnauthenticated,
    router,
  ]);

  const shouldWait =
    isLoading || (Boolean(whenAuthenticated) && isAuthenticated) ||
    (Boolean(whenUnauthenticated) && !isAuthenticated);
  return { isLoading, isAuthenticated, shouldWait };
}
