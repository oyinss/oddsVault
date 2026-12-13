"use client";

import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import {
  faArrowsRotate,
  faBullseye,
  faChartLine,
  faLayerGroup,
  faTrashCan,
  type IconDefinition,
} from "@fortawesome/free-solid-svg-icons";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";

import { LoadingNote } from "@/components/loading-note";
import {
  PaperPickCard,
  STATUS_ICONS,
} from "@/features/corners/paper-pick-card";
import { PaperPickForm } from "@/features/corners/paper-pick-form";
import { meetsPickPattern } from "@/features/corners/pick-quality";
import {
  readPickPatterns,
  type PatternCell,
} from "@/features/corners/pick-patterns";
import { useAuthUser } from "@/features/auth/use-auth-user";
import { Icon, type IconName } from "@/features/my-bets/icons";
import {
  deletePaperPick,
  formatAge,
  formatMoney,
  getPaperPicks,
  getPaperLegsPage,
  type PaperSlipLeg,
  setManualFinal,
  setManualSlipLegFinal,
  type PaperPick,
  type PaperPicks,
} from "@/lib/api";
import { useApiData } from "@/lib/use-api";

import { buildPaperTickets, ticketTotals } from "@/features/my-bets/tickets";
import { FilterPanel, downloadCsv } from "./filter-panel";
import { useCornerFavorites } from "@/features/corners/use-corner-favorites";

type RangeKey = "today" | "week" | "month" | "all" | "lastmonth" | "custom";
type StatusKey = "pending" | "needs_data" | "won" | "lost" | "push" | "void";
type SideCount = { total: number; over: number; under: number };

