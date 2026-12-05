"use client";

import {
  Edit,
  SelectInput,
  SimpleForm,
  TextInput,
} from "@/components/admin";
import {
  AFFILIATIONS,
  CAMPUSES,
  GENDERS_WITH_EMPTY,
  USER_ROLES,
  USER_STATUSES,
  updateUserSchema,
  zodValidate,
} from "@/lib/admin/users";
import { UserEditActions } from "./actions";
import { WorkerRoleInput } from "./worker-role-input";

export const UserEdit = () => (
  <Edit mutationMode="pessimistic" actions={<UserEditActions />}>
    <SimpleForm validate={zodValidate(updateUserSchema)}>
      <TextInput source="firstName" />
      <TextInput source="lastName" />
      <TextInput source="email" type="email" />
      <TextInput source="phone" />
      <SelectInput source="gender" choices={GENDERS_WITH_EMPTY} />
      <SelectInput source="affiliation" choices={AFFILIATIONS} />
      <SelectInput source="campus" choices={CAMPUSES} />
      <SelectInput source="role" choices={USER_ROLES} />
      <WorkerRoleInput />
      <SelectInput source="status" choices={USER_STATUSES} />
    </SimpleForm>
  </Edit>
);
