import "./admin.css";
import AuthFooter from "@/components/auth/page-footer/auth-footer";

export default function AdminLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return <div className="admin-root min-h-screen">
    {children}</div>;
}
