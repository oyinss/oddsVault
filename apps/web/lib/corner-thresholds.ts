// How far a live corner count stands from one market line. Pure arithmetic on
// the provider's reported count: it says nothing about the model's chance and
// never substitutes for the settlement rule.
export type CornerThreshold = {
  text: string;
  title: string;
  tone: string;
};

// cornerThreshold answers both sides of one line. The over needs whole corners
// to pass the line. The under can absorb a bounded number before it loses; a
// whole line pushes at the line itself, so its cushion is one smaller than a
// half line's. Quarter lines split the stake, so they get no count rather than
// a half-truth.
//
// The hint shows the current total and the remaining winning cushion, so the
// reader can see how many more corners an under can allow and still win.
export function cornerThreshold(
  side: "over" | "under",
  line: number,
  total: number | null,
  minutesLeft: number | null = null,
): CornerThreshold | null {
  if (total === null || !Number.isFinite(line)) return null;
  if (!Number.isInteger(line * 2)) return null;
  const clock =
    minutesLeft !== null && Number.isFinite(minutesLeft) && minutesLeft >= 0
      ? `${Math.round(minutesLeft)}m`
      : "";
  const withClock = (text: string) => (clock ? `${text} · ${clock}` : text);
  const whole = Number.isInteger(line);
  if (side === "over") {
    const needed = Math.floor(line) + 1 - total;
    if (needed > 0) {
      return {
        text: withClock(`${total} +${needed} to win`),
        title: `${needed} more corner${needed === 1 ? "" : "s"} win over ${line}.${clock ? ` About ${Math.round(minutesLeft!)} minutes left.` : ""}`,
        tone: "text-turf-300",
      };
    }
    return {
      text: "line won",
      title: `The count has already passed over ${line}.`,
      tone: "text-mist-500",
    };
  }
  const lastSafe = whole ? line - 1 : Math.floor(line);
  const losesAt = whole ? line + 1 : Math.floor(line) + 1;
  const safeCornersLeft = lastSafe - total;
  if (safeCornersLeft > 0) {
    return {
      text: withClock(`${total} +${safeCornersLeft} still wins`),
      title:
        (whole
          ? `The under still wins with up to ${safeCornersLeft} more corner${safeCornersLeft === 1 ? "" : "s"} (total ${lastSafe}). A total of ${line} pushes; ${losesAt} loses.`
          : `The under still wins with up to ${safeCornersLeft} more corner${safeCornersLeft === 1 ? "" : "s"} (total ${lastSafe}); ${losesAt} loses.`) +
        (clock ? ` About ${Math.round(minutesLeft!)} minutes left.` : ""),
      tone: "text-turf-300",
    };
  }
  if (total === lastSafe) {
    return {
      text: withClock(whole ? `${total} · push at ${line}` : `${total} · wins now`),
      title:
        (whole
          ? `The under wins if the match ends now. A total of ${line} pushes; ${losesAt} loses.`
          : `The under wins if the match ends now; ${losesAt} loses.`) +
        (clock ? ` About ${Math.round(minutesLeft!)} minutes left.` : ""),
      tone: "text-turf-300",
    };
  }
  return {
    text: "line lost",
    title: `The count has already passed under ${line}.`,
    tone: "text-loss-300",
  };
}
