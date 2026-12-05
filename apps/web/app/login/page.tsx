"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import { faRightToBracket, faSpinner } from "@fortawesome/free-solid-svg-icons";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";

import { SiteHeader } from "@/components/site-header";
import { getToken, login } from "@/lib/auth";

function LoginForm() {
  const router = useRouter();
  const params = useSearchParams();
  const next = params.get("next") || "/profile";
  const [identifier, setIdentifier] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (getToken()) router.replace(next);
  }, [next, router]);

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await login(identifier.trim(), password);
      router.replace(next);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not sign in.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="mx-auto w-full max-w-sm rounded-2xl border border-line bg-ink-900/60 p-6">
      <p className="font-mono text-[10px] tracking-widest text-turf-300 uppercase">
        Account
      </p>
      <h1 className="mt-1 text-2xl font-bold tracking-tight">Sign in</h1>
      <p className="mt-1 text-sm text-mist-400">
        Use your username or email. Sessions last 30 days.
      </p>
      <form onSubmit={submit} className="mt-5 space-y-3">
        <label className="block">
          <span className="font-mono text-[10px] tracking-widest text-mist-500 uppercase">
            username or email
          </span>
          <input
            value={identifier}
            onChange={(event) => setIdentifier(event.target.value)}
            autoComplete="username"
            required
            className="mt-1 w-full rounded-lg border border-line bg-ink-950/60 px-3 py-2 text-sm text-mist-100 outline-none focus:border-turf-400/60"
          />
        </label>
        <label className="block">
          <span className="font-mono text-[10px] tracking-widest text-mist-500 uppercase">
            password
          </span>
          <input
            type="password"
            value={password}
            onChange={(event) => setPassword(event.target.value)}
            autoComplete="current-password"
            required
            className="mt-1 w-full rounded-lg border border-line bg-ink-950/60 px-3 py-2 text-sm text-mist-100 outline-none focus:border-turf-400/60"
          />
        </label>
        {error ? <p className="text-xs text-flag-400">{error}</p> : null}
        <button
          type="submit"
          disabled={busy}
          className="inline-flex w-full items-center justify-center gap-2 rounded-lg border border-turf-400/40 bg-turf-500/10 px-3 py-2 font-mono text-[11px] tracking-widest text-turf-200 uppercase transition hover:bg-turf-500/20 disabled:opacity-60"
        >
          <FontAwesomeIcon
            icon={busy ? faSpinner : faRightToBracket}
            className={`size-3 ${busy ? "animate-spin" : ""}`}
          />
          {busy ? "signing in" : "sign in"}
        </button>
      </form>
      <p className="mt-4 text-xs text-mist-500">
        Emife and paper are attribution labels without a login. Ask for a
        password to claim one.
      </p>
    </div>
  );
}

export default function LoginPage() {
  return (
    <>
      <SiteHeader />
      <main className="mx-auto w-full max-w-md px-6 py-12">
        <Suspense fallback={null}>
          <LoginForm />
        </Suspense>
        <p className="mx-auto mt-6 max-w-sm text-center text-xs text-mist-500">
          <Link href="/corners" className="text-turf-300 hover:text-turf-200">
            Back to the corner board
          </Link>
        </p>
      </main>
    </>
  );
}
