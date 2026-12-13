"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import {
  faArrowDown,
  faArrowTrendUp,
  faArrowUp,
  faChartLine,
  faCheck,
  faCircleInfo,
  faCopy,
  faFilePen,
  faFlag,
  faGaugeHigh,
  faStar,
  faTrashCan,
  faUser,
  type IconDefinition,
} from "@fortawesome/free-solid-svg-icons";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";

import { TeamCrest } from "@/components/team-crest";
import {
  absoluteAsset,
  type BoardTeamForm,
  type LiveCornerMatch,
} from "@/lib/api";
import { CornerLines } from "@/features/corners/corner-lines";

// MatchSnapshot is the card body the board renders before its own controls:
// team line, corner counters, the four metrics, the priced line grid and the
// stored-form panel. The detail page renders the same component, so a change
// here lands on both surfaces instead of drifting apart.
export function MatchSnapshot({
  match,
  line,
  detailHref = null,
  onSelectLine,
  activePickId = null,
  onSelectPick,
  onDeletePick,
  onAddToSlip,
}: {
  match: LiveCornerMatch;
  line: number;
  detailHref?: string | null;
  onSelectLine?: (side: "over" | "under", line: number) => void;
  activePickId?: number | null;
  onSelectPick?: (id: number) => void;
  onDeletePick?: (id: number) => void;
  onAddToSlip?: (side: "over" | "under", line: number) => void;
}) {
  // A reported zero and a missing count are different facts. The backend
  // publishes total_corners only when both sides were reported, so null means
  // the count never arrived and 0 means the match has genuinely had none.
  const countMissing = match.total_corners === null;
  const noCount = match.total_corners === 0;

  return (
    <div className="grid min-w-0 gap-4 px-4 py-3 min-[1360px]:grid-cols-[minmax(0,1fr)_18rem] min-[1360px]:items-start min-[1360px]:gap-x-5">
        <div className="flex min-w-0 flex-wrap items-start gap-x-5 gap-y-2 min-[1360px]:col-span-2">
          <div className="min-w-0">
          <MatchHeader match={match} detailHref={detailHref} />

          {hasCompleteMatchOdds(match) ? (
            <div className="mt-1 flex w-fit flex-wrap items-center gap-1">
              <span className="mr-0.5 font-mono text-[9px] tracking-widest text-mist-500 uppercase">
                1xBet 1X2
              </span>
              {[
                {
                  label: "home",
                  value: match.home_odds,
                  favourite: match.home_odds <= match.away_odds,
                },
                {
                  label: "draw",
                  value: match.draw_odds,
                  favourite: false,
                },
                {
                  label: "away",
                  value: match.away_odds,
                  favourite: match.away_odds < match.home_odds,
                },
              ].map((side) => (
                <span
                  key={side.label}
                  title={`1xBet ${side.label} ${side.value.toFixed(2)}${
                    side.favourite ? " · the shorter win price, so the market's stronger side" : ""
                  }`}
                  className={`flex min-w-[3.75rem] flex-col gap-0.5 rounded-lg border bg-ink-950/40 px-2.5 py-1 font-mono text-[10px] ${
                    side.favourite
                      ? "border-turf-400/40 text-turf-300"
                      : "border-line text-mist-400"
                  }`}
                >
                  <span className="text-[8px] tracking-widest text-mist-500 uppercase">
                    {side.label}
                  </span>
                  <span>{side.value.toFixed(2)}</span>
                </span>
              ))}
            </div>
          ) : null}
          </div>

          <div className="flex min-w-0 flex-wrap items-center gap-2">
            <CornersCell
              label="Home corners"
              title={match.home.name}
              value={match.home_corners}
            />
            <CornersCell
              label="Away corners"
              title={match.away.name}
              value={match.away_corners}
            />
            <CornersCell
              label="Total corners"
              title="Both teams"
              value={match.total_corners}
              strong
            />
            {match.paper_picks?.map((pick) => {
              const active = activePickId === pick.id;
              const tone = pick.side === "under"
                ? active
                  ? "border-flag-400/70 bg-flag-400/15 text-flag-400"
                  : "border-flag-400/40 bg-flag-400/10 text-flag-400 hover:border-flag-400/70"
                : active
                  ? "border-turf-400/70 bg-turf-500/20 text-turf-100"
                  : "border-turf-400/40 bg-turf-500/10 text-turf-200 hover:border-turf-400/70";
              const label = (
                <>
                  <FontAwesomeIcon icon={faFilePen} className="size-2.5" />
                  {pick.side === "under" ? "U" : "O"} {pick.line}
                </>
              );
              return onSelectPick ? (
                <span key={pick.id} className="inline-flex items-center gap-1">
                <button
                  type="button"
                  onClick={() => onSelectPick(pick.id)}
                  aria-pressed={active}
                  title={`${pick.provider} ${pick.side} ${pick.line} at ${pick.odds}. Click to edit this recording.`}
                  className={`inline-flex items-center gap-1.5 rounded border px-1.5 py-0.5 font-mono text-[9px] font-bold tracking-widest uppercase transition ${tone}`}
                >
                  {label}
                </button>
                {onDeletePick ? (
                  <button
                    type="button"
                    onClick={() => onDeletePick(pick.id)}
                    aria-label={`Delete recorded ${pick.side} ${pick.line} pick`}
                    title="Delete this paper pick"
                    className="grid size-5 place-items-center rounded border border-line text-mist-500 transition hover:border-loss-400/40 hover:text-loss-300"
                  >
                    <FontAwesomeIcon icon={faTrashCan} className="size-2.5" />
                  </button>
                ) : null}
                </span>
              ) : (
                <span
                  key={pick.id}
                  className={`inline-flex items-center gap-1.5 rounded border px-1.5 py-0.5 font-mono text-[9px] font-bold tracking-widest uppercase ${tone}`}
                  title={`${pick.provider} ${pick.side} ${pick.line} at ${pick.odds}`}
                >
                  {label}
                </span>
              );
            })}
          {match.minute !== null &&
          match.minute > 45 &&
          match.first_half_corners !== null &&
          match.first_half_corners !== undefined &&
          match.second_half_corners !== null &&
          match.second_half_corners !== undefined ? (
            <span
              className="inline-flex items-center gap-1.5 rounded-lg border border-line bg-white/[0.02] px-2.5 py-1"
              title="Corners in each half, counted from the snapshots captured while the match was live. The second half figure is the current total minus the count at the break."
            >
              <span className="font-mono text-[9px] tracking-wide text-mist-500 uppercase">
                1H
              </span>
              <span className="font-mono text-sm tabular-nums text-mist-100">
                {match.first_half_corners}
              </span>
              <span className="font-mono text-[10px] text-mist-600">·</span>
              <span className="font-mono text-[9px] tracking-wide text-mist-500 uppercase">
                2H
              </span>
              <span className="font-mono text-sm tabular-nums text-mist-100">
                {match.second_half_corners}
              </span>
            </span>
          ) : null}
          </div>

          <div className="grid min-w-0 basis-full grid-cols-2 gap-1.5 sm:gap-2 min-[1024px]:grid-cols-4">
          <Metric
            label="Pace"
            icon={faGaugeHigh}
            hint="Corners per minute so far: total corners divided by minutes played. Shown from the first minute; before the 15th it is early and noisy."
            value={
              match.corners_per_minute !== null
                ? match.corners_per_minute.toFixed(2)
                : "-"
            }
            note={
              countMissing
                ? "count missing"
                : noCount
                  ? "0 so far"
                  : match.early_pace
                    ? "early"
                    : match.corners_per_minute === null
                      ? "no count"
                      : undefined
            }
          />
          <Metric
            label="Proj."
            icon={faChartLine}
            hint="Blend of this match's corner rate with the teams' last-five totals, projected to 90. It is an extrapolation, not a prediction."
            value={
              match.projected_total !== null
                ? match.projected_total.toFixed(1)
                : "-"
            }
            note={
              countMissing
                ? "count missing"
                : match.projection_low !== null && match.projection_high !== null
                  ? `${match.projection_low.toFixed(0)}-${match.projection_high.toFixed(0)} likely${
                      match.early_pace && match.prior_total !== null
                        ? ` · prior ${match.prior_total.toFixed(1)}`
                        : ""
                    }`
                  : noCount
                    ? "no read yet"
                    : undefined
            }
          />
          <Metric
            label="Over"
            icon={faFlag}
            hint="Highest over line that still sits below the low end of the likely range, so the whole range clears it. When the range still spans a line there is no edge and it reads pass, with the fair line shown underneath."
            value={
              match.rec_over_line !== null
                ? match.rec_over_line.toFixed(1)
                : match.projected_total !== null
                  ? "pass"
                  : "-"
            }
            small={match.rec_over_line === null && match.projected_total !== null}
            note={
              match.rec_over_line !== null && match.total_corners !== null
                ? `${Math.max(0, Math.ceil(match.rec_over_line) - match.total_corners)} needed`
                : match.rec_over_line === null && match.projected_total !== null
                  ? `fair ${fairLine(match.projected_total)} · no edge`
                  : match.projected_total === null
                    ? countMissing
                      ? "count missing"
                      : noCount
                        ? "0 so far"
                        : "before 15 min"
                    : undefined
            }
          />
          <Metric
            label="Under"
            icon={faFlag}
            hint="Lowest under line that still sits above the high end of the likely range, so the whole range stays under it. When the range still spans a line there is no edge and it reads pass, with the fair line shown underneath."
            value={
              match.rec_under_line !== null
                ? match.rec_under_line.toFixed(1)
                : match.projected_total !== null
                  ? "pass"
                  : "-"
            }
            small={match.rec_under_line === null && match.projected_total !== null}
            note={
              match.rec_under_line !== null && match.total_corners !== null
                ? `${Math.max(0, Math.floor(match.rec_under_line) - match.total_corners)} room`
                : match.rec_under_line === null && match.projected_total !== null
                  ? `fair ${fairLine(match.projected_total)} · no edge`
                  : match.projected_total === null
                    ? countMissing
                      ? "count missing"
                      : noCount
                        ? "0 so far"
                        : "before 15 min"
                    : undefined
            }
          />

          </div>
        </div>

        <CornerLines
          match={match}
          line={line}
          onSelect={onSelectLine}
          onAddToSlip={onAddToSlip}
        />

        {match.home_form ||
        match.away_form ||
        (match.bet_history?.recent?.length ?? 0) > 0 ? (
          <div className="min-w-0 max-w-xl space-y-2.5 min-[1360px]:border-l min-[1360px]:border-line min-[1360px]:pl-4">
            <FormPanel
              title={`${match.home.name} · last 5`}
              form={match.home_form ?? null}
            />
            <FormPanel
              title={`${match.away.name} · last 5`}
              form={match.away_form ?? null}
            />
            <PlayedPanel recent={match.bet_history?.recent ?? []} />
          </div>
        ) : (
          <p className="max-w-xl font-mono text-[9px] leading-4 tracking-widest text-mist-500 uppercase min-[1360px]:border-l min-[1360px]:border-line min-[1360px]:pl-4">
            no stored corner form for these teams, and no linked journal legs
          </p>
        )}
      </div>
  );
}

