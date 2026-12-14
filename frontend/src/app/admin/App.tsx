"use client";

import type { ReactNode } from "react";

import { Resource } from "ra-core";

import { useAuth } from "@/providers/auth-provider";
import { useAuthRedirect } from "@/hooks/use-auth-redirect";

import { AccessDenied, Admin, Layout } from "@/components/admin";
import { UserCreate } from "@/components/admin/users/create";
import { UserEdit } from "@/components/admin/users/edit";
import { UserList } from "@/components/admin/users/list";
import { UserShow } from "@/components/admin/users/show";

import { createAdminDataProvider } from "@/lib/admin/dataProvider";
import { identityApi } from "@/lib/auth/api";

const dataProvider = createAdminDataProvider(identityApi);
function AdminLayout({ children }: { children: ReactNode }) {
  return <Layout>{children}</Layout>;
}

export default function App() {
  const { user, isLoading } = useAuth();

  const { shouldWait } = useAuthRedirect({
    whenUnauthenticated: "/login?returnTo=%2Fadmin",
  });

  if (isLoading || shouldWait) {
    return null;
  }

  if (!user || user.role !== "admin") {
    return <AccessDenied />;
  }

  return (
    <Admin
      dataProvider={dataProvider}
      layout={AdminLayout}
      loginPage={false}
      requireAuth={false}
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
