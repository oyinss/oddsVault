import { userAuthHeader } from "@/lib/auth-token";

/**
 * Prefix the browser uses for every API read.
 *
 * The static export is served by Cloudflare Pages, whose advanced-mode worker
 * (see `public/_worker.js`) proxies `/svc/*` to the Go API. Keeping the prefix
 * same-origin means the upstream host can move without rebuilding the site and
 * no CORS exceptions are needed. During `next dev`, `next.config.ts` has no
 * proxy, so set NEXT_PUBLIC_API_BASE_URL=http://localhost:8080 in `.env.local`.
 */
export const API_BASE_URL =
  process.env.NEXT_PUBLIC_API_BASE_URL ?? "/svc";

export type ServiceHealth =
  | { reachable: true; version: string; uptimeSeconds: number }
  | { reachable: false; error: string };

export type Competition = {
  slug: string;
  name: string;
  country: string | null;
  current_season: string | null;
};

export type EventTeam = {
  id: number;
  name: string;
  slug: string;
  crest_url: string | null;
};

export type EventResult = {
  home_score: number | null;
  away_score: number | null;
  home_score_ht: number | null;
  away_score_ht: number | null;
  provider: string;
  captured_at: string | null;
};

export type LiveView = {
  status: string;
  home_score: number | null;
  away_score: number | null;
  detail: string | null;
  provider: string;
  captured_at: string;
};

export type EventOdds = {
  home: number | null;
  draw: number | null;
  away: number | null;
};

export type EventItem = {
  id: number;
  sport: string;
  sport_name: string;
  competition: string;
  competition_name: string;
  competition_country: string | null;
  season: string | null;
  start_date: string | null;
  start_time: string | null;
  start_time_local: string | null;
  status: string;
  round: string | null;
  identity_status: string;
  home: EventTeam;
  away: EventTeam;
  result: EventResult | null;
  live: LiveView | null;
  odds: EventOdds | null;
  updated_at: string;
};

export type EventList =
  | { ok: true; events: EventItem[] }
  | { ok: false; error: string };

const REQUEST_TIMEOUT_MS = 12000;

async function getJSON<T>(path: string): Promise<T> {
  // One retry, but only for a transport failure or a timeout. An HTTP error is
  // a real answer from the API and is not repeated; the board would wait
  // longer for the same result. The live board is a 200 KB payload that goes
  // through the tunnel and the Pages proxy, so a 4 second cutoff was aborting
  // loads that were merely slow, and the page reported "Failed to fetch".
  for (let attempt = 0; ; attempt += 1) {
    try {
      const res = await fetch(`${API_BASE_URL}${path}`, {
        cache: "no-store",
        signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
      });
      if (!res.ok) {
        throw new Error(`HTTP ${res.status}`);
      }
      return (await res.json()) as T;
    } catch (error) {
      const httpError =
        error instanceof Error && error.message.startsWith("HTTP ");
      if (attempt > 0 || httpError) throw error;
      await new Promise((resolve) => setTimeout(resolve, 400));
    }
  }
}

/**
 * Reads the Go API health endpoint from the server. A down API is a normal
 * state, not an exception: the foundation page reports it instead of failing.
 */
export async function getApiHealth(): Promise<ServiceHealth> {
  try {
    const body = await getJSON<{ version?: string; uptime_sec?: number }>(
      "/healthz",
    );
    return {
      reachable: true,
      version: body.version ?? "dev",
      uptimeSeconds: body.uptime_sec ?? 0,
    };
  } catch (error) {
    return {
      reachable: false,
      error: error instanceof Error ? error.message : "unreachable",
    };
  }
}

export async function getCompetitions(): Promise<Competition[]> {
  try {
    const body = await getJSON<{ competitions: Competition[] }>(
      "/api/v1/competitions",
    );
    return body.competitions;
  } catch {
    return [];
  }
}

export async function getEvents(options: {
  sport?: string;
  status?: string;
  competition?: string;
  from?: string;
  to?: string;
  sort?: string;
  limit?: number;
} = {}): Promise<EventList> {
  const params = new URLSearchParams();
  params.set("limit", String(options.limit ?? 60));
  if (options.sport) params.set("sport", options.sport);
  if (options.status) params.set("status", options.status);
  if (options.competition) params.set("competition", options.competition);
  if (options.from) params.set("from", options.from);
  if (options.to) params.set("to", options.to);
  if (options.sort) params.set("sort", options.sort);

  try {
    const body = await getJSON<{ events: EventItem[] }>(
      `/api/v1/events?${params.toString()}`,
    );
    return { ok: true, events: body.events };
  } catch (error) {
    return {
      ok: false,
      error: error instanceof Error ? error.message : "unreachable",
    };
  }
}

export type SelectionView = {
  id: number;
  selection: string;
  decimal_odds: string | null;
  bookmaker: string | null;
  price_kind: string | null;
  odds_captured_at: string | null;
  settlement_status: string | null;
  settlement_reason: string | null;
  settlement_actual: string | null;
};

export type MarketView = {
  id: number;
  type: string;
  period: string;
  line: string | null;
  selections: SelectionView[];
};

export type ProviderLink = {
  provider: string;
  provider_event_id: string;
  match_method: string | null;
  linked_at: string;
};

export type EventDetail = {
  event: EventItem;
  provider_links: ProviderLink[];
  markets: MarketView[];
};

export async function getEvent(id: string): Promise<EventDetail | null> {
  try {
    return await getJSON<EventDetail>(`/api/v1/events/${id}`);
  } catch {
    return null;
  }
}

export async function getLive(): Promise<EventList> {
  try {
    const body = await getJSON<{ events: EventItem[] }>("/api/v1/live");
    return { ok: true, events: body.events };
  } catch (error) {
    return {
      ok: false,
      error: error instanceof Error ? error.message : "unreachable",
    };
  }
}

export type BetTeam = {
  id: number;
  name: string;
  slug: string;
  crest_url: string | null;
};

export type BetLeg = {
  leg_number: number;
  competition: string | null;
  event_raw: string;
  market_raw: string | null;
  selection_raw: string | null;
  market_family: string | null;
  market_side: string | null;
  market_line: number | null;
  odds_taken: number | null;
  leg_status: string;
  identity_status: string;
  resolution_note: string | null;
  event_id: number | null;
  home_team: BetTeam | null;
  away_team: BetTeam | null;
};