// PaperPicksPanel shows hand-recorded picks inside My Bets. It keeps the money
// reading as a paper/ticket view (no real stake) and also carries the manage
// features from the retired /paper-picks page: URL-synced filters, week picker,
// pattern filter, clickable status summary, edit/delete/settle, and patterns.
export function PaperPicksPanel() {
  const searchParams = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();

  const [status, setStatus] = useState<"all" | PaperPick["status"]>(
    () => (searchParams.get("pstatus") as PaperPick["status"]) ?? "all",
  );

  // Source filter: slip legs are flattened into single-game cards alongside
  // the hand-made picks, so every slip game is readable in this tab.
  // "all" merges both, "mine" is picks only, "slips" is slip legs only.
  const [source, setSource] = useState<"all" | "mine" | "slips">(() => {
    const value = searchParams.get("psource");
    return value === "mine" || value === "slips" ? value : "all";
  });
  const showLegs = source !== "mine";
  const {
    data: legsData,
    reload: reloadLegs,
    loading: legsLoading,
  } = useApiData<{ legs: PaperSlipLeg[]; total: number }>(
    `my-bets-all-games-${source}-${status}`,
    () =>
      showLegs
        ? getPaperLegsPage(500, status === "all" ? undefined : status)
        : Promise.resolve({ legs: [], total: 0 }),
    showLegs ? { refreshMs: 60000 } : {},
  );
  // Older slip pages, appended on demand (the endpoint caps at 500/request).
  const [extraLegs, setExtraLegs] = useState<PaperSlipLeg[]>([]);
  const [loadingMoreLegs, setLoadingMoreLegs] = useState(false);
  useEffect(() => {
    setExtraLegs([]);
  }, [status, source]);

  // "All" must reach every slip game, not just the newest 500: fetch the
  // remaining pages (500 at a time) until the server-reported total is loaded.
  async function loadMoreLegs() {
    if (loadingMoreLegs) return;
    setLoadingMoreLegs(true);
    try {
      let offset = (legsData?.legs.length ?? 0) + extraLegs.length;
      const total = legsData?.total ?? 0;
      while (offset < total) {
        const page = await getPaperLegsPage(
          500,
          status === "all" ? undefined : status,
          offset,
        );
        if (page.legs.length === 0) break;
        setExtraLegs((current) => [...current, ...page.legs]);
        offset += page.legs.length;
        if (page.legs.length < 500) break;
      }
    } catch {
      // Keep what is already on screen; the button can be tried again.
    } finally {
      setLoadingMoreLegs(false);
    }
  }

  // Fetch every pick (207 total): the cards render incrementally, so the
  // tab still paints fast while the full history is available.
  const { data, loading, error, reload, cachedAt, attempts } = useApiData<PaperPicks | null>(
    "my-bets-paper",
    () => getPaperPicks(500),
    { refreshMs: 60000 },
  );
  const [book, setBook] = useState(() => searchParams.get("pbook") ?? "");
  const [competition, setCompetition] = useState(
    () => searchParams.get("pcompetition") ?? "",
  );
  const [query, setQuery] = useState(() => searchParams.get("pq") ?? "");
  const [patternOnly, setPatternOnly] = useState(
    () => searchParams.get("ppattern") === "1",
  );
  const [range, setRange] = useState<RangeKey>(() => {
    const value = searchParams.get("pdate");
    return value === "today" || value === "month" || value === "all" || value === "lastmonth" ? value : "week";
  });
  const [dateMonth, setDateMonth] = useState("");
  const [dateYear, setDateYear] = useState("");
  const [startDate, setStartDate] = useState("");
  const [endDate, setEndDate] = useState("");
  const [weekValue, setWeekValue] = useState("");
  const [rowsCap, setRowsCap] = useState("all");
  const applyPickPreset = (next: "all" | "today" | "week" | "month" | "lastmonth" | "custom") => {
    setDateMonth("");
    setDateYear("");
    const now = new Date();
    const key = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
    if (next === "today") {
      setRange("today");
      setStartDate(key(now));
      setEndDate(key(now));
    } else if (next === "week") {
      setRange("week");
      const monday = new Date(now);
      monday.setDate(monday.getDate() - ((monday.getDay() + 6) % 7));
      const sunday = new Date(monday);
      sunday.setDate(sunday.getDate() + 6);
      setStartDate(key(monday));
      setEndDate(key(sunday));
    } else if (next === "month") {
      setRange("month");
      setStartDate("");
      setEndDate("");
    } else if (next === "lastmonth") {
      setRange("lastmonth");
      setStartDate("");
      setEndDate("");
    } else if (next === "all") {
      setRange("all");
      setStartDate("");
      setEndDate("");
    } else {
      setRange("custom");
      setStartDate(key(now));
      setEndDate(key(now));
    }
    setWeek("");
  };
  const [onlyFinishedFollowed, setOnlyFinishedFollowed] = useState(false);
  const favorites = useCornerFavorites([]);
  const [week, setWeek] = useState(() => {
    const value = searchParams.get("pweek");
    if (value && /^\d{4}-\d{2}-\d{2}$/.test(value)) return value;
    return "";
  });

  const { user } = useAuthUser();
  const stake = user?.paper_stake && user.paper_stake > 0 ? user.paper_stake : 1000;

  const picks = data?.picks ?? [];
  // Every fetched slip leg (first page plus any older pages loaded on
  // demand), de-duplicated by leg id across refreshes.
  const allLegs: PaperSlipLeg[] = (() => {
    if (!showLegs) return [];
    const byId = new Map<number, PaperSlipLeg>();
    for (const leg of [...(legsData?.legs ?? []), ...extraLegs]) byId.set(leg.id, leg);
    return [...byId.values()];
  })();
  const legById = new Map(allLegs.map((leg) => [leg.id, leg]));
  const slipLegsAsPicks: PaperPick[] = allLegs
      .filter((leg) => leg.event_id !== null)
      .map((leg) => ({
        id: -leg.id,
        event_id: leg.event_id!,
        competition: leg.competition,
        home: leg.home,
        away: leg.away,
        provider: leg.provider,
        provider_slug: leg.provider_slug,
        home_team_id: leg.home_team_id ?? 0,
        away_team_id: leg.away_team_id ?? 0,
        event_status: leg.event_status ?? "unknown",
        kickoff: leg.kickoff ?? null,
        side: leg.side,
        line: leg.line,
        odds: leg.odds,
        minute: leg.minute,
        home_score_at_save: null,
        away_score_at_save: null,
        total_corners: leg.total_corners,
        home_corners: null,
        away_corners: null,
        pace_per_minute: null,
        projected_total: null,
        projection_low: null,
        projection_high: null,
        rec_over_line: null,
        rec_under_line: null,
        needed: null,
        needed_per_minute: null,
        model_risk: false,
        early_pace: false,
        event_status_at_save: leg.event_status ?? "unknown",
        status: leg.status,
        final_total: leg.final_total,
        final_home_corners: null,
        final_away_corners: null,
        model_over: null,
        model_under: leg.model_probability,
        outcome: null,
        match_period: null,
        first_half_corners_so_far: null,
        second_half_corners_so_far: null,
        selected_model_probability: leg.model_probability,
        bookmaker_implied_probability: null,
        home_odds_at_pick: null,
        draw_odds_at_pick: null,
        away_odds_at_pick: null,
        market_favourite: null,
        form_stronger: null,
        stats: null,
        stats_captured_at: null,
        stats_source: null,
        stats_minute: null,
        settlement_rule: null,
        settlement_reason_code: leg.settlement_reason_code,
        settlement_detail: leg.settlement_detail,
        created_at: leg.price_captured_at ?? leg.kickoff ?? new Date().toISOString(),
        settled_at: null,
        data_cutoff_at: leg.price_captured_at ?? leg.kickoff ?? new Date().toISOString(),
      })) as PaperPick[];
  const effectivePicks =
    source === "mine"
      ? picks
      : source === "slips"
        ? slipLegsAsPicks
        : [...picks, ...slipLegsAsPicks];
  // Your own settled picks for each fixture, newest first — same event,
  // then either team, then the league — so every card shows its history
  // the way the corners board does.
  const pickHistory = (() => {
    const byEvent = new Map<number, PaperPick[]>();
    const byTeam = new Map<number, PaperPick[]>();
    const byLeague = new Map<string, PaperPick[]>();
    for (const pick of effectivePicks) {
      if (
        pick.status !== "won" &&
        pick.status !== "lost" &&
        pick.status !== "push" &&
        pick.status !== "void"
      )
        continue;
      for (const [map, key] of [
        [byEvent, pick.event_id],
        [byTeam, pick.home_team_id],
        [byTeam, pick.away_team_id],
      ] as const) {
        const list = map.get(key) ?? [];
        list.push(pick);
        map.set(key, list);
      }
      const league = byLeague.get(pick.competition) ?? [];
      league.push(pick);
      byLeague.set(pick.competition, league);
    }
    const sortNewest = (list: PaperPick[]) =>
      list.sort((a, b) => (b.kickoff ?? "").localeCompare(a.kickoff ?? ""));
    for (const list of [...byEvent.values(), ...byTeam.values(), ...byLeague.values()]) {
      sortNewest(list);
    }
    return { byEvent, byTeam, byLeague };
  })();
  const books = useMemo(
    () => [...new Set(effectivePicks.map((pick) => pick.provider))].sort(),
    [effectivePicks],
  );
  const competitions = useMemo(
    () => [...new Set(effectivePicks.map((pick) => pick.competition))].sort(),
    [effectivePicks],
  );

  const recordedWeeks = useMemo(() => {
    const counts = new Map<string, number>();
    for (const pick of effectivePicks) {
      const created = new Date(pick.created_at);
      if (Number.isNaN(created.getTime())) continue;
      const key = localDayKey(weekStartFor(created));
      counts.set(key, (counts.get(key) ?? 0) + 1);
    }
    const current = localDayKey(weekStartFor(new Date()));
    if (!counts.has(current)) counts.set(current, 0);
    return [...counts.entries()].sort((a, b) => b[0].localeCompare(a[0]));
  }, [effectivePicks]);

  const currentWeekKey = localDayKey(weekStartFor(new Date()));
  const previousWeekDate = new Date();
  previousWeekDate.setDate(previousWeekDate.getDate() - 7);
  const lastWeekKey = localDayKey(weekStartFor(previousWeekDate));
  const lastWeekCount =
    recordedWeeks.find(([key]) => key === lastWeekKey)?.[1] ?? 0;

  const needle = query.trim().toLowerCase();
  const rangeStart = rangeStartFor(range);
  const weekBounds = weekBoundsFor(week);
  // Weeks that actually have picks, newest first, labeled by week number.
  const pickWeeks = (() => {
    const byMonday = new Map<string, number>();
    for (const pick of effectivePicks) {
      const at = Date.parse(pick.created_at);
      if (Number.isNaN(at)) continue;
      const monday = new Date(at);
      monday.setDate(monday.getDate() - ((monday.getDay() + 6) % 7));
      monday.setHours(0, 0, 0, 0);
      const key = monday.toISOString().slice(0, 10);
      byMonday.set(key, (byMonday.get(key) ?? 0) + 1);
    }
    const weekNumber = (d: Date) => {
      const target = new Date(Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()));
      const day = (target.getUTCDay() + 6) % 7;
      target.setUTCDate(target.getUTCDate() - day + 3);
      const first = new Date(Date.UTC(target.getUTCFullYear(), 0, 4));
      return 1 + Math.round(((target.getTime() - first.getTime()) / 86400000 - 3 + ((first.getUTCDay() + 6) % 7)) / 7);
    };
    const fmt = (key: string) =>
      new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short" }).format(new Date(key + "T00:00:00"));
    return [...byMonday.entries()]
      .sort((a, b) => b[0].localeCompare(a[0]))
      .map(([key, count]) => {
        const monday = new Date(key + "T00:00:00");
        const sunday = new Date(monday);
        sunday.setDate(sunday.getDate() + 6);
        return {
          value: key,
          label: `Week ${weekNumber(monday)} · ${fmt(key)}–${fmt(sunday.toISOString().slice(0, 10))} (${count})`,
        };
      });
  })();
  const matchesDate = (createdAt: string) => {
    const at = Date.parse(createdAt);
    if (Number.isNaN(at)) return false;
    if (weekBounds) return at >= weekBounds.start && at < weekBounds.end;
    // Custom start/end dates only belong to the today/week/custom presets.
    // Applying them under month/all made those filters silently stay narrow.
    if (
      (range === "today" || range === "week" || range === "custom") &&
      (startDate || endDate)
    ) {
      const d = new Date(at);
      const day = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
      if (startDate && day < startDate) return false;
      if (endDate && day > endDate) return false;
    }
    if (dateMonth || dateYear) {
      const d = new Date(at);
      if (dateMonth && String(d.getMonth() + 1).padStart(2, "0") !== dateMonth) return false;
      if (dateYear && String(d.getFullYear()) !== dateYear) return false;
    }
    if (range === "lastmonth") {
      const first = new Date();
      first.setHours(0, 0, 0, 0);
      first.setDate(1);
      return rangeStart !== null && at >= rangeStart && at < first.getTime();
    }
    return !rangeStart || at >= rangeStart;
  };

  // Summary follows date range but ignores status filter so tiles don't collapse.
  const rangeScoped = effectivePicks.filter((pick) => matchesDate(pick.created_at));
  const summary = rangeScoped.reduce(
    (acc, pick) => {
      const key = pick.status as StatusKey;
      if (key in acc) {
        acc[key].total += 1;
        acc[key][pick.side] += 1;
      }
      return acc;
    },
    {
      pending: { total: 0, over: 0, under: 0 },
      needs_data: { total: 0, over: 0, under: 0 },
      won: { total: 0, over: 0, under: 0 },
      lost: { total: 0, over: 0, under: 0 },
      push: { total: 0, over: 0, under: 0 },
      void: { total: 0, over: 0, under: 0 },
    } as Record<StatusKey, SideCount>,
  );

  const visible = effectivePicks
    .filter((pick) => {
      if (!matchesDate(pick.created_at)) return false;
      if (onlyFinishedFollowed) {
        const finished =
          pick.status === "won" ||
          pick.status === "lost" ||
          pick.status === "push" ||
          pick.status === "void";
        if (!finished || !favorites.isFollowed(pick.event_id)) return false;
      }
      if (status !== "all" && pick.status !== status) return false;
      if (patternOnly && !meetsPickPattern(pick.total_corners, pick.odds)) return false;
      if (book && pick.provider !== book) return false;
      if (competition && pick.competition !== competition) return false;
      if (
        needle &&
        ![pick.home, pick.away, pick.competition, pick.provider, pick.side]
          .join(" ")
          .toLowerCase()
          .includes(needle)
      ) {
        return false;
      }
      return true;
    })
    .sort((a, b) => {
      const openFirst = (pick: PaperPick) =>
        pick.status === "pending" || pick.status === "needs_data" ? 0 : 1;
      const pendingFirst = openFirst(a) - openFirst(b);
      if (pendingFirst !== 0) return pendingFirst;
      return Date.parse(b.created_at) - Date.parse(a.created_at);
    });

  // True total behind the count line: every pick in scope plus every slip
  // game on the server (not just the pages loaded so far).
  const totalGames =
    (source === "slips" ? 0 : picks.length) +
    (showLegs ? (legsData?.total ?? allLegs.length) : 0);
  // Under All dates the denominator is that true total; under a narrower
  // preset it is the loaded games in scope, so today never reads 482 of 7,595.
  const scopedTotalGames =
    range === "all" && !weekBounds ? totalGames : effectivePicks.length;

  // All dates means every slip game, not just the newest page: once the
  // first page lands, fetch the remaining pages automatically so the All
  // tile and filters reconcile with the slips total (2 games per slip).
  useEffect(() => {
    if (!showLegs || range !== "all" || weekBounds || loadingMoreLegs) return;
    const total = legsData?.total ?? 0;
    if (total > (legsData?.legs.length ?? 0) + extraLegs.length) {
      void loadMoreLegs();
    }
  }, [showLegs, range, weekBounds, legsData, extraLegs.length, loadingMoreLegs]);

  const rangeLabel = weekBounds
    ? "Selected week"
    : range === "today"
      ? "Today"
      : range === "week"
        ? "This week"
        : range === "month"
          ? "This month"
          : range === "lastmonth"
            ? "Last month"
            : range === "custom"
              ? "Custom range"
              : "All dates";

  // Money/ticket reading uses scope filters only (not status/search/pattern),
  // so a status filter cannot re-pair legs into different tickets.
  const scoped = picks.filter((pick) => {
    if (!matchesDate(pick.created_at)) return false;
    if (book && pick.provider !== book) return false;
    if (competition && pick.competition !== competition) return false;
    return true;
  });
  const tickets = buildPaperTickets(scoped);
  const money = ticketTotals(tickets, stake);

  const [editing, setEditing] = useState<PaperPick | null>(null);
  const [settling, setSettling] = useState<PaperPick | null>(null);
  const [deleting, setDeleting] = useState<PaperPick | null>(null);
  const [deletingBusy, setDeletingBusy] = useState(false);

  // Render one slice at a time: with slip legs merged in, mounting every
  // matching card at once is what made this tab feel stuck.
  const RENDER_PAGE = 50;
  const [renderLimit, setRenderLimit] = useState(RENDER_PAGE);
  useEffect(() => {
    setRenderLimit(RENDER_PAGE);
  }, [status, book, competition, query, range, week, source, startDate, endDate, dateMonth, dateYear]);

  useEffect(() => {
    if (!deleting) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape" && !deletingBusy) setDeleting(null);
    };
    window.addEventListener("keydown", onKey);
    const previous = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      window.removeEventListener("keydown", onKey);
      document.body.style.overflow = previous;
    };
  }, [deleting, deletingBusy]);

  // Sync filters to URL (prefixed to avoid clashing with My Bets page params).
  useEffect(() => {
    const params = new URLSearchParams(searchParams.toString());
    // Preserve view param.
    const setOrDel = (key: string, value: string, def: string) => {
      if (value && value !== def) params.set(key, value);
      else params.delete(key);
    };
    if (week) params.set("pweek", week);
    else params.delete("pweek");
    if (!week && (range === "today" || range === "month" || range === "all"))
      params.set("pdate", range);
    else params.delete("pdate");
    setOrDel("pstatus", status, "all");
    setOrDel("psource", source, "all");
    if (patternOnly) params.set("ppattern", "1");
    else params.delete("ppattern");
    setOrDel("pbook", book, "");
    setOrDel("pcompetition", competition, "");
    if (query.trim()) params.set("pq", query.trim());
    else params.delete("pq");

    const next = params.toString();
    const current = searchParams.toString();
    if (next !== current) {
      router.replace(next ? `${pathname}?${next}` : pathname, { scroll: false });
    }
  }, [range, week, status, source, patternOnly, book, competition, query, pathname, router, searchParams]);

  async function confirmDelete() {
    if (!deleting || deletingBusy) return;
    setDeletingBusy(true);
    try {
      await deletePaperPick(deleting.id);
      setDeleting(null);
      reload();
    } finally {
      setDeletingBusy(false);
    }
  }

  if (error && !cachedAt) {
    return (
      <div className="mt-6 rounded-xl border border-flag-400/30 bg-flag-400/[0.04] p-5">
        <p className="text-sm font-medium text-flag-400">Paper picks unavailable</p>
        <p className="mt-1 text-xs text-mist-400">{error}</p>
        <button
          type="button"
          onClick={reload}
          className="mt-3 rounded-lg border border-flag-400/40 px-3 py-1.5 text-xs font-semibold text-flag-400"
        >
          Try again
        </button>
      </div>
    );
  }
  if (loading && !data) {
    return <LoadingNote label="Reading paper picks…" />;
  }

  return (
    <section className="mt-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="max-w-2xl text-xs leading-relaxed text-mist-400">
          Hand-recorded corner picks, with every paper-slip game shown as a
          single game alongside them. Only verified final results qualify for
          training. Unverified games stay pending; the last live corner count is
          never treated as the final count.
        </p>
        <button
          type="button"
          onClick={reload}
          className="inline-flex items-center gap-2 rounded-xl border border-line px-3 py-2 font-mono text-[10px] tracking-widest text-mist-400 uppercase transition hover:text-mist-100"
        >
          <FontAwesomeIcon icon={faArrowsRotate} className="size-3" />
          refresh
        </button>
      </div>

      <div className="mt-4 flex flex-wrap items-center gap-2">
        {(
          [
            { key: "all", label: "All games" },
            { key: "mine", label: "My picks" },
            { key: "slips", label: "Slip legs" },
          ] as const
        ).map((option) => (
          <button
            key={option.key}
            type="button"
            onClick={() => setSource(option.key)}
            aria-pressed={source === option.key}
            className={`inline-flex items-center gap-1.5 rounded-full border px-3 py-1.5 text-xs font-semibold transition ${
              source === option.key
                ? "border-turf-400/60 bg-turf-500 text-ink-950"
                : "border-line text-mist-200 hover:border-turf-400/40"
            }`}
          >
            <FontAwesomeIcon icon={faLayerGroup} className="size-3" />
            {option.label}
          </button>
        ))}
        {showLegs ? (
          <span className="font-mono text-[10px] tracking-widest text-mist-500 uppercase">
            {legsLoading && allLegs.length === 0
              ? "reading slip games..."
              : `${allLegs.length} of ${legsData?.total ?? allLegs.length} slip games loaded`}
          </span>
        ) : null}
      </div>

      {data || allLegs.length > 0 ? (
        <div className="mt-4">
          <FilterPanel
            preset={range}
            onPreset={applyPickPreset}
            month={dateMonth}
            onMonth={setDateMonth}
            year={dateYear}
            onYear={setDateYear}
            startDate={startDate}
            onStartDate={setStartDate}
            endDate={endDate}
            onEndDate={setEndDate}
            weeks={pickWeeks}
            weekValue={weekValue}
            onWeekChange={(value) => {
              setWeekValue(value);
              if (!value) {
                applyPickPreset("week");
                return;
              }
              const monday = new Date(value + "T00:00:00");
              const sunday = new Date(monday);
              sunday.setDate(sunday.getDate() + 6);
              const key = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
              setStartDate(key(monday));
              setEndDate(key(sunday));
            }}
            rows={rowsCap}
            onRows={setRowsCap}
            query={query}
            onQuery={setQuery}
            searchPlaceholder="Search team, side, provider…"
            onExport={() =>
              downloadCsv(
                "paper-picks.csv",
                [
                  "created_at,home,away,competition,side,line,odds,status,final_total",
                  ...visible.map((pick) =>
                    [
                      pick.created_at,
                      JSON.stringify(pick.home),
                      JSON.stringify(pick.away),
                      JSON.stringify(pick.competition),
                      pick.side,
                      pick.line,
                      pick.odds,
                      pick.status,
                      pick.final_total ?? "",
                    ].join(","),
                  ),
                ],
              )
            }
            onReset={() => {
              setRange("all");
              setDateMonth("");
              setDateYear("");
              setStartDate("");
              setEndDate("");
              setRowsCap("all");
              setOnlyFinishedFollowed(false);
              setStatus("all");
              setBook("");
              setCompetition("");
              setQuery("");
              setPatternOnly(false);
              setWeek("");
            }}
            extra={
              <>
                <label
                  className={`inline-flex cursor-pointer items-center gap-1.5 self-end rounded-lg border px-3 py-1.5 font-mono text-[10px] tracking-widest uppercase transition ${
                    patternOnly
                      ? "border-turf-400/40 bg-turf-500/10 text-turf-200"
                      : "border-line text-mist-400 hover:text-mist-100"
                  }`}
                  title="Show only picks with 4+ corners already seen and a price under 1.45"
                >
                  <input
                    type="checkbox"
                    checked={patternOnly}
                    onChange={(event) => setPatternOnly(event.target.checked)}
                    className="sr-only"
                  />
                  <FontAwesomeIcon icon={faBullseye} className="size-3" />
                  pattern
                </label>
                <label className="flex flex-col gap-1">
                  <span className="font-mono text-[10px] tracking-widest text-mist-500 uppercase">Bookmaker</span>
                  <select
                    value={book}
                    onChange={(event) => setBook(event.target.value)}
                    aria-label="Bookmaker"
                    className="rounded-xl border border-line bg-ink-900 px-3 py-2 text-[12px] text-mist-100"
                  >
                    <option value="">All bookmakers</option>
                    {books.map((name) => (
                      <option key={name} value={name}>
                        {name}
                      </option>
                    ))}
                  </select>
                </label>
                <label className="flex flex-col gap-1">
                  <span className="font-mono text-[10px] tracking-widest text-mist-500 uppercase">Competition</span>
                  <select
                    value={competition}
                    onChange={(event) => setCompetition(event.target.value)}
                    aria-label="Competition"
                    className="max-w-[240px] rounded-xl border border-line bg-ink-900 px-3 py-2 text-[12px] text-mist-100"
                  >
                    <option value="">All competitions</option>
                    {competitions.map((name) => (
                      <option key={name} value={name}>
                        {name}
                      </option>
                    ))}
                  </select>
                </label>
              </>
            }
          />
        </div>
      ) : null}

      {data || allLegs.length > 0 ? (
        <div className="mt-4 grid grid-cols-2 gap-2 sm:grid-cols-4 lg:grid-cols-8">
          <Summary
            key="all"
            label="All"
            value={range === "all" && !weekBounds ? totalGames : rangeScoped.length}
            sides={{
              total: rangeScoped.length,
              over: rangeScoped.filter((pick) => pick.side === "over").length,
              under: rangeScoped.filter((pick) => pick.side === "under").length,
            }}
            tone="text-mist-100"
            icon={faLayerGroup}
            active={status === "all"}
            onSelect={() => setStatus("all")}
          />
          {(
            [
              { key: "pending", label: "Pending", tone: "text-mist-100" },
              { key: "needs_data", label: "Needs data", tone: "text-flag-400" },
              { key: "won", label: "Won", tone: "text-turf-300" },
              { key: "lost", label: "Lost", tone: "text-loss-300" },
              { key: "push", label: "Push", tone: "text-mist-100" },
              { key: "void", label: "Void", tone: "text-mist-100" },
            ] as const
          ).map((item) => (
            <Summary
              key={item.key}
              label={item.label}
              value={summary[item.key].total}
              sides={summary[item.key]}
              tone={item.tone}
              icon={STATUS_ICONS[item.key]}
              active={status === item.key}
              onSelect={() =>
                setStatus((current) => (current === item.key ? "all" : item.key))
              }
            />
          ))}
          <Summary
            key="finished"
            label="Finished"
            value={effectivePicks.filter(
              (pick) =>
                (pick.status === "won" ||
                  pick.status === "lost" ||
                  pick.status === "push" ||
                  pick.status === "void") &&
                favorites.isFollowed(pick.event_id),
            ).length}
            sides={{
              total: effectivePicks.filter(
                (pick) =>
                  (pick.status === "won" ||
                    pick.status === "lost" ||
                    pick.status === "push" ||
                    pick.status === "void") &&
                  favorites.isFollowed(pick.event_id),
              ).length,
              over: 0,
              under: 0,
            }}
            tone="text-mist-100"
            icon={STATUS_ICONS.won}
            active={onlyFinishedFollowed}
            onSelect={() => setOnlyFinishedFollowed((current) => !current)}
          />
        </div>
      ) : null}


      {data && picks.length > 0 ? <PickPatternsPanel picks={picks} /> : null}

      {error && cachedAt ? (
        <div
          className="mt-4 flex flex-wrap items-center gap-3 rounded-xl border border-flag-400/30 bg-flag-400/[0.04] px-3 py-2"
          aria-busy={loading}
        >
          <div className="min-w-0 flex-1">
            <p className="text-xs leading-relaxed text-mist-300">
              The API is not answering, so this is the last list we saved in
              this browser, {formatAge(cachedAt)}. Settlement may have moved
              on since.
            </p>
            <p className="mt-1 font-mono text-[10px] leading-relaxed text-flag-300/80">
              {loading
                ? "checking the API now..."
                : `last attempt: ${error}${attempts > 0 ? ` (retry ${attempts})` : ""}`}
            </p>
          </div>
          <button
            type="button"
            onClick={reload}
            disabled={loading}
            className="rounded-lg border border-flag-400/40 px-2.5 py-1 font-mono text-[10px] tracking-widest text-flag-400 uppercase transition hover:bg-flag-400/10 disabled:cursor-wait disabled:opacity-60"
          >
            {loading ? "retrying..." : "retry"}
          </button>
        </div>
      ) : null}

      <div className="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <MoneyCard
          icon="wallet"
          label="Staked"
          value={formatMoney(money.staked)}
          hint={`${money.settled} tickets at ${formatMoney(stake)} each`}
        />
        <MoneyCard
          icon="refresh"
          label="Returned"
          value={formatMoney(money.returns)}
          hint="from winning and void tickets"
        />
        <MoneyCard
          icon="trend"
          label="Profit / loss"
          value={formatMoney(money.profit)}
          tone={money.profit >= 0 ? "good" : "bad"}
          hint={
            money.roi === null
              ? "nothing settled in this view"
              : `${money.roi >= 0 ? "+" : ""}${money.roi.toFixed(1)}% ROI`
          }
        />
        <MoneyCard
          icon="trophy"
          label="Tickets"
          value={`${money.won}W · ${money.lost}L`}
          hint={`${money.tickets} tickets · ${money.doubles} doubles${money.trebles ? ` · ${money.trebles} treble${money.trebles === 1 ? "" : "s"}` : ""}`}
        />
      </div>

      {data || allLegs.length > 0 ? (
        <p className="mt-4 font-mono text-[10px] tracking-widest text-mist-500 uppercase">
          Showing {visible.length} of {scopedTotalGames} games · {rangeLabel}
          {status !== "all" ? ` · ${status.replace("_", " ")}` : ""}
          {source === "mine" ? " · my picks" : source === "slips" ? " · slip legs" : ""}
        </p>
      ) : null}

      {visible.length === 0 ? (
        <div className="mt-4 rounded-xl border border-line bg-ink-900/50 p-5 text-sm text-mist-400">
          <p>
            {source === "mine"
              ? "No paper picks match these filters."
              : "No games match these filters."}
          </p>
          {range === "week" && !week && lastWeekCount > 0 ? (
            <p className="mt-2 text-xs">
              Nothing is recorded this week yet. Last week has {lastWeekCount} picks.{" "}
              <button
                type="button"
                onClick={() => setWeek(lastWeekKey)}
                className="text-turf-300 hover:text-turf-200"
              >
                Show last week
              </button>
            </p>
          ) : null}
        </div>
      ) : (
        <div className="mt-4 space-y-3">
          {(rowsCap === "all"
            ? visible.slice(0, renderLimit)
            : visible.slice(0, Number(rowsCap))
          ).map((pick) => {
            const leg = pick.id < 0 ? legById.get(-pick.id) : undefined;
            return (
            <div key={pick.id}>
              {leg ? (
                <p className="mb-1 flex items-center gap-1.5 font-mono text-[9px] tracking-widest text-mist-500 uppercase">
                  <FontAwesomeIcon icon={faLayerGroup} className="size-2.5 text-turf-300" />
                  slip #{leg.slip_id ?? "?"} · leg {leg.leg_number} · single game
                </p>
              ) : null}
              {editing?.id === pick.id && pick.id > 0 ? (
                <div className="mb-1 rounded-xl border border-turf-400/40 bg-ink-950/40 px-3 py-2">
                  <PaperPickForm
                    eventId={pick.event_id}
                    defaultLine={pick.line}
                    editing={{
                      id: pick.id,
                      provider_slug: pick.provider_slug,
                      side: pick.side,
                      line: pick.line,
                      odds: pick.odds,
                    }}
                    onCancel={() => setEditing(null)}
                    onSaved={() => {
                      setEditing(null);
                      reload();
                    }}
                  />
                </div>
              ) : null}
              {settling?.id === pick.id ? (
                <ManualFinalForm
                  pick={pick}
                  onCancel={() => setSettling(null)}
                  onSaved={() => {
                    setSettling(null);
                    reload();
                    reloadLegs();
                  }}
                />
              ) : null}
              <PaperPickCard
                pick={pick}
                history={pickHistory.byEvent.get(pick.event_id) ?? pickHistory.byTeam.get(pick.home_team_id) ?? pickHistory.byTeam.get(pick.away_team_id) ?? pickHistory.byLeague.get(pick.competition) ?? []}
                onEdit={pick.id < 0 ? undefined : (target) => setEditing(target)}
                onDelete={
                  pick.id < 0
                    ? undefined
                    : (id) => setDeleting(picks.find((item) => item.id === id) ?? null)
                }
                onSettle={(target) => setSettling(target)}
              />
            </div>
            );
          })}
        </div>
      )}

      {visible.length > 0 ? (
        <div className="mt-4 flex flex-wrap items-center justify-center gap-2">
          {rowsCap === "all" && visible.length > renderLimit ? (
            <button
              type="button"
              onClick={() => setRenderLimit((v) => v + 250)}
              className="rounded-lg border border-line px-4 py-2 font-mono text-[11px] tracking-widest text-mist-300 uppercase transition hover:border-turf-400/40 hover:text-turf-200"
            >
              show more games ({Math.min(renderLimit, visible.length)} of {visible.length})
            </button>
          ) : null}
          {showLegs &&
          (legsData?.total ?? 0) > (legsData?.legs.length ?? 0) + extraLegs.length ? (
            <button
              type="button"
              onClick={() => void loadMoreLegs()}
              disabled={loadingMoreLegs}
              className="rounded-lg border border-line px-4 py-2 font-mono text-[11px] tracking-widest text-mist-300 uppercase transition hover:border-turf-400/40 hover:text-turf-200 disabled:opacity-60"
            >
              {loadingMoreLegs
                ? "loading all slip games..."
                : `load all slip games (${(legsData?.total ?? 0) - ((legsData?.legs.length ?? 0) + extraLegs.length)} more)`}
            </button>
          ) : null}
        </div>
      ) : null}

      <p className="mt-3 text-[11px] leading-relaxed text-mist-500">
        The amounts above read the record the way the picks were played: two
        picks recorded the same day combine into one double at{" "}
        <span className="text-mist-300">{formatMoney(stake)}</span> per ticket,
        so their prices multiply and both must win. An odd pick joins that day&apos;s
        last double as a third leg, so none is read as a single. A lost leg loses
        the ticket; a void leg counts as 1.00. Nothing is staked and the journal
        totals are untouched. Change the amount in your{" "}
        <Link href="/profile" className="text-turf-300 hover:text-turf-200">
          profile
        </Link>
        . Each leg still settles on the final corner count.
      </p>

      {deleting ? (
        <div
          className="fixed inset-0 z-50 flex items-end justify-center sm:items-center"
          role="dialog"
          aria-modal="true"
          aria-label="Delete paper pick"
        >
          <button
            type="button"
            aria-label="Cancel delete"
            onClick={() => !deletingBusy && setDeleting(null)}
            className="absolute inset-0 bg-ink-950/70 backdrop-blur-sm"
          />
          <div className="relative w-full max-w-md rounded-t-2xl border border-line bg-ink-900 p-5 shadow-2xl sm:rounded-2xl">
            <div className="flex items-start gap-3">
              <span className="grid size-9 shrink-0 place-items-center rounded-lg border border-loss-400/30 bg-loss-400/10 text-loss-300">
                <FontAwesomeIcon icon={faTrashCan} className="size-3.5" />
              </span>
              <div className="min-w-0">
                <p className="text-sm font-semibold text-mist-100">Delete this paper pick?</p>
                <p className="mt-1 text-xs leading-relaxed text-mist-400">
                  {deleting.home} v {deleting.away} · {deleting.side} {deleting.line} @{" "}
                  {deleting.odds.toFixed(2)}. This removes the record and cannot be undone.
                </p>
              </div>
            </div>
            <div className="mt-4 flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setDeleting(null)}
                disabled={deletingBusy}
                className="rounded-lg border border-line px-3 py-1.5 text-xs font-semibold text-mist-200 transition hover:border-white/20 hover:text-mist-100 disabled:opacity-50"
              >
                Cancel
              </button>
              <button
                type="button"
                onClick={() => void confirmDelete()}
                disabled={deletingBusy}
                className="rounded-lg border border-loss-400/40 bg-loss-400/10 px-3 py-1.5 text-xs font-semibold text-loss-300 transition hover:bg-loss-400/20 disabled:opacity-50"
              >
                {deletingBusy ? "deleting" : "Delete pick"}
              </button>
            </div>
          </div>
        </div>
      ) : null}
    </section>
  );
}

