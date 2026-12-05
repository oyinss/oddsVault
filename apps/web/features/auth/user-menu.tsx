"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import {
  faArrowRightFromBracket,
  faGear,
  faUser,
} from "@fortawesome/free-solid-svg-icons";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";

import { Avatar } from "@/features/auth/avatar";
import { useAuthUser } from "@/features/auth/use-auth-user";
import { logout } from "@/lib/auth";

// UserMenu is the account corner of the navigation. It reads the token, not a
// provider, so a sign-in in another tab shows up here too.
export function UserMenu({ variant }: { variant: "sidebar" | "drawer" }) {
  const { user, ready } = useAuthUser();
  const router = useRouter();

  async function signOut() {
    await logout();
    router.push("/");
  }

  if (!ready) {
    return variant === "sidebar" ? (
      <div className="h-11 animate-pulse rounded-lg border border-line bg-ink-900/60" />
    ) : null;
  }

  if (!user) {
    return variant === "sidebar" ? (
      <Link
        href="/login?next=/profile"
        className="flex items-center gap-3 rounded-lg border border-line px-3 py-2 text-sm font-semibold text-mist-200 transition hover:bg-raised hover:text-mist-100"
      >
        <span className="grid size-7 shrink-0 place-items-center rounded-md border border-line bg-raised text-mist-400">
          <FontAwesomeIcon icon={faUser} className="size-3" />
        </span>
        Sign in
      </Link>
    ) : (
      <li>
        <Link
          href="/login?next=/profile"
          onClick={() => undefined}
          className="flex items-center gap-3 rounded-lg px-3 py-2.5 text-sm font-semibold text-mist-200 hover:bg-raised"
        >
          <span className="grid size-8 shrink-0 place-items-center rounded-md border border-line bg-raised text-mist-400">
            <FontAwesomeIcon icon={faUser} style={{ width: 13, height: 13 }} />
          </span>
          <span className="flex-1">Sign in</span>
        </Link>
      </li>
    );
  }

  const avatar = (
    <Avatar
      username={user.username}
      displayName={user.display_name || user.username}
      updatedAt={user.avatar_updated_at}
      className="size-8 text-xs"
    />
  );

  if (variant === "sidebar") {
    return (
      <div className="rounded-lg border border-line bg-ink-900/60 p-2">
        <Link href="/profile" className="flex items-center gap-2.5">
          {avatar}
          <span className="min-w-0 flex-1">
            <span className="block truncate text-sm font-semibold text-mist-100">
              {user.display_name}
            </span>
            <span className="block truncate font-mono text-[10px] text-mist-500">
              @{user.username}
            </span>
          </span>
        </Link>
        <div className="mt-2 flex items-center gap-1">
          <Link
            href="/profile"
            className="flex-1 rounded-md border border-line px-2 py-1 text-center font-mono text-[9px] tracking-widest text-mist-400 uppercase hover:text-mist-100"
          >
            profile
          </Link>
          <Link
            href="/settings"
            title="Settings"
            aria-label="Settings"
            className="grid size-6 place-items-center rounded-md border border-line text-mist-500 hover:text-mist-100"
          >
            <FontAwesomeIcon icon={faGear} className="size-2.5" />
          </Link>
          <button
            type="button"
            onClick={() => void signOut()}
            title="Sign out"
            aria-label="Sign out"
            className="grid size-6 place-items-center rounded-md border border-line text-mist-500 hover:text-loss-300"
          >
            <FontAwesomeIcon icon={faArrowRightFromBracket} className="size-2.5" />
          </button>
        </div>
      </div>
    );
  }

  return (
    <li className="mt-2 border-t border-line pt-2">
      <Link
        href="/profile"
        className="flex items-center gap-3 rounded-lg px-3 py-2.5 text-sm font-semibold text-mist-100 hover:bg-raised"
      >
        {avatar}
        <span className="min-w-0 flex-1">
          <span className="block truncate">{user.display_name}</span>
          <span className="block truncate font-mono text-[10px] text-mist-500">
            @{user.username}
          </span>
        </span>
      </Link>
      <Link
        href="/settings"
        className="flex w-full items-center gap-3 rounded-lg px-3 py-2 font-mono text-[10px] tracking-widest text-mist-500 uppercase hover:text-mist-100"
      >
        <FontAwesomeIcon icon={faGear} className="size-3" />
        settings
      </Link>
      <button
        type="button"
        onClick={() => void signOut()}
        className="flex w-full items-center gap-3 rounded-lg px-3 py-2 font-mono text-[10px] tracking-widest text-mist-500 uppercase hover:text-loss-300"
      >
        <FontAwesomeIcon icon={faArrowRightFromBracket} className="size-3" />
        sign out
      </button>
    </li>
  );
}
