"use client";

import {
  CreateButton,
  DataTable,
  DateField,
  EditButton,
  FilterButton,
  List,
  SearchInput,
  SelectInput,
} from "@/components/admin";
import { CAMPUSES, USER_ROLES, USER_STATUSES } from "@/lib/admin/users";

const userFilters = [
  <SearchInput key="q" source="q" alwaysOn />,
  <SelectInput key="role" source="role" choices={USER_ROLES} alwaysOn />,
  <SelectInput key="status" source="status" choices={USER_STATUSES} />,
  <SelectInput key="campus" source="campus" choices={CAMPUSES} />,
];

export const UserList = () => (
  <List
    actions={
      <div className="flex items-center gap-2">
        <FilterButton />
        <CreateButton />
      </div>
    }
    filters={userFilters}
    sort={{ field: "createdAt", order: "DESC" }}
  >
    {/* Bulk actions disabled: the API has no bulk endpoints. */}
    <DataTable bulkActionButtons={false}>
      <DataTable.Col
        label="Name"
        disableSort
        render={(record) => `${record.firstName} ${record.lastName}`}
      />
      <DataTable.Col source="email" />
      <DataTable.Col source="role" />
      <DataTable.Col source="workerRole" label="Worker role" />
      <DataTable.Col source="status" />
      <DataTable.Col source="campus" />
      <DataTable.Col source="createdAt" label="Created">
        <DateField source="createdAt" />
      </DataTable.Col>
      <DataTable.Col label="Actions" disableSort>
        <EditButton />
      </DataTable.Col>
    </DataTable>
  </List>
);