function Summary({
  label,
  value,
  sides,
  tone = "text-mist-100",
  icon,
  active,
  onSelect,
}: {
  label: string;
  value: number;
  sides: SideCount;
  tone?: string;
  icon: IconDefinition;
  active: boolean;
  onSelect: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onSelect}
      aria-pressed={active}
      title={
        label === "All"
          ? "All games in this view - every status"
          : active
            ? `Showing only ${label.toLowerCase()} picks. Click to clear.`
            : `Show only ${label.toLowerCase()} picks`
      }
      className={`rounded-xl border px-3 py-2.5 text-left transition ${
        active
          ? "border-turf-400/60 bg-turf-500/10"
          : "border-line bg-ink-950/40 hover:border-turf-400/40"
      }`}
    >
      <span className="flex items-center justify-between font-mono text-[9px] tracking-widest text-mist-500 uppercase">
        {label}
        <FontAwesomeIcon
          icon={icon}
          style={{ width: "1rem", height: "1rem" }}
          className={active ? "text-turf-300" : "text-mist-500"}
        />
      </span>
      <span className={`mt-0.5 block font-mono text-lg tabular-nums ${tone}`}>{value}</span>
      {value > 0 ? (
        <span className="mt-0.5 flex items-center gap-1.5 font-mono text-[9px] tracking-wide text-mist-500">
          <span className="text-turf-300" title={`${sides.over} of these ${label.toLowerCase()} picks took the over`}>
            over {sides.over}
          </span>
          <span className="text-mist-600">·</span>
          <span className="text-flag-400" title={`${sides.under} of these ${label.toLowerCase()} picks took the under`}>
            under {sides.under}
          </span>
        </span>
      ) : null}
    </button>
  );
}

