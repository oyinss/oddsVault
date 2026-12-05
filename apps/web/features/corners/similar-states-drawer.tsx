"use client";

import { useEffect, useState } from "react";
import {
  faChartLine,
  faSpinner,
  faTriangleExclamation,
  faXmark,
} from "@fortawesome/free-solid-svg-icons";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";

import { getSimilarStates, type SimilarStateResponse } from "@/lib/api";

const PROFILES = [
  { id: "corner_similarity_v1", label: "Default" },
  { id: "corner_similarity_strict_v1", label: "Strict" },
  { id: "corner_similarity_broad_v1", label: "Broad" },
];

const QUALITY_LABEL: Record<string, string> = {
  insufficient: "insufficient sample",
  very_low: "very low confidence",
  low: "low confidence",
  moderate: "moderate sample",
  stronger: "stronger sample",
};

function pct(value: number | null): string {
  return value === null ? "-" : `${Math.round(value * 100)}%`;
}

function num(value: number | null, digits = 1): string {
  return value === null ? "-" : value.toFixed(digits);
}

function diff(value: number | null): string {
  if (value === null) return "-";
  const points = Math.round(value * 100);
  return `${points > 0 ? "+" : ""}${points}pp`;
}

export function SimilarStatesDrawer({
  open,
  onClose,
  eventId,
  competitionId,
  minute,
  totalCorners,
  homeScore,
  awayScore,
  line,
  side,
  projection,
  modelProbability,
  odds,
}: {
  open: boolean;
  onClose: () => void;
  eventId: number;
  competitionId: number;
  minute: number | null;
  totalCorners: number | null;
  homeScore: number | null;
  awayScore: number | null;
  line: number;
  side: "over" | "under";
  projection: number | null;
  modelProbability: number | null;
  odds: number | null;
}) {
  const [profile, setProfile] = useState(PROFILES[0].id);
  const [chosenSide, setChosenSide] = useState<"over" | "under">(side);
  const [dedupe, setDedupe] = useState("closest_state_per_fixture");
  const [data, setData] = useState<SimilarStateResponse | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    setChosenSide(side);
  }, [side, open]);

  useEffect(() => {
    if (!open) return;
    let active = true;
    setLoading(true);
    setError(null);
    getSimilarStates({
      event_id: eventId,
      competition_id: competitionId || undefined,
      minute: minute ?? undefined,
      total_corners: totalCorners ?? undefined,
      home_score: homeScore ?? undefined,
      away_score: awayScore ?? undefined,
      line,
      selected_side: chosenSide,
      projection: projection ?? undefined,
      model_probability: modelProbability ?? undefined,
      bookmaker_odds: odds ?? undefined,
      profile,
      dedupe,
      limit: 10,
    })
      .then((response) => active && setData(response))
      .catch(
        (err) =>
          active &&
          setError(err instanceof Error ? err.message : "could not read history"),
      )
      .finally(() => active && setLoading(false));
    return () => {
      active = false;
    };
  }, [
    open,
    eventId,
    competitionId,
    minute,
    totalCorners,
    homeScore,
    awayScore,
    line,
    chosenSide,
    projection,
    modelProbability,
    odds,
    profile,
    dedupe,
  ]);

  if (!open) return null;

  const metrics = data?.metrics;
  const enough = data ? data.settled_sample_size >= 10 : false;

  return (
    <div className="fixed inset-0 z-[60] flex justify-end" role="dialog" aria-modal>
      <button
        type="button"
        aria-label="Close similar states"
        onClick={onClose}
        className="absolute inset-0 bg-ink-950/70 backdrop-blur-sm"
      />
      <aside className="relative flex h-full w-full max-w-xl flex-col overflow-y-auto border-l border-line bg-ink-900 shadow-2xl">
        <header className="sticky top-0 z-10 flex items-center justify-between border-b border-line bg-ink-900/95 px-4 py-3 backdrop-blur">
          <div>
            <p className="font-mono text-[9px] tracking-widest text-turf-300 uppercase">
              Empirical layer
            </p>
            <h2 className="flex items-center gap-2 text-base font-bold">
              <FontAwesomeIcon icon={faChartLine} className="size-4 text-turf-300" />
              Similar states
            </h2>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close"
            className="grid size-8 place-items-center rounded-lg border border-line text-mist-400 hover:text-mist-100"
          >
            <FontAwesomeIcon icon={faXmark} className="size-3.5" />
          </button>
        </header>

        <div className="space-y-4 px-4 py-4">
          <p className="text-xs leading-relaxed text-mist-400">
            What happened in earlier matches that looked like this one. This is
            not the model probability and never changes it.
          </p>

          <div className="flex flex-wrap items-center gap-2">
            <div className="flex overflow-hidden rounded-lg border border-line">
              {PROFILES.map((option) => (
                <button
                  key={option.id}
                  type="button"
                  onClick={() => setProfile(option.id)}
                  className={`px-2.5 py-1.5 font-mono text-[9px] tracking-widest uppercase transition ${
                    profile === option.id
                      ? "bg-turf-500/15 text-turf-200"
                      : "text-mist-400 hover:text-mist-100"
                  }`}
                >
                  {option.label}
                </button>
              ))}
            </div>
            <div className="flex overflow-hidden rounded-lg border border-line">
              {(["over", "under"] as const).map((option) => (
                <button
                  key={option}
                  type="button"
                  onClick={() => setChosenSide(option)}
                  className={`px-2.5 py-1.5 font-mono text-[9px] tracking-widest uppercase transition ${
                    chosenSide === option
                      ? "bg-turf-500/15 text-turf-200"
                      : "text-mist-400 hover:text-mist-100"
                  }`}
                >
                  {option}
                </button>
              ))}
            </div>
            <select
              value={dedupe}
              onChange={(event) => setDedupe(event.target.value)}
              aria-label="Fixture deduplication"
              className="rounded-lg border border-line bg-ink-950 px-2 py-1.5 font-mono text-[10px] text-mist-200"
            >
              <option value="closest_state_per_fixture">one per fixture (closest)</option>
              <option value="earliest_pick_per_fixture">one per fixture (earliest)</option>
              <option value="none">every snapshot</option>
            </select>
          </div>

          {loading ? (
            <p className="flex items-center gap-2 font-mono text-[10px] tracking-widest text-mist-400 uppercase">
              <FontAwesomeIcon icon={faSpinner} className="size-3 animate-spin" />
              reading history
            </p>
          ) : null}

          {error ? (
            <p className="flex items-start gap-2 rounded-lg border border-flag-400/30 bg-flag-400/[0.04] px-3 py-2 text-xs text-flag-400">
              <FontAwesomeIcon icon={faTriangleExclamation} className="mt-0.5 size-3 shrink-0" />
              {error}
            </p>
          ) : null}

          {data && metrics ? (
            <>
              <div className="rounded-xl border border-line bg-ink-950/50 px-4 py-3">
                <div className="flex flex-wrap items-baseline justify-between gap-2">
                  <div>
                    <p className="font-mono text-[9px] tracking-widest text-mist-500 uppercase">
                      historical hit rate
                    </p>
                    {enough && metrics.hit_rate !== null ? (
                      <p className="mt-0.5 font-mono text-2xl tabular-nums text-mist-100">
                        {pct(metrics.hit_rate)}
                        <span className="ml-2 text-[10px] font-normal tracking-widest text-mist-500 uppercase">
                          {metrics.settled_sample_size} settled
                        </span>
                      </p>
                    ) : (
                      <p className="mt-0.5 text-sm font-semibold text-flag-400">
                        {data.settled_sample_size === 0
                          ? "No settled state matches"
                          : "Insufficient sample"}
                        <span className="ml-2 text-[10px] font-normal text-mist-500">
                          · {data.settled_sample_size} settled state
                          {data.settled_sample_size === 1 ? "" : "s"}
                        </span>
                      </p>
                    )}
                  </div>
                  <span className="rounded border border-line px-2 py-0.5 font-mono text-[9px] tracking-widest text-mist-400 uppercase">
                    {QUALITY_LABEL[data.sample_quality] ?? data.sample_quality}
                  </span>
                </div>
                <p className="mt-2 text-[10px] text-mist-500">
                  {data.profile.name} v{data.profile.version} · {data.profile.description}
                </p>
              </div>

              <div className="grid grid-cols-2 gap-2">
                <Metric label="avg FT corners" value={num(metrics.average_final_corners)} />
                <Metric
                  label="avg remaining"
                  value={num(metrics.average_remaining_corners)}
                  note={
                    metrics.p25_remaining_corners !== null && metrics.p75_remaining_corners !== null
                      ? `${num(metrics.p25_remaining_corners)} to ${num(metrics.p75_remaining_corners)}`
                      : undefined
                  }
                />
                <Metric label="avg 2H corners" value={num(metrics.average_second_half_corners)} />
                <Metric
                  label={`${chosenSide} rate at ${line}`}
                  value={
                    enough
                      ? pct(
                          chosenSide === "over"
                            ? metrics.over_rate_at_selected_line
                            : metrics.under_rate_at_selected_line,
                        )
                      : "insufficient"
                  }
                  note={
                    enough
                      ? chosenSide === "over"
                        ? `under ${pct(metrics.under_rate_at_selected_line)}`
                        : `over ${pct(metrics.over_rate_at_selected_line)}`
                      : `${data.settled_sample_size} settled states`
                  }
                />
                <Metric
                  label="model vs history"
                  value={enough ? diff(metrics.historical_minus_model) : "insufficient"}
                  tone={
                    !enough || metrics.historical_minus_model === null
                      ? undefined
                      : metrics.historical_minus_model < -0.05
                        ? "text-loss-300"
                        : "text-mist-100"
                  }
                  note="history minus model probability"
                />
                <Metric
                  label="history vs price"
                  value={enough ? diff(metrics.historical_minus_implied) : "insufficient"}
                  note="history minus implied"
                />
              </div>

              <div className="rounded-lg border border-line bg-ink-950/40 px-3 py-2 font-mono text-[9px] leading-relaxed text-mist-500">
                {data.diagnostics.candidates} candidates before scoring ·{" "}
                {data.diagnostics.excluded_missing_required} dropped for missing required data ·{" "}
                {data.diagnostics.excluded_out_of_tolerance} outside tolerance ·{" "}
                {data.diagnostics.deduped_from} matched snapshots ·{" "}
                {data.diagnostics.dedupe.replaceAll("_", " ")}
                <br />
                cutoff {new Date(data.diagnostics.cutoff).toLocaleString("en-GB")}
                {data.diagnostics.leakage_guard
                  ? " · only matches finished before the cutoff"
                  : " · retrospective, no finish-time guard"}
              </div>

              {data.matches.length > 0 ? (
                <div className="overflow-x-auto rounded-xl border border-line">
                  <table className="w-full border-collapse text-left font-mono text-[10px]">
                    <thead>
                      <tr className="border-b border-line text-[8px] tracking-widest text-mist-500 uppercase">
                        <th className="px-2 py-1.5">match</th>
                        <th className="px-2 py-1.5 text-right">min</th>
                        <th className="px-2 py-1.5 text-right">score</th>
                        <th className="px-2 py-1.5 text-right">c</th>
                        <th className="px-2 py-1.5 text-right">line</th>
                        <th className="px-2 py-1.5 text-right">proj</th>
                        <th className="px-2 py-1.5 text-right">model</th>
                        <th className="px-2 py-1.5 text-right">ft</th>
                        <th className="px-2 py-1.5">result</th>
                        <th className="px-2 py-1.5 text-right">sim</th>
                      </tr>
                    </thead>
                    <tbody>
                      {data.matches.map((match) => (
                        <tr key={match.pick_id} className="border-b border-line/60 last:border-0">
                          <td className="max-w-[180px] truncate px-2 py-1.5 text-mist-200">
                            {match.home} v {match.away}
                          </td>
                          <td className="px-2 py-1.5 text-right text-mist-400">{match.minute ?? "-"}</td>
                          <td className="px-2 py-1.5 text-right text-mist-400">{match.score ?? "-"}</td>
                          <td className="px-2 py-1.5 text-right text-mist-400">{match.total_corners ?? "-"}</td>
                          <td className="px-2 py-1.5 text-right text-mist-300">
                            {match.side === "over" ? "O" : "U"} {match.line}
                          </td>
                          <td className="px-2 py-1.5 text-right text-mist-400">
                            {match.projection === null ? "-" : match.projection.toFixed(1)}
                          </td>
                          <td className="px-2 py-1.5 text-right text-mist-400">
                            {pct(match.model_probability)}
                          </td>
                          <td className="px-2 py-1.5 text-right text-mist-200">
                            {match.full_time_total_corners ?? "-"}
                          </td>
                          <td
                            className={`px-2 py-1.5 ${
                              match.result === "hit"
                                ? "text-turf-300"
                                : match.result === "miss"
                                  ? "text-loss-300"
                                  : "text-mist-500"
                            }`}
                          >
                            {match.result}
                          </td>
                          <td className="px-2 py-1.5 text-right text-mist-300">
                            {match.similarity.toFixed(2)}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              ) : null}

              <p className="text-[9px] leading-relaxed text-mist-600">
                The historical rate is the share of genuinely similar settled
                states that hit. It is a separate number from the model
                probability and the bookmaker's implied price, and it never
                rewrites the pick.
              </p>
            </>
          ) : null}
        </div>
      </aside>
    </div>
  );
}

function Metric({
  label,
  value,
  note,
  tone = "text-mist-100",
}: {
  label: string;
  value: string;
  note?: string;
  tone?: string;
}) {
  return (
    <div className="rounded-lg border border-line bg-ink-950/40 px-3 py-2">
      <p className="font-mono text-[8px] tracking-widest text-mist-500 uppercase">{label}</p>
      <p className={`mt-0.5 font-mono text-base tabular-nums ${tone}`}>{value}</p>
      {note ? <p className="font-mono text-[8px] text-mist-600">{note}</p> : null}
    </div>
  );
}
