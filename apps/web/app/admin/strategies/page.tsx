"use client";

import { useEffect, useState } from "react";
import { faChartColumn } from "@fortawesome/free-solid-svg-icons";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";

import { LoadingNote } from "@/components/loading-note";
import { SiteHeader } from "@/components/site-header";
import { getToken } from "@/lib/auth";

type Stats = {
  strategy: string;
  n: number;
  fixtures: number;
  won: number;
  lost: number;
  push: number;
  win_pct: number;
  win_low: number;
  win_high: number;
  roi_pct: number;
  drawdown_pct: number;
};

type LeagueQuality = {
  competition_id: number;
  competition: string;
  fixtures: number;
  fulltime_pct: number;
  periods_pct: number;
  live_pct: number;
  freshness_hours: number;
  quality_score: number;
  legs: number;
  won: number;
  lost: number;
  under_win_pct: number | null;
  under_roi_pct: number | null;
};

export default function StrategiesPage() {
  const [v1, setV1] = useState<Stats | null>(null);
  const [v2, setV2] = useState<Stats | null>(null);
  const [leagues, setLeagues] = useState<LeagueQuality[] | null>(null);
  const [showAllLeagues, setShowAllLeagues] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    const url = process.env.NEXT_PUBLIC_API_BASE_URL ?? "";
    if (!getToken()) {
      setError("Sign in as an admin to read strategy stats.");
      return;
    }
    Promise.all([
      fetch(`${url}/api/v1/admin/strategies`, {
        headers: { Authorization: `Bearer ${getToken()}` },
      }).then(async (res) => {
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        return res.json() as Promise<{
          v1: Stats;
          v2: Stats;
          league_quality: LeagueQuality[];
        }>;
      }),
    ])
      .then(([data]) => {
        if (!active) return;
        setV1(data.v1);
        setV2(data.v2);
        setLeagues(data.league_quality);
      })
      .catch((err: unknown) => {
        if (!active) return;
        setError(err instanceof Error ? err.message : "could not load strategies");
      });
    return () => {
      active = false;
    };
  }, []);

  if (error || !v1 || !v2 || !leagues) {
    return (
      <>
        <SiteHeader />
        <main className="mx-auto max-w-6xl px-4 py-12 sm:px-6">
          {error ? (
            <p className="text-sm text-flag-400">{error}</p>
          ) : (
            <LoadingNote label="Loading strategy comparison…" />
          )}
        </main>
      </>
    );
  }

  const card = (title: string, s: Stats, blurb: string) => (
    <div className="rounded-2xl border border-line bg-ink-900/50 p-4">
      <p className="font-mono text-[10px] tracking-widest text-mist-500 uppercase">{title}</p>
      <p className="mt-1 text-xs text-mist-400">{blurb}</p>
      <div className="mt-3 grid grid-cols-3 gap-2 font-mono text-xs">
        <span>Settled<br /><b className="text-base">{s.n}</b><br /><span className="text-mist-500">{s.fixtures} fixtures</span></span>
        <span>Win rate<br /><b className="text-base">{s.win_pct.toFixed(1)}%</b><br /><span className="text-mist-500">95% CI {s.win_low.toFixed(0)}–{s.win_high.toFixed(0)}</span></span>
        <span>ROI<br /><b className={`text-base ${s.roi_pct >= 0 ? "text-turf-300" : "text-loss-300"}`}>{s.roi_pct >= 0 ? "+" : ""}{s.roi_pct.toFixed(1)}%</b><br /><span className="text-mist-500">drawdown {s.drawdown_pct.toFixed(0)}%</span></span>
      </div>
      <p className="mt-2 font-mono text-[10px] text-mist-500">
        {s.won}W · {s.lost}L · {s.push} push (flat stake)
      </p>
    </div>
  );

  return (
    <>
      <SiteHeader />
      <main className="mx-auto max-w-6xl px-4 py-8 sm:px-6">
        <p className="font-mono text-[11px] tracking-widest text-turf-300 uppercase">
          Admin · Strategy comparison
        </p>
        <h1 className="mt-2 text-3xl font-bold tracking-tight">Corner selection strategies</h1>
        <p className="mt-2 max-w-2xl text-sm leading-relaxed text-mist-300">
          V1 is the frozen pace-model journal. V2 is the shadow strategy
          (under corners, combined form sample 10–14) paper-tested on live
          fixtures — it never touches the journal. Win rate alone is not
          performance: ROI at actual recorded prices is the measure.
        </p>

        <div className="mt-6 grid gap-3 sm:grid-cols-2">
          {card("V1 · pace-model journal", v1, "Settled paper picks, all time.")}
          {card("V2 · shadow (under, form 10–14)", v2, "Shadow picks created on live fixtures. Frozen rule — do not retune mid-test.")}
        </div>

        <h2 className="mt-10 flex items-center gap-2 text-lg font-semibold">
          <FontAwesomeIcon icon={faChartColumn} className="size-4" />
          League data quality (latest profiles)
        </h2>
        <p className="mt-1 text-xs leading-relaxed text-mist-400">
          Coverage quality is separate from prediction performance: a
          well-covered league is not automatically a profitable one.
        </p>
        <div className="mt-4 overflow-x-auto rounded-2xl border border-line bg-ink-900/50">
          <table className="w-full text-left font-mono text-xs">
            <thead>
              <tr className="text-mist-500 uppercase">
                <th className="p-2">League</th>
                <th className="p-2">Fixtures</th>
                <th className="p-2">Full-time cov</th>
                <th className="p-2">Period cov</th>
                <th className="p-2">Live cov</th>
                <th className="p-2">Freshness h</th>
                <th className="p-2">Quality</th>
                <th className="p-2">Under WR</th>
                <th className="p-2">Under ROI</th>
              </tr>
            </thead>
            <tbody>
              {(showAllLeagues ? leagues : leagues.slice(0, 30)).map((l) => (
                <tr key={l.competition_id} className="border-t border-line text-mist-200">
                  <td className="p-2">{l.competition}</td>
                  <td className="p-2">{l.fixtures}</td>
                  <td className="p-2">{l.fulltime_pct.toFixed(0)}%</td>
                  <td className="p-2">{l.periods_pct.toFixed(0)}%</td>
                  <td className="p-2">{l.live_pct.toFixed(0)}%</td>
                  <td className="p-2">{l.freshness_hours.toFixed(0)}</td>
                  <td className="p-2 font-bold text-turf-300">{l.quality_score.toFixed(0)}</td>
                  <td className="p-2">{l.under_win_pct != null ? `${l.under_win_pct.toFixed(1)}%` : "—"}</td>
                  <td className="p-2">{l.under_roi_pct != null ? `${l.under_roi_pct >= 0 ? "+" : ""}${l.under_roi_pct.toFixed(1)}%` : "—"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {leagues.length > 30 ? (
          <button
            type="button"
            onClick={() => setShowAllLeagues((current) => !current)}
            className="mt-3 rounded-xl border border-line-strong px-3 py-2 text-xs text-mist-200 transition hover:bg-raised"
          >
            {showAllLeagues ? `Show top 30 (of ${leagues.length})` : `Show all ${leagues.length} leagues`}
          </button>
        ) : null}
      </main>
    </>
  );
}