function ManualFinalForm({
  pick,
  onCancel,
  onSaved,
}: {
  pick: PaperPick;
  onCancel: () => void;
  onSaved: () => void;
}) {
  const [home, setHome] = useState("");
  const [away, setAway] = useState("");
  const [source, setSource] = useState("AiScore");
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const { user } = useAuthUser();

  async function save() {
    const homeCount = Number(home);
    const awayCount = Number(away);
    if (
      !Number.isInteger(homeCount) ||
      !Number.isInteger(awayCount) ||
      homeCount < 0 ||
      awayCount < 0 ||
      homeCount > 100 ||
      awayCount > 100
    ) {
      setError("Enter both corner counts as whole numbers.");
      return;
    }
    if (!source.trim()) {
      setError("Name the source you checked.");
      return;
    }
    setSaving(true);
    setError(null);
    try {
      // Negative ids are slip legs flattened as single games; their final
      // goes to the slip-leg endpoint, real picks to the pick endpoint.
      if (pick.id < 0) {
        await setManualSlipLegFinal(-pick.id, homeCount, awayCount, source.trim(), user?.username ?? "");
      } else {
        await setManualFinal(pick.id, homeCount, awayCount, source.trim(), user?.username ?? "");
      }
      onSaved();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Could not save the final.");
      setSaving(false);
    }
  }

  return (
    <div className="mb-1 rounded-xl border border-turf-400/40 bg-ink-950/40 px-3 py-2">
      <p className="font-mono text-[10px] tracking-widest text-mist-500 uppercase">
        final corners · {pick.home} v {pick.away}
      </p>
      <div className="mt-2 flex flex-wrap items-center gap-2">
        <label className="flex items-center gap-1.5 font-mono text-[10px] text-mist-500 uppercase">
          home
          <input
            type="number"
            min={0}
            max={100}
            value={home}
            onChange={(event) => setHome(event.target.value)}
            className="w-14 rounded-md border border-line bg-ink-900 px-2 py-1 font-mono text-sm text-mist-100 outline-none focus:border-turf-400/50"
          />
        </label>
        <label className="flex items-center gap-1.5 font-mono text-[10px] text-mist-500 uppercase">
          away
          <input
            type="number"
            min={0}
            max={100}
            value={away}
            onChange={(event) => setAway(event.target.value)}
            className="w-14 rounded-md border border-line bg-ink-900 px-2 py-1 font-mono text-sm text-mist-100 outline-none focus:border-turf-400/50"
          />
        </label>
        <label className="flex items-center gap-1.5 font-mono text-[10px] text-mist-500 uppercase">
          source
          <input
            value={source}
            onChange={(event) => setSource(event.target.value)}
            maxLength={80}
            placeholder="AiScore"
            className="w-32 rounded-md border border-line bg-ink-900 px-2 py-1 text-sm text-mist-100 outline-none focus:border-turf-400/50"
          />
        </label>
        <button
          type="button"
          onClick={() => void save()}
          disabled={saving}
          className="rounded-md border border-turf-400/40 bg-turf-500/10 px-2.5 py-1 font-mono text-[10px] tracking-widest text-turf-200 uppercase transition hover:bg-turf-500/20 disabled:opacity-60"
        >
          {saving ? "saving" : "settle"}
        </button>
        <button
          type="button"
          onClick={onCancel}
          className="rounded-md border border-line px-2.5 py-1 font-mono text-[10px] tracking-widest text-mist-400 uppercase hover:text-mist-200"
        >
          cancel
        </button>
      </div>
      <p className="mt-1.5 text-[10px] leading-relaxed text-mist-500">
        Enter the full-time count only after the match has ended, and name where you read it.
        The label is stored as manually verified, with that source, not as a provider result.
      </p>
      {error ? <p className="mt-1 text-[10px] text-flag-400">{error}</p> : null}
    </div>
  );
}

