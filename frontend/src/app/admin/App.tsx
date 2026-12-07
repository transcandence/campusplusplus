"use client";

import type { ReactNode } from "react";
import { Resource, usePermissions } from "ra-core";

import { AccessDenied, Admin, Layout } from "@/components/admin";
import { UserCreate } from "@/components/admin/users/create";
import { UserEdit } from "@/components/admin/users/edit";
import { UserList } from "@/components/admin/users/list";
import { UserShow } from "@/components/admin/users/show";
import { createAuthProvider } from "@/lib/admin/authProvider";
import { createAdminDataProvider } from "@/lib/admin/dataProvider";
import { http, identityApi } from "@/lib/auth/api";

const dataProvider = createAdminDataProvider(http);
const authProvider = createAuthProvider(identityApi);

// Admin-only gate: the backend is the real protection; this is UX.
function AdminGate({ children }: { children: ReactNode }) {
  const { permissions, isPending } = usePermissions();

  if (isPending) {
    return null;
  }

  if (permissions !== "admin") {
    return <AccessDenied />;
  }

  return <Layout>{children}</Layout>;
}

export default function App() {
  return (
    <Admin
      dataProvider={dataProvider}
      authProvider={authProvider}
      layout={AdminGate}
      loginPage={false}
      requireAuth
      title="Campus++ Admin panel"
      disableTelemetry
    >
      <Resource
        name="users"
        list={UserList}
        show={UserShow}
        create={UserCreate}
        edit={UserEdit}
        recordRepresentation={(record) =>
          `${record.firstName} ${record.lastName}`
        }
      />
    </Admin>
  );
}