export type PersonalBet = {
  id: number;
  external_id: string;
  bookmaker: string;
  currency: string;
  placed_at: string | null;
  placed_at_raw: string | null;
  bet_type: string | null;
  stake: number | null;
  combined_odds: number | null;
  potential_return: number | null;
  status: string;
  actual_return: number | null;
  profit_loss: number | null;
  source: string;
  placed_by: string | null;
  imported_at?: string | null;
  legs: BetLeg[];
};

export type BetSummary = {
  bets: number;
  staked: number;
  returned: number;
  profit_loss: number;
  won: number;
  lost: number;
  pending: number;
};

// The journal is behind the account login, so the request carries the user's
// bearer token. A 401 means "you are not signed in", which the page shows as
// a sign-in card rather than a generic error.
export async function getMyBets(): Promise<
  | { ok: true; summary: BetSummary; bets: PersonalBet[] }
  | { ok: false; error: string; needsSignIn?: boolean }
> {
  try {
    const res = await fetch(`${API_BASE_URL}/api/v1/my-bets`, {
      cache: "no-store",
      headers: userAuthHeader(),
      signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
    });
    if (res.status === 401) {
      return {
        ok: false,
        error: "Sign in to read the journal.",
        needsSignIn: true,
      };
    }
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const body = (await res.json()) as { summary: BetSummary; bets: PersonalBet[] };
    return { ok: true, summary: body.summary, bets: body.bets };
  } catch (error) {
    return {
      ok: false,
      error: error instanceof Error ? error.message : "unreachable",
    };
  }
}

export type MovementPoint = { at: string; odds: number };

export type MovementSelection = {
  selection: string;
  opening: number;
  current: number;
  high: number;
  low: number;
  samples: number;
  first_at: string;
  last_at: string;
  series: MovementPoint[];
};

export type MovementMarket = {
  type: string;
  line: number | null;
  selections: MovementSelection[];
};

export async function getEventMovement(
  id: string,
): Promise<MovementMarket[]> {
  try {
    const body = await getJSON<{ markets: MovementMarket[] }>(
      `/api/v1/events/${id}/movement`,
    );
    return body.markets;
  } catch {
    return [];
  }
}

export type BookmakerRef = { slug: string; name: string };

export type BookmakerPrice = {
  bookmaker: string;
  bookmaker_name: string;
  odds: number;
  price_kind: string;
  captured_at: string;
};

export type PricedSelection = { selection: string; prices: BookmakerPrice[] };

export type PricedMarket = {
  type: string;
  line: number | null;
  selections: PricedSelection[];
};

export type EventPrices = {
  bookmakers: BookmakerRef[];
  markets: PricedMarket[];
};

export async function getEventPrices(id: string): Promise<EventPrices | null> {
  try {
    return await getJSON<EventPrices>(`/api/v1/events/${id}/prices`);
  } catch {
    return null;
  }
}

export type SnapshotRow = {
  captured_at: string;
  decimal_odds: number;
  price_kind: string;
  bookmaker: string;
  bookmaker_name: string;
  event_id: number;
  competition: string;
  competition_name: string;
  competition_country: string | null;
  home: string;
  away: string;
  start_date: string | null;
  market: string;
  line: number | null;
  selection: string;
  settlement_status: string | null;
};

export async function getSnapshots(params: {
  kind?: string;
  market?: string;
  bookmaker?: string;
  limit?: number;
}): Promise<SnapshotRow[]> {
  const query = new URLSearchParams();
  if (params.kind) query.set("kind", params.kind);
  if (params.market) query.set("market", params.market);
  if (params.bookmaker) query.set("bookmaker", params.bookmaker);
  query.set("limit", String(params.limit ?? 120));
  try {
    const body = await getJSON<{ snapshots: SnapshotRow[] }>(
      `/api/v1/snapshots?${query.toString()}`,
    );
    return body.snapshots;
  } catch {
    return [];
  }
}

export type BetInsights = {
  min_sample: number;
  overall: {
    bets: number;
    staked: number;
    returned: number;
    profit_loss: number;
    roi: number;
    settled_legs: number;
    verified_legs: number;
    disagreements: number;
  };
  lines: Array<{
    family: string;
    side: string;
    line: number | null;
    legs: number;
    won: number;
    lost: number;
    rate: number;
    verified: number;
    disagreements: number;
  }>;
  competitions: Array<{
    label: string;
    legs: number;
    won: number;
    lost: number;
    rate: number;
    verified: number;
  }>;
  odds_buckets: Array<{
    low: number;
    high: number | null;
    legs: number;
    won: number;
    lost: number;
    rate: number;
  }>;
  stakes: Array<{
    label: string;
    bets: number;
    staked: number;
    returned: number;
    profit_loss: number;
  }>;
  factors?: Array<{
    group: string;
    note: string;
    rows: Array<{
      label: string;
      bets: number;
      staked: number;
      returned: number;
      profit_loss: number;
      won: number;
      lost: number;
      roi: number;
    }>;
  }>;
  fixtures?: Array<{
    label: string;
    legs: number;
    won: number;
    lost: number;
    rate: number;
    verified: number;
  }>;
  corner_calibration?: Array<{
    bucket: string;
    samples: number;
    bias: number;
    mae: number;
  }>;
  bet_timing?: Array<{
    bucket: string;
    legs: number;
    won: number;
    lost: number;
    rate: number;
    avg_minutes_left: number;
  }>;
  bettors?: Array<{
    label: string;
    bets: number;
    staked: number;
    returned: number;
    profit_loss: number;
    won: number;
    lost: number;
    roi: number;
  }>;
  disagreements: Array<{
    leg_id: number;
    event_raw: string;
    side: string;
    line: number | null;
    provider_status: string;
    verified_status: string;
    note: string;
    event_id: number | null;
  }>;
};

export async function getBetInsights(
  minSample: number,
): Promise<BetInsights | null> {
  try {
    const res = await fetch(
      `${API_BASE_URL}/api/v1/my-bets/insights?min_sample=${minSample}`,
      { cache: "no-store", headers: userAuthHeader() },
    );
    if (!res.ok) return null;
    return (await res.json()) as BetInsights;
  } catch {
    return null;
  }
}

