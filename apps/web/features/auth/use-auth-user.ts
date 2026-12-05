"use client";

import { useEffect, useState } from "react";

import { fetchMe, getToken, onAuthChange, type AuthUser } from "@/lib/auth";

// useAuthUser answers "who is signed in" without a provider: the token is the
// source of truth, and a login or logout dispatches an event this hook listens
// for.
export function useAuthUser() {
  const [user, setUser] = useState<AuthUser | null>(null);
  const [ready, setReady] = useState(false);

  useEffect(() => {
    let active = true;

    async function load() {
      if (!getToken()) {
        if (active) {
          setUser(null);
          setReady(true);
        }
        return;
      }
      try {
        const me = await fetchMe();
        if (active) setUser(me.user);
      } catch {
        if (active) setUser(null);
      } finally {
        if (active) setReady(true);
      }
    }

    void load();
    const off = onAuthChange(() => void load());
    return () => {
      active = false;
      off();
    };
  }, []);

  return { user, ready };
}
