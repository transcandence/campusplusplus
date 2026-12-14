const DEFAULT_AFTER_LOGIN = "/";
const BASE = "http://internal.invalid";

/**
 * Returns a safe path on this site to navigate to after login.
 * The value is parsed the way the browser parses it, so anything that
 * would leave this site falls back to the home page.
 */
export function safeNextPath(search: string, param = "next"): string
{
  const next = new URLSearchParams(search).get(param);

  if (!next || !next.startsWith("/") || !URL.canParse(next, BASE))
  {
    return DEFAULT_AFTER_LOGIN;
  }

  const url = new URL(next, BASE);

  if (url.origin !== BASE || url.pathname.startsWith("//") || url.pathname === "/login")
  {
    return DEFAULT_AFTER_LOGIN;
  }

  return url.pathname + url.search + url.hash;
}