export function MatchHeader({
  match,
  detailHref = null,
}: {
  match: LiveCornerMatch;
  detailHref?: string | null;
}) {
  const homeCrest = absoluteAsset(match.home.crest_url);
  const awayCrest = absoluteAsset(match.away.crest_url);
  const edge = cornerEdge(match);
  const favourite = marketFavourite(match);

  const team = (side: "home" | "away") => {
    const isHome = side === "home";
    const data = isHome ? match.home : match.away;
    const crest = isHome ? homeCrest : awayCrest;
    return detailHref ? (
      <Link
        href={detailHref}
        title="Open match detail"
        className="flex min-w-0 items-center gap-2 hover:text-turf-300"
      >
        <TeamCrest src={crest} name={data.name} size={16} />
        <span>{data.name}</span>
      </Link>
    ) : (
      <span className="flex min-w-0 items-center gap-2">
        <TeamCrest src={crest} name={data.name} size={16} />
        <span>{data.name}</span>
      </span>
    );
  };

  const star = (side: "home" | "away") => {
    if (edge === side) {
      const strong = side === "home" ? match.home : match.away;
      const other = side === "home" ? match.away : match.home;
      const strongForm = side === "home" ? match.home_form : match.away_form;
      const otherForm = side === "home" ? match.away_form : match.home_form;
      return (
        <span
          className="inline-flex shrink-0"
          title={`Stronger corner side: ${strong.name} wins ${strongForm?.avg_for.toFixed(1)} corners a game over its last ${strongForm?.sample}, ${other.name} ${otherForm?.avg_for.toFixed(1)} over ${otherForm?.sample}`}
        >
          <FontAwesomeIcon icon={faStar} className="size-3 text-flag-400" />
        </span>
      );
    }
    if (favourite === side) {
      const strong = side === "home" ? match.home : match.away;
      const other = side === "home" ? match.away : match.home;
      const strongOdds = side === "home" ? match.home_odds : match.away_odds;
      const otherOdds = side === "home" ? match.away_odds : match.home_odds;
      return (
        <span
          className="inline-flex shrink-0"
          title={`1xBet favourite: ${strong.name} ${strongOdds?.toFixed(2)} vs ${other.name} ${otherOdds?.toFixed(2)}. The shorter win price is the market's stronger side.`}
        >
          <FontAwesomeIcon icon={faStar} className="size-3 text-turf-300" />
        </span>
      );
    }
    return null;
  };

  return (
    <span className="flex flex-wrap items-center gap-2 text-sm font-semibold text-mist-100">
      {team("home")}
      <CopyTeamName name={match.home.name} />
      {star("home")}
      {match.home_score !== null && match.away_score !== null ? (
        <span className="font-mono text-base font-bold tabular-nums text-mist-100">
          {match.home_score}-{match.away_score}
        </span>
      ) : null}
      {team("away")}
      <CopyTeamName name={match.away.name} />
      {star("away")}
    </span>
  );
}

