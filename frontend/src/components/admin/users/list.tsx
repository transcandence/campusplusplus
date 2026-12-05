"use client";

import {
  CreateButton,
  DataTable,
  DateField,
  EditButton,
  List,
  SearchInput,
} from "@/components/admin";

import { UserDeleteButton } from "./actions";
import { UserFilterBar } from "./filters";

const userFilters = [<SearchInput key="q" source="q" alwaysOn />];

export const UserList = () => (
  <List
    actions={<CreateButton />}
    filters={userFilters}
    sort={{ field: "createdAt", order: "DESC" }}
  >
    <UserFilterBar />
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
        <div
          className="flex items-center gap-2"
          onClick={(event) => event.stopPropagation()}
        >
          <EditButton />
          <UserDeleteButton />
        </div>
      </DataTable.Col>
    </DataTable>
  </List>
);
