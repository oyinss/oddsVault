"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import {
  faArrowRightFromBracket,
  faCalendarDays,
  faCircleCheck,
  faCircleXmark,
  faCircleMinus,
  faCircleQuestion,
  faEnvelope,
  faFloppyDisk,
  faGear,
  faShieldHalved,
  faUser,
} from "@fortawesome/free-solid-svg-icons";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";

import { SiteHeader } from "@/components/site-header";
import { LoadingNote } from "@/components/loading-note";
import { formatMoney, formatMoment } from "@/lib/api";
import { fetchMe, getToken, logout, updatePaperStake, type Me } from "@/lib/auth";
import { AvatarUploader } from "@/features/auth/avatar";

export default function ProfilePage() {
  const [state, setState] = useState<{ me: Me | null; error: string | null }>({
    me: null,
    error: null,
  });
  const [loading, setLoading] = useState(true);
  const [signedOut, setSignedOut] = useState(false);

  useEffect(() => {
    let active = true;
    if (!getToken()) {
      setSignedOut(true);
      setLoading(false);
      return;
    }
    fetchMe()
      .then((me) => active && setState({ me, error: null }))
      .catch(
        (err) =>
          active &&
          setState({
            me: null,
            error: err instanceof Error ? err.message : "could not load profile",
          }),
      )
      .finally(() => active && setLoading(false));
    return () => {
      active = false;
    };
  }, []);

  async function signOut() {
    await logout();
    setSignedOut(true);
    setState({ me: null, error: null });
  }

  async function refresh() {
    try {
      const me = await fetchMe();
      setState({ me, error: null });
    } catch (err) {
      setState({
        me: null,
        error: err instanceof Error ? err.message : "could not load profile",
      });
    }
  }

  return (
    <>
      <SiteHeader />
      <main className="mx-auto w-full max-w-4xl px-4 py-10 sm:px-6">
        {loading ? <LoadingNote label="Reading your profile…" /> : null}

        {signedOut && !loading ? (
          <div className="rounded-2xl border border-line bg-ink-900/60 p-6">
            <p className="font-mono text-[10px] tracking-widest text-turf-300 uppercase">
              Account
            </p>
            <h1 className="mt-1 text-2xl font-bold tracking-tight">Your profile</h1>
            <p className="mt-2 text-sm text-mist-400">
              Sign in to see your record across the corner board and the paper
              picks.
            </p>
            <Link
              href="/login?next=/profile"
              className="mt-4 inline-flex items-center gap-2 rounded-lg border border-turf-400/40 bg-turf-500/10 px-3 py-2 font-mono text-[11px] tracking-widest text-turf-200 uppercase hover:bg-turf-500/20"
            >
              <FontAwesomeIcon icon={faUser} className="size-3" />
              sign in
            </Link>
          </div>
        ) : null}

        {state.error && !loading ? (
          <div className="rounded-2xl border border-flag-400/30 bg-flag-400/[0.04] p-6">
            <p className="text-sm font-medium text-flag-400">{state.error}</p>
            <Link href="/login?next=/profile" className="mt-3 inline-block text-xs text-turf-300">
              Sign in again
            </Link>
          </div>
        ) : null}

        {state.me ? <ProfileBody me={state.me} onSignOut={signOut} onUpdated={refresh} /> : null}
      </main>
    </>
  );
}

const STATUS_ICON: Record<string, typeof faCircleCheck> = {
  won: faCircleCheck,
  lost: faCircleXmark,
  void: faCircleMinus,
  pending: faCircleQuestion,
  unknown: faCircleQuestion,
};