export function MatchHeaderSummary({
  home,
  away,
  homeScore,
  awayScore,
  detailHref = null,
}: {
  home: { name: string; crestUrl: string | null };
  away: { name: string; crestUrl: string | null };
  homeScore: number | null;
  awayScore: number | null;
  detailHref?: string | null;
}) {
  const team = (data: { name: string; crestUrl: string | null }) => {
    const inner = (
      <>
        <TeamCrest
          src={absoluteAsset(data.crestUrl)}
          name={data.name}
          size={16}
        />
        <span>{data.name}</span>
      </>
    );
    return detailHref ? (
      <Link
        href={detailHref}
        title="Open match detail"
        className="flex min-w-0 items-center gap-2 hover:text-turf-300"
      >
        {inner}
      </Link>
    ) : (
      <span className="flex min-w-0 items-center gap-2">{inner}</span>
    );
  };

  return (
    <span className="flex flex-wrap items-center gap-2 text-sm font-semibold text-mist-100">
      {team(home)}
      <CopyTeamName name={home.name} />
      {homeScore !== null && awayScore !== null ? (
        <span className="font-mono text-base font-bold tabular-nums text-mist-100">
          {homeScore}-{awayScore}
        </span>
      ) : null}
      {team(away)}
      <CopyTeamName name={away.name} />
    </span>
  );
}

