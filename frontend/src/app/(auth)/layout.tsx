import AuthFooter from "@/components/auth/page-footer/auth-footer";
import AuthHeader from "@/components/auth/login-header/auth-header";

export default function AuthLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <section className="flex min-h-screen flex-col">
      <AuthHeader />
      {children}
      <AuthFooter />
    </section>
  );
}