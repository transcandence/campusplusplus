"use client";

import { useWatch } from "react-hook-form";
import { SelectInput } from "@/components/admin";
import { WORKER_ROLES } from "@/lib/admin/users";

/** Worker role is only relevant when the selected role is "worker". */
export function WorkerRoleInput() {
  const role = useWatch({ name: "role" });

  if (role !== "worker") {
    return null;
  }

  return <SelectInput source="workerRole" choices={WORKER_ROLES} />;
}