function ProfileBody({
  me,
  onSignOut,
  onUpdated,
}: {
  me: Me;
  onSignOut: () => void;
  onUpdated: () => void;
}) {
  const { user, profile } = me;
  const settled = profile.won + profile.lost;
  const hitRate = settled > 0 ? Math.round((100 * profile.won) / settled) : null;
  const [stake, setStake] = useState(String(user.paper_stake ?? 1000));
  const [savingStake, setSavingStake] = useState(false);
  const [stakeNote, setStakeNote] = useState<{ ok: boolean; text: string } | null>(
    null,
  );

  async function saveStake() {
    const amount = Number(stake);
    if (!Number.isFinite(amount) || amount <= 0 || amount > 1_000_000) {
      setStakeNote({ ok: false, text: "Enter an amount between 1 and 1,000,000." });
      return;
    }
    setSavingStake(true);
    setStakeNote(null);
    try {
      await updatePaperStake(amount);
      setStakeNote({ ok: true, text: "Saved." });
      onUpdated();
    } catch (err) {
      setStakeNote({
        ok: false,
        text: err instanceof Error ? err.message : "Could not save the stake.",
      });
    } finally {
      setSavingStake(false);
    }
  }

  return (
    <div className="space-y-5">
      <section className="rounded-2xl border border-line bg-ink-900/60 p-5">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="flex items-center gap-3">
            <AvatarUploader user={user} onUpdated={onUpdated} />
            <div>
              <h1 className="text-xl font-bold tracking-tight">{user.display_name}</h1>
              <p className="font-mono text-[11px] text-mist-500">@{user.username}</p>
            </div>
          </div>
          <button
            type="button"
            onClick={onSignOut}
            className="inline-flex items-center gap-2 rounded-lg border border-line px-3 py-1.5 font-mono text-[10px] tracking-widest text-mist-400 uppercase hover:text-mist-100"
          >
            <FontAwesomeIcon icon={faArrowRightFromBracket} className="size-3" />
            sign out
          </button>
        </div>
        <dl className="mt-4 grid gap-2 font-mono text-[11px] sm:grid-cols-3">
          <div className="rounded-lg border border-line bg-ink-950/40 px-3 py-2">
            <dt className="flex items-center gap-1.5 text-[9px] tracking-widest text-mist-500 uppercase">
              <FontAwesomeIcon icon={faEnvelope} className="size-2.5 text-mist-400" />
              email
            </dt>
            <dd className="mt-0.5 text-mist-100">{user.email ?? "not set"}</dd>
          </div>
          <div className="rounded-lg border border-line bg-ink-950/40 px-3 py-2">
            <dt className="flex items-center gap-1.5 text-[9px] tracking-widest text-mist-500 uppercase">
              <FontAwesomeIcon icon={faShieldHalved} className="size-2.5 text-mist-400" />
              role
            </dt>
            <dd className="mt-0.5 text-mist-100 capitalize">{user.role}</dd>
          </div>
          <div className="rounded-lg border border-line bg-ink-950/40 px-3 py-2">
            <dt className="flex items-center gap-1.5 text-[9px] tracking-widest text-mist-500 uppercase">
              <FontAwesomeIcon icon={faCalendarDays} className="size-2.5 text-mist-400" />
              member since
            </dt>
            <dd className="mt-0.5 text-mist-100">{formatMoment(user.created_at)}</dd>
          </div>
        </dl>
      </section>

      <section className="rounded-2xl border border-line bg-ink-900/50 p-5">
        <h2 className="text-sm font-semibold text-mist-100">Paper pick stake</h2>
        <p className="mt-1 text-xs leading-relaxed text-mist-500">
          A flat amount used only to read your paper picks as money, so you can
          see whether the record is making progress. Nothing is staked and it
          never touches the bet journal.
        </p>
        <div className="mt-3 flex flex-wrap items-end gap-2">
          <label className="flex flex-col gap-1 font-mono text-[9px] tracking-widest text-mist-500 uppercase">
            per pick (NGN)
            <input
              type="number"
              min={1}
              max={1000000}
              step="50"
              value={stake}
              onChange={(event) => setStake(event.target.value)}
              className="w-40 rounded-md border border-line bg-ink-900 px-2.5 py-1.5 font-mono text-sm text-mist-100 outline-none focus:border-turf-400/50"
            />
          </label>
          <button
            type="button"
            onClick={() => void saveStake()}
            disabled={savingStake}
            className="inline-flex items-center gap-2 rounded-md border border-turf-400/40 bg-turf-500/10 px-3 py-1.5 font-mono text-[10px] tracking-widest text-turf-200 uppercase hover:bg-turf-500/20 disabled:opacity-60"
          >
            <FontAwesomeIcon icon={faFloppyDisk} className="size-3" />
            {savingStake ? "saving" : "save"}
          </button>
          {stakeNote ? (
            <span
              className={`font-mono text-[10px] ${stakeNote.ok ? "text-turf-300" : "text-flag-400"}`}
            >
              {stakeNote.text}
            </span>
          ) : null}
        </div>
      </section>

      <section className="rounded-2xl border border-line bg-ink-900/50 p-5">
        <h2 className="text-sm font-semibold text-mist-100">Corner record</h2>
        <p className="mt-1 text-xs text-mist-500">
          From journal legs attributed to @{profile.username}. Paper picks are
          unattributed and not counted here.
        </p>
        <div className="mt-3 grid grid-cols-2 gap-2 sm:grid-cols-4">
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
                  icon={STATUS_ICON[leg.status] ?? faCircleQuestion}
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

      <section className="rounded-2xl border border-line bg-ink-900/50 p-5">
        <h2 className="flex items-center gap-2 text-sm font-semibold text-mist-100">
          <FontAwesomeIcon icon={faGear} className="size-3 text-mist-500" />
          Password and security
        </h2>
        <p className="mt-1 text-xs text-mist-500">
          Change your password and review your session from Settings.
        </p>
        <Link
          href="/settings"
          className="mt-3 inline-flex items-center gap-2 rounded-lg border border-line px-3 py-1.5 font-mono text-[10px] tracking-widest text-mist-300 uppercase hover:text-mist-100"
        >
          <FontAwesomeIcon icon={faGear} className="size-3" />
          open settings
        </Link>
      </section>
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
      <p className="font-mono text-[9px] tracking-widest text-mist-500 uppercase">
        {label}
      </p>
      <p className={`mt-0.5 font-mono text-base tabular-nums ${tone}`}>{value}</p>
      {note ? <p className="font-mono text-[9px] text-mist-600">{note}</p> : null}
    </div>
  );
}
