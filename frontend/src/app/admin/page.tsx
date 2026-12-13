"use client";

import dynamic from "next/dynamic";

// The kit is a client-only SPA (it uses react-router internally), so it must
// never be server-rendered.
const App = dynamic(() => import("./App"), { ssr: false });

export default function AdminPage() {
  return <App />;
}
