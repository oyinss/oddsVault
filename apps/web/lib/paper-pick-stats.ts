// The match-statistics panel as the sites show it, in the order a person reads
// it. Corners are deliberately absent: the pick already freezes the feed's
// corner count, and a second copy would let two sources disagree.
export type PaperPickStatField = {
  key: string;
  label: string;
  kind: "count" | "percent" | "decimal";
  // Short note for the input, e.g. what the number means.
  hint?: string;
};

export const PAPER_PICK_STAT_FIELDS: PaperPickStatField[] = [
  { key: "possession", label: "Possession", kind: "percent" },
  { key: "xg", label: "xG", kind: "decimal" },
  { key: "xgot", label: "xGOT", kind: "decimal" },
  { key: "big_chances", label: "Big chances", kind: "count" },
  { key: "total_shots", label: "Total shots", kind: "count" },
  { key: "shots_on_target", label: "Shots on target", kind: "count" },
  { key: "shots_off_target", label: "Shots off target", kind: "count" },
  { key: "blocked_shots", label: "Blocked shots", kind: "count" },
  { key: "shots_inside_box", label: "Shots inside box", kind: "count" },
  { key: "attacks", label: "Attacks", kind: "count" },
  { key: "dangerous_attacks", label: "Dangerous attacks", kind: "count" },
  { key: "interceptions", label: "Interceptions", kind: "count" },
  { key: "pass_accuracy", label: "Pass accuracy", kind: "percent" },
  { key: "crosses", label: "Crosses", kind: "count" },
  { key: "fouls", label: "Fouls", kind: "count" },
  { key: "offsides", label: "Offsides", kind: "count" },
  { key: "yellow_cards", label: "Yellow cards", kind: "count" },
  { key: "goalkeeper_saves", label: "Goalkeeper saves", kind: "count" },
  { key: "throw_ins", label: "Throw-ins", kind: "count" },
  { key: "free_kicks", label: "Free kicks", kind: "count" },
];

export function formatStatValue(
  value: number | null | undefined,
  kind: PaperPickStatField["kind"],
): string {
  if (value === null || value === undefined || Number.isNaN(value)) return "-";
  if (kind === "percent") return `${value}%`;
  if (kind === "decimal") return value.toFixed(2);
  return String(value);
}
