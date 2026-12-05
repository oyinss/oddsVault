// The user bearer token lives in localStorage because the API is on the tunnel
// origin. This module exists so the API client and the auth client share one
// key without importing each other.
export const USER_TOKEN_KEY = "oddsvault:user-token";

export function readUserToken(): string | null {
  if (typeof window === "undefined") return null;
  try {
    return window.localStorage.getItem(USER_TOKEN_KEY);
  } catch {
    return null;
  }
}

export function userAuthHeader(): Record<string, string> {
  const token = readUserToken();
  return token ? { Authorization: `Bearer ${token}` } : {};
}