function PickPatternsPanel({ picks }: { picks: PaperPick[] }) {
  const patterns = useMemo(() => readPickPatterns(picks), [picks]);
  if (patterns.settled < 30) return null;
  const ruleRate = patterns.rule.hitRate;

  return (
    <details className="mt-4 rounded-2xl border border-line bg-ink-900/40">
      <summary className="flex cursor-pointer flex-wrap items-center gap-x-3 gap-y-1 px-4 py-3">
        <FontAwesomeIcon icon={faChartLine} className="size-3 text-turf-300" />
        <span className="font-mono text-[10px] tracking-widest text-mist-300 uppercase">
          What the record says
        </span>
        <span className="text-[11px] text-mist-500">{patterns.settled} graded picks, all dates</span>
        {ruleRate !== null ? (
          <span className="ml-auto rounded-full border border-turf-400/30 bg-turf-500/10 px-2 py-0.5 font-mono text-[10px] text-turf-200">
            {patterns.rule.won}/{patterns.rule.graded} on the strongest pattern
          </span>
        ) : null}
      </summary>
      <div className="border-t border-line px-4 py-4">
        <p className="text-xs leading-relaxed text-mist-300">
          Picks taken when the match had already shown{" "}
          <span className="text-mist-100">4 or more corners</span> and the price was{" "}
          <span className="text-mist-100">under 1.45</span> landed{" "}
          {ruleRate === null ? (
            "no graded picks yet"
          ) : (
            <>
              <span className="font-semibold text-turf-300">{ruleRate.toFixed(1)}%</span> of the
              time ({patterns.rule.won}/{patterns.rule.graded}).
            </>
          )}{" "}
          Neither condition alone was as strong as the pair.
        </p>
        <div className="mt-3 grid gap-3 sm:grid-cols-2">
          <PatternTable title="By price" cells={patterns.byPrice} />
          <PatternTable title="By corners already seen" cells={patterns.byCorners} />
        </div>
        <div className="mt-3 grid gap-3 sm:grid-cols-2">
          <PatternTable title="Corners and price together" cells={patterns.grid} />
          {patterns.modelTop ? (
            <div className="rounded-xl border border-line bg-ink-950/40 p-3">
              <p className="font-mono text-[9px] tracking-widest text-mist-500 uppercase">
                The model&apos;s own confidence
              </p>
              <p className="mt-2 text-[11px] leading-relaxed text-mist-300">
                On its most confident fifth it said{" "}
                <span className="text-mist-100">{patterns.modelTop.predicted.toFixed(0)}%</span> on
                average; <span className="text-mist-100">{patterns.modelTop.actual.toFixed(0)}%</span>{" "}
                actually landed ({Math.round((patterns.modelTop.actual / 100) * patterns.modelTop.graded)}/
                {patterns.modelTop.graded}). The price ranked the picks better in this record.
              </p>
            </div>
          ) : null}
        </div>
        <p className="mt-3 text-[10px] leading-relaxed text-mist-500">
          Rates are won over graded picks; pushes and open picks are left out. The thresholds were
          chosen by reading this same record, so treat them as a hypothesis to test forward, not a
          guarantee.
        </p>
      </div>
    </details>
  );
}

