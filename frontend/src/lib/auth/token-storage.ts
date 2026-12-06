const REFRESH_TOKEN_KEY = "campus.refreshToken";

let accessToken: string | null = null;

function getSessionStorage(): Storage | null
{
  try
  {
    if (typeof window === "undefined")
    {
      return null;
    }

    return window.sessionStorage;
  }
  catch
  {
    // sessionStorage can throw in private mode / when blocked.
    return null;
  }
}

export function getAccessToken(): string | null
{
  return accessToken;
}

export function getRefreshToken(): string | null
{
  return getSessionStorage()?.getItem(REFRESH_TOKEN_KEY) ?? null;
}

export function setTokens(tokens: {
  accessToken: string;
  refreshToken?: string | null;
}): void
{
  accessToken = tokens.accessToken;

  const storage = getSessionStorage();

  // Refresh rotates the token, so a new refresh token (when present) must
  // replace the previous one.
  if (storage && tokens.refreshToken)
  {
    storage.setItem(REFRESH_TOKEN_KEY, tokens.refreshToken);
  }
}

export function clearTokens(): void
{
  accessToken = null;
  getSessionStorage()?.removeItem(REFRESH_TOKEN_KEY);
}
