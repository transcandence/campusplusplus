/**
 * Sends the browser to the login page, carrying an admin-only return path.
 * Safe to call in the browser; no-op during SSR.
 */
export function redirectToLogin(): void
{
  if (typeof window === "undefined")
  {
    return;
  }

  const path = window.location.pathname;

  if (path === "/login")
  {
    return;
  }

  const isAdmin = path === "/admin" || path.startsWith("/admin/");
  const target = isAdmin ? `/login?next=${encodeURIComponent("/admin")}` : "/login";

  window.location.assign(target);
}