function hasCompleteMatchOdds(
  match: LiveCornerMatch,
): match is LiveCornerMatch & {
  home_odds: number;
  draw_odds: number;
  away_odds: number;
} {
  return (
    typeof match.home_odds === "number" &&
    Number.isFinite(match.home_odds) &&
    typeof match.draw_odds === "number" &&
    Number.isFinite(match.draw_odds) &&
    typeof match.away_odds === "number" &&
    Number.isFinite(match.away_odds)
  );
}

function CornersCell({
  label,
  title,
  value,
  strong,
}: {
  label: string;
  title: string;
  value: number | null;
  strong?: boolean;
}) {
  return (
    <span
      className={`rounded-lg border px-2.5 py-1 ${
        strong
          ? "border-turf-400/30 bg-turf-500/10"
          : "border-line bg-white/[0.02]"
      }`}
      title={title}
    >
      <span className="font-mono text-[9px] tracking-wide text-mist-500 uppercase">
        {label}
      </span>
      <span
        className={`ml-2 font-mono tabular-nums ${
          strong ? "text-sm text-turf-200" : "text-sm text-mist-100"
        }`}
      >
        {value !== null ? value : "-"}
      </span>
    </span>
  );
}

function Metric({
  label,
  icon,
  hint,
  value,
  note,
  small = false,
}: {
  label: string;
  icon: IconDefinition;
  hint: string;
  value: string;
  note?: string;
  small?: boolean;
}) {
  return (
    <div className="min-w-0 rounded-lg border border-line bg-ink-950/40 px-2 py-1.5 sm:px-2.5">
      <p className="flex items-center gap-1.5 font-mono text-[9px] tracking-wide text-mist-500 uppercase">
        <FontAwesomeIcon icon={icon} className="size-2.5 shrink-0" />
        <span className="truncate">{label}</span>
        <Hint text={hint} />
      </p>
      <p
        className={`font-mono tabular-nums ${
          small ? "text-xs text-mist-300" : "text-sm text-mist-100"
        }`}
      >
        {value}
      </p>
      {note ? (
        <p className="font-mono text-[9px] text-mist-500">{note}</p>
      ) : null}
    </div>
  );
}

