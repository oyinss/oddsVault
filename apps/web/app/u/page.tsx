"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import {
  faCircleCheck,
  faCircleMinus,
  faCircleQuestion,
  faCircleXmark,
  faUser,
} from "@fortawesome/free-solid-svg-icons";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";

import { LoadingNote } from "@/components/loading-note";
import { SiteHeader } from "@/components/site-header";
import { formatMoney, formatMoment } from "@/lib/api";
import { Avatar } from "@/features/auth/avatar";
import { fetchUserProfile, type ProfileRecord } from "@/lib/auth";

function UserView() {
  const params = useSearchParams();
  const name = (params.get("name") ?? "").trim();
  const [profile, setProfile] = useState<ProfileRecord | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    if (!name) {
      setError("No profile requested.");
      return;
    }
    fetchUserProfile(name)
      .then((data) => active && setProfile(data))
      .catch(
        (err) =>
          active &&
          setError(err instanceof Error ? err.message : "Could not read the profile."),
      );
    return () => {
      active = false;
    };
  }, [name]);

  if (error) {
    return (
      <div className="rounded-2xl border border-line bg-ink-900/60 p-6">
        <p className="text-sm text-mist-300">{error}</p>
        <Link href="/corners" className="mt-3 inline-block text-xs text-turf-300">
          Back to the corner board
        </Link>
      </div>
    );
  }
  if (!profile) return <LoadingNote label="Reading the record…" />;

  const settled = profile.won + profile.lost;
  const hitRate = settled > 0 ? Math.round((100 * profile.won) / settled) : null;

  return (
    <div className="space-y-5">
      <section className="rounded-2xl border border-line bg-ink-900/60 p-5">
        <div className="flex items-center gap-3">
          <Avatar
            username={profile.username}
            displayName={profile.display_name}
            updatedAt={profile.avatar_updated_at}
          />
          <div>
            <h1 className="text-xl font-bold tracking-tight">{profile.display_name}</h1>
            <p className="font-mono text-[11px] text-mist-500">
              @{profile.username} · member since {formatMoment(profile.member_since)}
            </p>
          </div>
        </div>
        <p className="mt-3 text-xs text-mist-500">
          Journal corner legs attributed to this name. Email and sign-in details
          stay private.
        </p>
      </section>

      <section className="rounded-2xl border border-line bg-ink-900/50 p-5">
        <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
          <Tile label="Corner legs" value={String(profile.corner_legs)} />
          <Tile label="Won" value={String(profile.won)} tone="text-turf-300" />
          <Tile label="Lost" value={String(profile.lost)} tone="text-loss-300" />
          <Tile
            label="Hit rate"
            value={hitRate === null ? "-" : `${hitRate}%`}
            note={settled > 0 ? `${settled} settled` : "nothing settled"}
          />
          <Tile label="Open" value={String(profile.pending)} />
          <Tile label="Void" value={String(profile.void)} />
          <Tile label="Slips" value={String(profile.bets)} />
          <Tile
            label="P/L"
            value={formatMoney(profile.profit_loss)}
            tone={profile.profit_loss >= 0 ? "text-turf-300" : "text-loss-300"}
          />
        </div>
      </section>

      <section className="rounded-2xl border border-line bg-ink-900/50 p-5">
        <h2 className="text-sm font-semibold text-mist-100">Recent corner legs</h2>
        {profile.recent.length === 0 ? (
          <p className="mt-2 text-xs text-mist-500">No corner legs attributed yet.</p>
        ) : (
          <ul className="mt-3 space-y-1.5">
            {profile.recent.map((leg, index) => (
              <li
                key={`${leg.event}-${index}`}
                className="flex flex-wrap items-baseline gap-x-2 rounded-lg border border-line bg-ink-950/40 px-3 py-1.5 font-mono text-[11px]"
              >
                <FontAwesomeIcon
                  icon={
                    leg.status === "won"
                      ? faCircleCheck
                      : leg.status === "lost"
                        ? faCircleXmark
                        : leg.status === "void"
                          ? faCircleMinus
                          : faCircleQuestion
                  }
                  className={`size-3 ${
                    leg.status === "won"
                      ? "text-turf-300"
                      : leg.status === "lost"
                        ? "text-loss-300"
                        : "text-mist-500"
                  }`}
                />
                <span className="min-w-0 flex-1 truncate text-mist-200">{leg.event}</span>
                <span className="text-mist-400">
                  {leg.side} {leg.line}
                </span>
                <span className="text-mist-500">{leg.odds.toFixed(2)}</span>
                {leg.placed_at ? (
                  <span className="text-mist-600">{formatMoment(leg.placed_at)}</span>
                ) : null}
              </li>
            ))}
          </ul>
        )}
      </section>

      <p className="text-center text-xs text-mist-500">
        <Link href="/profile" className="inline-flex items-center gap-1.5 text-turf-300 hover:text-turf-200">
          <FontAwesomeIcon icon={faUser} className="size-3" />
          Your account
        </Link>
      </p>
    </div>
  );
}

function Tile({
  label,
  value,
  tone = "text-mist-100",
  note,
}: {
  label: string;
  value: string;
  tone?: string;
  note?: string;
}) {
  return (
    <div className="rounded-lg border border-line bg-ink-950/40 px-3 py-2">
      <p className="font-mono text-[9px] tracking-widest text-mist-500 uppercase">{label}</p>
      <p className={`mt-0.5 font-mono text-base tabular-nums ${tone}`}>{value}</p>
      {note ? <p className="font-mono text-[9px] text-mist-600">{note}</p> : null}
    </div>
  );
}

export default function UserPage() {
  return (
    <>
      <SiteHeader />
      <main className="mx-auto w-full max-w-4xl px-4 py-10 sm:px-6">
        <Suspense fallback={<LoadingNote label="Reading the record…" />}>
          <UserView />
        </Suspense>
      </main>
    </>
  );
}
