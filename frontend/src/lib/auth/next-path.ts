const DEFAULT_AFTER_LOGIN = "/";

/**
 * Returns a safe same-origin path to navigate to after login.
 *
 * Reads the `next` query param, but only accepts an absolute path on this
 * origin (no protocol, no `//` host, no backslash trick). Anything else
 * falls back to the home page. The login page itself is never a target.
 */
export function safeNextPath(search: string): string
{
  const next = new URLSearchParams(search).get("next");

  if (!next || !next.startsWith("/"))
  {
    return DEFAULT_AFTER_LOGIN;
  }

  if (next.startsWith("//") || next.startsWith("/\\"))
  {
    return DEFAULT_AFTER_LOGIN;
  }

  if (next === "/login" || next.startsWith("/login?"))
  {
    return DEFAULT_AFTER_LOGIN;
  }

  return next;
}
