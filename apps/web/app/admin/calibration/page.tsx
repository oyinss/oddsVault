"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { faChartLine, faUser } from "@fortawesome/free-solid-svg-icons";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";

import { LoadingNote } from "@/components/loading-note";
import { SiteHeader } from "@/components/site-header";
import {
  getCalibration,
  type CalibrationBucket,
  type CalibrationSegment,
} from "@/lib/api";
import { getToken } from "@/lib/auth";

const GROUPS = [
  { id: "", label: "All states" },
  { id: "minute_bucket", label: "Minute bucket" },
  { id: "line_bucket", label: "Line bucket" },
  { id: "score_state", label: "Score state" },
  { id: "competition", label: "Competition" },
  { id: "side", label: "Side" },
  { id: "first_half_bucket", label: "First-half corners" },
  { id: "match_period", label: "Match period" },
];

export default function CalibrationPage() {
  const [buckets, setBuckets] = useState<CalibrationBucket[] | null>(null);
  const [segments, setSegments] = useState<CalibrationSegment[]>([]);
  const [groupBy, setGroupBy] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [signedOut, setSignedOut] = useState(false);

  useEffect(() => {
    let active = true;
    if (!getToken()) {
      setSignedOut(true);
      return;
    }
    setBuckets(null);
    getCalibration(groupBy)
      .then((data) => {
        if (!active) return;
        setBuckets(data.buckets);
        setSegments(data.segments);
      })
      .catch((err) => {
        if (!active) return;
        const message = err instanceof Error ? err.message : "could not load calibration";
        if (message.includes("401")) setSignedOut(true);
        else setError(message);
      });
    return () => {
      active = false;
    };
  }, [groupBy]);

  return (
    <>
      <SiteHeader />
      <main className="mx-auto w-full max-w-5xl px-4 py-10 sm:px-6">
        <p className="font-mono text-[10px] tracking-widest text-turf-300 uppercase">
          Model evaluation
        </p>
        <h1 className="mt-1 flex items-center gap-2 text-2xl font-bold tracking-tight">
          <FontAwesomeIcon icon={faChartLine} className="size-5 text-turf-300" />
          Calibration
        </h1>
        <p className="mt-2 max-w-2xl text-sm text-mist-400">
          The chance the baseline model gave the picked side, against what
          actually happened. Every settled pick is counted, winners and losers.
          A negative difference means the model was overconfident in that bucket.
        </p>

        <div className="mt-4 flex flex-wrap items-center gap-2">
          <label className="font-mono text-[10px] tracking-widest text-mist-500 uppercase">
            segment
          </label>
          <select
            value={groupBy}
            onChange={(event) => setGroupBy(event.target.value)}
            className="rounded-lg border border-line bg-ink-900 px-3 py-1.5 text-xs text-mist-100"
          >
            {GROUPS.map((group) => (
              <option key={group.id} value={group.id}>
                {group.label}
              </option>
            ))}
          </select>
          <span className="font-mono text-[10px] text-mist-500">
            Calibration is still the model number, split by situation.
          </span>
        </div>

        {signedOut ? (
          <div className="mt-5 rounded-2xl border border-line bg-ink-900/60 p-6">
            <p className="text-sm text-mist-300">Sign in to read model calibration.</p>
            <Link
              href="/login?next=/admin/calibration"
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

        {!signedOut && !error && !buckets ? <LoadingNote label="Reading calibration…" /> : null}

        {buckets && groupBy === "" ? (
          <CalibrationTable rows={buckets} />
        ) : null}

        {buckets && groupBy !== "" ? (
          segments.length === 0 ? (
            <p className="mt-5 rounded-2xl border border-line bg-ink-900/50 p-5 text-sm text-mist-400">
              No settled picks carry that segmentation yet.
            </p>
          ) : (
            <div className="mt-5 space-y-4">
              {segments.map((segment) => (
                <section
                  key={segment.key}
                  className="rounded-2xl border border-line bg-ink-900/50 p-4"
                >
                  <h2 className="font-mono text-[10px] tracking-widest text-mist-300 uppercase">
                    {segment.key}
                  </h2>
                  <div className="mt-2">
                    <CalibrationTable rows={segment.buckets} dense />
                  </div>
                </section>
              ))}
            </div>
          )
        ) : null}

        {buckets && buckets.length === 0 ? (
          <p className="mt-5 rounded-2xl border border-line bg-ink-900/50 p-5 text-sm text-mist-400">
            No settled picks carry a model probability yet.
          </p>
        ) : null}
      </main>
    </>
  );
}

function CalibrationTable({
  rows,
  dense = false,
}: {
  rows: CalibrationBucket[];
  dense?: boolean;
}) {
  return (
    <div className="overflow-x-auto rounded-2xl border border-line bg-ink-900/50">
      <table className="w-full border-collapse text-left font-mono text-[11px]">
        <thead>
          <tr className="border-b border-line text-[9px] tracking-widest text-mist-500 uppercase">
            <th className="px-3 py-2">bucket</th>
            <th className="px-3 py-2 text-right">picks</th>
            <th className="px-3 py-2 text-right">wins</th>
            <th className="px-3 py-2 text-right">losses</th>
            <th className="px-3 py-2 text-right">pushes</th>
            <th className="px-3 py-2 text-right">hit rate</th>
            <th className="px-3 py-2 text-right">average</th>
            <th className="px-3 py-2 text-right">difference</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((bucket) => (
            <tr key={bucket.bucket} className="border-b border-line/60 last:border-0">
              <td className={`px-3 ${dense ? "py-1" : "py-2"} text-mist-200`}>{bucket.bucket}</td>
              <td className={`px-3 ${dense ? "py-1" : "py-2"} text-right tabular-nums text-mist-300`}>{bucket.predictions}</td>
              <td className={`px-3 ${dense ? "py-1" : "py-2"} text-right tabular-nums text-turf-300`}>{bucket.wins}</td>
              <td className={`px-3 ${dense ? "py-1" : "py-2"} text-right tabular-nums text-loss-300`}>{bucket.losses}</td>
              <td className={`px-3 ${dense ? "py-1" : "py-2"} text-right tabular-nums text-mist-500`}>{bucket.pushes}</td>
              <td className={`px-3 ${dense ? "py-1" : "py-2"} text-right tabular-nums text-mist-200`}>
                {bucket.hit_rate === null ? "-" : `${Math.round(bucket.hit_rate * 100)}%`}
              </td>
              <td className={`px-3 ${dense ? "py-1" : "py-2"} text-right tabular-nums text-mist-300`}>
                {bucket.average_predicted === null ? "-" : `${Math.round(bucket.average_predicted * 100)}%`}
              </td>
              <td
                className={`px-3 ${dense ? "py-1" : "py-2"} text-right tabular-nums ${
                  bucket.calibration_difference === null
                    ? "text-mist-500"
                    : bucket.calibration_difference < -0.05
                      ? "text-loss-300"
                      : bucket.calibration_difference > 0.05
                        ? "text-turf-300"
                        : "text-mist-300"
                }`}
              >
                {bucket.calibration_difference === null
                  ? "-"
                  : `${bucket.calibration_difference > 0 ? "+" : ""}${Math.round(
                      bucket.calibration_difference * 100,
                    )} pts`}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
