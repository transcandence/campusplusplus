"use client";

import dynamic from "next/dynamic";

// Catch-all for client-side admin routes (e.g. /admin/users/3) so a hard
// refresh doesn't 404. The SPA's router reads the path after basename="/admin".
const App = dynamic(() => import("../App"), { ssr: false });

export default function AdminCatchAllPage() {
  return <App />;
}
