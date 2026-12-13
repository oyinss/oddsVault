"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import {
  faBullseye,
  faChartLine,
  faClock,
  faFilePen,
  faCircleCheck,
  faCircleMinus,
  faCircleQuestion,
  faCircleXmark,
  faGaugeHigh,
  faPenToSquare,
  faTrashCan,
  faTriangleExclamation,
  faTrophy,
  faCopy,
  faCheck,
} from "@fortawesome/free-solid-svg-icons";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import type { IconDefinition } from "@fortawesome/free-solid-svg-icons";

import { TeamCrest } from "@/components/team-crest";
import { absoluteAsset, formatAge, type PaperPick } from "@/lib/api";
import {
  baseRatePercent,
  impliedPercent,
  priceGapPoints,
} from "@/lib/corner-base-rates";
import {
  PAPER_PICK_STAT_FIELDS,
  formatStatValue,
} from "@/lib/paper-pick-stats";

const STATUS_STYLES: Record<PaperPick["status"], string> = {
  pending: "border-line text-mist-300",
  needs_data: "border-flag-400/40 bg-flag-400/[0.06] text-flag-400",
  won: "border-turf-400/40 bg-turf-500/10 text-turf-300",
  lost: "border-loss-400/40 bg-loss-400/10 text-loss-300",
  push: "border-line text-mist-300",
  void: "border-line text-mist-400",
};

// One glyph per outcome so a card can be read at a glance without parsing the
// word, and the icons stay monochrome so the status colour still leads.
// needsDataReason turns the audit's machine reason into the sentence a person
// needs. The raw code stays in the tooltip so it can still be traced in the
// journal, but it is never the headline.
const NEEDS_DATA_REASONS: Record<string, { title: string; hint: string }> = {
  provider_payload_missing: {
    title: "no final corner count published",
    hint: "None of the reachable providers carried a full-time corner pair for this fixture. Use the final button to record a pair you checked, or leave it out of training.",
  },
  final_corner_data_missing: {
    title: "the result came without corners",
    hint: "A provider confirmed the final score but published no corner statistics. Use the final button to record the pair you checked.",
  },
  team_identity_mismatch: {
    title: "the provider fixture did not line up",
    hint: "The published names or kickoff did not match this pick, so its corners were not trusted. Link the provider spelling, or record the pair with the final button.",
  },
  provider_payload_not_terminal: {
    title: "the response was not full time",
    hint: "The stored payload did not confirm regular time, so it cannot settle this pick.",
  },
  provider_payload_invalid: {
    title: "the provider response could not be read",
    hint: "The stored payload failed the corner decode. Use the final button to record the pair you checked.",
  },
  provider_corner_conflict: {
    title: "two sources disagree on the corners",
    hint: "Verified providers published different full-time pairs. Record the pair you trust with the final button, and name the source.",
  },
  final_score_pending: {
    title: "the match has not finished",
    hint: "There is no final score yet, so there is nothing to settle.",
  },
  fixture_identity_unresolved: {
    title: "the fixture has no kickoff",
    hint: "Without a kickoff the result cannot be tied to this pick. Fix the fixture time first.",
  },
};

function needsDataReason(code: string | null) {
  if (code && NEEDS_DATA_REASONS[code]) return NEEDS_DATA_REASONS[code];
  return {
    title: "final corner data is missing",
    hint: "No verified full-time corner pair is stored for this fixture. Use the final button to record the pair you checked.",
  };
}

export const STATUS_ICONS: Record<PaperPick["status"], IconDefinition> = {
  pending: faClock,
  needs_data: faTriangleExclamation,
  won: faCircleCheck,
  lost: faCircleXmark,
  push: faCircleMinus,
  void: faCircleQuestion,
};

