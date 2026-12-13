"use client";

import {
  CreateButton,
  DataTable,
  DateField,
  EditButton,
  List,
} from "@/components/admin";

import { UserDeleteButton } from "./actions";
import { UserFilterBar } from "./filters";

export const UserList = () => (
  <List
    actions={<CreateButton />}
    sort={{ field: "createdAt", order: "DESC" }}
  >
    <UserFilterBar />
    {/* Bulk actions disabled: the API has no bulk endpoints. */}
    <DataTable bulkActionButtons={false}>
      <DataTable.Col
        label="Name"
        disableSort
        className="max-w-[9rem] sm:max-w-xs"
        render={(record) => (
          <div className="min-w-0">
            <div className="truncate font-medium">
              {`${record.firstName} ${record.lastName}`}
            </div>
            {/* On phones the email column is hidden, so show it under the name. */}
            <div className="truncate text-xs text-muted-foreground md:hidden">
              {record.email}
            </div>
          </div>
        )}
      />
      <DataTable.Col source="email" className="hidden md:table-cell" />
      <DataTable.Col source="role" className="hidden sm:table-cell" />
      <DataTable.Col
        source="workerRole"
        label="Worker role"
        className="hidden lg:table-cell"
      />
      <DataTable.Col source="status" />
      <DataTable.Col source="campus" className="hidden lg:table-cell" />
      <DataTable.Col
        source="createdAt"
        label="Created"
        className="hidden xl:table-cell"
      >
        <DateField source="createdAt" />
      </DataTable.Col>
      <DataTable.Col label="Actions" disableSort headerClassName="text-right">
        <div
          className="flex items-center justify-end gap-1 sm:gap-2"
          onClick={(event) => event.stopPropagation()}
        >
          <EditButton />
          <UserDeleteButton />
        </div>
      </DataTable.Col>
    </DataTable>
  </List>
);
