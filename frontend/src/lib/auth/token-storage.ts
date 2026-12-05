const REFRESH_TOKEN_KEY = "campus.refreshToken";
const SESSION_HINT_KEY = "campus_has_session";

let accessToken: string | null = null;

function getSessionStorage(): Storage | null {
  try {
    if (typeof window === "undefined") {
      return null;
    }

    return window.sessionStorage;
  } catch {
    // sessionStorage can throw in private mode / when blocked.
    return null;
  }
}

export function getAccessToken(): string | null {
  return accessToken;
}

export function getRefreshToken(): string | null {
  return getSessionStorage()?.getItem(REFRESH_TOKEN_KEY) ?? null;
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
  refreshToken?: string | null;
}): void {
  accessToken = tokens.accessToken;

  const storage = getSessionStorage();
  // Refresh rotates the token, so a new refresh token (when present) must
  // replace the previous one.
  if (storage && tokens.refreshToken) {
    storage.setItem(REFRESH_TOKEN_KEY, tokens.refreshToken);
  }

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
  getSessionStorage()?.removeItem(REFRESH_TOKEN_KEY);

  if (typeof window !== "undefined") {
    try {
      window.localStorage.removeItem(SESSION_HINT_KEY);
    } catch {
      // Ignore storage errors.
    }
  }
}