function PatternTable({ title, cells }: { title: string; cells: PatternCell[] }) {
  return (
    <div className="rounded-xl border border-line bg-ink-950/40 p-3">
      <p className="font-mono text-[9px] tracking-widest text-mist-500 uppercase">{title}</p>
      <dl className="mt-2 space-y-1.5">
        {cells.map((cell) => (
          <div key={cell.key} className="flex items-baseline justify-between gap-3">
            <dt className="text-[11px] text-mist-300">{cell.label}</dt>
            <dd className="shrink-0 font-mono text-[11px] tabular-nums">
              {cell.hitRate === null ? (
                <span className="text-mist-500">no graded picks</span>
              ) : (
                <>
                  <span
                    className={
                      cell.hitRate >= 70
                        ? "text-turf-300"
                        : cell.hitRate >= 55
                          ? "text-mist-100"
                          : "text-loss-300"
                    }
                  >
                    {cell.hitRate.toFixed(1)}%
                  </span>
                  <span className="ml-1.5 text-mist-500">
                    {cell.won}/{cell.graded}
                  </span>
                </>
              )}
            </dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

function MoneyCard({
  icon,
  label,
  value,
  hint,
  tone,
}: {
  icon: IconName;
  label: string;
  value: string;
  hint: string;
  tone?: "good" | "bad";
}) {
  return (
    <div className="rounded-xl border border-line bg-ink-900/60 p-4">
      <div className="flex items-start gap-3">
        <span className="grid size-9 shrink-0 place-items-center rounded-lg border border-turf-400/20 bg-turf-500/10 text-turf-300">
          <Icon name={icon} className="size-4" />
        </span>
        <div className="min-w-0 flex-1">
          <p className="font-mono text-[9px] tracking-widest text-mist-500 uppercase">{label}</p>
          <p
            className={`mt-0.5 truncate text-[17px] font-semibold tracking-tight ${
              tone === "good"
                ? "text-turf-300"
                : tone === "bad"
                  ? "text-loss-300"
                  : "text-mist-100"
            }`}
          >
            {value}
          </p>
          <p className="mt-1 text-[10px] text-mist-500">{hint}</p>
        </div>
      </div>
    </div>
  );
}

/* ---- date helpers ---- */

function localDayKey(date: Date): string {
  const month = String(date.getMonth() + 1).padStart(2, "0");
  const day = String(date.getDate()).padStart(2, "0");
  return `${date.getFullYear()}-${month}-${day}`;
}

function weekStartFor(date: Date): Date {
  const start = new Date(date);
  start.setHours(0, 0, 0, 0);
  const offset = (start.getDay() + 6) % 7;
  start.setDate(start.getDate() - offset);
  return start;
}

function weekBoundsFor(week: string): { start: number; end: number } | null {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(week);
  if (!match) return null;
  const start = new Date(Number(match[1]), Number(match[2]) - 1, Number(match[3]));
  if (Number.isNaN(start.getTime())) return null;
  const end = new Date(start);
  end.setDate(end.getDate() + 7);
  return { start: start.getTime(), end: end.getTime() };
}

function formatWeekRange(start: Date): string {
  const end = new Date(start);
  end.setDate(end.getDate() + 6);
  const fmt = (d: Date) => d.toLocaleDateString("en-GB", { day: "numeric", month: "short" });
  return `${fmt(start)} - ${fmt(end)}`;
}

function weekOptionLabel(week: string, count: number): string {
  const bounds = weekBoundsFor(week);
  if (!bounds) return week;
  const start = new Date(bounds.start);
  const current = localDayKey(weekStartFor(new Date()));
  const previous = new Date();
  previous.setDate(previous.getDate() - 7);
  const last = localDayKey(weekStartFor(previous));
  const range = formatWeekRange(start);
  let label: string;
  if (week === current) label = `This week · ${range}`;
  else if (week === last) label = `Last week · ${range}`;
  else label = `Week of ${range}`;
  return count > 0 ? `${label} · ${count} pick${count === 1 ? "" : "s"}` : label;
}

function rangePlaceholder(range: RangeKey): string {
  switch (range) {
    case "today":
      return "Today";
    case "month":
      return "This month";
    case "all":
      return "All dates";
    default:
      return "This week";
  }
}

function rangeStartFor(range: RangeKey): number | null {
  if (range === "all") return null;
  const start = new Date();
  start.setHours(0, 0, 0, 0);
  if (range === "lastmonth") {
    start.setDate(1);
    start.setMonth(start.getMonth() - 1);
    return start.getTime();
  }
  if (range === "week") {
    const offset = (start.getDay() + 6) % 7;
    start.setDate(start.getDate() - offset);
  } else if (range === "month") {
    start.setDate(1);
  }
  return start.getTime();
}
