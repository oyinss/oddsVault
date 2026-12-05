"use client";

import { useMemo } from "react";

import type { PersonalBet } from "@/lib/api";

import { marketLabel } from "./derive";

type LinePattern = {
  label: string;
  settled: number;
  won: number;
  winRate: number;
};

type PatternSummary = {
  settledBets: number;
  topLines: LinePattern[];
  preferredType: string | null;
  preferredOdds: string | null;
  avgStake: number | null;
  currency: string;
};

function summarize(bets: PersonalBet[]): PatternSummary | null {
  const settledBets = bets.filter((b) => b.status === "won" || b.status === "lost");
  if (settledBets.length < 3) return null;

  const byLine = new Map<string, { won: number; lost: number }>();
  for (const bet of settledBets) {
    for (const leg of bet.legs) {
      const label = marketLabel(leg);
      if (!label) continue;
      const row = byLine.get(label) ?? { won: 0, lost: 0 };
      if (leg.leg_status === "won") row.won += 1;
      if (leg.leg_status === "lost") row.lost += 1;
      byLine.set(label, row);
    }
  }

  const topLines = [...byLine.entries()]
    .map(([label, row]) => {
      const settled = row.won + row.lost;
      return { label, settled, won: row.won, winRate: settled > 0 ? row.won / settled : 0 };
    })
    .filter((row) => row.settled >= 3)
    .sort((a, b) => b.winRate - a.winRate || b.settled - a.settled)
    .slice(0, 3);

  const typeCounts = new Map<string, number>();
  for (const bet of settledBets) {
    const type = (bet.bet_type ?? "").toLowerCase();
    if (!type) continue;
    typeCounts.set(type, (typeCounts.get(type) ?? 0) + 1);
  }
  const preferredType = [...typeCounts.entries()].sort((a, b) => b[1] - a[1])[0]?.[0] ?? null;

  const odds = settledBets
    .map((b) => b.combined_odds)
    .filter((v): v is number => v !== null && Number.isFinite(v) && v > 1)
    .sort((a, b) => a - b);
  let preferredOdds: string | null = null;
  if (odds.length >= 3) {
    const mid = Math.floor(odds.length / 2);
    const median = odds.length % 2 === 0 ? (odds[mid - 1] + odds[mid]) / 2 : odds[mid];
    const low = odds[Math.max(0, Math.floor(odds.length * 0.25) - 1)];
    const high = odds[Math.min(odds.length - 1, Math.floor(odds.length * 0.75))];
    preferredOdds = `${median.toFixed(2)} median (${low.toFixed(2)}–${high.toFixed(2)} usual range)`;
  }

  const stakes = settledBets.map((b) => b.stake).filter((v): v is number => v !== null && v > 0);
  const avgStake = stakes.length > 0 ? stakes.reduce((a, b) => a + b, 0) / stakes.length : null;

  return {
    settledBets: settledBets.length,
    topLines,
    preferredType,
    preferredOdds,
    avgStake,
    currency: settledBets[0]?.currency ?? "NGN",
  };
}

export function BettingPattern({ bets }: { bets: PersonalBet[] }) {
  const pattern = useMemo(() => summarize(bets), [bets]);
  if (!pattern) return null;

  return (
    <section className="mt-4 rounded-2xl border border-line bg-ink-900/40 p-4">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div>
          <p className="font-mono text-[10px] tracking-widest text-turf-300 uppercase">
            Your betting pattern
          </p>
          <p className="mt-1 text-xs leading-relaxed text-mist-400">
            Based on {pattern.settledBets} settled slips in your journal. Rates show
            settled legs only; small samples are noisy.
          </p>
        </div>
      </div>

      <div className="mt-3 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <div className="rounded-xl border border-line bg-ink-950/40 px-3 py-2.5">
          <p className="font-mono text-[9px] tracking-widest text-mist-500 uppercase">
            Preferred type
          </p>
          <p className="mt-1 text-sm text-mist-100 capitalize">
            {pattern.preferredType ?? "Not enough data"}
          </p>
        </div>

        <div className="rounded-xl border border-line bg-ink-950/40 px-3 py-2.5">
          <p className="font-mono text-[9px] tracking-widest text-mist-500 uppercase">
            Usual combined odds
          </p>
          <p className="mt-1 text-sm text-mist-100">
            {pattern.preferredOdds ?? "Not enough data"}
          </p>
        </div>

        <div className="rounded-xl border border-line bg-ink-950/40 px-3 py-2.5">
          <p className="font-mono text-[9px] tracking-widest text-mist-500 uppercase">
            Avg stake
          </p>
          <p className="mt-1 text-sm text-mist-100">
            {pattern.avgStake !== null
              ? `${pattern.currency} ${pattern.avgStake.toLocaleString(undefined, { maximumFractionDigits: 0 })}`
              : "Not enough data"}
          </p>
        </div>

        <div className="rounded-xl border border-line bg-ink-950/40 px-3 py-2.5">
          <p className="font-mono text-[9px] tracking-widest text-mist-500 uppercase">
            Strongest lines
          </p>
          {pattern.topLines.length > 0 ? (
            <ul className="mt-1 space-y-1">
              {pattern.topLines.map((line) => (
                <li key={line.label} className="text-[11px] text-mist-200">
                  <span className="text-turf-300">{(line.winRate * 100).toFixed(0)}%</span>{" "}
                  {line.label}{" "}
                  <span className="font-mono text-[9px] text-mist-500">
                    ({line.won}/{line.settled})
                  </span>
                </li>
              ))}
            </ul>
          ) : (
            <p className="mt-1 text-sm text-mist-400">Not enough settled line data</p>
          )}
        </div>
      </div>

      <div className="mt-3 rounded-xl border border-turf-400/15 bg-turf-500/5 px-3 py-2.5">
        <p className="font-mono text-[9px] tracking-widest text-turf-300 uppercase">
          Recommendation rule (from your bets)
        </p>
        <p className="mt-1 text-[11px] leading-relaxed text-mist-200">
          {pattern.topLines[0] ? (
            <>
              Prefer <span className="text-mist-100">{pattern.preferredType ?? "your usual"} slips</span>
              {pattern.preferredOdds ? <> around <span className="text-mist-100">{pattern.preferredOdds}</span></> : null}
              ; prioritize <span className="text-turf-300">{pattern.topLines[0].label}</span>{" "}
              <span className="font-mono text-[9px] text-mist-500">
                ({(pattern.topLines[0].winRate * 100).toFixed(0)}% over {pattern.topLines[0].settled} settled legs)
              </span>
              {pattern.topLines[1] ? <>, then {pattern.topLines[1].label}</> : null}.
            </>
          ) : (
            <>Not enough settled history yet to recommend lines from your bets.</>
          )}
        </p>
        <p className="mt-1 text-[10px] leading-relaxed text-mist-500">
          Use this as context, not a guarantee. Only follow it when current prices and model/read quality also support it.
        </p>
      </div>
    </section>
  );
}