/** Small hover/focus explanation attached to a metric label. */
function Hint({ text }: { text: string }) {
  return (
    <span className="group relative inline-flex shrink-0" tabIndex={0} title={text}>
      <FontAwesomeIcon
        icon={faCircleInfo}
        className="size-2.5 text-mist-500 transition group-hover:text-mist-200 group-focus:text-mist-200"
      />
      <span
        role="tooltip"
        className="pointer-events-none absolute bottom-full left-1/2 z-30 mb-2 w-56 -translate-x-1/2 rounded-lg border border-line-strong bg-ink-900 p-2.5 text-[10px] leading-relaxed font-normal tracking-normal text-mist-300 normal-case opacity-0 shadow-2xl transition-opacity group-hover:opacity-100 group-focus:opacity-100"
      >
        {text}
      </span>
    </span>
  );
}

// fairLine is the standard line nearest the projection, the one a book would
// hang at even money. It is shown only to explain why no line qualified.
function fairLine(projected: number): string {
  return (Math.round(projected * 2) / 2).toFixed(1);
}

// cornerEdge marks the side that wins more corners per game, but only when both
// teams have a real sample and the gap is at least one corner. It is a corner
// edge, not a claim about who wins the match.
// The stronger corner side is the team that has won more corners across its
// last five matches. The sample is shown in the tooltip: most board teams have
// fewer than five finished matches with corner data, and a one-game sample is
// never enough for the star.
// The market favourite is the shorter 1X2 win price. It is a fallback when
// neither side has enough corner history for the form star, and a second read
// when it disagrees with it.
function marketFavourite(match: LiveCornerMatch): "home" | "away" | null {
  const home = match.home_odds;
  const away = match.away_odds;
  if (home === null || away === null || home <= 1 || away <= 1) return null;
  if (Math.abs(home - away) < 0.02) return null;
  return home < away ? "home" : "away";
}

function cornerEdge(match: LiveCornerMatch): "home" | "away" | null {
  const home = match.home_form;
  const away = match.away_form;
  if (!home || !away || home.sample < 2 || away.sample < 2) return null;
  const gap = home.avg_for - away.avg_for;
  if (Math.abs(gap) < 0.5) return null;
  return gap > 0 ? "home" : "away";
}

function shortDay(value: string | null) {
  if (!value) return "-";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleDateString("en-GB", { day: "numeric", month: "short" });
}

const PLAYED_STATUS: Record<string, string> = {
  won: "text-turf-300",
  lost: "text-loss-300",
  void: "text-mist-500",
  pending: "text-flag-400",
};

// Who played the leg: the journal stores a bettor per slip, a paper pick is
// recorded on this board. Unknown stays unknown rather than being attributed.
const PLAYED_BY: Record<string, { label: string; cls: string }> = {
  emife: { label: "Emife", cls: "border-flag-400/40 text-flag-400" },
  oyins: { label: "Oyins", cls: "border-turf-400/40 text-turf-300" },
  agent: { label: "Agent", cls: "border-line text-mist-300" },
  paper: { label: "Paper", cls: "border-line text-mist-300" },
  slip: { label: "Slip", cls: "border-turf-400/40 text-turf-300" },
  unknown: { label: "Unlabelled", cls: "border-line text-mist-500" },
};

