"use client";

import { useState } from "react";
import { Trash } from "lucide-react";
import {
  useDelete,
  useNotify,
  useRecordContext,
  useRedirect,
  useRefresh,
  useUpdate,
} from "ra-core";
import { useAuth } from "@/providers/auth-provider";
import { Confirm } from "@/components/admin/confirm";
import { EditButton } from "@/components/admin/edit-button";
import { Button } from "@/components/ui/button";
import { toProblemDetails } from "@/lib/utils/problem-details";

/** True when the record being acted on is the logged-in account. */
function useIsSelf(): boolean {
  const record = useRecordContext();
  const { user } = useAuth();

  return !!record && !!user && record.id === user.id;
}

export function UserDeleteButton({
  redirectToList = false,
}: {
  redirectToList?: boolean;
}) {
  const record = useRecordContext();
  const notify = useNotify();
  const redirect = useRedirect();
  const refresh = useRefresh();
  const isSelf = useIsSelf();
  const [open, setOpen] = useState(false);
  const [deleteOne, { isPending }] = useDelete("users");

  if (!record) {
    return null;
  }

  if (isSelf) {
    return (
      <Button
        variant="outline"
        disabled
        title="You cannot delete your own account"
        aria-label="Delete user"
        className="gap-0 px-2 sm:gap-2 sm:px-3"
      >
        <Trash />
        <span className="hidden sm:inline">Delete</span>
      </Button>
    );
  }

  const handleDelete = () => {
    deleteOne(
      "users",
      { id: record.id, previousData: record },
      {
        mutationMode: "pessimistic",
        onSuccess: () => {
          setOpen(false);
          notify("User deleted", { type: "success" });
          if (redirectToList) {
            redirect("list", "users");
          } else {
            refresh();
          }
        },
        onError: (error) => {
          setOpen(false);
          notify(toProblemDetails(error).message, { type: "error" });
        },
      },
    );
  };

  return (
    <>
      <Button
        variant="destructive"
        aria-label="Delete user"
        className="gap-0 px-2 sm:gap-2 sm:px-3"
        onClick={(event) => {
          event.stopPropagation();
          setOpen(true);
        }}
      >
        <Trash />
        <span className="hidden sm:inline">Delete</span>
      </Button>
      <Confirm
        isOpen={open}
        title="Delete this user?"
        content="The account will be soft-deleted and all its sessions revoked."
        onConfirm={handleDelete}
        onClose={() => setOpen(false)}
        loading={isPending}
        confirmColor="warning"
      />
    </>
  );
}

export function UserSuspendButton() {
  const record = useRecordContext();
  const notify = useNotify();
  const refresh = useRefresh();
  const isSelf = useIsSelf();
  const [update, { isPending }] = useUpdate("users");

  if (!record) {
    return null;
  }

  const suspended = record.status === "suspended";
  const label = suspended ? "Reactivate" : "Suspend";

  if (isSelf) {
    return (
      <Button variant="outline" disabled title="You cannot suspend your own account">
        {label}
      </Button>
    );
  }

  const handleClick = () => {
    update(
      "users",
      {
        id: record.id,
        data: { status: suspended ? "active" : "suspended" },
        previousData: record,
      },
      {
        mutationMode: "pessimistic",
        onSuccess: () => {
          notify(suspended ? "User reactivated" : "User suspended", {
            type: "success",
          });
          refresh();
        },
        onError: (error) => {
          notify(toProblemDetails(error).message, { type: "error" });
        },
      },
    );
  };

  return (
    <Button
      variant="outline"
      onClick={(event) => {
        event.stopPropagation();
        handleClick();
      }}
      disabled={isPending}
    >
      {label}
    </Button>
  );
}

export function UserShowActions() {
  return (
    <div className="flex gap-2">
      <EditButton />
      <UserSuspendButton />
      <UserDeleteButton redirectToList />
    </div>
  );
}

export function UserEditActions() {
  return (
    <div className="flex gap-2">
      <UserSuspendButton />
      <UserDeleteButton redirectToList />
    </div>
  );
}
