"use client";

import Link from "next/link";
import { useState } from "react";
import { faKey, faSpinner } from "@fortawesome/free-solid-svg-icons";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";

import { changePassword, setToken } from "@/lib/auth";

// PasswordForm is the one place a password is changed. Both the profile and the
// settings page render it, so the two cannot drift.
export function PasswordForm() {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [confirm, setConfirm] = useState("");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<string | null>(null);
  const [failed, setFailed] = useState(false);
  // A revoked or expired token looks like "sign in first". That is not a
  // password error, so say what happened and offer the way back in.
  const [expired, setExpired] = useState(false);

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    if (next !== confirm) {
      setFailed(true);
      setMessage("The new passwords do not match.");
      return;
    }
    setBusy(true);
    setFailed(false);
    setMessage(null);
    try {
      await changePassword(current, next);
      setCurrent("");
      setNext("");
      setConfirm("");
      setMessage("Password changed. Other devices were signed out.");
    } catch (err) {
      const text = err instanceof Error ? err.message : "Could not change the password.";
      if (/sign in|unauthorized|expired/i.test(text)) {
        setToken(null);
        setExpired(true);
        setMessage(null);
      } else {
        setFailed(true);
        setMessage(text);
      }
    } finally {
      setBusy(false);
    }
  }

  if (expired) {
    return (
      <section className="rounded-2xl border border-flag-400/30 bg-flag-400/[0.04] p-5">
        <h2 className="flex items-center gap-2 text-sm font-semibold text-flag-400">
          <FontAwesomeIcon icon={faKey} className="size-3" />
          Session ended
        </h2>
        <p className="mt-2 text-xs text-mist-300">
          This session was revoked or expired, so the password could not be
          changed. Sign in again and the form will work.
        </p>
        <Link
          href="/login?next=/settings"
          className="mt-3 inline-flex items-center gap-2 rounded-lg border border-turf-400/40 bg-turf-500/10 px-3 py-2 font-mono text-[10px] tracking-widest text-turf-200 uppercase hover:bg-turf-500/20"
        >
          sign in again
        </Link>
      </section>
    );
  }

  return (
    <section className="rounded-2xl border border-line bg-ink-900/50 p-5">
      <h2 className="flex items-center gap-2 text-sm font-semibold text-mist-100">
        <FontAwesomeIcon icon={faKey} className="size-3 text-mist-500" />
        Password
      </h2>
      <p className="mt-1 text-xs text-mist-500">
        Changing it signs out every other device. This one stays signed in.
      </p>
      <form onSubmit={submit} className="mt-3 grid gap-2 sm:grid-cols-3">
        <input
          type="password"
          value={current}
          onChange={(event) => setCurrent(event.target.value)}
          placeholder="current password"
          autoComplete="current-password"
          required
          className="rounded-lg border border-line bg-ink-950/60 px-3 py-2 text-sm text-mist-100 outline-none focus:border-turf-400/60"
        />
        <input
          type="password"
          value={next}
          onChange={(event) => setNext(event.target.value)}
          placeholder="new password (10+ chars)"
          autoComplete="new-password"
          minLength={10}
          required
          className="rounded-lg border border-line bg-ink-950/60 px-3 py-2 text-sm text-mist-100 outline-none focus:border-turf-400/60"
        />
        <input
          type="password"
          value={confirm}
          onChange={(event) => setConfirm(event.target.value)}
          placeholder="repeat new password"
          autoComplete="new-password"
          minLength={10}
          required
          className="rounded-lg border border-line bg-ink-950/60 px-3 py-2 text-sm text-mist-100 outline-none focus:border-turf-400/60"
        />
        <button
          type="submit"
          disabled={busy}
          className="rounded-lg border border-turf-400/40 bg-turf-500/10 px-3 py-2 font-mono text-[10px] tracking-widest text-turf-200 uppercase hover:bg-turf-500/20 disabled:opacity-60 sm:col-span-3"
        >
          <FontAwesomeIcon
            icon={busy ? faSpinner : faKey}
            className={`mr-2 size-3 ${busy ? "animate-spin" : ""}`}
          />
          {busy ? "saving" : "change password"}
        </button>
      </form>
      {message ? (
        <p className={`mt-2 text-xs ${failed ? "text-flag-400" : "text-turf-300"}`}>
          {message}
        </p>
      ) : null}
    </section>
  );
}