// FormPanel shows the last five finished matches that carry a corner count for
// one team. A missing sample prints as missing, never as zero corners.
function FormPanel({
  title,
  form,
}: {
  title: string;
  form: BoardTeamForm | null;
}) {
  const matches = form?.matches ?? [];
  return (
    <div className="min-w-0">
      <p className="truncate font-mono text-[9px] tracking-widest text-mist-500 uppercase">
        {title}
      </p>
      {matches.length === 0 ? (
        <p className="mt-1 text-[10px] text-mist-500">
          no finished match with corner data
        </p>
      ) : (
        <>
          <ul className="mt-1 space-y-0.5 font-mono text-[10px]">
            {matches.map((item) => (
              <li
                key={item.event_id}
                className="grid grid-cols-[2.75rem_minmax(0,1fr)_2.75rem_4rem] items-baseline gap-x-1.5"
              >
                <span className="text-mist-500">
                  {shortDay(item.date)}
                </span>
                <span className="truncate text-mist-300" title={item.opponent}>
                  {item.home ? "v" : "@"} {item.opponent}
                </span>
                <span className="text-right text-mist-200 tabular-nums">
                  {item.corners_for}-{item.corners_against}
                </span>
                <span
                  className="text-right text-mist-400 tabular-nums"
                  title={
                    item.first_half_corners != null &&
                    item.second_half_corners != null
                      ? `${item.total_corners} corners: ${item.first_half_corners} in the first half, ${item.second_half_corners} in the second`
                      : `${item.total_corners} corners. No first or second half split was captured for this match.`
                  }
                >
                  {item.total_corners}
                  {item.first_half_corners != null &&
                  item.second_half_corners != null ? (
                    <span className="text-mist-500">
                      {" "}
                      ({item.first_half_corners}+{item.second_half_corners})
                    </span>
                  ) : null}
                </span>
              </li>
            ))}
          </ul>
          <p className="mt-1 font-mono text-[9px] text-mist-500">
            avg {form?.avg_for.toFixed(1)} for · {form?.avg_total.toFixed(1)} total
            · {form?.sample} matches
          </p>
        </>
      )}
    </div>
  );
}

