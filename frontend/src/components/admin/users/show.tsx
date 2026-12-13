"use client";

import { RecordField, Show } from "@/components/admin";
import { UserShowActions } from "./actions";

export const UserShow = () => (
  <Show actions={<UserShowActions />}>
    <div className="flex flex-col gap-4">
      <RecordField source="id" />
      <RecordField source="firstName" />
      <RecordField source="lastName" />
      <RecordField source="email" />
      <RecordField source="phone" />
      <RecordField source="gender" />
      <RecordField source="affiliation" />
      <RecordField source="role" />
      <RecordField source="workerRole" />
      <RecordField source="status" />
      <RecordField source="campus" />
      <RecordField source="createdAt" />
      <RecordField source="updatedAt" />
    </div>
  </Show>
);
