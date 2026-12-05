// The tested pattern. Reading the settled paper picks back (153 graded at the
// time of writing), the band that separated winners from losers was a match
// that had already shown four corners and a price under 1.45: 40 of 48 landed,
// against 9 of 18 at 1.50 and up. It is a selection guardrail, not a model:
// nothing here changes a projection, it only says whether a selection sits in
// the part of the record that has held up.
export const PATTERN_MIN_CORNERS = 4;
export const PATTERN_MAX_ODDS = 1.45;

export const PATTERN_RULE = `4+ corners already seen and a price under ${PATTERN_MAX_ODDS}`;

export function meetsPickPattern(
  totalCorners: number | null | undefined,
  odds: number | null | undefined,
): boolean {
  if (totalCorners === null || totalCorners === undefined) return false;
  if (odds === null || odds === undefined || !Number.isFinite(odds)) return false;
  return totalCorners >= PATTERN_MIN_CORNERS && odds < PATTERN_MAX_ODDS;
}
