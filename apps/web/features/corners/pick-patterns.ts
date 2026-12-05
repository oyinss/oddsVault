import {
  PATTERN_MAX_ODDS,
  PATTERN_MIN_CORNERS,
} from "@/features/corners/pick-quality";
import type { PaperPick } from "@/lib/api";

// PickPatterns reads the settled record for the handful of conditions that
// separated winners from losers. It is descriptive, not a model: every figure
// is a count of graded picks, and the thresholds were chosen by looking at this
// same record, so they are a hypothesis to test, not a promise.
export type PatternCell = {
  key: string;
  label: string;
  graded: number;
  won: number;
  lost: number;
  hitRate: number | null;
};

export type PickPatterns = {
  settled: number;
  byPrice: PatternCell[];
  byCorners: PatternCell[];
  grid: PatternCell[];
  rule: PatternCell;
  modelTop: { predicted: number; actual: number; graded: number } | null;
};

type Matcher = { key: string; label: string; match: (pick: PaperPick) => boolean };

function cellsFrom(picks: PaperPick[], matchers: Matcher[]): PatternCell[] {
  return matchers.map((matcher) => {
    const rows = picks.filter(matcher.match);
    const won = rows.filter((pick) => pick.status === "won").length;
    const lost = rows.filter((pick) => pick.status === "lost").length;
    const graded = won + lost;
    return {
      key: matcher.key,
      label: matcher.label,
      graded,
      won,
      lost,
      hitRate: graded > 0 ? (100 * won) / graded : null,
    };
  });
}

const CORNERS_KNOWN = (pick: PaperPick) => pick.total_corners !== null;

const PRICE_MATCHERS: Matcher[] = [
  { key: "under-140", label: "under 1.40", match: (pick) => pick.odds < 1.4 },
  {
    key: "140-150",
    label: "1.40 - 1.49",
    match: (pick) => pick.odds >= 1.4 && pick.odds < 1.5,
  },
  { key: "150-plus", label: "1.50 and up", match: (pick) => pick.odds >= 1.5 },
];

const CORNER_MATCHERS: Matcher[] = [
  {
    key: "0-3",
    label: "0 - 3 corners seen",
    match: (pick) => CORNERS_KNOWN(pick) && (pick.total_corners ?? 0) <= 3,
  },
  {
    key: "4-plus",
    label: "4+ corners seen",
    match: (pick) => CORNERS_KNOWN(pick) && (pick.total_corners ?? 0) >= 4,
  },
];

// One source of truth with the recorder, the board markers and the alerts.
const PRICE_CUT = PATTERN_MAX_ODDS;
const CORNER_CUT = PATTERN_MIN_CORNERS;

const RULE: Matcher = {
  key: "rule",
  label: "4+ corners seen and price under 1.45",
  match: (pick) =>
    CORNERS_KNOWN(pick) &&
    (pick.total_corners ?? 0) >= CORNER_CUT &&
    pick.odds < PRICE_CUT,
};

const GRID: Matcher[] = [
  {
    key: "low-corners-cheap",
    label: "0 - 3 seen, under 1.45",
    match: (pick) =>
      CORNERS_KNOWN(pick) &&
      (pick.total_corners ?? 0) < CORNER_CUT &&
      pick.odds < PRICE_CUT,
  },
  {
    key: "low-corners-dear",
    label: "0 - 3 seen, 1.45 and up",
    match: (pick) =>
      CORNERS_KNOWN(pick) &&
      (pick.total_corners ?? 0) < CORNER_CUT &&
      pick.odds >= PRICE_CUT,
  },
  {
    key: "high-corners-cheap",
    label: "4+ seen, under 1.45",
    match: (pick) =>
      CORNERS_KNOWN(pick) &&
      (pick.total_corners ?? 0) >= CORNER_CUT &&
      pick.odds < PRICE_CUT,
  },
  {
    key: "high-corners-dear",
    label: "4+ seen, 1.45 and up",
    match: (pick) =>
      CORNERS_KNOWN(pick) &&
      (pick.total_corners ?? 0) >= CORNER_CUT &&
      pick.odds >= PRICE_CUT,
  },
];

export function readPickPatterns(picks: PaperPick[]): PickPatterns {
  const settled = picks.filter(
    (pick) => pick.status === "won" || pick.status === "lost",
  );

  const [rule] = cellsFrom(settled, [RULE]);

  // The model's own confidence, read back against the results. The top fifth of
  // picks by stated probability, compared with what actually landed.
  let modelTop: PickPatterns["modelTop"] = null;
  const scored = settled
    .filter(
      (pick) =>
        typeof pick.selected_model_probability === "number" &&
        pick.selected_model_probability !== null,
    )
    .sort(
      (a, b) =>
        (b.selected_model_probability ?? 0) - (a.selected_model_probability ?? 0),
    );
  if (scored.length >= 25) {
    const top = scored.slice(0, Math.max(1, Math.round(scored.length * 0.2)));
    const won = top.filter((pick) => pick.status === "won").length;
    const predicted =
      (top.reduce(
        (sum, pick) => sum + (pick.selected_model_probability ?? 0),
        0,
      ) /
        top.length) *
      100;
    modelTop = {
      predicted,
      actual: (100 * won) / top.length,
      graded: top.length,
    };
  }

  return {
    settled: settled.length,
    byPrice: cellsFrom(settled, PRICE_MATCHERS),
    byCorners: cellsFrom(settled, CORNER_MATCHERS),
    grid: cellsFrom(settled, GRID),
    rule,
    modelTop,
  };
}
