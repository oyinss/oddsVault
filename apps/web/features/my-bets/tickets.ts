import type { PaperPick } from "@/lib/api";

// A paper ticket is how the picks would have been played: two picks of the same
// day combined into one double, so the prices multiply. Picks are paired in the
// order they were recorded. When a day leaves one pick without a partner it
// joins that day's last double as a third leg, so no pick is ever read as a
// single. A day holding a single pick joins the latest ticket before it.
export type PaperTicket = {
  key: string;
  day: string;
  legs: PaperPick[];
};

export type TicketOutcome = "won" | "lost" | "push" | "pending";

export type TicketResult = {
  outcome: TicketOutcome;
  // Product of the prices of the legs that won. A pushed or void leg counts as
  // 1.00, the standard rule for a leg that did not run.
  combinedOdds: number;
  returns: number;
};

function dayKeyFor(iso: string): string {
  const at = new Date(iso);
  if (Number.isNaN(at.getTime())) return "unknown";
  const month = `${at.getMonth() + 1}`.padStart(2, "0");
  const day = `${at.getDate()}`.padStart(2, "0");
  return `${at.getFullYear()}-${month}-${day}`;
}

export function buildPaperTickets(picks: PaperPick[]): PaperTicket[] {
  const ordered = [...picks].sort(
    (a, b) => Date.parse(a.created_at) - Date.parse(b.created_at) || a.id - b.id,
  );

  const byDay = new Map<string, PaperPick[]>();
  for (const pick of ordered) {
    const day = dayKeyFor(pick.created_at);
    const bucket = byDay.get(day);
    if (bucket) bucket.push(pick);
    else byDay.set(day, [pick]);
  }

  const tickets: PaperTicket[] = [];
  let carry: PaperPick | null = null;

  for (const [day, dayPicks] of byDay) {
    const queue: PaperPick[] = carry ? [carry, ...dayPicks] : dayPicks;
    carry = null;
    for (let i = 0; i < queue.length; i += 2) {
      const pair: PaperPick[] = queue.slice(i, i + 2);
      if (pair.length === 2) {
        tickets.push({
          key: pair.map((pick) => pick.id).join("-"),
          day,
          legs: pair,
        });
      } else {
        carry = pair[0];
      }
    }
    if (carry) {
      const latest = tickets[tickets.length - 1];
      if (latest) {
        latest.legs.push(carry);
        latest.key = `${latest.key}-${carry.id}`;
        carry = null;
      }
    }
  }

  if (carry) {
    const latest = tickets[tickets.length - 1];
    if (latest) {
      latest.legs.push(carry);
      latest.key = `${latest.key}-${carry.id}`;
    } else {
      // Only reachable when a single pick exists in the whole set.
      tickets.push({ key: `${carry.id}`, day: dayKeyFor(carry.created_at), legs: [carry] });
    }
  }

  return tickets;
}

export function resultForTicket(ticket: PaperTicket, stake: number): TicketResult {
  if (ticket.legs.some((leg) => leg.status === "lost")) {
    return { outcome: "lost", combinedOdds: 0, returns: 0 };
  }
  if (
    ticket.legs.some(
      (leg) => leg.status === "pending" || leg.status === "needs_data",
    )
  ) {
    return { outcome: "pending", combinedOdds: 0, returns: 0 };
  }

  let combinedOdds = 1;
  let anyWon = false;
  for (const leg of ticket.legs) {
    if (leg.status === "won") {
      combinedOdds *= leg.odds;
      anyWon = true;
    }
  }
  // Every leg pushed or voided: the stake comes back untouched.
  return { outcome: anyWon ? "won" : "push", combinedOdds, returns: stake * combinedOdds };
}

export type TicketTotals = {
  tickets: number;
  picks: number;
  doubles: number;
  trebles: number;
  settled: number;
  open: number;
  staked: number;
  returns: number;
  profit: number;
  roi: number | null;
  won: number;
  lost: number;
  push: number;
};

export function ticketTotals(tickets: PaperTicket[], stake: number): TicketTotals {
  const totals: TicketTotals = {
    tickets: tickets.length,
    picks: 0,
    doubles: 0,
    trebles: 0,
    settled: 0,
    open: 0,
    staked: 0,
    returns: 0,
    profit: 0,
    roi: null,
    won: 0,
    lost: 0,
    push: 0,
  };

  for (const ticket of tickets) {
    totals.picks += ticket.legs.length;
    if (ticket.legs.length === 2) totals.doubles += 1;
    if (ticket.legs.length >= 3) totals.trebles += 1;

    const result = resultForTicket(ticket, stake);
    if (result.outcome === "pending") {
      totals.open += 1;
      continue;
    }
    totals.settled += 1;
    totals.staked += stake;
    totals.returns += result.returns;
    if (result.outcome === "won") totals.won += 1;
    else if (result.outcome === "lost") totals.lost += 1;
    else totals.push += 1;
  }

  totals.profit = totals.returns - totals.staked;
  totals.roi = totals.staked > 0 ? (totals.profit / totals.staked) * 100 : null;
  return totals;
}