export type HomeSummary = {
  sport: string;
  date: string;
  live: number;
  today: number;
  today_scheduled: number;
  today_finished: number;
  upcoming: number;
  competitions: number;
};

export async function getHomeSummary(
  sport: string,
  date: string,
): Promise<HomeSummary | null> {
  try {
    return await getJSON<HomeSummary>(
      `/api/v1/home/summary?sport=${encodeURIComponent(sport)}&date=${encodeURIComponent(date)}`,
    );
  } catch {
    return null;
  }
}

export type LiveCornerMatch = {
  corner_odds?: {
    bookmaker: string;
    captured_at: string | null;
    status: "available" | "unavailable" | "suspended" | "needs_data";
    freshness: "fresh" | "stale" | "unknown";
    quotes: Array<{ line: number; side: "over" | "under"; decimal_odds: number | null; status: "available" | "unavailable" | "suspended" }>;
  } | null;
  event_id: number;
  event_status: string;
  competition_id: number;
  competition: string;
  competition_slug: string;
  competition_country: string | null;
  competition_logo: string | null;
  kickoff: string;
  home: { id: number; name: string; crest_url: string | null };
  away: { id: number; name: string; crest_url: string | null };
  home_score: number | null;
  away_score: number | null;
  // 1X2 live prices from the 1xBet feed; the shorter home/away price is the
  // market's favourite.
  home_odds: number | null;
  draw_odds: number | null;
  away_odds: number | null;
  clock: string;
  minute: number | null;
  home_corners: number | null;
  away_corners: number | null;
  total_corners: number | null;
  projected_total: number | null;
  projection_low: number | null;
  projection_high: number | null;
  rec_over_line: number | null;
  rec_under_line: number | null;
  line_gap: number | null;
  model_risk: boolean;
  model_risk_reason?: string;
  corners_per_minute: number | null;
  early_pace: boolean;
  remaining_minutes: number | null;
  needed: number | null;
  needed_per_minute: number | null;
  captured_at: string | null;
  pace: "above" | "below" | "on_pace" | "unknown";
  pace_line: number | null;
  prior_total: number | null;
  prior_source?: "team_form" | "neutral";
  paper_picks?: Array<{
    id: number;
    side: "over" | "under";
    line: number;
    odds: number;
    provider: string;
    provider_slug: string;
  }> | null;
  bet_history?: {
    legs: number;
    won: number;
    lost: number;
    void: number;
    open: number;
    unsettled: number;
    over_won: number;
    over_lost: number;
    under_won: number;
    under_lost: number;
    league: boolean;
    teams: boolean;
    recent?: Array<{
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
  } | null;
  home_form?: BoardTeamForm | null;
  away_form?: BoardTeamForm | null;
  first_half_corners?: number | null;
  second_half_corners?: number | null;
  // Chance the match finishes above each half line, from the projection's
  // Poisson assumption. Compare with the price before playing anything.
  model_over?: Record<string, number>;
  // The bookmaker's own identifiers, present when the fixture is matched to
  // 1xBet, used to open the same match on their site.
  onexbet_league_id?: number | null;
  onexbet_event_id?: string | null;
};

// BestPick is the board's strongest priced line by model probability. The
// sample size travels with the percentage so a thin read is never hidden.
export type BestPick = {
  event_id: number;
  competition: string;
  home: string;
  away: string;
  kickoff: string;
  side: "over" | "under";
  line: number;
  odds: number;
  model_probability: number;
  form_sample: number;
  prior_source: string;
  minute: number | null;
  total_corners: number | null;
  price_captured_at: string | null;
  freshness: string;
  model_risk: boolean;
};

export type LiveCorners = {
  generated_at: string;
  line: number;
  sort: string;
  count: number;
  matches: LiveCornerMatch[];
  best_picks?: BestPick[];
};

export type CornerFormMatch = {
  event_id: number;
  date: string;
  opponent: string;
  home: boolean;
  corners_for: number;
  corners_against: number;
  total_corners: number;
  // Only known for matches we tracked live, because they come from snapshots.
  first_half_corners?: number | null;
  second_half_corners?: number | null;
};

export type CornerTeamForm = {
  team: { id: number; name: string; slug: string; crest_url: string | null };
  matches: CornerFormMatch[];
  sample: number;
  avg_for: number;
  avg_against: number;
  avg_total: number;
  over_rates: Record<string, number>;
};

// The board ships the same last-five shape as the detail page but without the
// team identity block, because the card already knows which team it is.
export type BoardTeamForm = {
  matches: CornerFormMatch[];
  sample: number;
  avg_for: number;
  avg_against: number;
  avg_total: number;
  over_rates: Record<string, number>;
};

export type CornerMetrics = {
  event_id: number;
  competition: string;
  clock: string;
  minute: number | null;
  home_score: number | null;
  away_score: number | null;
  home_corners: number | null;
  away_corners: number | null;
  total_corners: number | null;
  projected_total: number | null;
  projection_low: number | null;
  projection_high: number | null;
  rec_over_line: number | null;
  rec_under_line: number | null;
  line_gap: number | null;
  model_risk: boolean;
  model_risk_reason?: string;
  corners_per_minute: number | null;
  early_pace: boolean;
  remaining_minutes: number | null;
  needed: number | null;
  needed_per_minute: number | null;
  captured_at: string | null;
  pace: "above" | "below" | "on_pace" | "unknown";
  pace_line: number | null;
  prior_total: number | null;
  prior_source?: "team_form" | "neutral";
  paper_picks?: Array<{
    side: "over" | "under";
    line: number;
    odds: number;
    provider: string;
  }> | null;
  bet_history?: {
    legs: number;
    won: number;
    lost: number;
    void: number;
    open: number;
    unsettled: number;
    over_won: number;
    over_lost: number;
    under_won: number;
    under_lost: number;
    league: boolean;
    teams: boolean;
  } | null;
};

export type CornerBetSide = {
  legs: number;
  won: number;
  lost: number;
  void: number;
  pending: number;
  unknown: number;
};

export type CornerBetMoney = {
  bets: number;
  stake: number;
  profit_loss: number;
};

export type CornerBetLeg = {
  side: "over" | "under";
  line: number | null;
  odds: number | null;
  status: string;
  date: string | null;
  home?: string;
  away?: string;
};

export type CornerBetRecord = {
  over: CornerBetSide;
  under: CornerBetSide;
  single_bet: CornerBetMoney;
  recent: CornerBetLeg[];
};

export type CornerBetHistory = {
  competition: CornerBetRecord | null;
  home: CornerBetRecord | null;
  away: CornerBetRecord | null;
  journal: { corner_legs: number; linked_legs: number; league_legs: number };
  note: string;
};

export type MatchShapeGoal = {
  minute: number;
  home: boolean;
  player: string;
  own_goal: boolean;
};

export type MatchShapeTeam = {
  shots: number | null;
  shots_on_target: number | null;
  big_chances: number | null;
  passes: number | null;
  xg: number | null;
  possession: number | null;
};

export type MatchShape = {
  goals: MatchShapeGoal[];
  home: MatchShapeTeam;
  away: MatchShapeTeam;
  favourite: string | null;
  favourite_odds: number | null;
  state_at_60: string | null;
  home_score: number | null;
  away_score: number | null;
};

export type CornerContext = {
  event: EventDetail["event"];
  line: number;
  metrics: CornerMetrics | null;
  home_form: CornerTeamForm;
  away_form: CornerTeamForm;
  points: Array<{ minute: number | null; total_corners: number; captured_at: string }>;
  bet_history?: CornerBetHistory | null;
  shape?: MatchShape | null;
  coverage_note: string;
};

export async function getCornerContext(
  id: string,
  line: number,
): Promise<CornerContext | null> {
  try {
    return await getJSON<CornerContext>(
      `/api/v1/events/${id}/corner-context?line=${line}`,
    );
  } catch {
    return null;
  }
}

// The same card payload the board renders, for one live fixture. The detail
// page uses it so the snapshot above the extra sections is the board's view,
// not a second implementation of it.
export async function getLiveCornerMatch(
  id: string | number,
  line: number,
): Promise<LiveCornerMatch | null> {
  try {
    const body = await getJSON<{ match: LiveCornerMatch }>(
      `/api/v1/corners/live/${id}?line=${line}`,
    );
    return body.match ?? null;
  } catch {
    return null;
  }
}

export type CornerSort =
  | "remaining"
  | "remaining_asc"
  | "kickoff"
  | "projection"
  | "pace"
  | "corners"
  | "competition"
  | "played"
  | "played_league"
  | "played_teams";

export async function getLiveCorners(
  line: number,
  sort: string = "remaining",
  followed: number[] = [],
): Promise<LiveCorners> {
  // Errors propagate on purpose: a swallowed failure looks like an empty board
  // and would replace the cached copy the page falls back to. Followed ids keep
  // finished fixtures on the board; they are capped server-side.
  const params = new URLSearchParams({ line: String(line), sort });
  if (followed.length > 0) params.set("followed", followed.join(","));
  return getJSON<LiveCorners>(`/api/v1/corners/live?${params.toString()}`);
}

export type SearchResult = {
  query: string;
  count: number;
  events: EventItem[];
};

export async function searchEvents(query: string): Promise<SearchResult | null> {
  try {
    return await getJSON<SearchResult>(
      `/api/v1/search?q=${encodeURIComponent(query)}&limit=30`,
    );
  } catch {
    return null;
  }
}

export type BoardPrice = {
  bookmaker: string;
  bookmaker_name: string;
  odds: number;
  price_kind: string;
  captured_at: string;
};

export type BoardSelection = {
  selection: string;
  best: BoardPrice | null;
  opening: BoardPrice | null;
  movement: number | null;
  prices: BoardPrice[];
};

export type BoardLine = {
  line: number | null;
  selections: BoardSelection[];
};

export type BoardEvent = {
  event_id: number;
  sport: string;
  competition: string;
  competition_slug: string;
  competition_country: string | null;
  home: { id: number; name: string; crest_url: string | null };
  away: { id: number; name: string; crest_url: string | null };
  kickoff: string;
  status: string;
  lines: BoardLine[];
  last_captured_at: string | null;
};

export type OddsBoard = {
  sport: string;
  market: string;
  generated_at: string;
  count: number;
  events: BoardEvent[];
};

export async function getOddsBoard(params: {
  sport: string;
  market?: string;
  competition?: string;
  limit?: number;
}): Promise<OddsBoard | null> {
  const query = new URLSearchParams({ sport: params.sport });
  if (params.market) query.set("market", params.market);
  if (params.competition) query.set("competition", params.competition);
  if (params.limit) query.set("limit", String(params.limit));
  try {
    return await getJSON<OddsBoard>(`/api/v1/odds/board?${query.toString()}`);
  } catch {
    return null;
  }
}

export type ModelPick = {
  id: number;
  run_id: number;
  event_id: number;
  sport: string;
  competition: string;
  home_name: string;
  away_name: string;
  kickoff: string;
  market_type: string;
  selection: string;
  odds: number;
  status: "pending" | "won" | "lost" | "void" | "partial" | "unknown";
  locked_at: string;
  samples: number;
  hit_rate: number;
  implied: number;
  edge: number;
  strategy_slug: string;
  strategy_version: number;
  data_cutoff_at: string;
};

export type ModelPicks = {
  picks: ModelPick[];
  data_cutoff_at: string | null;
  run_id: number | null;
  strategy: string;
  count: number;
};

export async function getModelPicks(): Promise<ModelPicks | null> {
  try {
    return await getJSON<ModelPicks>("/api/v1/model-picks");
  } catch {
    return null;
  }
}

export type AdminHealth = {
  corner_odds?: Array<{
    provider_event_id: string;
    event_id: number | null;
    home: string;
    away: string;
    captured_at: string;
    status: string;
    unmapped: number;
    offers: number;
  }>;
  generated_at: string;
  database: { reachable: boolean; latency_ms: number };
  counts: {
    events: number;
    events_today: number;
    results: number;
    odds_snapshots: number;
    odds_last_hour: number;
    live_states: number;
    personal_bets: number;
  };
  import_runs: Array<{
    provider: string;
    job_type: string;
    status: string;
    started_at: string;
    finished_at: string | null;
    records_received: number;
    records_inserted: number;
    records_updated: number;
    records_skipped: number;
    error_message: string | null;
  }>;
  feeds: Array<{
    provider: string;
    job_type: string;
    last_success: string;
    age_seconds: number;
  }>;
  collectors: Array<{
    bookmaker: string;
    source_kind: string;
    status: string;
    completed_at: string | null;
    offer_count: number;
    age_seconds: number | null;
  }>;
  unmatched: { bookmaker_events: number; events: number; bet_legs: number };
};

export async function getAdminHealth(): Promise<AdminHealth | null> {
  try {
    const res = await fetch(`${API_BASE_URL}/api/v1/admin/health`, {
      cache: "no-store",
      headers: userAuthHeader(),
    });
    if (!res.ok) return null;
    return (await res.json()) as AdminHealth;
  } catch {
    return null;
  }
}

export type SourceCoverage = {
  name: string;
  role: "primary" | "secondary" | "historical" | "candidate" | string;
  access: string;
  permitted: boolean;
  integrated: boolean;
  fields: string;
  competitions: string;
  notes: string;
  last_success: string | null;
  fixtures_matched: number;
  verified_full_time_corners: number;
  verified_first_half_corners: number;
  verified_second_half_corners: number;
  conflicts: number;
  rate_limit_failures: number;
  recovered_picks: number;
};

export async function getAdminSources(): Promise<SourceCoverage[] | null> {
  try {
    const res = await fetch(`${API_BASE_URL}/api/v1/admin/sources`, {
      cache: "no-store",
      headers: userAuthHeader(),
    });
    if (!res.ok) return null;
    const body = (await res.json()) as { sources?: SourceCoverage[] };
    return body.sources ?? [];
  } catch {
    return null;
  }
}

export type SimilarStateMatch = {
  pick_id: number;
  event_id: number;
  competition: string;
  home: string;
  away: string;
  captured_at: string;
  minute: number | null;
  score: string | null;
  home_corners: number | null;
  away_corners: number | null;
  total_corners: number | null;
  side: "over" | "under";
  line: number;
  projection: number | null;
  model_probability: number | null;
  halftime_score: string | null;
  first_half_total_corners: number | null;
  second_half_total_corners: number | null;
  full_time_score: string | null;
  full_time_total_corners: number | null;
  result: string;
  similarity: number;
};

export type SimilarStateMetrics = {
  sample_size: number;
  settled_sample_size: number;
  outcome_sample_size: number;
  hits: number;
  misses: number;
  pushes: number;
  voids: number;
  needs_data: number;
  pending: number;
  hit_rate: number | null;
  average_final_corners: number | null;
  median_final_corners: number | null;
  average_second_half_corners: number | null;
  median_second_half_corners: number | null;
  average_remaining_corners: number | null;
  median_remaining_corners: number | null;
  p25_remaining_corners: number | null;
  p75_remaining_corners: number | null;
  over_rate_at_selected_line: number | null;
  under_rate_at_selected_line: number | null;
  push_rate_at_selected_line: number | null;
  average_model_probability: number | null;
  average_bookmaker_implied: number | null;
  historical_minus_model: number | null;
  historical_minus_implied: number | null;
};

export type SimilarStateResponse = {
  query_state: {
    event_id?: number;
    competition_id?: number;
    captured_at: string;
    minute: number | null;
    total_corners: number | null;
    home_score: number | null;
    away_score: number | null;
    score_state: string;
    line: number;
    side: "over" | "under";
    projection: number | null;
    model_probability: number | null;
    bookmaker_implied_probability: number | null;
  };
  profile: {
    name: string;
    version: string;
    description: string;
    features: Array<{
      key: string;
      method: string;
      tolerance: number;
      weight: number;
      required: boolean;
    }>;
  };
  sample_size: number;
  settled_sample_size: number;
  sample_quality: "insufficient" | "very_low" | "low" | "moderate" | "stronger";
  metrics: SimilarStateMetrics;
  diagnostics: {
    candidates: number;
    excluded_missing_required: number;
    excluded_out_of_tolerance: number;
    deduped_from: number;
    dedupe: string;
    cutoff: string;
    leakage_guard: boolean;
    same_model_version: boolean;
  };
  matches: SimilarStateMatch[];
  pagination: { limit: number; offset: number; total: number };
};

export async function getSimilarStates(
  params: Record<string, string | number | undefined>,
): Promise<SimilarStateResponse> {
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== "") search.set(key, String(value));
  }
  const res = await fetch(`${API_BASE_URL}/api/v1/admin/similar-states?${search}`, {
    cache: "no-store",
    headers: userAuthHeader(),
  });
  if (!res.ok) {
    const detail = await res.text().catch(() => "");
    let message = `HTTP ${res.status}`;
    try {
      const parsed = JSON.parse(detail) as { error?: { message?: string } };
      if (parsed.error?.message) message = parsed.error.message;
    } catch {
      if (detail) message = detail.slice(0, 160);
    }
    throw new Error(message);
  }
  return (await res.json()) as SimilarStateResponse;
}

