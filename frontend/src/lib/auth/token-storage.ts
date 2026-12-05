let accessToken: string | null = null;
const SESSION_HINT_KEY = "campus_has_session";

export function getAccessToken(): string | null {
  return accessToken;
}

export function hasSessionHint(): boolean {
  if (typeof window === "undefined") {
    return false;
  }

  try {
    return window.localStorage.getItem(SESSION_HINT_KEY) === "1";
  } catch {
    return false;
  }
}

export function setTokens(tokens: {
  accessToken: string;
}): void {
  accessToken = tokens.accessToken;

  if (typeof window !== "undefined") {
    try {
      window.localStorage.setItem(SESSION_HINT_KEY, "1");
    } catch {
      // Ignore storage errors (e.g., restricted browser storage).
    }
  }
}

export function clearTokens(): void {
  accessToken = null;

  if (typeof window !== "undefined") {
    try {
      window.localStorage.removeItem(SESSION_HINT_KEY);
    } catch {
      // Ignore storage errors.
    }
  }
}