// PlayedPanel lists the corner legs already settled or open for this league or
// either team, so the card shows the selection itself, not just a tally.
function PlayedPanel({
  recent,
}: {
  recent: Array<{
    side: "over" | "under";
    line: number | null;
    odds: number | null;
    status: string;
    date: string | null;
    scope: "league" | "team" | "match";
    by?: string;
    total_corners?: number;
    first_half_corners?: number;
    second_half_corners?: number;
    pick_corners?: number;
    pick_minute?: number;
  }>;
}) {
  type Leg = (typeof recent)[number];
  const isSettled = (leg: Leg) =>
    leg.status === "won" ||
    leg.status === "lost" ||
    leg.status === "push" ||
    leg.status === "void";
  const settledLegs = recent.filter(isSettled);
  const openLegs = recent.filter((leg) => !isSettled(leg));
  // Settled legs carry a known outcome and drive the decision; open legs
  // (pending / needs data) sit in their own section underneath so fresh
  // pendings never push outcomes off the card.
  const renderLeg = (leg: Leg, index: number) => {
            const source =
              PLAYED_BY[leg.by ?? "unknown"] ?? PLAYED_BY.unknown;
            const settled = isSettled(leg);
            // The player badge rides the second line, so the first line keeps
            // the same four columns as a stored-form row.
            const playerChip =
              leg.by &&
              leg.by !== "unknown" &&
              leg.by !== "agent" &&
              leg.by !== "paper" &&
              leg.by !== "slip" ? (
                <Link
                  href={`/u?name=${encodeURIComponent(leg.by)}`}
                  title={`Open ${source.label}'s profile`}
                  className={`inline-flex shrink-0 items-center gap-1 rounded border px-1 py-0.5 text-[8px] tracking-wider uppercase transition hover:brightness-125 ${source.cls}`}
                >
                  <FontAwesomeIcon icon={faUser} className="size-2 shrink-0" />
                  {source.label}
                </Link>
              ) : (
                <span
                  className={`inline-flex shrink-0 items-center gap-1 rounded border px-1 py-0.5 text-[8px] tracking-wider uppercase ${source.cls}`}
                >
                  <FontAwesomeIcon icon={faUser} className="size-2 shrink-0" />
                  {source.label}
                </span>
              );
            return (
              <li
                key={`${leg.side}-${leg.line}-${index}`}
                className="space-y-0.5"
                title={`${leg.side} ${leg.line ?? "-"} · ${leg.status} · ${leg.scope} · played by ${leg.by ?? "unknown"}${
                  leg.by === "paper" && leg.pick_corners !== undefined
                    ? ` · ${leg.pick_corners} corners at ${leg.pick_minute ?? "?"}'`
                    : ""
                }`}
              >
                <div className="grid grid-cols-[2.75rem_minmax(0,1fr)_2.75rem_4rem] items-baseline gap-x-1.5">
                  <span className="text-mist-500">
                    {shortDay(leg.date)}
                  </span>
                  <span
                    className={`flex min-w-0 items-center gap-1 truncate font-bold uppercase ${
                      leg.side === "over" ? "text-turf-300" : "text-flag-400"
                    }`}
                    title={`${leg.side} ${leg.line ?? ""}`}
                  >
                    <FontAwesomeIcon
                      icon={leg.side === "over" ? faArrowUp : faArrowDown}
                      className="size-2.5 shrink-0"
                    />
                    <span className="truncate">
                      {leg.side === "over" ? "O" : "U"} {leg.line ?? "-"}
                    </span>
                  </span>
                  <span className="text-right text-mist-300 tabular-nums">
                    {leg.odds !== null ? `@${leg.odds}` : ""}
                  </span>
                  <span
                    className={`text-right ${PLAYED_STATUS[leg.status] ?? "text-mist-500"}`}
                  >
                    {leg.status}
                  </span>
                </div>
                <div className="grid grid-cols-[2.75rem_minmax(0,1fr)_2.75rem_4rem] items-center gap-x-1.5 font-mono text-[9px] text-mist-500">
                  <span aria-hidden="true" />
                  <span className="truncate">
                    {leg.by === "paper"
                      ? leg.pick_corners !== undefined
                        ? `at ${leg.pick_minute ?? "?"}' · ${leg.pick_corners} corners${
                            settled && leg.total_corners !== undefined
                              ? ` · final ${leg.total_corners}`
                              : ""
                          }`
                        : "corners not reported at pick"
                      : settled
                        ? leg.total_corners !== undefined
                          ? `final ${leg.total_corners} corners${
                              leg.first_half_corners !== undefined &&
                              leg.second_half_corners !== undefined
                                ? ` · 1H ${leg.first_half_corners} · 2H ${leg.second_half_corners}`
                                : ""
                            }`
                          : "no corner count stored"
                        : ""}
                  </span>
                  <span aria-hidden="true" />
                  <span className="flex justify-end">{playerChip}</span>
                </div>
              </li>
            );
  };

  return (
    <div className="min-w-0">
      <p className="truncate font-mono text-[9px] tracking-widest text-mist-500 uppercase">
        your last 5 legs
      </p>
      {recent.length === 0 ? (
        <p className="mt-1 text-[10px] text-mist-500">
          no linked corner legs on record
        </p>
      ) : settledLegs.length === 0 ? (
        <p className="mt-1 text-[10px] text-mist-500">no settled legs yet</p>
      ) : (
        <ul className="mt-1 space-y-0.5 font-mono text-[10px]">
          {settledLegs.map((leg, index) => renderLeg(leg, index))}
        </ul>
      )}
      {openLegs.length > 0 ? (
        <>
          <p className="mt-2 truncate font-mono text-[9px] tracking-widest text-flag-400 uppercase">
            pending - no outcome yet ({openLegs.length})
          </p>
          <ul className="mt-1 space-y-0.5 font-mono text-[10px]">
            {openLegs.map((leg, index) => renderLeg(leg, index))}
          </ul>
        </>
      ) : null}
    </div>
  );
}

// CopyTeamName puts the exact team spelling on the clipboard, because the
// next step is usually pasting it into a search or a provider search box.
// The button is a sibling of the detail link, never inside it.
function CopyTeamName({ name }: { name: string }) {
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
      await navigator.clipboard.writeText(name);
    } catch {
      // Older or non-secure contexts: fall back to a temporary textarea.
      const area = document.createElement("textarea");
      area.value = name;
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
      title={copied ? "Copied" : `Copy ${name}`}
      aria-label={`Copy ${name}`}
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
