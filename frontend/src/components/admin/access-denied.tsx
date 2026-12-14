"use client";

import { Lock } from "lucide-react";
import { Translate } from "ra-core";
import Link from "next/link"
import { useAuth } from "@/providers/auth-provider";

/**
 * Page displayed when the current user doesn't have the permissions to access a page.
 *
 * Used by default by `<Admin accessDenied>`, and can be passed to `<CanAccess accessDenied>`.
 */

export const AccessDenied = () => {

  const { user } = useAuth();

  let returnPath = "/profile";

  if (user?.role === "worker") {
    if (user.workerRole === "housing_manager") {
      returnPath = "/housingmanager";
    } else if (user.workerRole === "housing_operator") {
      returnPath = "/housingoperator";
    } else if (user.workerRole === "housekeeper_supervisor") {
      returnPath = "/housekeepersupervisor";
    } else if (user.workerRole === "housekeeper_operator") {
      returnPath = "/housekeeper";
    }
  }
  return(
  <div className="flex min-h-[50vh] flex-1 flex-col items-center justify-center gap-2 text-center">
    <Lock className="h-16 w-16 text-muted-foreground" />
    <h1 className="text-2xl font-semibold">
      <Translate i18nKey="ra.page.access_denied" />
    </h1>
    <p className="max-w-xl text-muted-foreground">
      <Translate i18nKey="ra.message.access_denied" />
    </p>
    <div className="mt-6 flex gap-4 text-xs">
      <a href="/privacy" className="underline">
        Privacy Policy
      </a>
      <a href="/terms" className="underline">
        Terms of Service
      </a>

      <Link href={returnPath} className="underline">
            Go back to your profile
      </Link>
      
    </div>
  </div>
  )
};
