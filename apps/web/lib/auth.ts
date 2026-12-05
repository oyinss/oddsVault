import { API_BASE_URL } from "@/lib/api";
import { USER_TOKEN_KEY } from "@/lib/auth-token";

// The bearer token is kept in localStorage because the API lives on a different
// origin (the tunnel), where an HttpOnly cookie cannot be shared. It is sent
// only to our own API through the /svc proxy.
const TOKEN_KEY = USER_TOKEN_KEY;
const AUTH_EVENT = "oddsvault:auth";

export type AuthUser = {
  username: string;
  display_name: string;
  email: string | null;
  role: string;
  has_password: boolean;
  created_at: string;
  avatar_updated_at: string | null;
  paper_stake?: number;
};

export type ProfileLeg = {
  event: string;
  side: string;
  line: number;
  odds: number;
  status: string;
  placed_at?: string | null;
};

export type ProfileRecord = {
  username: string;
  display_name: string;
  role: string;
  member_since: string;
  avatar_updated_at?: string | null;
  bets: number;
  corner_legs: number;
  won: number;
  lost: number;
  void: number;
  pending: number;
  stake: number;
  profit_loss: number;
  recent: ProfileLeg[];
};

export type Me = {
  user: AuthUser;
  profile: ProfileRecord;
};

export function getToken(): string | null {
  if (typeof window === "undefined") return null;
  try {
    return window.localStorage.getItem(TOKEN_KEY);
  } catch {
    return null;
  }
}

export function setToken(token: string | null) {
  if (typeof window === "undefined") return;
  try {
    if (token) window.localStorage.setItem(TOKEN_KEY, token);
    else window.localStorage.removeItem(TOKEN_KEY);
  } catch {
    // A blocked storage is not worth failing the page for.
  }
  window.dispatchEvent(new Event(AUTH_EVENT));
}

function notifyAuthChange() {
  if (typeof window === "undefined") return;
  window.dispatchEvent(new Event(AUTH_EVENT));
}

export function onAuthChange(handler: () => void): () => void {
  if (typeof window === "undefined") return () => {};
  window.addEventListener(AUTH_EVENT, handler);
  window.addEventListener("storage", handler);
  return () => {
    window.removeEventListener(AUTH_EVENT, handler);
    window.removeEventListener("storage", handler);
  };
}

async function readError(res: Response): Promise<string> {
  const detail = await res.text().catch(() => "");
  try {
    const parsed = JSON.parse(detail) as { error?: { message?: string } };
    if (parsed.error?.message) return parsed.error.message;
  } catch {
    // fall through
  }
  return detail.slice(0, 160) || `HTTP ${res.status}`;
}

export async function login(identifier: string, password: string): Promise<AuthUser> {
  const res = await fetch(`${API_BASE_URL}/api/v1/auth/login`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ identifier, password }),
  });
  if (!res.ok) throw new Error(await readError(res));
  const body = (await res.json()) as { token: string; user: AuthUser };
  setToken(body.token);
  return body.user;
}

export async function fetchMe(): Promise<Me> {
  const token = getToken();
  if (!token) throw new Error("not signed in");
  const res = await fetch(`${API_BASE_URL}/api/v1/auth/me`, {
    headers: { Authorization: `Bearer ${token}` },
  });
  if (res.status === 401) {
    setToken(null);
    throw new Error("your session expired; sign in again");
  }
  if (!res.ok) throw new Error(await readError(res));
  return (await res.json()) as Me;
}

// The flat amount the account reads each paper pick at. Stored server-side so
// it follows the person across devices.
export async function updatePaperStake(amount: number): Promise<AuthUser> {
  const token = getToken();
  if (!token) throw new Error("not signed in");
  const res = await fetch(`${API_BASE_URL}/api/v1/auth/me`, {
    method: "PATCH",
    headers: {
      Authorization: `Bearer ${token}`,
      "Content-Type": "application/json",
    },
    body: JSON.stringify({ paper_stake: amount }),
  });
  if (res.status === 401) {
    setToken(null);
    throw new Error("your session expired; sign in again");
  }
  if (!res.ok) throw new Error(await readError(res));
  const body = (await res.json()) as { user: AuthUser };
  return body.user;
}

export async function logout(): Promise<void> {
  const token = getToken();
  setToken(null);
  if (!token) return;
  await fetch(`${API_BASE_URL}/api/v1/auth/logout`, {
    method: "POST",
    headers: { Authorization: `Bearer ${token}` },
  }).catch(() => undefined);
}

export async function changePassword(current: string, next: string): Promise<void> {
  const token = getToken();
  if (!token) throw new Error("not signed in");
  const res = await fetch(`${API_BASE_URL}/api/v1/auth/password`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${token}`,
    },
    body: JSON.stringify({ current_password: current, new_password: next }),
  });
  if (!res.ok) throw new Error(await readError(res));
}

// The photo URL carries its version, so a new upload appears immediately even
// though the response is cacheable.
export function avatarUrl(
  username: string,
  updatedAt: string | null | undefined,
): string | null {
  if (!updatedAt) return null;
  return `${API_BASE_URL}/api/v1/users/${encodeURIComponent(username)}/avatar?v=${encodeURIComponent(updatedAt)}`;
}

export async function uploadAvatar(image: Blob): Promise<string> {
  const token = getToken();
  if (!token) throw new Error("sign in first");
  const form = new FormData();
  form.append("file", image, "avatar.jpg");
  const res = await fetch(`${API_BASE_URL}/api/v1/auth/avatar`, {
    method: "POST",
    headers: { Authorization: `Bearer ${token}` },
    body: form,
  });
  if (!res.ok) throw new Error(await readError(res));
  const body = (await res.json()) as { avatar_updated_at: string };
  notifyAuthChange();
  return body.avatar_updated_at;
}

export async function removeAvatar(): Promise<void> {
  const token = getToken();
  if (!token) throw new Error("sign in first");
  const res = await fetch(`${API_BASE_URL}/api/v1/auth/avatar`, {
    method: "DELETE",
    headers: { Authorization: `Bearer ${token}` },
  });
  if (!res.ok) throw new Error(await readError(res));
  notifyAuthChange();
}

// The public record behind a bettor name. No email, no session needed.
export async function fetchUserProfile(username: string): Promise<ProfileRecord> {
  const res = await fetch(
    `${API_BASE_URL}/api/v1/users/${encodeURIComponent(username)}`,
  );
  if (!res.ok) throw new Error(await readError(res));
  return (await res.json()) as ProfileRecord;
}