export type ReconciliationRow = {
  pick_id: number;
  event_id: number;
  home: string;
  away: string;
  competition: string;
  kickoff: string;
  status: string;
  reason_code: string | null;
  detail: string | null;
  attempts: number;
  last_attempt_at: string | null;
  next_attempt_at: string | null;
  data_source: string | null;
};

export async function getCornerReconciliation(params: {
  reason_code?: string;
  provider?: string;
  competition?: string;
  fixture?: number;
  pick?: number;
  limit?: number;
}): Promise<{ counts: Record<string, number>; rows: ReconciliationRow[] }> {
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== "" && value !== 0) {
      search.set(key, String(value));
    }
  }
  const res = await fetch(
    `${API_BASE_URL}/api/v1/admin/corner-reconciliation?${search}`,
    { cache: "no-store", headers: userAuthHeader() },
  );
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return (await res.json()) as {
    counts: Record<string, number>;
    rows: ReconciliationRow[];
  };
}

export async function retryCornerReconciliation(eventId: number): Promise<{
  reason_code: string;
  detail: string;
}> {
  const res = await fetch(
    `${API_BASE_URL}/api/v1/admin/corner-reconciliation/${eventId}/retry`,
    { method: "POST", headers: userAuthHeader() },
  );
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return (await res.json()) as { reason_code: string; detail: string };
}