// PaperPickCard mirrors the live corner card: the same header, corner cells,
// three metric tiles and footer, with the recorded decision pinned to the card
// so progress can be read exactly where it is read on the board.
// CopyFixtureButton copies "Home vs Away - 9 Dec 2026" so the fixture can
// be pasted straight into a search.
function CopyFixtureButton({ text }: { text: string }) {
  const [copied, setCopied] = useState(false);
  const timer = useRef<number | null>(null);

  useEffect(
    () => () => {
      if (timer.current !== null) window.clearTimeout(timer.current);
    },
    [],
  );

  async function copy() {
    try {
      await navigator.clipboard.writeText(text);
    } catch {
      const area = document.createElement("textarea");
      area.value = text;
      area.style.position = "fixed";
      area.style.opacity = "0";
      document.body.appendChild(area);
      area.select();
      try {
        document.execCommand("copy");
      } finally {
        area.remove();
      }
    }
    setCopied(true);
    if (timer.current !== null) window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setCopied(false), 1500);
  }

  return (
    <button
      type="button"
      onClick={() => void copy()}
      title={copied ? "Copied" : `Copy ${text}`}
      aria-label={`Copy ${text}`}
      className={`grid size-5 shrink-0 place-items-center rounded border transition ${
        copied
          ? "border-turf-400/40 bg-turf-500/10 text-turf-300"
          : "border-line text-mist-500 hover:border-turf-400/40 hover:text-turf-200"
      }`}
    >
      <FontAwesomeIcon icon={copied ? faCheck : faCopy} className="size-2.5" />
    </button>
  );
}

