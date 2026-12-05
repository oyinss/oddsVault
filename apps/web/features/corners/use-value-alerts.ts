"use client";

import { useCallback, useEffect, useRef, useState } from "react";

import { meetsPickPattern } from "@/features/corners/pick-quality";
import type { LiveCornerMatch } from "@/lib/api";

// A value alert is meant to be rare: the model has to be confident, not merely
// far from the price, because a big gap on a coin-flip is model noise. It fires
// when all five hold: the model gives the side at least MIN_CHANCE, the price is
// at least MIN_ODDS and inside the tested pattern (under PATTERN_MAX_ODDS with
// 4+ corners already seen), the chance sits GAP above what the price implies,
// and the match has a real read (past the early window, no model-risk flag).
const GAP = 0.2;
const MIN_CHANCE = 0.7;
const MIN_ODDS = 1.4;
const MIN_MINUTE = 15;
const STORAGE_KEY = "oddsvault-value-alerts";
// One alert per fixture, so a 30 second poll cannot repeat it and a second
// juicy line in the same match does not queue another notice.
const SEEN_TTL_MS = 12 * 60 * 60 * 1000;

export type ValueAlert = {
  key: string;
  eventId: number;
  title: string;
  body: string;
};

type Seen = Record<string, number>;

function loadSeen(): Seen {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) return {};
    const parsed = JSON.parse(raw) as Seen;
    if (!parsed || typeof parsed !== "object") return {};
    return parsed;
  } catch {
    return {};
  }
}

function storeSeen(seen: Seen) {
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(seen));
  } catch {
    // Storage may be refused; the in-memory set still dedupes this session.
  }
}

// Asking the board to reveal a fixture, so a notification opens the card the
// person is watching rather than the bookmaker page.
const FOCUS_EVENT = "oddsvault:focus-match";

function focusMatch(eventId: number) {
  window.focus();
  window.dispatchEvent(new CustomEvent(FOCUS_EVENT, { detail: eventId }));
}

/**
 * Watches the live board for a price that sits well below the model's chance.
 *
 * It is a convenience, not a recommendation: the alert names the gap and the
 * clock so the decision is still made on the card. Alerts are deduped per
 * fixture for half a day.
 */
export function useValueAlerts(matches: LiveCornerMatch[]) {
  const [alert, setAlert] = useState<ValueAlert | null>(null);
  const seenRef = useRef<Seen>({});
  const loadedRef = useRef(false);

  useEffect(() => {
    seenRef.current = loadSeen();
    loadedRef.current = true;
  }, []);

  const dismiss = useCallback(() => setAlert(null), []);

  useEffect(() => {
    if (!loadedRef.current || matches.length === 0) return;
    const now = Date.now();
    const seen = seenRef.current;
    for (const key of Object.keys(seen)) {
      if (now - seen[key] > SEEN_TTL_MS) delete seen[key];
    }

    let best: {
      match: LiveCornerMatch;
      side: "over" | "under";
      line: number;
      odds: number;
      chance: number;
      gap: number;
    } | null = null;

    for (const match of matches) {
      const odds = match.corner_odds;
      if (!odds || odds.status !== "available" || odds.freshness !== "fresh") {
        continue;
      }
      // Early projections move too much to call an offer, and a flagged model
      // risk row is the board telling us the read is weak.
      if (match.model_risk) continue;
      if (match.minute === null || match.minute < MIN_MINUTE) continue;
      const modelOver = match.model_over;
      if (!modelOver) continue;
      for (const quote of odds.quotes) {
        if (quote.status !== "available" || quote.decimal_odds === null) continue;
        if (quote.decimal_odds < MIN_ODDS) continue;
        // The record says the edge is not in every price. Below 1.45 and after
        // four corners the band landed 40 of 48; at 1.50 and up it was a coin
        // flip, so an alert there would be noise rather than a lead.
        if (!meetsPickPattern(match.total_corners, quote.decimal_odds)) continue;
        const over = modelOver[quote.line.toFixed(1)];
        if (over === undefined) continue;
        const chance = quote.side === "over" ? over : 1 - over;
        if (chance < MIN_CHANCE) continue;
        const gap = chance - 1 / quote.decimal_odds;
        if (gap < GAP) continue;
        const key = String(match.event_id);
        if (seen[key] !== undefined) continue;
        if (!best || gap > best.gap) {
          best = {
            match,
            side: quote.side,
            line: quote.line,
            odds: quote.decimal_odds,
            chance,
            gap,
          };
        }
      }
    }

    if (!best) return;

    const key = String(best.match.event_id);
    seen[key] = now;
    storeSeen(seen);

    const implied = Math.round((1 / best.odds) * 100);
    const chance = Math.round(best.chance * 100);
    const clock =
      best.match.remaining_minutes !== null
        ? ` · ${best.match.remaining_minutes}m left`
        : best.match.minute !== null
          ? ` · ${best.match.minute}'`
          : "";
    const title = `value on ${best.side} ${best.line}`;
    const body = `${best.match.home.name} v ${best.match.away.name}: model ${chance}% vs price ${implied}% at ${best.odds.toFixed(2)}${clock}`;
    const eventId = best.match.event_id;

    setAlert({ key, eventId, title, body });

    if (
      typeof Notification !== "undefined" &&
      Notification.permission === "granted"
    ) {
      try {
        const notification = new Notification(title, {
          body,
          tag: `value-${key}`,
        });
        notification.onclick = () => {
          // Clicking the notice resolves it: drop the in-page copy too.
          setAlert(null);
          focusMatch(eventId);
          notification.close();
        };
      } catch {
        // The in-page alert already carries the same content.
      }
    }
  }, [matches]);

  return { alert, dismiss };
}
