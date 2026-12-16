import type { ErrorInfo } from "react";
import { Suspense, useState } from "react";
import type { CoreLayoutProps } from "ra-core";
import { ErrorBoundary } from "react-error-boundary";
import { ThemeModeToggle } from "@/components/admin/theme-mode-toggle";
import { Notification } from "@/components/admin/notification";
import { RefreshButton } from "@/components/admin/refresh-button";
import { Error } from "@/components/admin/error";
import { Loading } from "@/components/admin/loading";


/**
 * The main application layout with , header, and content area.
 *
 * Renders the app structure with header and with navigation,
 * theme toggle, user menu, and main content area. Includes error boundary and loading states.
 *
 * @see {@link https://marmelab.com/shadcn-admin-kit/docs/layout/ Layout documentation}
 */
export const Layout = (props: CoreLayoutProps) => {
  const [errorInfo, setErrorInfo] = useState<ErrorInfo | undefined>(undefined);
  const handleError = (_: unknown, info: ErrorInfo) => {
    setErrorInfo(info);
  };
  return (
      <>
      <main className="flex min-h-0 flex-1 flex-col overflow-y-auto px-c4">
        <header className="flex h-16 md:h-12 shrink-0 items-center gap-2 px-4">
          <div className="flex-1 flex items-center"/>
          <ThemeModeToggle />
          <RefreshButton />
        </header>
        <ErrorBoundary
          onError={handleError}
          fallbackRender={({ error, resetErrorBoundary }) => (
            <Error
              error={error}
              errorInfo={errorInfo}
              resetErrorBoundary={resetErrorBoundary}
            />
          )}
        >
          <Suspense fallback={<Loading />}>
            <div className="flex min-h-0 flex-1 flex-col overflow-y-auto px-4">
              {props.children}
            </div>
          </Suspense>
        </ErrorBoundary>
      </main>
      <Notification />
      </>
  );
};
