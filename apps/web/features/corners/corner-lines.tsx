"use client";

import { useEffect, useState } from "react";
import { faArrowUpRightFromSquare, faChartLine } from "@fortawesome/free-solid-svg-icons";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";

import { meetsPickPattern } from "@/features/corners/pick-quality";
import { formatAge, type LiveCornerMatch } from "@/lib/api";
import { SimilarStatesDrawer } from "@/features/corners/similar-states-drawer";
import { cornerThreshold } from "@/lib/corner-thresholds";

// oddsText prints a decimal price without trailing zeros, the way a book hangs
// it. A missing price stays missing; it never reads as a number.
function oddsText(quote: { decimal_odds: number | null } | null): string {
  if (!quote || quote.decimal_odds === null) return "unavailable";
  return `@ ${quote.decimal_odds.toFixed(3).replace(/0+$/, "").replace(/\.$/, "")}`;
}

export function CornerLines({
  match,
  line,
  onSelect,
  onAddToSlip,
}: {
  match: LiveCornerMatch;
  line: number;
  // Clicking a line opens the record form on that side and line. The pick is
  // still confirmed in the form, so a stray tap never records a selection.
  onSelect?: (side: "over" | "under", line: number) => void;
  // The plus button adds this priced line to the accumulator slip. It is a
  // separate action from the single-pick recorder, so both stay available.
  onAddToSlip?: (side: "over" | "under", line: number) => void;
}) {
  const [now, setNow] = useState<number | null>(null);
  const [historyOpen, setHistoryOpen] = useState(false);
  useEffect(() => {
    setNow(Date.now());
    const timer = window.setInterval(() => setNow(Date.now()), 15_000);
    return () => window.clearInterval(timer);
  }, []);

  // 1xBet resolves the fixture from its own ids and canonicalises the slugs,
  // so the league and event ids are enough to open the exact match page.
  const betUrl =
    match.onexbet_league_id != null && match.onexbet_event_id
      ? `https://1xbet.ng/en/live/football/${match.onexbet_league_id}/${match.onexbet_event_id}`
      : null;

  const odds = match.corner_odds;
  const captured = odds?.captured_at ? Date.parse(odds.captured_at) : NaN;
  const stale = odds?.freshness === "stale" ||
    (now !== null && (!Number.isFinite(captured) || now - captured > 120_000 || captured - now > 5_000));
  const hasCapture = Boolean(odds?.captured_at);
  const captureState = !hasCapture ? "awaiting prices" : stale ? "stale" : odds?.status === "available" ? "fresh" : odds?.status;
  const hasModel = Boolean(match.model_over);
  // Every percentage in this grid comes from the same live projection, so the
  // sample behind them is printed once alongside the grid rather than repeated
  // on each row. A neutral prior has no team-form sample.
  const formSample =
    (match.home_form && match.home_form.sample >= 3 ? match.home_form.sample : 0) +
    (match.away_form && match.away_form.sample >= 3 ? match.away_form.sample : 0);
  const sampleText = `n=${formSample} · ${
    match.prior_source === "team_form" ? "form matches" : "neutral prior, no form sample"
  } · ${match.minute ?? "?"}' observed · ${match.total_corners ?? "?"} corners`;
  // A reported zero and a missing count are different facts, and the card says
  // which one it has. Only the reported zero means the match has played with
  // no corner; a missing count means the provider never sent one.
  const zeroCorners = match.total_corners === 0;
  const countMissing = match.total_corners === null;
  const priced = (odds?.quotes ?? [])
    .filter(
      (quote) => quote.status === "available" && quote.decimal_odds !== null,
    )
    .sort((a, b) => a.line - b.line);
  const historyLine = match.rec_over_line ?? match.rec_under_line ?? line;
  const historySide: "over" | "under" =
    match.rec_over_line !== null
      ? "over"
      : match.rec_under_line !== null
        ? "under"
        : "over";
  const historyOver = match.model_over?.[historyLine.toFixed(1)];
  const historyProbability =
    historyOver == null
      ? null
      : historySide === "over"
        ? historyOver
        : 1 - historyOver;
  const historyQuote = odds?.quotes.find(
    (quote) =>
      quote.line === historyLine &&
      quote.side === historySide &&
      quote.status === "available",
  );
  const historyOdds = historyQuote?.decimal_odds ?? null;

  const recSide =
    match.rec_over_line !== null
      ? "over"
      : match.rec_under_line !== null
        ? "under"
        : null;
  const recLine = match.rec_over_line ?? match.rec_under_line ?? null;
  // The price the board read would actually be taken at, so the card can say
  // whether that selection sits in the band the settled record favours.
  const readQuote =
    recSide !== null && recLine !== null
      ? (odds?.quotes.find(
          (quote) => quote.side === recSide && quote.line === recLine,
        ) ?? null)
      : null;
  const readInPattern = meetsPickPattern(
    match.total_corners,
    readQuote?.decimal_odds ?? null,
  );

  // Without a model read there is no chance to compare, but the prices are
  // still real and belong on the card. That now only happens when the count is
  // missing or the clock has not started; the prior carries the read otherwise.
  if (!hasModel) {
    if (priced.length === 0) return null;
    return (
      <div className="min-w-0">
        <p className="font-mono text-[9px] tracking-widest text-mist-500 uppercase">
          market only ·{" "}
          {zeroCorners
            ? "0 corners so far"
            : countMissing
              ? "no count from provider"
              : "read not open yet"}
        </p>
        <div className="mt-1 flex flex-wrap items-baseline gap-x-2">
          <p className={`font-mono text-[9px] ${stale && hasCapture ? "text-flag-400" : "text-mist-400"}`}>
            1xBet full-match corners · {captureState}
            {hasCapture ? ` · ${formatAge(odds!.captured_at)}` : ""}
          </p>
          {betUrl ? (
  <a
    href={betUrl}
    target="_blank"
    rel="noopener noreferrer"
    title="Open this match on 1xBet to place the bet"
    // no-referrer keeps our address out of the bookmaker's request log; the
    // rel attribute is the fallback for browsers that ignore this.
    referrerPolicy="no-referrer"
    className="ml-auto inline-flex shrink-0 items-center gap-1 rounded border border-turf-400/40 px-1.5 py-0.5 font-mono text-[9px] tracking-widest text-turf-200 uppercase transition hover:bg-turf-500/10"
  >
    bet on
    {/* eslint-disable-next-line @next/next/no-img-element */}
    <img
      src="/brand/1xbet.png"
      alt="1xBet"
      width={56}
      height={12}
      className="h-3 w-auto brightness-0 invert"
    />
    <FontAwesomeIcon icon={faArrowUpRightFromSquare} className="size-2" />
  </a>
) : null}
        </div>
        <p className="mt-2 rounded-lg border border-line bg-ink-950/40 px-2.5 py-2 text-[10px] leading-relaxed text-mist-400">
          {zeroCorners
            ? "The count is a reported zero, not missing data, and that gives the model no rate to project from. There is no read and no pick."
            : countMissing
              ? "The provider has not published a corner count for this match, so there is no read and no pick."
              : "No read has been computed yet."}{" "}
          The book has priced the market, and these are its live lines.
        </p>
        <div className="mt-1.5 grid grid-cols-2 gap-x-4 font-mono text-[10px]">
          {(["over", "under"] as const).map((side) => (
            <div key={side} className="min-w-0">
              <p className={`font-bold uppercase ${side === "over" ? "text-turf-300" : "text-flag-400"}`}>
                {side === "over" ? "↑" : "↓"} {side}
              </p>
              <ul className="mt-1 space-y-1">
                {priced
                  .filter((quote) => quote.side === side)
                  .map((quote) => {
                    const threshold = cornerThreshold(side, quote.line, match.total_corners, match.remaining_minutes);
                    return (
                    <li
                      key={`${side}-${quote.line}`}
                      className="flex items-baseline gap-x-1.5 rounded-md border border-line bg-ink-950/40 px-1.5 py-1 text-mist-400"
                    >
                      <span className="w-7 shrink-0 text-mist-500">
                        {quote.line}
                      </span>
                      <span className="text-turf-200">{oddsText(quote)}</span>
                      {meetsPickPattern(match.total_corners, quote.decimal_odds) ? (
                        <span
                          className="size-1.5 shrink-0 rounded-full bg-turf-400"
                          title="In the tested pattern: 4+ corners already seen and a price under 1.45"
                        />
                      ) : null}
                      {threshold ? (
                        <span
                          className={`ml-auto shrink-0 ${threshold.tone}`}
                          title={threshold.title}
                        >
                          {threshold.text}
                        </span>
                      ) : null}
                      {onAddToSlip ? (
                        <button
                          type="button"
                          onClick={() => onAddToSlip(side, quote.line)}
                          title={`Add ${side} ${quote.line} to the slip`}
                          aria-label={`Add ${side} ${quote.line} to the slip`}
                          className={`grid size-4 shrink-0 place-items-center rounded border border-line font-mono text-[10px] leading-none text-mist-400 transition hover:border-turf-400/60 hover:text-turf-200 ${threshold ? "" : "ml-auto"}`}
                        >
                          +
                        </button>
                      ) : null}
                    </li>
                    );
                  })}
              </ul>
            </div>
          ))}
        </div>
      </div>
    );
  }

  return (
    <div className="min-w-0">
      <p className="font-mono text-[9px] tracking-widest text-mist-500 uppercase">
        {match.early_pace ? "early read · " : ""}
        proj {match.projected_total?.toFixed(1) ?? "-"} · prior{" "}
        {match.prior_total?.toFixed(1) ?? "-"}{" "}
        {match.prior_source === "team_form" ? "form" : "base"} · both sides where priced
      </p>
      <p className="mt-0.5 font-mono text-[9px] text-mist-500">
        model chance · {sampleText} · not a historical hit rate
      </p>
      <div className="mt-1 flex flex-wrap items-baseline gap-x-2">
        <p className={`font-mono text-[9px] ${stale && hasCapture ? "text-flag-400" : "text-mist-400"}`}>
          1xBet full-match corners · {captureState}
          {hasCapture ? ` · ${formatAge(odds!.captured_at)}` : ""}
        </p>
        {betUrl ? (
  <a
    href={betUrl}
    target="_blank"
    rel="noopener noreferrer"
    title="Open this match on 1xBet to place the bet"
    // no-referrer keeps our address out of the bookmaker's request log; the
    // rel attribute is the fallback for browsers that ignore this.
    referrerPolicy="no-referrer"
    className="ml-auto inline-flex shrink-0 items-center gap-1 rounded border border-turf-400/40 px-1.5 py-0.5 font-mono text-[9px] tracking-widest text-turf-200 uppercase transition hover:bg-turf-500/10"
  >
    bet on
    {/* eslint-disable-next-line @next/next/no-img-element */}
    <img
      src="/brand/1xbet.png"
      alt="1xBet"
      width={56}
      height={12}
      className="h-3 w-auto brightness-0 invert"
    />
    <FontAwesomeIcon icon={faArrowUpRightFromSquare} className="size-2" />
  </a>
) : null}
      </div>
      <p className="mt-1 font-mono text-[10px] leading-relaxed text-mist-300">
        {recSide !== null && recLine !== null ? (
          <>
            <span className="text-mist-500">board read · </span>
            <span className="font-bold text-turf-200 uppercase">
              {recSide} {recLine}
            </span>{" "}
            <span className="text-mist-400">{oddsText(readQuote)}</span>
            {readInPattern ? (
              <span className="ml-1 rounded border border-turf-400/40 bg-turf-500/10 px-1 py-0.5 font-mono text-[8px] tracking-widest text-turf-200 uppercase">
                pattern
              </span>
            ) : null}
            <span className="text-mist-500"> · the only side the whole range clears</span>
          </>
        ) : (
          <>
            <span className="text-mist-500">board read · </span>
            <span className="text-flag-400">pass</span>
            <span className="text-mist-500">
              {" "}
              · the likely range spans the market, so no line qualifies. Compare
              prices only; there is no pick here.
            </span>
          </>
        )}
      </p>
      <div className="mt-1 grid grid-cols-2 gap-x-4 gap-y-1 font-mono text-[10px]">
        {(["over", "under"] as const).map((side) => {
          const projection = match.projected_total ?? 0;
          // The side the read backs is listed in full, including lines the book
          // does not hang. The other side is listed wherever the book does have
          // a price, so an under price is never hidden just because the
          // projection leans over.
          const lines = Object.entries(match.model_over ?? {})
            .sort((a, b) => Number(a[0]) - Number(b[0]))
            .filter(([line]) => {
              const value = Number(line);
              if (value < 4.5) return false;
              const favored =
                side === "over" ? projection > value : projection < value;
              // Keep the same range on both sides, then drop any line the book
              // does not price on this side. A row with no price is not a
              // market you can take, so it does not belong in the list.
              if (favored ? value > 12.5 : value > 15.5) return false;
              const quote = odds?.quotes.find(
                (q) => q.line === value && q.side === side,
              );
              return quote?.status === "available" && quote.decimal_odds !== null;
            });
          return (
            <div key={side} className="min-w-0">
              <p className={`font-bold uppercase ${side === "over" ? "text-turf-300" : "text-flag-400"}`}>
                {side === "over" ? "↑" : "↓"} {side}
              </p>
              {lines.length === 0 ? <p className="text-mist-500">none</p> : (
                <ul className="mt-1 space-y-1">
                  {lines.map(([line, prob]) => {
                    const chance = side === "over" ? prob : 1 - prob;
                    const quote = odds?.quotes.find((q) => q.line === Number(line) && q.side === side);
                    const status = !hasCapture ? "no price" : stale ? "stale" : odds?.status === "suspended" ? "suspended" : quote?.status ?? "unavailable";
                    const price = status === "available" && quote?.decimal_odds != null ? oddsText(quote) : status;
                    const threshold = cornerThreshold(side, Number(line), match.total_corners, match.remaining_minutes);
                    const isRec = side === recSide && Number(line) === recLine;
                    // The qualifying line is tinted with its own side colour:
                    // green for an over read, yellow for an under read, so the
                    // highlight never reads as an over when it is an under.
                    // Every option is its own small card; the recommended
                    // line keeps its side colour on top of that card.
                    const rowTone = isRec
                      ? side === "under"
                        ? "border-flag-400/30 bg-flag-400/10"
                        : "border-turf-400/30 bg-turf-500/10"
                      : "border-line bg-ink-950/40";
                    return (
                      <li key={line} className="min-w-0">
                        <div
                          className={`flex items-baseline gap-x-1.5 rounded-md border px-2 py-1 ${rowTone}`}
                        >
                          <button
                            type="button"
                            onClick={() => onSelect?.(side, Number(line))}
                            title={`Record ${side} ${line}${quote?.decimal_odds != null ? ` at ${quote.decimal_odds.toFixed(3)}` : ""} as a single paper pick`}
                            className="flex min-w-0 flex-1 flex-wrap items-baseline gap-x-1.5 text-left text-mist-400 transition hover:text-mist-100"
                          >
                            <span
                              className={`w-7 shrink-0 ${
                                isRec
                                  ? side === "under"
                                    ? "text-flag-400"
                                    : "text-turf-200"
                                  : "text-mist-500"
                              }`}
                            >
                              {line}
                            </span>
                            <span
                              className={status === "available" ? "text-turf-200" : "text-mist-500"}
                              title={`1xBet ${side} ${line} full-match corners. ${hasCapture ? `Captured ${odds!.captured_at}. ${captureState}.` : "No verified price capture."}`}
                            >{price}</span>
                            {threshold ? (
                              <span
                                className={`ml-auto shrink-0 ${threshold.tone}`}
                                title={threshold.title}
                              >
                                {threshold.text}
                              </span>
                            ) : null}
                            <span
                              className={`${threshold ? "" : "ml-auto"} w-8 shrink-0 text-right ${
                                isRec
                                  ? side === "under"
                                    ? "text-flag-400"
                                    : "text-turf-100"
                                  : "text-mist-200"
                              }`}
                              title={`${Math.round(chance * 100)}% · ${sampleText}. Model probability from the live projection; not a historical hit rate.`}
                            >
                              {Math.round(chance * 100)}%
                            </span>
                          </button>
                          {onAddToSlip ? (
                            <button
                              type="button"
                              onClick={() => onAddToSlip(side, Number(line))}
                              title={`Add ${side} ${line} to the slip`}
                              aria-label={`Add ${side} ${line} to the slip`}
                              className="grid size-4 shrink-0 place-items-center rounded border border-line font-mono text-[10px] leading-none text-mist-400 transition hover:border-turf-400/60 hover:text-turf-200"
                            >
                              +
                            </button>
                          ) : null}
                        </div>
                      </li>
                    );
                  })}
                </ul>
              )}
            </div>
          );
        })}
      </div>

      <div className="mt-2 flex flex-wrap items-center gap-3">
        <button
          type="button"
          onClick={() => setHistoryOpen(true)}
          title="What happened in earlier matches that looked like this one. Separate from the model probability."
          className="inline-flex items-center gap-1.5 rounded-md border border-line px-2 py-1 font-mono text-[9px] tracking-widest text-mist-400 uppercase transition hover:border-turf-400/40 hover:text-turf-200"
        >
          <FontAwesomeIcon icon={faChartLine} className="size-2.5" />
          similar states
        </button>
        <span className="font-mono text-[9px] tracking-wide text-mist-600">
          click a line to record it
        </span>
      </div>

      <SimilarStatesDrawer
        open={historyOpen}
        onClose={() => setHistoryOpen(false)}
        eventId={match.event_id}
        competitionId={match.competition_id}
        minute={match.minute}
        totalCorners={match.total_corners}
        homeScore={match.home_score}
        awayScore={match.away_score}
        line={historyLine}
        side={historySide}
        projection={match.projected_total}
        modelProbability={historyProbability}
        odds={historyOdds}
      />
    </div>
  );
}
