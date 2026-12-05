"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import {
  faArrowRightFromBracket,
  faGear,
  faUser,
} from "@fortawesome/free-solid-svg-icons";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";

import { SiteHeader } from "@/components/site-header";
import { LoadingNote } from "@/components/loading-note";
import { PasswordForm } from "@/features/auth/password-form";
import { AvatarUploader } from "@/features/auth/avatar";
import { formatMoment } from "@/lib/api";
import { fetchMe, getToken, logout, type Me } from "@/lib/auth";

export default function SettingsPage() {
  const [me, setMe] = useState<Me | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [signedOut, setSignedOut] = useState(false);
  const [leaving, setLeaving] = useState(false);

  useEffect(() => {
    let active = true;
    if (!getToken()) {
      setSignedOut(true);
      setLoading(false);
      return;
    }
    fetchMe()
      .then((data) => active && setMe(data))
      .catch(
        (err) =>
          active &&
          setError(err instanceof Error ? err.message : "could not load settings"),
      )
      .finally(() => active && setLoading(false));
    return () => {
      active = false;
    };
  }, []);

  async function signOut() {
    setLeaving(true);
    await logout();
    setLeaving(false);
    setSignedOut(true);
    setMe(null);
  }

  async function refresh() {
    try {
      setMe(await fetchMe());
    } catch (err) {
      setError(err instanceof Error ? err.message : "could not load settings");
    }
  }

  return (
    <>
      <SiteHeader />
      <main className="mx-auto w-full max-w-3xl px-4 py-10 sm:px-6">
        <p className="font-mono text-[10px] tracking-widest text-turf-300 uppercase">
          Account
        </p>
        <h1 className="mt-1 text-2xl font-bold tracking-tight">Settings</h1>

        {loading ? <LoadingNote label="Reading your account…" /> : null}

        {signedOut && !loading ? (
          <div className="mt-4 rounded-2xl border border-line bg-ink-900/60 p-6">
            <p className="text-sm text-mist-300">Sign in to change your password.</p>
            <Link
              href="/login?next=/settings"
              className="mt-3 inline-flex items-center gap-2 rounded-lg border border-turf-400/40 bg-turf-500/10 px-3 py-2 font-mono text-[11px] tracking-widest text-turf-200 uppercase hover:bg-turf-500/20"
            >
              <FontAwesomeIcon icon={faUser} className="size-3" />
              sign in
            </Link>
          </div>
        ) : null}

        {error && !loading ? (
          <div className="mt-4 rounded-2xl border border-flag-400/30 bg-flag-400/[0.04] p-6">
            <p className="text-sm text-flag-400">{error}</p>
            <Link href="/login?next=/settings" className="mt-3 inline-block text-xs text-turf-300">
              Sign in again
            </Link>
          </div>
        ) : null}

        {me ? (
          <div className="mt-4 space-y-4">
            <section className="rounded-2xl border border-line bg-ink-900/60 p-5">
              <h2 className="text-sm font-semibold text-mist-100">Account</h2>
              <div className="mt-3 flex flex-wrap items-start gap-4">
                <AvatarUploader user={me.user} onUpdated={() => void refresh()} />
                <dl className="grid min-w-0 flex-1 gap-2 font-mono text-[11px] sm:grid-cols-3">
                <Field label="username" value={`@${me.user.username}`} />
                <Field label="email" value={me.user.email ?? "not set"} />
                <Field label="role" value={me.user.role} />
                <Field label="display name" value={me.user.display_name} />
                <Field label="member since" value={formatMoment(me.user.created_at)} />
                <div className="rounded-lg border border-line bg-ink-950/40 px-3 py-2">
                  <dt className="text-[9px] tracking-widest text-mist-500 uppercase">
                    public profile
                  </dt>
                  <dd className="mt-0.5">
                    <Link
                      href={`/u?name=${encodeURIComponent(me.user.username)}`}
                      className="text-turf-300 hover:text-turf-200"
                    >
                      /u?name={me.user.username}
                    </Link>
                  </dd>
                </div>
                </dl>
              </div>
              <p className="mt-3 text-xs text-mist-500">
                Email and username changes are not available yet. Ask for them and
                they will be applied with an audit entry.
              </p>
            </section>

            <PasswordForm />

            <section className="rounded-2xl border border-line bg-ink-900/50 p-5">
              <h2 className="flex items-center gap-2 text-sm font-semibold text-mist-100">
                <FontAwesomeIcon icon={faUser} className="size-3 text-mist-500" />
                Session
              </h2>
              <p className="mt-1 text-xs text-mist-500">
                Sessions last 30 days. Signing out revokes this device only; a
                password change revokes every other device.
              </p>
              <button
                type="button"
                onClick={() => void signOut()}
                disabled={leaving}
                className="mt-3 inline-flex items-center gap-2 rounded-lg border border-line px-3 py-1.5 font-mono text-[10px] tracking-widest text-mist-400 uppercase hover:text-mist-100 disabled:opacity-60"
              >
                <FontAwesomeIcon icon={faArrowRightFromBracket} className="size-3" />
                {leaving ? "signing out" : "sign out this device"}
              </button>
            </section>

            <p className="text-center text-xs text-mist-500">
              <Link href="/profile" className="text-turf-300 hover:text-turf-200">
                Back to your profile
              </Link>
            </p>
          </div>
        ) : null}
      </main>
    </>
  );
}

function Field({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-lg border border-line bg-ink-950/40 px-3 py-2">
      <dt className="text-[9px] tracking-widest text-mist-500 uppercase">{label}</dt>
      <dd className="mt-0.5 text-mist-100">{value}</dd>
    </div>
  );
}
