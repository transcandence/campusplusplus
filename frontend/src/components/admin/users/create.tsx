"use client";

import {
  Create,
  SelectInput,
  SimpleForm,
  TextInput,
} from "@/components/admin";
import {
  AFFILIATIONS,
  CAMPUSES,
  GENDERS,
  USER_ROLES,
  USER_STATUSES,
  createUserSchema,
  zodValidate,
} from "@/lib/admin/users";
import { WorkerRoleInput } from "./worker-role-input";

export const UserCreate = () => (
  <Create mutationMode="pessimistic">
    <SimpleForm validate={zodValidate(createUserSchema)}>
      <TextInput source="fullName" />
      <TextInput source="email" type="email" />
      <TextInput source="password" type="password" autoComplete="new-password" />
      <SelectInput source="role" choices={USER_ROLES} />
      <WorkerRoleInput />
      <TextInput source="phone" />
      <SelectInput source="gender" choices={GENDERS} />
      <SelectInput source="affiliation" choices={AFFILIATIONS} />
      <SelectInput source="campus" choices={CAMPUSES} defaultValue="rabat" />
      <SelectInput source="status" choices={USER_STATUSES} defaultValue="active" />
    </SimpleForm>
  </Create>
);