export type CalibrationBucket = {
  bucket: string;
  predictions: number;
  wins: number;
  losses: number;
  pushes: number;
  hit_rate: number | null;
  average_predicted: number | null;
  calibration_difference: number | null;
};

export type CalibrationSegment = { key: string; buckets: CalibrationBucket[] };

// Admin-only, signed-in read: a bucket is only shown when it has predictions.
export async function getCalibration(groupBy = ""): Promise<{
  buckets: CalibrationBucket[];
  segments: CalibrationSegment[];
}> {
  const search = groupBy ? `?group_by=${encodeURIComponent(groupBy)}` : "";
  const res = await fetch(`${API_BASE_URL}/api/v1/admin/calibration${search}`, {
    cache: "no-store",
    headers: userAuthHeader(),
  });
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  const body = (await res.json()) as {
    buckets: CalibrationBucket[];
    segments?: CalibrationSegment[];
  };
  return { buckets: body.buckets, segments: body.segments ?? [] };
}

export function formatAgeSeconds(seconds: number | null): string {
  if (seconds === null) return "never";
  if (seconds < 60) return `${seconds}s ago`;
  const minutes = Math.round(seconds / 60);
  if (minutes < 60) return `${minutes}m ago`;
  const hours = Math.round(minutes / 60);
  if (hours < 48) return `${hours}h ago`;
  return `${Math.round(hours / 24)}d ago`;
}