export function PaperPickCard({
  pick,
  history,
  onDelete,
  onEdit,
  onSettle,
}: {
  pick: PaperPick;
  history?: PaperPick[];
  onDelete?: (id: number) => void;
  onEdit?: (pick: PaperPick) => void;
  onSettle?: (pick: PaperPick) => void;
}) {
  const kickoffDate = pick.kickoff
    ? new Intl.DateTimeFormat("en-GB", {
        day: "numeric",
        month: "short",
        year: "numeric",
        hour: "2-digit",
        minute: "2-digit",
      }).format(new Date(pick.kickoff))
    : null;
  const pastPicks = (history ?? []).filter((h) => h.id !== pick.id);
  const homeCrest = absoluteAsset(`/api/v1/teams/${pick.home_team_id}/crest`);
  const awayCrest = absoluteAsset(`/api/v1/teams/${pick.away_team_id}/crest`);

  // needs_data is not a result: the match is over but the corner pair is not
  // verified. It must not read as a settled pick.
  const needsData = pick.status === "needs_data";
  const settled =
    pick.status === "won" ||
    pick.status === "lost" ||
    pick.status === "push" ||
    pick.status === "void";
  const current = pick.current ?? null;
  const live = current?.live === true;
  // A settled pick shows the verified full-time split. The live snapshot it
  // carries is the last one before the whistle, so rendering it as the result
  // would put a stale in-play total next to the final one.
  const finalHome = pick.final_home_corners;
  const finalAway = pick.final_away_corners;
  const hasFinalSplit = settled && finalHome !== null && finalAway !== null;
  const minute = current?.minute ?? pick.minute;
  const homeCorners = current?.home_corners ?? pick.home_corners;
  const awayCorners = current?.away_corners ?? pick.away_corners;
  const totalCorners = current?.total_corners ?? pick.total_corners;
  const pace = current?.pace_per_minute ?? pick.pace_per_minute;
  const projected = current?.projected_total ?? pick.projected_total;
  const projectionLow = current?.projection_low ?? pick.projection_low;
  const projectionHigh = current?.projection_high ?? pick.projection_high;
  const remaining = current?.remaining_minutes ?? null;
  const toLine = current?.to_line ?? null;
  const homeScore = current?.home_score ?? null;
  const awayScore = current?.away_score ?? null;
  const room = pick.side === "under";
  const implied = impliedPercent(pick.odds);
  const base = baseRatePercent(pick.side, pick.line);
  const gap = priceGapPoints(pick.side, pick.line, pick.odds);
  // Against the read means the pick sits on the wrong side of the projection
  // frozen with it, not the live one: the decision is judged on what was on
  // screen when it was taken.
  const savedProjection = pick.projected_total;
  const againstRead =
    savedProjection !== null &&
    (pick.side === "over"
      ? savedProjection <= pick.line
      : savedProjection >= pick.line);
  const followedLine =
    (pick.side === "over" && pick.rec_over_line === pick.line) ||
    (pick.side === "under" && pick.rec_under_line === pick.line);
  const risk = pick.model_risk || (projected !== null && projected > pick.line * 1.4 && (minute ?? 99) < 30);
  // The chance the model gave the side that was taken, frozen with the pick.
  const modelChance = pick.side === "over" ? pick.model_over : pick.model_under;
  const highLine = pick.line >= 11 && pick.line <= 12.5;
  const disagreement =
    modelChance !== null ? modelChance - 1 / pick.odds : null;
  const overDisagreement = disagreement !== null && disagreement >= 0.2;
  const statRows = pick.stats
    ? PAPER_PICK_STAT_FIELDS.filter((field) => pick.stats?.[field.key])
    : [];
  // What the match did after the pick. An early read can be right at the
  // moment and still lose if the corner rate changes; showing the before and
  // after rate makes that visible instead of leaving it to memory.
  const afterCorners =
    (pick.status === "won" || pick.status === "lost") &&
    pick.final_total !== null &&
    pick.total_corners !== null
      ? pick.final_total - pick.total_corners
      : null;
  const minutesLeft = pick.minute !== null ? 90 - pick.minute : null;
  const paceAfter =
    afterCorners !== null && minutesLeft !== null && minutesLeft > 0
      ? afterCorners / minutesLeft
      : null;
  const paceBefore = pick.pace_per_minute;
  const rateChanged =
    paceAfter !== null &&
    paceBefore !== null &&
    (paceAfter >= paceBefore * 1.6 + 0.02 || paceAfter <= paceBefore * 0.5);
  const rateHurt =
    rateChanged &&
    (pick.side === "under" ? paceAfter! > paceBefore! : paceAfter! < paceBefore!);

  // The result, in the words the footer already uses. Shown in the header too,
  // next to the recorded selection, so a scanned list answers "how did it go?"
  // without opening the card.
  const statusLabel =
    pick.status === "needs_data"
      ? "needs data"
      : pick.status === "pending" && pick.current?.status === "finished"
        ? "ended · final corners missing"
        : pick.settlement_rule === "awaiting_verified_final"
          ? "unverified"
          : pick.status;

  const tone = needsData
    ? "border-flag-400/30 bg-flag-400/[0.03]"
    : settled
      ? pick.status === "won"
        ? "border-turf-400/40 bg-turf-500/[0.06]"
        : pick.status === "lost"
          ? "border-loss-400/25 bg-loss-400/[0.03]"
          : "border-line"
      : "border-line";

  return (
    <article className={`rounded-2xl border ${tone}`}>
      <header className="flex flex-wrap items-center justify-between gap-2 border-b border-line px-4 py-2.5">
        <div className="flex flex-wrap items-center gap-2">
          <span className="grid size-7 shrink-0 place-items-center rounded-md border border-turf-400/25 bg-turf-500/10 text-turf-300">
            <FontAwesomeIcon icon={faFilePen} className="size-3.5" />
          </span>
          <span className="rounded bg-white/[0.06] px-1.5 py-0.5 font-mono text-[9px] tracking-wider text-mist-400 uppercase">
            {pick.competition}
          </span>
          {live ? (
            <span className="flex items-center gap-1.5 font-mono text-[11px] text-red-300">
              <span className="size-1.5 animate-pulse rounded-full bg-red-400" />
              {minute !== null ? `${minute} minutes` : "live"}
            </span>
          ) : (
            <span className="font-mono text-[10px] text-mist-500">
              {pick.event_status}
            </span>
          )}
          <span className="font-mono text-[10px] text-mist-500">
            recorded {formatAge(pick.created_at)}
          </span>
          {kickoffDate ? (
            <span className="font-mono text-[10px] text-mist-400">
              {kickoffDate}
            </span>
          ) : null}
          {pick.recovered_at ? (
            <span
              title="Reconstructed from the corner snapshot taken when it was recorded, after a dedupe merge deleted the row."
              className="rounded border border-flag-400/40 bg-flag-400/[0.06] px-1.5 py-0.5 font-mono text-[9px] tracking-widest text-flag-300 uppercase"
            >
              recovered
            </span>
          ) : null}
        </div>
        <span className="flex flex-wrap items-center gap-1.5">
          <span
            className={`inline-flex items-center gap-1 rounded border px-1.5 py-0.5 font-mono text-[9px] tracking-widest uppercase ${STATUS_STYLES[pick.status]}`}
            title={`This pick is ${statusLabel}`}
          >
            <FontAwesomeIcon
              icon={STATUS_ICONS[pick.status]}
              className="size-2.5"
            />
            {statusLabel}
          </span>
          <span className="inline-flex items-center gap-1.5 rounded-md border border-turf-400/40 bg-turf-500/10 px-2 py-1 font-mono text-[10px] font-bold tracking-widest text-turf-200 uppercase">
            <FontAwesomeIcon icon={faFilePen} className="size-2.5" />
            {pick.side} {pick.line} @ {pick.odds.toFixed(2)} · {pick.provider}
          </span>
          {kickoffDate ? (
            <CopyFixtureButton
              text={`${pick.home} vs ${pick.away} - ${new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", year: "numeric" }).format(new Date(pick.kickoff!))}`}
            />
          ) : null}
        </span>
      </header>

      <div className="px-4 py-3">
        <div className="flex flex-wrap items-center gap-2 text-sm font-semibold text-mist-100">
          <TeamCrest src={homeCrest} name={pick.home} size={16} />
          <span>{pick.home}</span>
          {homeScore !== null && awayScore !== null ? (
            <span className="font-mono text-xs text-mist-300">
              {homeScore}-{awayScore}
            </span>
          ) : null}
          <TeamCrest src={awayCrest} name={pick.away} size={16} />
          <span>{pick.away}</span>
        </div>

        <div className="mt-3 grid grid-cols-3 gap-1.5 sm:max-w-md">
          <CornersCell
            label={hasFinalSplit ? "Final home" : "Home corners"}
            value={hasFinalSplit ? finalHome : homeCorners}
          />
          <CornersCell
            label={hasFinalSplit ? "Final away" : "Away corners"}
            value={hasFinalSplit ? finalAway : awayCorners}
          />
          <CornersCell
            label={hasFinalSplit ? "Final total" : "Total corners"}
            value={
              hasFinalSplit && finalHome !== null && finalAway !== null
                ? finalHome + finalAway
                : totalCorners
            }
            strong
          />
        </div>

        {pastPicks.length > 0 ? (
          <p className="mt-2 font-mono text-[9px] tracking-widest text-mist-400 uppercase">
            <span className="mr-1 text-mist-500">your last legs on this fixture:</span>
            {pastPicks
              .slice(0, 2)
              .map((h) => {
                const day = h.kickoff
                  ? new Intl.DateTimeFormat("en-GB", {
                      day: "numeric",
                      month: "short",
                    }).format(new Date(h.kickoff))
                  : "?";
                const total =
                  h.final_total !== null ? ` · ${h.final_total}` : "";
                return `${day} · ${h.side === "over" ? "O" : "U"} ${h.line} @${h.odds.toFixed(2)}${total} · ${h.status.toUpperCase()}`;
              })
              .join(" · ")}
            {pastPicks.length > 2 ? ` · +${pastPicks.length - 2} more` : ""}
          </p>
        ) : null}

        {settled || needsData ? null : (
        <div className="mt-3 grid gap-1.5 sm:grid-cols-3">
          <Metric
            icon={faGaugeHigh}
            label="Pace"
            value={pace !== null ? pace.toFixed(2) : "-"}
            note={live ? "live" : pick.early_pace ? "early" : undefined}
          />
          <Metric
            icon={faChartLine}
            label="Proj."
            value={projected !== null ? projected.toFixed(1) : "-"}
            note={
              projectionLow !== null && projectionHigh !== null
                ? `${projectionLow.toFixed(1)}-${projectionHigh.toFixed(1)} likely`
                : pick.early_pace
                  ? "early"
                  : undefined
            }
          />
          <Metric
            icon={faBullseye}
            label={room ? `Room ${pick.line}` : `Need ${pick.line}`}
            value={toLine !== null ? String(toLine) : "-"}
            note={
              toLine !== null
                ? room
                  ? `corners before ${pick.line} is beaten`
                  : `corners still needed${remaining !== null ? ` · ${remaining} min` : ""}`
                : undefined
            }
          />
        </div>
        )}

        {settled || needsData ? (
          <p className="mt-3 font-mono text-[10px] text-mist-500">
            picked at {pick.minute ?? "?"}&apos;
            {pick.home_score_at_save !== null && pick.away_score_at_save !== null
              ? ` · ${pick.home_score_at_save}-${pick.away_score_at_save}`
              : ""}
            {pick.home_corners !== null && pick.away_corners !== null
              ? ` · corners ${pick.home_corners}-${pick.away_corners} (${pick.total_corners ?? "-"})`
              : ""}
            {pick.pace_per_minute !== null ? ` · pace ${pick.pace_per_minute.toFixed(2)}` : ""}
            {pick.projected_total !== null ? ` · proj ${pick.projected_total.toFixed(1)}` : ""}
            {pick.selected_model_probability !== null
              ? ` · model ${Math.round(pick.selected_model_probability * 100)}%`
              : ""}
          </p>
        ) : null}

        {pick.form_stronger || pick.market_favourite ? (
          <p className="mt-1 font-mono text-[10px] text-mist-500">
            strength at pick ·{" "}
            {pick.form_stronger ? `form ${pick.form_stronger}` : "form n/a"}
            {pick.market_favourite ? (
              <>
                {" · "}market {pick.market_favourite}
                {pick.market_favourite === "home" && pick.home_odds_at_pick !== null
                  ? ` ${pick.home_odds_at_pick.toFixed(2)}`
                  : ""}
                {pick.market_favourite === "away" && pick.away_odds_at_pick !== null
                  ? ` ${pick.away_odds_at_pick.toFixed(2)}`
                  : ""}
              </>
            ) : null}
          </p>
        ) : null}

        {rateChanged ? (
          <p
            className={`mt-1 font-mono text-[10px] ${
              rateHurt ? "text-loss-300" : "text-mist-500"
            }`}
          >
            rate after the pick {paceAfter!.toFixed(2)}/min vs{" "}
            {paceBefore!.toFixed(2)} before
            {rateHurt ? " · the match changed against the pick" : ""}
          </p>
        ) : null}

        {pick.status === "needs_data" ? (
          <div
            className="mt-3 rounded-lg border border-flag-400/30 bg-flag-400/[0.04] px-3 py-2"
            title={pick.settlement_reason_code ?? "needs_data"}
          >
            <p className="font-mono text-[9px] tracking-widest text-flag-400 uppercase">
              needs final corners · {needsDataReason(pick.settlement_reason_code).title}
            </p>
            <p className="mt-1 text-[10px] leading-relaxed text-mist-300">
              {needsDataReason(pick.settlement_reason_code).hint}
            </p>
          </div>
        ) : null}

        {pick.outcome ? (
          <div className="mt-3 rounded-lg border border-line bg-ink-950/40 px-3 py-2">
            <p className="font-mono text-[9px] tracking-widest text-mist-500 uppercase">
              the match
            </p>
            <div className="mt-1 grid gap-1.5 font-mono text-[10px] sm:grid-cols-3">
              <div>
                <p className="text-[8px] tracking-widest text-mist-600 uppercase">half time</p>
                <p className="text-mist-200">
                  {scoreText(pick.outcome.halftime_home_score, pick.outcome.halftime_away_score)}
                  <PeriodCorners
                    home={pick.outcome.first_half_home_corners}
                    away={pick.outcome.first_half_away_corners}
                  />
                </p>
              </div>
              <div>
                <p className="text-[8px] tracking-widest text-mist-600 uppercase">second half</p>
                <p className="text-mist-200">
                  <PeriodCorners
                    home={pick.outcome.second_half_home_corners}
                    away={pick.outcome.second_half_away_corners}
                    prefix=""
                  />
                </p>
              </div>
              <div>
                <p className="text-[8px] tracking-widest text-mist-600 uppercase">full time</p>
                <p className="text-mist-200">
                  {scoreText(pick.outcome.full_time_home_score, pick.outcome.full_time_away_score)}
                  <PeriodCorners
                    home={pick.outcome.full_time_home_corners}
                    away={pick.outcome.full_time_away_corners}
                  />
                </p>
              </div>
            </div>
            {pick.outcome.verification_status !== "verified" ? (
              <p className="mt-1 text-[9px] text-flag-400">
                period data {pick.outcome.verification_status}
                {pick.outcome.reason_code ? ` · ${pick.outcome.reason_code}` : ""}
              </p>
            ) : null}
          </div>
        ) : null}

        {statRows.length > 0 ? (
          <details className="mt-3 rounded-lg border border-line bg-ink-950/40 px-3 py-2">
            <summary className="cursor-pointer select-none font-mono text-[10px] tracking-widest text-mist-500 uppercase">
              stats at save · {statRows.length} rows · {pick.stats_source}
              {pick.stats_captured_at ? ` · ${formatAge(pick.stats_captured_at)}` : ""}
            </summary>
            <div className="mt-2 grid gap-x-3 gap-y-1 sm:grid-cols-2 lg:grid-cols-3">
              {statRows.map((field) => {
                const pair = pick.stats?.[field.key];
                return (
                  <div
                    key={field.key}
                    className="flex items-baseline justify-between gap-2 font-mono text-[10px]"
                  >
                    <span className="truncate text-mist-500 uppercase">
                      {field.label}
                    </span>
                    <span className="tabular-nums text-mist-200">
                      {formatStatValue(pair?.home, field.kind)}
                      <span className="mx-1 text-mist-600">/</span>
                      {formatStatValue(pair?.away, field.kind)}
                    </span>
                  </div>
                );
              })}
            </div>
            {pick.stats_minute !== null ? (
              <p className="mt-1 font-mono text-[9px] tracking-widest text-mist-600 uppercase">
                read at {pick.stats_minute}&apos;
              </p>
            ) : null}
          </details>
        ) : null}
      </div>

      <footer className="flex flex-wrap items-center justify-between gap-2 border-t border-line px-4 py-2">
        <span className="flex flex-wrap items-center gap-2 font-mono text-[10px] uppercase">
          <span
            className="inline-flex items-center gap-1 rounded border border-line px-1.5 py-0.5 text-[9px] tracking-widest text-mist-300"
            title={
              base === null
                ? `The price asks for ${implied ?? "?"}% of the time. No base rate is measured at ${pick.line}.`
                : `The price asks for ${implied}%. The neutral base at ${pick.side} ${pick.line} is ${base}%, so the live read has to find ${gap} points.`
            }
          >
            price {implied !== null ? `${implied}%` : "-"}
            {base !== null ? ` · base ${base}%` : ""}
          </span>
          {againstRead ? (
            <span
              className="inline-flex items-center gap-1 rounded border border-flag-400/40 bg-flag-400/[0.06] px-1.5 py-0.5 text-[9px] tracking-widest text-flag-400"
              title={`The projection at save was ${savedProjection?.toFixed(1)}, on the other side of ${pick.line}.`}
            >
              <FontAwesomeIcon icon={faTriangleExclamation} className="size-2.5" />
              against the read
            </span>
          ) : followedLine ? (
            <span
              className="inline-flex items-center gap-1 rounded border border-turf-400/40 px-1.5 py-0.5 text-[9px] tracking-widest text-turf-300"
              title="This is the line the board recommended when it was recorded."
            >
              followed the card
            </span>
          ) : null}
          {modelChance !== null ? (
            <span
              className="inline-flex items-center gap-1 rounded border border-line px-1.5 py-0.5 text-[9px] tracking-widest text-mist-300"
              title="The chance the board's model gave this side and line when the pick was recorded."
            >
              model {Math.round(modelChance * 100)}%
            </span>
          ) : null}
          {highLine ? (
            <span
              className="inline-flex items-center gap-1 rounded border border-flag-400/40 bg-flag-400/[0.06] px-1.5 py-0.5 text-[9px] tracking-widest text-flag-400"
              title="Picks on 11-12.5 lines are the weakest band on the settled record."
            >
              high line
            </span>
          ) : null}
          {overDisagreement && disagreement !== null ? (
            <span
              className="inline-flex items-center gap-1 rounded border border-flag-400/40 bg-flag-400/[0.06] px-1.5 py-0.5 text-[9px] tracking-widest text-flag-400"
              title={`The model sat ${Math.round(disagreement * 100)} points above the price. Picks with a gap that wide have gone 12 of 19.`}
            >
              model vs market {Math.round(disagreement * 100)}
            </span>
          ) : null}
          <span
            className={`inline-flex items-center gap-1 rounded border px-1.5 py-0.5 text-[9px] tracking-widest ${STATUS_STYLES[pick.status]}`}
          >
            <FontAwesomeIcon icon={STATUS_ICONS[pick.status]} className="size-2.5" />
            {statusLabel}
          </span>
          <span className="text-mist-400">
            {pick.training_eligible ? "Verified final · eligible for training" : "Excluded from training · final evidence or decision provenance not verified"}
          </span>
          {needsData ? (
            <span className="flex items-center gap-1.5 text-flag-400">
              <FontAwesomeIcon icon={faTriangleExclamation} className="size-2.5" />
              needs final corner data
            </span>
          ) : settled ? (
            <span
              className="flex items-center gap-1.5 text-mist-400"
              title={
                pick.settlement_rule === "total_corners_after_timeout"
                  ? "Settled from the stored corner counts after the feed stopped updating; the provider never published a final status."
                  : undefined
              }
            >
              <FontAwesomeIcon icon={faTrophy} className="size-2.5" />
              final {pick.final_total ?? "-"} corners
              {pick.settlement_rule === "total_corners_after_timeout" ? (
                <span className="rounded border border-line px-1.5 py-0.5 text-[9px] tracking-widest uppercase">
                  after timeout
                </span>
              ) : null}
            </span>
          ) : live ? (
            <span className="flex items-center gap-1.5 text-mist-400">
              <FontAwesomeIcon icon={faClock} className="size-2.5" />
              live{remaining !== null ? ` · ${remaining} min left` : ""}
              {toLine !== null
                ? room
                  ? ` · ${toLine} corners of room`
                  : ` · ${toLine} needed`
                : ""}
            </span>
          ) : (
            <span className="flex items-center gap-1.5 text-mist-500">
              <FontAwesomeIcon icon={faClock} className="size-2.5" />
              waiting for the final corner count
            </span>
          )}
          {risk ? (
            <span className="flex items-center gap-1 rounded border border-flag-400/40 px-1.5 py-0.5 text-[9px] tracking-widest text-flag-400">
              <FontAwesomeIcon icon={faTriangleExclamation} className="size-2.5" />
              early projection
            </span>
          ) : null}
        </span>
        <span className="flex items-center gap-3">
          <Link
            href={`/corners/detail?id=${pick.event_id}&line=${pick.line}`}
            className="font-mono text-[10px] text-turf-300 hover:text-turf-200"
          >
            details
          </Link>
          {onSettle && (pick.status === "pending" || pick.status === "needs_data") ? (
            <button
              type="button"
              onClick={() => onSettle(pick)}
              title="Enter the final corner count from a source you checked"
              className="inline-flex items-center gap-1 rounded border border-line px-1.5 py-0.5 font-mono text-[9px] tracking-widest text-mist-400 uppercase transition hover:border-turf-400/40 hover:text-turf-200"
            >
              <FontAwesomeIcon icon={faCircleCheck} className="size-2.5" />
              final
            </button>
          ) : null}
          {onEdit && !settled ? (
            <button
              type="button"
              onClick={() => onEdit(pick)}
              title="Edit the side, line, price or bookmaker"
              className="grid size-6 place-items-center rounded border border-line text-mist-500 transition hover:border-turf-400/40 hover:text-turf-200"
            >
              <FontAwesomeIcon icon={faPenToSquare} className="size-2.5" />
            </button>
          ) : null}
          {onDelete ? (
            <button
              type="button"
              onClick={() => onDelete(pick.id)}
              title="Delete this recording"
              className="grid size-6 place-items-center rounded border border-line text-mist-500 transition hover:border-loss-400/40 hover:text-loss-300"
            >
              <FontAwesomeIcon icon={faTrashCan} className="size-2.5" />
            </button>
          ) : null}
        </span>
      </footer>
    </article>
  );
}

