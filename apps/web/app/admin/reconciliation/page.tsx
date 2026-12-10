"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import {
  faArrowsRotate,
  faSpinner,
  faTriangleExclamation,
  faUser,
} from "@fortawesome/free-solid-svg-icons";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";

import { LoadingNote } from "@/components/loading-note";
import { SiteHeader } from "@/components/site-header";
import {
  formatAge,
  getCornerReconciliation,
  getPaperSlips,
  retryCornerReconciliation,
  type PaperSlips,
  type ReconciliationRow,
} from "@/lib/api";
import { getToken } from "@/lib/auth";
import { useApiData } from "@/lib/use-api";

const REASON_LABEL: Record<string, string> = {
  pending: "not finished",
  final_score_pending: "not finished",
  final_corner_data_missing: "finished, no corner data",
  team_identity_mismatch: "team identity mismatch",
  provider_payload_missing: "no provider payload",
  provider_payload_not_terminal: "payload not terminal",
  provider_payload_invalid: "payload invalid",
  provider_corner_conflict: "provider conflict",
  fixture_identity_unresolved: "fixture unresolved",
  unsupported_quarter_line: "quarter line unsupported",
};

export default function ReconciliationPage() {
  const [rows, setRows] = useState<ReconciliationRow[]>([]);
  // Page the table: mounting all 200 rows at once made this admin page hang.
  const PAGE_SIZE = 25;
  const [visible, setVisible] = useState(PAGE_SIZE);
  const [counts, setCounts] = useState<Record<string, number>>({});
  const [reason, setReason] = useState("");
  const [provider, setProvider] = useState("");
  const [competition, setCompetition] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [signedOut, setSignedOut] = useState(false);
  const [busy, setBusy] = useState<number | null>(null);
  const [reloadKey, setReloadKey] = useState(0);

  useEffect(() => {
    if (!getToken()) {
      setSignedOut(true);
      setLoading(false);
      return;
    }
    let active = true;
    setLoading(true);
    getCornerReconciliation({
      reason_code: reason,
      provider,
      competition,
      limit: 200,
    })
      .then((data) => {
        if (!active) return;
        setRows(data.rows);
        setCounts(data.counts);
        setError(null);
      })
      .catch((err) => {
        if (!active) return;
        const message = err instanceof Error ? err.message : "could not read reconciliation";
        if (message.includes("401")) setSignedOut(true);
        else setError(message);
      })
      .finally(() => active && setLoading(false));
    return () => {
      active = false;
    };
  }, [reason, provider, competition, reloadKey]);

  async function retry(eventId: number) {
    setBusy(eventId);
    try {
      await retryCornerReconciliation(eventId);
      setReloadKey((value) => value + 1);
    } catch (err) {
      setError(err instanceof Error ? err.message : "retry failed");
    } finally {
      setBusy(null);
    }
  }

  return (
    <>
      <SiteHeader />
      <main className="mx-auto w-full max-w-6xl px-4 py-10 sm:px-6">
        <p className="font-mono text-[10px] tracking-widest text-turf-300 uppercase">
          Admin · Settlement
        </p>
        <h1 className="mt-1 flex items-center gap-2 text-2xl font-bold tracking-tight">
          <FontAwesomeIcon icon={faTriangleExclamation} className="size-5 text-flag-400" />
          Corner reconciliation
        </h1>
        <p className="mt-2 max-w-2xl text-sm text-mist-400">
          Finished fixtures that still have an unresolved corner pick, with the
          specific reason. A finished score is not a corner result; nothing here
          settles from a live count.
        </p>

        <SlipNeedsDataPanel />

        {signedOut ? (
          <div className="mt-5 rounded-2xl border border-line bg-ink-900/60 p-6">
            <p className="text-sm text-mist-300">Sign in to read reconciliation.</p>
            <Link
              href="/login?next=/admin/reconciliation"
              className="mt-3 inline-flex items-center gap-2 rounded-lg border border-turf-400/40 bg-turf-500/10 px-3 py-2 font-mono text-[11px] tracking-widest text-turf-200 uppercase hover:bg-turf-500/20"
            >
              <FontAwesomeIcon icon={faUser} className="size-3" />
              sign in
            </Link>
          </div>
        ) : null}

        {error ? (
          <p className="mt-5 rounded-2xl border border-flag-400/30 bg-flag-400/[0.04] p-5 text-sm text-flag-400">
            {error}
          </p>
        ) : null}

        {Object.keys(counts).length > 0 ? (
          <div className="mt-5 grid grid-cols-2 gap-2 sm:grid-cols-4">
            {Object.entries(counts)
              .sort((a, b) => b[1] - a[1])
              .map(([code, count]) => (
                <button
                  key={code}
                  type="button"
                  onClick={() => setReason(reason === code ? "" : code)}
                  className={`rounded-xl border px-3 py-2 text-left transition ${
                    reason === code
                      ? "border-flag-400/60 bg-flag-400/10"
                      : "border-line bg-ink-950/40 hover:border-flag-400/40"
                  }`}
                >
                  <span className="font-mono text-[9px] tracking-widest text-mist-500 uppercase">
                    {REASON_LABEL[code] ?? code}
                  </span>
                  <span className="mt-0.5 block font-mono text-lg tabular-nums text-mist-100">
                    {count}
                  </span>
                </button>
              ))}
          </div>
        ) : null}

        <div className="mt-4 flex flex-wrap items-center gap-2">
          <select
            value={reason}
            onChange={(event) => setReason(event.target.value)}
            className="rounded-lg border border-line bg-ink-900 px-3 py-1.5 text-xs text-mist-100"
          >
            <option value="">All reasons</option>
            {Object.keys(REASON_LABEL).map((code) => (
              <option key={code} value={code}>
                {REASON_LABEL[code]}
              </option>
            ))}
          </select>
          <select
            value={provider}
            onChange={(event) => setProvider(event.target.value)}
            className="rounded-lg border border-line bg-ink-900 px-3 py-1.5 text-xs text-mist-100"
          >
            <option value="">All providers</option>
            <option value="fotmob">FotMob</option>
            <option value="espn">ESPN</option>
            <option value="onexbet">1xBet</option>
          </select>
          <input
            value={competition}
            onChange={(event) => setCompetition(event.target.value)}
            placeholder="competition"
            className="w-48 rounded-lg border border-line bg-ink-900 px-3 py-1.5 text-xs text-mist-100 placeholder:text-mist-500"
          />
          <button
            type="button"
            onClick={() => setReloadKey((value) => value + 1)}
            className="inline-flex items-center gap-1.5 rounded-lg border border-line px-3 py-1.5 font-mono text-[10px] tracking-widest text-mist-400 uppercase hover:text-mist-100"
          >
            <FontAwesomeIcon icon={faArrowsRotate} className="size-3" />
            refresh
          </button>
        </div>

        {loading ? <LoadingNote label="Reading unresolved picks…" /> : null}

        {!loading && rows.length === 0 ? (
          <p className="mt-5 rounded-2xl border border-line bg-ink-900/50 p-5 text-sm text-mist-400">
            No unresolved corner picks match these filters.
          </p>
        ) : null}

        {rows.length > 0 ? (
          <div className="mt-4 overflow-x-auto rounded-2xl border border-line bg-ink-900/50">
            <table className="w-full border-collapse text-left font-mono text-[10px]">
              <thead>
                <tr className="border-b border-line text-[8px] tracking-widest text-mist-500 uppercase">
                  <th className="px-3 py-2">fixture</th>
                  <th className="px-3 py-2">kickoff</th>
                  <th className="px-3 py-2">status</th>
                  <th className="px-3 py-2">reason</th>
                  <th className="px-3 py-2 text-right">tries</th>
                  <th className="px-3 py-2">next</th>
                  <th className="px-3 py-2" />
                </tr>
              </thead>
              <tbody>
                {rows.slice(0, visible).map((row) => (
                  <tr key={row.pick_id} className="border-b border-line/60 last:border-0">
                    <td className="max-w-[260px] px-3 py-2">
                      <span className="block truncate text-mist-200">
                        {row.home} v {row.away}
                      </span>
                      <span className="block truncate text-[9px] text-mist-500">
                        {row.competition} · pick {row.pick_id}
                      </span>
                    </td>
                    <td className="px-3 py-2 text-mist-400">
                      {new Date(row.kickoff).toLocaleString("en-GB", {
                        day: "numeric",
                        month: "short",
                        hour: "2-digit",
                        minute: "2-digit",
                      })}
                    </td>
                    <td className="px-3 py-2 text-mist-300">{row.status}</td>
                    <td className="max-w-[260px] px-3 py-2">
                      <span className="block text-flag-400">{row.reason_code ?? "-"}</span>
                      {row.detail ? (
                        <span className="block truncate text-[9px] text-mist-500" title={row.detail}>
                          {row.detail}
                        </span>
                      ) : null}
                    </td>
                    <td className="px-3 py-2 text-right tabular-nums text-mist-400">{row.attempts}</td>
                    <td className="px-3 py-2 text-mist-500">
                      {row.next_attempt_at
                        ? new Date(row.next_attempt_at).toLocaleTimeString("en-GB", {
                            hour: "2-digit",
                            minute: "2-digit",
                          })
                        : "stopped"}
                    </td>
                    <td className="px-3 py-2 text-right">
                      <button
                        type="button"
                        onClick={() => void retry(row.event_id)}
                        disabled={busy === row.event_id}
                        className="inline-flex items-center gap-1.5 rounded-md border border-line px-2 py-1 font-mono text-[9px] tracking-widest text-mist-400 uppercase hover:text-mist-100 disabled:opacity-60"
                      >
                        <FontAwesomeIcon
                          icon={busy === row.event_id ? faSpinner : faArrowsRotate}
                          className={`size-2.5 ${busy === row.event_id ? "animate-spin" : ""}`}
                        />
                        retry
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : null}

        {visible < rows.length ? (
          <div className="mt-4 text-center">
            <button
              type="button"
              onClick={() => setVisible((v) => v + PAGE_SIZE)}
              className="rounded-lg border border-line px-4 py-2 font-mono text-[11px] tracking-widest text-mist-300 uppercase transition hover:border-turf-400/40 hover:text-turf-200"
            >
              show more ({Math.min(visible, rows.length)} of {rows.length})
            </button>
          </div>
        ) : null}
      </main>
    </>
  );
}

// SlipNeedsDataPanel gives the operator visibility of accumulators whose legs
// are still waiting on a verified final corner pair. The single-pick list above
// does not include them, so they would otherwise be invisible in admin.
function SlipNeedsDataPanel() {
  const { data, loading } = useApiData<PaperSlips | null>(
    "admin-paper-slips",
    () => getPaperSlips(100),
    { refreshMs: 60000 },
  );
  const needing = (data?.slips ?? []).filter(
    (slip) => slip.status === "needs_data",
  );
  if (loading && !data) return null;
  if (needing.length === 0) return null;
  return (
    <section className="mt-5 rounded-2xl border border-flag-400/30 bg-flag-400/[0.04] p-4">
      <h2 className="font-mono text-[10px] tracking-widest text-flag-400 uppercase">
        Paper slips needing data · {needing.length}
      </h2>
      <p className="mt-1 text-xs leading-relaxed text-mist-400">
        Accumulators whose legs have finished but have no verified final corner
        pair. A live count never settles one.
      </p>
      <ul className="mt-3 space-y-1.5">
        {needing.map((slip) => (
          <li
            key={slip.id}
            className="flex flex-wrap items-baseline gap-2 rounded-lg border border-line bg-ink-900/50 px-3 py-2 font-mono text-[10px] text-mist-300"
          >
            <span className="text-flag-400">slip #{slip.id}</span>
            <span>{slip.leg_count} legs</span>
            <span>
              {slip.legs.filter((leg) => leg.status === "needs_data").length}{" "}
              legs without a final
            </span>
            <span className="text-mist-500">
              recorded {formatAge(slip.created_at)}
            </span>
          </li>
        ))}
      </ul>
      <Link
        href="/my-bets/?view=slips"
        className="mt-3 inline-flex items-center gap-2 rounded-lg border border-turf-400/40 px-3 py-1.5 font-mono text-[10px] tracking-widest text-turf-200 uppercase hover:bg-turf-500/10"
      >
        open paper slips
      </Link>
    </section>
  );
}
