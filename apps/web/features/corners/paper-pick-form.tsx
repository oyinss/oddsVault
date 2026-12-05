"use client";

import { useEffect, useState } from "react";
import { faFloppyDisk, faSpinner, faXmark } from "@fortawesome/free-solid-svg-icons";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";

import {
  baseRatePercent,
  impliedPercent,
  priceGapPoints,
} from "@/lib/corner-base-rates";
import {
  createPaperPick,
  getPaperPickProviders,
  savePaperPickStats,
  updatePaperPick,
  formatAge,
  type BookmakerOption,
  type LiveCornerMatch,
  type PaperPick,
  type PaperPickStatsValues,
} from "@/lib/api";
import { meetsPickPattern } from "@/features/corners/pick-quality";
import { PAPER_PICK_STAT_FIELDS } from "@/lib/paper-pick-stats";
import { cornerThreshold } from "@/lib/corner-thresholds";

// Corner lines the books actually hang. A free number box invited typos like
// 9.4, which settlement would then grade against a line that never existed.
const LINE_OPTIONS = Array.from({ length: 24 }, (_, index) =>
  (5.5 + index * 0.5).toFixed(1),
);

// PaperPickForm records a corner selection by hand. No stake is involved: the
// API freezes the board context with the pick so it can be scored and used as
// training data later.
export function PaperPickForm({
  eventId,
  defaultLine,
  initialSide,
  initialLine,
  recOverLine,
  recUnderLine,
  projectedTotal,
  modelOver,
  minute,
  totalCorners,
  cornerOdds,
  editing,
  onSaved,
  onCancel,
}: {
  eventId: number;
  defaultLine: number;
  // A line clicked on the model strip opens the form on that side and line.
  initialSide?: "over" | "under";
  initialLine?: number;
  // The board's own recommendation, so the form opens on the read the card is
  // showing instead of the generic board line.
  recOverLine?: number | null;
  recUnderLine?: number | null;
  projectedTotal?: number | null;
  // The model chances the card's strip is showing, keyed by half-step line.
  modelOver?: Record<string, number> | null;
  minute?: number | null;
  // The live count the threshold hint is measured against.
  totalCorners?: number | null;
  cornerOdds?: LiveCornerMatch["corner_odds"];
  editing?: {
    id: number;
    provider_slug: string;
    side: "over" | "under";
    line: number;
    odds: number;
  } | null;
  onSaved?: (pick: PaperPick, message: string) => void;
  onCancel?: () => void;
}) {
  const [providers, setProviders] = useState<BookmakerOption[]>([]);
  const [provider, setProvider] = useState(editing?.provider_slug ?? "1xbet");
  const [side, setSide] = useState<"over" | "under">(
    editing?.side ??
      initialSide ??
      (recOverLine != null ? "over" : recUnderLine != null ? "under" : "under"),
  );
  const [line, setLine] = useState(
    (
      editing?.line ??
      initialLine ??
      recOverLine ??
      recUnderLine ??
      defaultLine
    ).toFixed(1),
  );
  // An explicit edit belongs to this selection. Live refreshes may update the
  // suggested price, but must never rewrite an operator's entered/saved price.
  const [enteredOdds, setEnteredOdds] = useState<string | null>(
    editing?.odds != null ? String(editing.odds) : null,
  );
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 15_000);
    return () => window.clearInterval(timer);
  }, []);

  const captured = cornerOdds?.captured_at
    ? Date.parse(cornerOdds.captured_at)
    : NaN;
  const quote = provider === "1xbet"
    ? cornerOdds?.quotes.find((offer) => offer.side === side && offer.line === Number(line))
    : undefined;
  // A new capture can arrive between timer ticks; compare it with the wall
  // clock at this render rather than treating it as a future observation.
  const checkedAt = Math.max(now, Date.now());
  const fresh = cornerOdds?.freshness === "fresh" &&
    Number.isFinite(captured) && checkedAt - captured <= 120_000 && captured - checkedAt <= 5_000;
  const available = fresh && cornerOdds?.status === "available" &&
    quote?.status === "available" && quote.decimal_odds != null && quote.decimal_odds > 1;
  const odds = enteredOdds ?? (available ? String(quote!.decimal_odds) : "");
  const chosenOdds =
    odds.trim() !== "" && Number.isFinite(Number(odds)) && Number(odds) > 1
      ? Number(odds)
      : null;
  const inPattern =
    chosenOdds !== null && meetsPickPattern(totalCorners ?? null, chosenOdds);
  const threshold = cornerThreshold(side, Number(line), totalCorners ?? null);
  const priceNote = provider !== "1xbet"
    ? "No automatic price for this bookmaker. Enter the odds manually."
    : !cornerOdds?.captured_at
      ? "No captured price for this match. Enter the odds manually."
      : !fresh
        ? "The captured price is stale. Enter current odds manually."
        : cornerOdds.status === "suspended" || quote?.status === "suspended"
          ? "This market is suspended."
          : !available
            ? "No available price for this side and line. Enter the odds manually."
            : `1xBet ${formatAge(cornerOdds.captured_at)} · ${enteredOdds === null ? "odds loaded automatically" : "using your entered odds"}.`;
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState<string | null>(null);
  const [failed, setFailed] = useState(false);
  // The match-statistics panel is optional. Empty cells stay missing, never 0.
  const [statValues, setStatValues] = useState<
    Record<string, { home: string; away: string }>
  >({});
  const [statSource, setStatSource] = useState("scangoal.com");
  const [statSourceUrl, setStatSourceUrl] = useState("");

  useEffect(() => {
    let active = true;
    void getPaperPickProviders().then((list) => {
      if (!active || list.length === 0) return;
      setProviders(list);
      setProvider((current) =>
        list.some((option) => option.slug === current) ? current : list[0].slug,
      );
    });
    return () => {
      active = false;
    };
  }, []);

  async function save() {
    const lineValue = Number(line);
    const oddsValue = Number(odds);
    if (!provider) {
      setFailed(true);
      setMessage("Choose the bookmaker that offered the price.");
      return;
    }
    if (!Number.isFinite(lineValue) || lineValue <= 0) {
      setFailed(true);
      setMessage("Enter the corner line.");
      return;
    }
    if (!Number.isFinite(oddsValue) || oddsValue <= 1) {
      setFailed(true);
      setMessage("Enter the odds you would have taken (above 1).");
      return;
    }
    // Read the panel before saving anything, so a half-typed number cannot be
    // stored as a statistic.
    const stats: PaperPickStatsValues = {};
    for (const field of PAPER_PICK_STAT_FIELDS) {
      const row = statValues[field.key];
      const homeText = row?.home?.trim() ?? "";
      const awayText = row?.away?.trim() ?? "";
      const home = homeText === "" ? null : Number(homeText);
      const away = awayText === "" ? null : Number(awayText);
      if ((home !== null && !Number.isFinite(home)) || (away !== null && !Number.isFinite(away))) {
        setFailed(true);
        setMessage(`Enter a number for ${field.label} on both sides, or leave it empty.`);
        return;
      }
      if (home !== null || away !== null) {
        stats[field.key] = { home, away };
      }
    }
    const statsCount = Object.keys(stats).length;
    if (statsCount > 0 && statSource.trim() === "") {
      setFailed(true);
      setMessage("Name the site you read the statistics from.");
      return;
    }
    setSaving(true);
    setFailed(false);
    setMessage(null);
    try {
      const pick = editing
        ? await updatePaperPick(editing.id, {
            provider,
            side,
            line: lineValue,
            odds: oddsValue,
          })
        : await createPaperPick({
            eventId,
            provider,
            side,
            line: lineValue,
            odds: oddsValue,
          });
      const confirmation = `${editing ? "Updated" : "Recorded"} ${pick.side} ${pick.line} at ${pick.odds.toFixed(2)} on ${pick.provider}.`;
      if (statsCount > 0) {
        try {
          await savePaperPickStats(pick.id, {
            minute: minute ?? null,
            source: statSource.trim(),
            sourceUrl: statSourceUrl.trim(),
            stats,
          });
        } catch (error) {
          setFailed(true);
          setMessage(
            `${confirmation} The pick saved, but the ${statsCount} stats did not: ${
              error instanceof Error ? error.message : "unknown error"
            }`,
          );
          onSaved?.(pick, confirmation);
          return;
        }
      }
      setMessage(confirmation);
      onSaved?.(pick, confirmation);
    } catch (error) {
      setFailed(true);
      setMessage(error instanceof Error ? error.message : "Could not save the pick.");
    } finally {
      setSaving(false);
    }
  }

  const oddsValue = Number(odds);
  const lineValue = Number(line);
  const implied = impliedPercent(oddsValue);
  const base = Number.isFinite(lineValue)
    ? baseRatePercent(side, lineValue)
    : null;
  const gap =
    Number.isFinite(lineValue) && Number.isFinite(oddsValue)
      ? priceGapPoints(side, lineValue, oddsValue)
      : null;
  // The same test the card uses: a pick is against the read when it sits on the
  // wrong side of the live projection.
  const againstRead =
    projectedTotal != null &&
    Number.isFinite(lineValue) &&
    (side === "over" ? projectedTotal <= lineValue : projectedTotal >= lineValue);
  const followedLine =
    (side === "over" && recOverLine != null && lineValue === recOverLine) ||
    (side === "under" && recUnderLine != null && lineValue === recUnderLine);
  // The same number the board's strip is showing for this line, flipped for the
  // side being taken, so a pick is judged against the chance it was given.
  const gridOver = modelOver?.[lineValue.toFixed(1)];
  const modelChance =
    gridOver == null ? null : side === "over" ? gridOver : 1 - gridOver;
  // Both guards come from the settled record, not from taste: picks before 30'
  // and lines 11-12.5 are where the losses concentrated. They warn, never block.
  const earlyRead = minute != null && minute < 30;
  const highLine = Number.isFinite(lineValue) && lineValue >= 11 && lineValue <= 12.5;
  // A big disagreement with the price is not an edge on this record: picks
  // where the model sat 20 points above the market went 12 of 19.
  const disagreement =
    modelChance !== null && implied !== null ? modelChance - implied / 100 : null;
  const overDisagreement = disagreement !== null && disagreement >= 0.2;
  const statsFilled = PAPER_PICK_STAT_FIELDS.some((field) => {
    const row = statValues[field.key];
    return Boolean(row?.home?.trim() || row?.away?.trim());
  });

  return (
    <div className="flex flex-wrap items-center gap-2">
      <label className="flex items-center gap-1.5 font-mono text-[10px] text-mist-500 uppercase">
        book
        <select
          value={provider}
          onChange={(event) => {
            setProvider(event.target.value);
            setEnteredOdds(null);
            setNow(Date.now());
          }}
          aria-label="Bookmaker"
          className="rounded-md border border-line bg-ink-900 px-2 py-1 font-mono text-xs text-mist-100 outline-none focus:border-turf-400/50"
        >
          {providers.length === 0 ? (
            <option value="">loading…</option>
          ) : (
            providers.map((option) => (
              <option key={option.slug} value={option.slug}>
                {option.name}
              </option>
            ))
          )}
        </select>
      </label>
      <div className="flex overflow-hidden rounded-md border border-line">
        {(["over", "under"] as const).map((option) => (
          <button
            key={option}
            type="button"
            onClick={() => {
              if (side === option) return;
              setSide(option);
              setEnteredOdds(null);
              setNow(Date.now());
            }}
            aria-pressed={side === option}
            className={`px-2.5 py-1 font-mono text-[10px] tracking-widest uppercase transition ${
              side === option
                ? "bg-turf-500/15 text-turf-200"
                : "text-mist-400 hover:text-mist-100"
            }`}
          >
            {option}
          </button>
        ))}
      </div>
      <label className="flex items-center gap-1.5 font-mono text-[10px] text-mist-500 uppercase">
        line
        <select
          value={line}
          onChange={(event) => {
            setLine(event.target.value);
            setEnteredOdds(null);
            setNow(Date.now());
          }}
          aria-label="Corner line"
          className="rounded-md border border-line bg-ink-900 px-2 py-1 font-mono text-xs text-mist-100 outline-none focus:border-turf-400/50"
        >
          {!LINE_OPTIONS.includes(line) ? (
            <option value={line}>{line}</option>
          ) : null}
          {LINE_OPTIONS.map((option) => (
            <option key={option} value={option}>
              {option}
            </option>
          ))}
        </select>
      </label>
      <label className="flex items-center gap-1.5 font-mono text-[10px] text-mist-500 uppercase">
        odds
        <input
          type="number"
          step="0.001"
          min="1.001"
          value={odds}
          onChange={(event) => setEnteredOdds(event.target.value)}
          placeholder="1.85"
          aria-label="Odds taken"
          className="w-20 rounded-md border border-line bg-ink-900 px-2 py-1 font-mono text-sm text-mist-100 outline-none focus:border-turf-400/50"
        />
      </label>
      <button
        type="button"
        onClick={() => void save()}
        disabled={saving}
        className="inline-flex items-center gap-1.5 rounded-md border border-turf-400/40 bg-turf-500/10 px-2.5 py-1 font-mono text-[10px] tracking-widest text-turf-200 uppercase transition hover:bg-turf-500/20 disabled:opacity-60"
      >
        <FontAwesomeIcon
          icon={saving ? faSpinner : faFloppyDisk}
          className={`size-2.5 ${saving ? "animate-spin" : ""}`}
        />
        {saving ? "saving" : editing ? "save changes" : "record"}
      </button>
      {onCancel ? (
        <button
          type="button"
          onClick={onCancel}
          className="grid size-6 place-items-center rounded-md border border-line text-mist-500 hover:text-mist-200"
          aria-label={editing ? "Cancel editing" : "Cancel recording"}
        >
          <FontAwesomeIcon icon={faXmark} className="size-2.5" />
        </button>
      ) : null}
      <span className="basis-full text-[10px] text-mist-400" role="status">
        {priceNote}
      </span>
      {chosenOdds !== null ? (
        inPattern ? (
          <span className="basis-full text-[10px] text-turf-300">
            Inside the tested pattern: 4+ corners already seen and a price under
            1.45, the band that has held up best in the settled record.
          </span>
        ) : (
          <span className="basis-full text-[10px] text-flag-400">
            Outside the tested pattern. The settled record is strongest with 4+
            corners already seen and a price under 1.45.
          </span>
        )
      ) : null}
      {threshold ? (
        <span className={`basis-full text-[10px] ${threshold.tone}`}>
          {threshold.title}
        </span>
      ) : null}
      <span className="basis-full text-[10px] text-mist-400">
        {implied !== null ? (
          <>
            <span className="text-mist-200">price asks {implied}%</span>
            {modelChance !== null ? (
              <>
                {" "}
                · model gives {side} {line} {Math.round(modelChance * 100)}%
              </>
            ) : null}
            {base !== null ? (
              <>
                {" "}
                · neutral base at {side} {line} is{" "}
                <span className="text-mist-200">{base}%</span> ·
                {gap !== null && gap > 0 ? (
                  <span className="text-flag-400">
                    {" "}
                    the read must find {gap} points
                  </span>
                ) : (
                  <span className="text-turf-300"> the price is on your side</span>
                )}
              </>
            ) : (
              <span> · no base rate measured at {line}</span>
            )}
          </>
        ) : (
          <>Enter the odds you can get to see what the price asks for.</>
        )}
      </span>
      {side === "under" &&
      typeof minute === "number" &&
      minute >= 18 &&
      minute <= 35 &&
      typeof totalCorners === "number" &&
      totalCorners <= 1 ? (
        <span className="basis-full text-[10px] text-flag-400">
          Stalled under: the match has barely produced a corner yet. That is the
          weakest under profile in the settled record; a later burst is what
          beats this line.
        </span>
      ) : null}
      {earlyRead ? (
        <span className="basis-full text-[10px] text-flag-400">
          Early read at {minute}&apos;: before 30 minutes the projection is still
          settling, so a thin edge here is noise rather than value.
        </span>
      ) : null}
      {highLine ? (
        <span className="basis-full text-[10px] text-flag-400">
          High line: 11-12.5 has been the weakest band with a real sample on
          this record. Take it only if the model gives a clear edge.
        </span>
      ) : null}
      {overDisagreement && disagreement !== null ? (
        <span className="basis-full text-[10px] text-flag-400">
          The model sits {Math.round(disagreement * 100)} points above the price.
          Picks with a gap that wide have hit less often than the rest of the
          record, so treat it as a disagreement, not an edge.
        </span>
      ) : null}
      {againstRead ? (
        <span className="basis-full text-[10px] text-flag-400">
          This is against the read: the projection is {projectedTotal?.toFixed(1)}
          , on the other side of {line}. The board would not pick this side; you
          are betting the projection is wrong.
        </span>
      ) : followedLine ? (
        <span className="basis-full text-[10px] text-turf-300">
          This is the line the card recommends.
        </span>
      ) : null}
      <details className="basis-full rounded-lg border border-line bg-ink-950/40 px-3 py-2">
        <summary className="cursor-pointer select-none font-mono text-[10px] tracking-widest text-mist-400 uppercase">
          match stats at save {statsFilled ? "· filled" : "(optional)"}
        </summary>
        <p className="mt-1 text-[10px] leading-relaxed text-mist-500">
          Home and away, as the site shows them. Leave a cell empty when the site
          does not publish it. These are stored beside the pick, never merged into
          the frozen corner count.
        </p>
        <div className="mt-2 grid gap-1.5 sm:grid-cols-2">
          <label className="flex items-center gap-1.5 font-mono text-[10px] text-mist-500 uppercase">
            site
            <input
              value={statSource}
              onChange={(event) => setStatSource(event.target.value)}
              placeholder="scangoal.com"
              maxLength={60}
              className="w-40 rounded-md border border-line bg-ink-900 px-2 py-1 font-mono text-xs text-mist-100 outline-none focus:border-turf-400/50"
            />
          </label>
          <label className="flex items-center gap-1.5 font-mono text-[10px] text-mist-500 uppercase">
            url
            <input
              value={statSourceUrl}
              onChange={(event) => setStatSourceUrl(event.target.value)}
              placeholder="https://…"
              maxLength={300}
              className="w-full rounded-md border border-line bg-ink-900 px-2 py-1 font-mono text-xs text-mist-100 outline-none focus:border-turf-400/50"
            />
          </label>
        </div>
        <div className="mt-2 grid gap-x-3 gap-y-1 sm:grid-cols-2 lg:grid-cols-3">
          {PAPER_PICK_STAT_FIELDS.map((field) => {
            const row = statValues[field.key] ?? { home: "", away: "" };
            return (
              <label
                key={field.key}
                className="flex items-center justify-between gap-1.5 font-mono text-[10px] text-mist-400 uppercase"
              >
                <span className="truncate">{field.label}</span>
                <span className="flex items-center gap-1">
                  <input
                    type="number"
                    step={field.kind === "decimal" ? "0.01" : "1"}
                    min="0"
                    value={row.home}
                    onChange={(event) =>
                      setStatValues((current) => ({
                        ...current,
                        [field.key]: { home: event.target.value, away: row.away },
                      }))
                    }
                    placeholder="H"
                    aria-label={`${field.label} home`}
                    className="w-14 rounded border border-line bg-ink-900 px-1 py-0.5 font-mono text-xs text-mist-100 outline-none focus:border-turf-400/50"
                  />
                  <input
                    type="number"
                    step={field.kind === "decimal" ? "0.01" : "1"}
                    min="0"
                    value={row.away}
                    onChange={(event) =>
                      setStatValues((current) => ({
                        ...current,
                        [field.key]: { home: row.home, away: event.target.value },
                      }))
                    }
                    placeholder="A"
                    aria-label={`${field.label} away`}
                    className="w-14 rounded border border-line bg-ink-900 px-1 py-0.5 font-mono text-xs text-mist-100 outline-none focus:border-turf-400/50"
                  />
                </span>
              </label>
            );
          })}
        </div>
      </details>
      {message ? (
        <span
          className={`text-[10px] ${failed ? "text-flag-400" : "text-turf-300"}`}
        >
          {message}
        </span>
      ) : null}
    </div>
  );
}