function CornersCell({
  label,
  value,
  strong = false,
}: {
  label: string;
  value: number | null;
  strong?: boolean;
}) {
  return (
    <div
      className={`rounded-lg border px-2.5 py-1.5 ${
        strong
          ? "border-turf-400/40 bg-turf-500/10"
          : "border-line bg-ink-950/40"
      }`}
    >
      <p className="font-mono text-[8px] tracking-widest text-mist-500 uppercase">
        {label}
      </p>
      <p
        className={`mt-0.5 font-mono text-base tabular-nums ${
          strong ? "text-turf-200" : "text-mist-100"
        }`}
      >
        {value !== null ? value : "-"}
      </p>
    </div>
  );
}

function Metric({
  icon,
  label,
  value,
  note,
}: {
  icon: typeof faGaugeHigh;
  label: string;
  value: string;
  note?: string;
}) {
  return (
    <div className="rounded-xl border border-line bg-ink-950/40 px-3 py-2.5">
      <p className="flex items-center gap-1.5 font-mono text-[9px] tracking-widest text-mist-500 uppercase">
        <FontAwesomeIcon icon={icon} className="size-2.5" />
        {label}
      </p>
      <p className="mt-0.5 font-mono text-lg tabular-nums text-mist-100">
        {value}
      </p>
      {note ? <p className="font-mono text-[10px] text-mist-500">{note}</p> : null}
    </div>
  );
}

function scoreText(home: number | null, away: number | null): string {
  if (home === null || away === null) return "score unknown";
  return `${home}-${away}`;
}

function PeriodCorners({
  home,
  away,
  prefix = " · ",
}: {
  home: number | null;
  away: number | null;
  prefix?: string;
}) {
  if (home === null || away === null) return <span className="text-mist-600">{prefix}corners not published</span>;
  return (
    <span className="text-mist-300">
      {prefix}
      {home}-{away} ({home + away})
    </span>
  );
}