export type OddsBucket = {
  low: number;
  high: number;
  samples: number;
  hits: number;
  misses: number;
  excluded: number;
  hit_rate: number;
  avg_odds: number;
};

export type OddsRanges = {
  market: string;
  line: number | null;
  bucket: number;
  settled: number;
  excluded: number;
  total: OddsBucket;
  buckets: OddsBucket[];
};

export async function getOddsRanges(
  market: string,
  line: number | undefined,
  bucket: number,
): Promise<OddsRanges | null> {
  const params = new URLSearchParams({ market, bucket: String(bucket) });
  if (line !== undefined) params.set("line", String(line));
  try {
    return await getJSON<OddsRanges>(
      `/api/v1/analytics/odds-ranges?${params.toString()}`,
    );
  } catch {
    return null;
  }
}

/** Same-origin flag URL for an ISO2 country code. */
export function flagUrl(iso: string | null | undefined): string | null {
  if (!iso || iso.length !== 2) return null;
  return absoluteAsset(`/api/v1/flags/${iso.toLowerCase()}`);
}

export function formatMoney(value: number | null, currency = "NGN"): string {
  if (value === null || Number.isNaN(value)) return "-";
  return `${currency} ${value.toLocaleString("en-NG", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  })}`;
}

/** Absolute URL for an API-served asset path (crest proxy, etc.). */
export function absoluteAsset(path: string | null): string | null {
  if (!path) return null;
  return path.startsWith("http") ? path : `${API_BASE_URL}${path}`;
}

export function formatUptime(seconds: number): string {
  if (seconds < 60) return `${seconds}s`;
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes}m`;
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  return rest === 0 ? `${hours}h` : `${hours}h ${rest}m`;
}

/** Short age label for a capture timestamp, e.g. "captured 3m ago". */
export function formatAge(iso: string | null): string {
  if (!iso) return "unknown capture time";
  const then = Date.parse(iso);
  if (Number.isNaN(then)) return "unknown capture time";
  const seconds = Math.max(0, Math.round((Date.now() - then) / 1000));
  if (seconds < 60) return `captured ${seconds}s ago`;
  const minutes = Math.round(seconds / 60);
  if (minutes < 60) return `captured ${minutes}m ago`;
  const hours = Math.round(minutes / 60);
  if (hours < 24) return `captured ${hours}h ago`;
  const days = Math.round(hours / 24);
  return `captured ${days}d ago`;
}

/** A full timestamp, for values that are not plain match dates. */
export function formatMoment(iso: string | null): string {
  if (!iso) return "unknown";
  const parsed = new Date(iso);
  if (Number.isNaN(parsed.valueOf())) return iso;
  return parsed.toLocaleDateString("en-GB", {
    day: "numeric",
    month: "short",
    year: "numeric",
    timeZone: "UTC",
  });
}

export function formatDate(iso: string | null): string {
  if (!iso) return "date unknown";
  const parsed = new Date(`${iso}T00:00:00Z`);
  if (Number.isNaN(parsed.valueOf())) return iso;
  return parsed.toLocaleDateString("en-GB", {
    weekday: "short",
    day: "numeric",
    month: "short",
    timeZone: "UTC",
  });
}

/** Today's date in the app's timezone, as YYYY-MM-DD. */
export function todayInLagos(): string {
  return new Intl.DateTimeFormat("en-CA", {
    timeZone: "Africa/Lagos",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(new Date());
}

export type Kickoff = {
  date: string;
  time: string;
  /** Viewer-timezone abbreviation, e.g. "GMT+1"; null when unavailable. */
  zone: string | null;
  /** Competition-local time when the provider publishes one. */
  venueTime: string | null;
  /** Explanation for a tooltip: never present a converted time as the venue's. */
  title: string;
};

/**
 * Kickoff in the viewer's timezone when the provider publishes a UTC instant.
 * Falls back to the competition-local clock (labelled as such) when it does
 * not, rather than guessing a timezone.
 */
export function kickoff(event: {
  start_date: string | null;
  start_time: string | null;
  start_time_local: string | null;
}): Kickoff {
  if (event.start_time) {
    const instant = new Date(event.start_time);
    if (!Number.isNaN(instant.valueOf())) {
      const zone =
        new Intl.DateTimeFormat("en-GB", { timeZoneName: "short" })
          .formatToParts(instant)
          .find((part) => part.type === "timeZoneName")?.value ?? null;

      return {
        date: instant.toLocaleDateString("en-GB", {
          weekday: "short",
          day: "numeric",
          month: "short",
        }),
        time: instant.toLocaleTimeString("en-GB", {
          hour: "2-digit",
          minute: "2-digit",
          hour12: false,
        }),
        zone,
        venueTime: event.start_time_local,
        title: `Kickoff in your timezone${zone ? ` (${zone})` : ""}.${
          event.start_time_local
            ? ` Competition-local: ${event.start_time_local}.`
            : ""
        }`,
      };
    }
  }

  return {
    date: formatDate(event.start_date),
    time: event.start_time_local ?? "time unknown",
    zone: null,
    venueTime: null,
    title: event.start_time_local
      ? "Competition-local kickoff; the provider did not publish a UTC time."
      : "Kickoff time unknown.",
  };
}

// One row of the match-statistics panel a person read when making the pick.
// Either side may be missing; the pair is never summed or inferred.
export type PaperPickStatPair = {
  home: number | null;
  away: number | null;
};
export type PaperPickStatsValues = Record<string, PaperPickStatPair>;

export type PaperPick = {
  id: number;
  event_id: number;
  competition: string;
  home: string;
  away: string;
  provider: string;
  provider_slug: string;
  home_team_id: number;
  away_team_id: number;
  event_status: string;
  kickoff: string | null;
  side: "over" | "under";
  line: number;
  odds: number;
  minute: number | null;
  home_score_at_save: number | null;
  away_score_at_save: number | null;
  total_corners: number | null;
  home_corners: number | null;
  away_corners: number | null;
  pace_per_minute: number | null;
  projected_total: number | null;
  projection_low: number | null;
  projection_high: number | null;
  rec_over_line: number | null;
  rec_under_line: number | null;
  needed: number | null;
  needed_per_minute: number | null;
  model_risk: boolean;
  early_pace: boolean;
  event_status_at_save: string;
  status: "pending" | "needs_data" | "won" | "lost" | "push" | "void";
  final_total: number | null;
  final_home_corners: number | null;
  final_away_corners: number | null;
  model_over: number | null;
  model_under: number | null;
  // The match-statistics panel read when the pick was made. Optional, and
  // stored beside the frozen board context, never merged into it.
  outcome: {
    verification_status: string;
    reason_code: string | null;
    halftime_home_score: number | null;
    halftime_away_score: number | null;
    full_time_home_score: number | null;
    full_time_away_score: number | null;
    first_half_home_corners: number | null;
    first_half_away_corners: number | null;
    second_half_home_corners: number | null;
    second_half_away_corners: number | null;
    full_time_home_corners: number | null;
    full_time_away_corners: number | null;
    first_half_corner_source: string | null;
    second_half_corner_source: string | null;
  } | null;
  match_period: string | null;
  first_half_corners_so_far: number | null;
  second_half_corners_so_far: number | null;
  selected_model_probability: number | null;
  bookmaker_implied_probability: number | null;
  // Frozen at the moment of the pick: the 1X2 prices and the two strength
  // reads the board was showing. Later prices or form runs cannot rewrite them.
  home_odds_at_pick: number | null;
  draw_odds_at_pick: number | null;
  away_odds_at_pick: number | null;
  market_favourite: "home" | "away" | null;
  form_stronger: "home" | "away" | null;
  stats: PaperPickStatsValues | null;
  stats_captured_at: string | null;
  stats_source: string | null;
  stats_minute: number | null;
  settlement_rule: string | null;
  settlement_reason_code: string | null;
  settlement_detail: string | null;
  training_eligible?: boolean;
  created_at: string;
  settled_at: string | null;
  data_cutoff_at: string;
  recovered_at?: string | null;
  current?: {
    live: boolean;
    status: string;
    home_score: number | null;
    away_score: number | null;
    minute: number | null;
    home_corners: number | null;
    away_corners: number | null;
    total_corners: number | null;
    pace_per_minute: number | null;
    projected_total: number | null;
    projection_low: number | null;
    projection_high: number | null;
    remaining_minutes: number | null;
    to_line: number | null;
    needed_per_minute: number | null;
    captured_at: string | null;
  } | null;
};

export type PaperPicks = {
  count: number;
  summary: Record<
    "pending" | "needs_data" | "won" | "lost" | "push" | "void",
    number
  >;
  picks: PaperPick[];
};

export type PaperSlipStatus =
  | "pending"
  | "needs_data"
  | "won"
  | "lost"
  | "push"
  | "void";

export type PaperSlipLeg = {
  id: number;
  slip_id?: number;
  leg_number: number;
  event_id: number | null;
  home_team_id?: number;
  away_team_id?: number;
  competition: string;
  home: string;
  away: string;
  home_crest_url: string | null;
  away_crest_url: string | null;
  event_status: string | null;
  home_score: number | null;
  away_score: number | null;
  side: "over" | "under";
  line: number;
  odds: number;
  provider: string;
  provider_slug: string;
  price_captured_at: string | null;
  minute: number | null;
  total_corners: number | null;
  model_probability: number | null;
  form_sample: number;
  prior_source: string;
  status: PaperSlipStatus;
  final_total: number | null;
  settlement_reason_code: string | null;
  settlement_detail: string | null;
  kickoff: string | null;
};

export type PaperSlip = {
  id: number;
  created_at: string;
  data_cutoff_at: string;
  leg_count: number;
  combined_odds: number;
  status: PaperSlipStatus;
  settled_at: string | null;
  settlement_reason_code: string | null;
  settlement_detail: string | null;
  source: string;
  legs: PaperSlipLeg[];
};

export type PaperSlips = {
  count: number;
  summary: Record<PaperSlipStatus, number>;
  slips: PaperSlip[];
};

// A slip only names the fixture and the line. The API freezes the price, model
// probability and observed corners itself, so the browser cannot invent them.
export async function createPaperSlip(
  legs: Array<{ event_id: number; side: "over" | "under"; line: number }>,
): Promise<PaperSlip> {
  const res = await fetch(`${API_BASE_URL}/api/v1/paper-slips`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ legs }),
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  });
  if (!res.ok) {
    const detail = await res.text().catch(() => "");
    throw new Error(detail.slice(0, 160) || `HTTP ${res.status}`);
  }
  return (await res.json()) as PaperSlip;
}

export async function getPaperSlips(
  limit = 200,
  status?: string,
  offset = 0,
  from?: string,
  to?: string,
): Promise<PaperSlips> {
  const qs = new URLSearchParams({ limit: String(limit) });
  if (status) qs.set("status", status);
  if (offset > 0) qs.set("offset", String(offset));
  if (from) qs.set("from", from);
  if (to) qs.set("to", to);
  return getJSON<PaperSlips>(`/api/v1/paper-slips?${qs.toString()}`);
}

export async function getPaperLegsPage(
  limit = 200,
  status?: string,
  offset = 0,
): Promise<{ legs: PaperSlipLeg[]; total: number }> {
  const qs = new URLSearchParams({ limit: String(limit) });
  if (status) qs.set("status", status);
  if (offset > 0) qs.set("offset", String(offset));
  const body = await getJSON<{ legs: PaperSlipLeg[]; total?: number }>(
    `/api/v1/paper-slips/legs?${qs.toString()}`,
  );
  return { legs: body.legs ?? [], total: body.total ?? body.legs?.length ?? 0 };
}

export async function getPaperLegs(
  limit = 200,
  status?: string,
  offset = 0,
): Promise<PaperSlipLeg[]> {
  return (await getPaperLegsPage(limit, status, offset)).legs;
}

export type SlipWeek = { Monday: string; Count: number };

export async function getPaperSlipWeeks(): Promise<SlipWeek[]> {
  const body = await getJSON<{ weeks: Array<{ Monday: string; Count: number }> }>(
    "/api/v1/paper-slips/weeks",
  );
  return body.weeks ?? [];
}

// Only an unsettled slip can be removed; a settled one keeps its audit trail.
export async function deletePaperSlip(id: number): Promise<void> {
  const res = await fetch(`${API_BASE_URL}/api/v1/paper-slips/${id}`, {
    method: "DELETE",
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  });
  if (!res.ok) {
    const detail = await res.text().catch(() => "");
    throw new Error(detail.slice(0, 160) || `HTTP ${res.status}`);
  }
}

// A paper pick is a corner selection recorded by hand with no stake. The API
// captures the board context itself, so the stored pick cannot drift from what
// the screen showed at that moment.
export async function createPaperPick(input: {
  eventId: number;
  provider: string;
  side: "over" | "under";
  line: number;
  odds: number;
}): Promise<PaperPick> {
  const res = await fetch(`${API_BASE_URL}/api/v1/paper-picks`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      event_id: input.eventId,
      provider: input.provider,
      side: input.side,
      line: input.line,
      odds: input.odds,
    }),
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  });
  if (!res.ok) {
    const detail = await res.text().catch(() => "");
    throw new Error(detail.slice(0, 160) || `HTTP ${res.status}`);
  }
  return (await res.json()) as PaperPick;
}

// Correct a recording that has not settled. The captured board context is not
// editable: only the side, line, price and bookmaker the user typed.
export async function updatePaperPick(
  id: number,
  input: { provider: string; side: "over" | "under"; line: number; odds: number },
): Promise<PaperPick> {
  const res = await fetch(`${API_BASE_URL}/api/v1/paper-picks/${id}`, {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  });
  if (!res.ok) {
    const detail = await res.text().catch(() => "");
    let message = `HTTP ${res.status}`;
    try {
      const parsed = JSON.parse(detail) as { error?: { message?: string } };
      if (parsed.error?.message) message = parsed.error.message;
    } catch {
      if (detail) message = detail.slice(0, 160);
    }
    throw new Error(message);
  }
  return (await res.json()) as PaperPick;
}

export async function getPaperPicks(limit = 200): Promise<PaperPicks> {
  return getJSON<PaperPicks>(`/api/v1/paper-picks?limit=${limit}`);
}

// Attach the match-statistics panel read when the pick was made. Append-only:
// nothing already recorded on the pick changes.
export async function savePaperPickStats(
  id: number,
  input: {
    minute?: number | null;
    source: string;
    sourceUrl?: string;
    note?: string;
    stats: PaperPickStatsValues;
  },
): Promise<void> {
  const res = await fetch(`${API_BASE_URL}/api/v1/paper-picks/${id}/stats`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      minute: input.minute ?? null,
      source: input.source,
      source_url: input.sourceUrl ?? "",
      note: input.note ?? "",
      stats: input.stats,
    }),
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  });
  if (!res.ok) {
    const detail = await res.text().catch(() => "");
    let message = `HTTP ${res.status}`;
    try {
      const parsed = JSON.parse(detail) as { error?: { message?: string } };
      if (parsed.error?.message) message = parsed.error.message;
    } catch {
      if (detail) message = detail.slice(0, 160);
    }
    throw new Error(message);
  }
}

// Record one manual final for a pending pick, verified against a named source.
export async function setManualFinal(
  id: number,
  homeCorners: number,
  awayCorners: number,
  source: string,
  enteredBy = "",
): Promise<void> {
  const res = await fetch(`${API_BASE_URL}/api/v1/paper-picks/${id}/final`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      home_corners: homeCorners,
      away_corners: awayCorners,
      source,
      entered_by: enteredBy,
    }),
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  });
  if (!res.ok) {
    const detail = await res.text().catch(() => "");
    let message = `HTTP ${res.status}`;
    try {
      const parsed = JSON.parse(detail) as { error?: { message?: string } };
      if (parsed.error?.message) message = parsed.error.message;
    } catch {
      if (detail) message = detail.slice(0, 160);
    }
    throw new Error(message);
  }
}

// Record one manual final for a pending/needs-data paper slip leg.
export async function setManualSlipLegFinal(
  id: number,
  homeCorners: number,
  awayCorners: number,
  source: string,
  enteredBy = "",
): Promise<void> {
  const res = await fetch(`${API_BASE_URL}/api/v1/paper-slips/legs/${id}/final`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      home_corners: homeCorners,
      away_corners: awayCorners,
      source,
      entered_by: enteredBy,
    }),
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  });
  if (!res.ok) {
    const detail = await res.text().catch(() => "");
    let message = `HTTP ${res.status}`;
    try {
      const parsed = JSON.parse(detail) as { error?: { message?: string } };
      if (parsed.error?.message) message = parsed.error.message;
    } catch {
      if (detail) message = detail.slice(0, 160);
    }
    throw new Error(message);
  }
}

export async function deletePaperPick(id: number): Promise<boolean> {
  const res = await fetch(`${API_BASE_URL}/api/v1/paper-picks/${id}`, {
    method: "DELETE",
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  });
  return res.ok;
}

export type BookmakerOption = { slug: string; name: string };

// The list the pick form offers. It comes from the same bookmakers table the
// odds snapshots use, so a pick can never name a bookmaker we do not know.
export async function getPaperPickProviders(): Promise<BookmakerOption[]> {
  try {
    const body = await getJSON<{ providers: BookmakerOption[] }>(
      "/api/v1/paper-picks/providers",
    );
    return body.providers;
  } catch {
    return [];
  }
}
