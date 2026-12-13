"use client";

import Link from "next/link";
import { usePathname, useSearchParams } from "next/navigation";
import {
  Suspense,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import {
  faArrowDownWideShort,
  faArrowDown,
  faArrowTrendUp,
  faArrowUp,
  faArrowsRotate,
  faBell,
  faBellSlash,
  faBullseye,
  faChartLine,
  faCircleInfo,
  faClockRotateLeft,
  faCoins,
  faFilePen,
  faFlag,
  faGaugeHigh,
  faFutbol,
  faLayerGroup,
  faMagnifyingGlass,
  faPlus,
  faStar,
  faXmark,
  faTrashCan,
  faTriangleExclamation,
  faUser,
  faCalendarDay,
  faFileCsv,
  faFilterCircleXmark,
  type IconDefinition,
} from "@fortawesome/free-solid-svg-icons";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";

import { LoadingNote } from "@/components/loading-note";
import { SiteHeader } from "@/components/site-header";
import { TeamCrest } from "@/components/team-crest";
import {
  absoluteAsset,
  createPaperSlip,
  deletePaperPick,
  flagUrl,
  formatAge,
  formatMoney,
  getLiveCorners,
  type BestPick,
  type BoardTeamForm,
  type CornerSort,
  type LiveCornerMatch,
  type LiveCorners,
} from "@/lib/api";
import { useApiData } from "@/lib/use-api";
import { useCornerAlerts } from "@/features/corners/use-corner-alerts";
import { useCornerFavorites } from "@/features/corners/use-corner-favorites";
import { useValueAlerts } from "@/features/corners/use-value-alerts";
import { useAuthUser } from "@/features/auth/use-auth-user";
import { MatchSnapshot } from "@/features/corners/match-snapshot";
import { CornerLines } from "@/features/corners/corner-lines";
import { PaperPickForm } from "@/features/corners/paper-pick-form";

// BOARD_LINE is the fallback an early match uses before it has a read of its
// own. Cards compare pace against their qualifying line, so most never touch
// this value.
const BOARD_LINE = 9.5;
const MIN_RECOMMENDATION_ODDS = 1.8;

// A slip leg is a priced line the person selected for an accumulator. The API
// freezes the real price again when the slip is recorded, so these values are
// only what the tray shows while the selection is being made.
type SlipLeg = {
  eventId: number;
  side: "over" | "under";
  line: number;
  odds: number;
  home: string;
  away: string;
  competition: string;
  chance: number | null;
  formSample: number;
  priorSource: string;
  capturedAt: string | null;
  minute: number | null;
  totalCorners: number | null;
};

export default function CornersPage() {
  // useSearchParams needs a boundary in a static export.
  return (
    <Suspense
      fallback={
        <>
          <SiteHeader />
          <main className="w-full px-4 py-8 sm:px-6 lg:px-8">
            <LoadingNote label="Reading live matches…" />
          </main>
        </>
      }
    >
      <CornersView />
    </Suspense>
  );
}

function CornersView() {
  const searchParams = useSearchParams();
  const pathname = usePathname();

  const [search, setSearch] = useState(() => searchParams.get("q") ?? "");
  const [sort, setSort] = useState<CornerSort>(
    () => (searchParams.get("sort") as CornerSort) ?? "remaining",
  );
  const [then, setThen] = useState<CornerSort | "">(
    () => (searchParams.get("then") as CornerSort) ?? "",
  );
  const sortParam = then ? `${sort},${then}` : sort;
  const { data, loading, error, reload, cachedAt, attempts } = useApiData<LiveCorners | null>(
    `live-corners:${sortParam}`,
    () => getLiveCorners(BOARD_LINE, sortParam, readFollowedIds()),
    { refreshMs: 30000 },
  );

  const [slipLegs, setSlipLegs] = useState<SlipLeg[]>([]);
  const [slipSaving, setSlipSaving] = useState(false);
  const [slipNotice, setSlipNotice] = useState<string | null>(null);
  const [slipNoticeAt, setSlipNoticeAt] = useState<number | null>(null);
  const { user, ready: authReady } = useAuthUser();
  const stake = user?.paper_stake && user.paper_stake > 0 ? user.paper_stake : 1000;

  const matches = data?.matches ?? [];
  const recommendedPicks = data?.best_picks ?? [];
  const recommendationOdds = recommendedPicks.reduce((total, pick) => total * pick.odds, 1);
  // Recheck every board refresh: a recommendation disappears if its prices
  // no longer meet the user's minimum of 90% of 2.00 combined odds.
  const showRecommendation = !error && recommendedPicks.length === 2 &&
    recommendedPicks.every((pick) =>
      Number.isFinite(pick.odds) && pick.odds > 1 &&
      pick.freshness === "fresh" && pick.price_captured_at !== null,
    ) && recommendationOdds >= MIN_RECOMMENDATION_ODDS * (1 - Number.EPSILON);
  const [recommendationNotifications, setRecommendationNotifications] = useState<NotificationPermission | "unsupported" | "loading">("loading");
  const [autoPlayedSlipId, setAutoPlayedSlipId] = useState<number | null>(null);
  const autoPlayAttempts = useRef(new Set<string>());
  const [nowTick, setNowTick] = useState(Date.now());
  useEffect(() => {
    setRecommendationNotifications(typeof Notification === "undefined" ? "unsupported" : Notification.permission);
  }, []);
  useEffect(() => {
    if (!showRecommendation || recommendationNotifications !== "granted") return;
    const key = recommendedPicks.map((pick) => pick.event_id).sort((a, b) => a - b).join(":");
    try {
      if (window.localStorage.getItem("oddsvault:recommended-slip-notified") === key) return;
      const notification = new Notification("A profitable-odds slip is available", {
        body: `${recommendedPicks.map((pick) => `${pick.home} v ${pick.away}`).join(" · ")} · ${recommendationOdds.toFixed(2)} combined odds`,
        tag: `recommended-slip-${key}`,
      });
      window.localStorage.setItem("oddsvault:recommended-slip-notified", key);
      notification.onclick = () => {
        window.focus();
        notification.close();
      };
    } catch {
      // The recommendation remains visible in the Corners page.
    }
  }, [recommendationNotifications, recommendationOdds, recommendedPicks, showRecommendation]);
  useEffect(() => {
    if (!showRecommendation || !authReady || !user) return;
    const key = recommendedPicks
      .map((pick) => `${pick.event_id}:${pick.side}:${pick.line}`)
      .sort()
      .join("|");
    if (autoPlayAttempts.current.has(key)) return;
    let recorded: string[] = [];
    try {
      recorded = JSON.parse(window.localStorage.getItem("oddsvault:auto-played-recommendations") ?? "[]") as string[];
    } catch {
      recorded = [];
    }
    if (recorded.includes(key)) return;
    autoPlayAttempts.current.add(key);
    void createPaperSlip(
      recommendedPicks.map((pick) => ({
        event_id: pick.event_id,
        side: pick.side,
        line: pick.line,
      })),
    ).then((slip) => {
      recorded = [...recorded.filter((entry) => entry !== key), key].slice(-100);
      try {
        window.localStorage.setItem("oddsvault:auto-played-recommendations", JSON.stringify(recorded));
      } catch {
        // The successful server record is still shown even if browser storage is unavailable.
      }
      setAutoPlayedSlipId(slip.id);
      setSlipNotice(`Recommendation automatically recorded as Slip #${slip.id} at ${slip.combined_odds.toFixed(3)} combined odds.`);
      setSlipNoticeAt(Date.now());
    }).catch((cause: unknown) => {
      autoPlayAttempts.current.delete(key);
      setSlipNotice(cause instanceof Error ? `Could not auto-record the recommendation: ${cause.message}` : "Could not auto-record the recommendation.");
      setSlipNoticeAt(Date.now());
    });
  }, [authReady, recommendedPicks, showRecommendation, user]);
  const enableRecommendationNotifications = async () => {
    if (typeof Notification === "undefined") {
      setRecommendationNotifications("unsupported");
      return;
    }
    const permission = await Notification.requestPermission();
    setRecommendationNotifications(permission);
  };
  // Alerts are opt-in per match through the notify button. A recorded pick is a
  // note on the board and does not subscribe to its corners.
  const alerts = useCornerAlerts(matches, BOARD_LINE);
  // A price that sits well under the model's chance is worth a clickable
  // alert, separate from the per-match count watches.
  const valueAlerts = useValueAlerts(matches);
  const [valueAlertAt, setValueAlertAt] = useState<number | null>(null);
  useEffect(() => {
    if (valueAlerts.alert) setValueAlertAt(Date.now());
    else setValueAlertAt(null);
  }, [valueAlerts.alert]);
  const [alertsNoticeAt, setAlertsNoticeAt] = useState<number | null>(null);
  useEffect(() => {
    if (alerts.notice) setAlertsNoticeAt(Date.now());
    else setAlertsNoticeAt(null);
  }, [alerts.notice]);
  const favorites = useCornerFavorites(matches);

  // The slip tray holds the lines selected for one accumulator. Selecting the
  // same line again removes it; the single-pick recorder stays independent.
  const addSlipLeg = useCallback((leg: SlipLeg) => {
    const key = `${leg.eventId}:${leg.side}:${leg.line}`;
    setSlipLegs((current) => {
      if (current.some((l) => `${l.eventId}:${l.side}:${l.line}` === key)) {
        return current.filter((l) => `${l.eventId}:${l.side}:${l.line}` !== key);
      }
      if (current.length >= 5) {
        setSlipNotice("A slip holds up to 5 legs. Record this one first.");
        setSlipNoticeAt(Date.now());
        return current;
      }
      return [...current, leg];
    });
  }, []);

  const addMatchToSlip = useCallback(
    (match: LiveCornerMatch, side: "over" | "under", line: number) => {
      const odds = match.corner_odds;
      if (!odds || odds.status !== "available" || odds.freshness !== "fresh") {
        setSlipNotice("1xBet has no fresh price on that match.");
        setSlipNoticeAt(Date.now());
        return;
      }
      const quote = odds.quotes.find(
        (q) =>
          q.side === side &&
          q.line === line &&
          q.status === "available" &&
          q.decimal_odds !== null,
      );
      if (!quote?.decimal_odds) {
        setSlipNotice("That line is not priced on 1xBet.");
        setSlipNoticeAt(Date.now());
        return;
      }
      const over = match.model_over?.[line.toFixed(1)] ?? null;
      const chance = over === null ? null : side === "over" ? over : 1 - over;
      let formSample = 0;
      if (match.home_form && match.home_form.sample >= 3) {
        formSample += match.home_form.sample;
      }
      if (match.away_form && match.away_form.sample >= 3) {
        formSample += match.away_form.sample;
      }
      addSlipLeg({
        eventId: match.event_id,
        side,
        line,
        odds: quote.decimal_odds,
        home: match.home.name,
        away: match.away.name,
        competition: match.competition,
        chance,
        formSample,
        priorSource: match.prior_source ?? "neutral",
        capturedAt: odds.captured_at ?? null,
        minute: match.minute,
        totalCorners: match.total_corners,
      });
    },
    [addSlipLeg],
  );

  const addBestPickToSlip = useCallback(
    (pick: BestPick) => {
      addSlipLeg({
        eventId: pick.event_id,
        side: pick.side,
        line: pick.line,
        odds: pick.odds,
        home: pick.home,
        away: pick.away,
        competition: pick.competition,
        chance: pick.model_probability,
        formSample: pick.form_sample,
        priorSource: pick.prior_source,
        capturedAt: pick.price_captured_at,
        minute: pick.minute,
        totalCorners: pick.total_corners,
      });
    },
    [addSlipLeg],
  );

  const combinedOdds = slipLegs.reduce((total, leg) => total * leg.odds, 1);

  async function recordSlip() {
    if (slipLegs.length < 2 || slipSaving) return;
    setSlipSaving(true);
    try {
      const slip = await createPaperSlip(
        slipLegs.map((leg) => ({
          event_id: leg.eventId,
          side: leg.side,
          line: leg.line,
        })),
      );
      setSlipLegs([]);
      setSlipNotice(
        `Slip #${slip.id} recorded at ${slip.combined_odds.toFixed(3)} combined odds.`,
      );
      setSlipNoticeAt(Date.now());
      reload();
    } catch (cause) {
      setSlipNotice(
        cause instanceof Error ? cause.message : "Could not record the slip.",
      );
      setSlipNoticeAt(Date.now());
    } finally {
      setSlipSaving(false);
    }
  }



  // A notification or value alert reveals the card it names instead of sending
  // the person to the bookmaker. When the card is filtered off the board, the
  // page reopens with ?event=<id> and focuses it once the data arrives.
  const [highlightId, setHighlightId] = useState<number | null>(null);
  const focusMatch = useCallback((eventId: number) => {
    const element = document.querySelector(
      `[data-corner-event="${eventId}"]`,
    );
    if (!element) return false;
    element.scrollIntoView({ behavior: "smooth", block: "center" });
    setHighlightId(eventId);
    window.setTimeout(() => {
      setHighlightId((current) => (current === eventId ? null : current));
    }, 3000);
    return true;
  }, []);
  const [onlyFollowed, setOnlyFollowed] = useState(
    () => searchParams.get("followed") === "1",
  );
  // The board is live-only: a followed match that has finished leaves the
  // board (and the Following view) once it is no longer live.
  const boardMatches = matches.filter(
    (match) => match.event_status !== "finished",
  );
  // Only still-live followed games count here: a followed match that has
  // finished drops out of the Following count (and the board view) once it
  // is no longer live.
  const boardCompetitions = useMemo(
    () => [...new Set(boardMatches.map((match) => match.competition))].sort(),
    [matches],
  );
  const liveFollowed = boardMatches.filter(
    (match) =>
      match.event_status !== "finished" && favorites.isFollowed(match.event_id),
  ).length;
  const [onlyRecorded, setOnlyRecorded] = useState(
    () => searchParams.get("recorded") === "1",
  );
  const [onlyPlayed, setOnlyPlayed] = useState(
    () => searchParams.get("played") === "1",
  );
  // Priced narrows the board to the games a bookmaker will actually take a bet
  // on right now, instead of the ones still waiting for a capture. The board
  // opens on that view, so a match without a current price has to be asked for.
  const [onlyPriced, setOnlyPriced] = useState(
    () =>
      searchParams.get("priced") !== "0" &&
      searchParams.get("recorded") !== "1",
  );
  const [pickNotice, setPickNotice] = useState<string | null>(null);
  const [pickNoticeAt, setPickNoticeAt] = useState<number | null>(null);

  useEffect(() => {
    const anyToast = pickNotice || slipNotice || alerts.notice || valueAlerts.alert;
    if (!anyToast) return;
    const id = setInterval(() => setNowTick(Date.now()), 1000);
    return () => clearInterval(id);
  }, [pickNotice, slipNotice, alerts.notice, valueAlerts.alert]);
  const [onlySide, setOnlySide] = useState<"none" | "over" | "under">(() => {
    const side = searchParams.get("side");
    return side === "over" || side === "under" ? side : "none";
  });
  // Kickoff month/year/rows filters, styled like the payroll filter bar:
  // preset pills on top, then Month / Year / Rows selects.
  const [todayOnly, setTodayOnly] = useState(
    () => searchParams.get("today") === "1",
  );
  const [competitionFilter, setCompetitionFilter] = useState(
    () => searchParams.get("competition") ?? "",
  );
  const [competitionQuery, setCompetitionQuery] = useState("");
  const [competitionOpen, setCompetitionOpen] = useState(false);
  const [rowsFilter, setRowsFilter] = useState(
    () => searchParams.get("rows") ?? "all",
  );
  const needle = search.trim().toLowerCase();
  const searched = needle
    ? boardMatches.filter((match) =>
        [match.home.name, match.away.name, match.competition]
          .join(" ")
          .toLowerCase()
          .includes(needle),
      )
    : boardMatches;
  const recordedCount = boardMatches.filter(
    (match) => (match.paper_picks?.length ?? 0) > 0,
  ).length;
  const overLineCount = boardMatches.filter(
    (match) => match.rec_over_line !== null,
  ).length;
  const underLineCount = boardMatches.filter(
    (match) => match.rec_under_line !== null,
  ).length;
  const playedCount = boardMatches.filter(
    (match) => (match.bet_history?.legs ?? 0) > 0,
  ).length;
  const pricedCount = boardMatches.filter(
    (match) =>
      hasAvailableOdds(match) && (match.paper_picks?.length ?? 0) === 0,
  ).length;
  // A priced match that already carries a recorded pick belongs to the Recorded
  // view, not this one, so the Priced count and list both leave it out.
  const pricedRecordedCount = boardMatches.filter(
    (match) =>
      hasAvailableOdds(match) && (match.paper_picks?.length ?? 0) > 0,
  ).length;
  const visible = searched
    .filter((match) => {
      if (!todayOnly && !competitionFilter) return true;
      const at = Date.parse(match.kickoff);
      if (Number.isNaN(at)) return false;
      const d = new Date(at);
      if (todayOnly) {
        const now = new Date();
        if (
          d.getFullYear() !== now.getFullYear() ||
          d.getMonth() !== now.getMonth() ||
          d.getDate() !== now.getDate()
        )
          return false;
      }
      if (competitionFilter && match.competition !== competitionFilter) return false;
      return true;
    })
    .filter((match) => !onlyFollowed || favorites.isFollowed(match.event_id))
    .filter(
      (match) => !onlyRecorded || (match.paper_picks?.length ?? 0) > 0,
    )
    .filter(
      (match) => !onlyPlayed || (match.bet_history?.legs ?? 0) > 0,
    )
    .filter(
      (match) =>
        !onlyPriced ||
        (hasAvailableOdds(match) && (match.paper_picks?.length ?? 0) === 0),
    )
    .filter((match) =>
      onlySide === "over"
        ? match.rec_over_line !== null
        : onlySide !== "under" || match.rec_under_line !== null,
    );
  // The Following view is a history as well as a live list: newest kickoff
  // first, so a match that just ended sits above the older ones.
  const ordered = onlyFollowed
    ? [...visible].sort(
        (a, b) => Date.parse(b.kickoff) - Date.parse(a.kickoff),
      )
    : visible;
  const capped =
    rowsFilter === "all"
      ? ordered
      : ordered.slice(0, Number(rowsFilter));

  const [editingId, setEditingId] = useState<number | null>(null);
  const [draft, setDraft] = useState("10");
  const [recordingId, setRecordingId] = useState<number | null>(null);
  const persistedRecorder = useRef(false);
  const restoredRecorder = useRef(false);
  const anchorRef = useRef<{ id: number | null; top: number | null }>({
    id: null,
    top: null,
  });
  const orderRef = useRef<number[]>([]);

  useEffect(() => {
    if (!persistedRecorder.current) {
      persistedRecorder.current = true;
      return;
    }
    try {
      if (recordingId === null) sessionStorage.removeItem("oddsvault:recording");
      else sessionStorage.setItem("oddsvault:recording", String(recordingId));
    } catch {
      // A blocked store only costs the reload restore.
    }
  }, [recordingId]);

  const orderedVisible = useMemo(() => {
    if (recordingId === null) {
      orderRef.current = capped.map((match) => match.event_id);
      return capped;
    }
    const byId = new Map(capped.map((match) => [match.event_id, match]));
    const kept = orderRef.current
      .map((id) => byId.get(id))
      .filter((match): match is LiveCornerMatch => Boolean(match));
    const keptIds = new Set(kept.map((match) => match.event_id));
    const out = [...kept, ...capped.filter((match) => !keptIds.has(match.event_id))];
    orderRef.current = out.map((match) => match.event_id);
    return out;
  }, [capped, recordingId]);

  // Compensate for layout shifts above the card being recorded, so a refresh
  // that removes or resizes other cards does not move it off screen.
  useLayoutEffect(() => {
    if (recordingId === null) {
      anchorRef.current = { id: null, top: null };
      return;
    }
    const element = document.querySelector<HTMLElement>(
      `[data-corner-event="${recordingId}"]`,
    );
    if (!element) return;
    const top = element.getBoundingClientRect().top;
    const previous = anchorRef.current;
    if (previous.id === recordingId && previous.top !== null) {
      const delta = top - previous.top;
      if (Math.abs(delta) > 6) window.scrollBy(0, delta);
    }
    anchorRef.current = {
      id: recordingId,
      top: element.getBoundingClientRect().top,
    };
  }, [orderedVisible, recordingId]);

  // Track the user's own scrolling so the anchor compares like with like.
  useEffect(() => {
    if (recordingId === null) return;
    let frame = 0;
    const track = () => {
      frame = 0;
      const element = document.querySelector<HTMLElement>(
        `[data-corner-event="${recordingId}"]`,
      );
      if (element) {
        anchorRef.current = {
          id: recordingId,
          top: element.getBoundingClientRect().top,
        };
      }
    };
    const onScroll = () => {
      if (!frame) frame = requestAnimationFrame(track);
    };
    window.addEventListener("scroll", onScroll, { passive: true });
    track();
    return () => {
      window.removeEventListener("scroll", onScroll);
      if (frame) cancelAnimationFrame(frame);
    };
  }, [recordingId]);

  // Restore the recorder once the first board payload arrives, so a reload
  // lands back on the same match.
  useEffect(() => {
    if (restoredRecorder.current || boardMatches.length === 0) return;
    restoredRecorder.current = true;
    try {
      const saved = Number(sessionStorage.getItem("oddsvault:recording"));
      if (saved && boardMatches.some((match) => match.event_id === saved)) {
        setRecordingId(saved);
      } else {
        sessionStorage.removeItem("oddsvault:recording");
      }
    } catch {
      // Ignore a blocked store.
    }
  }, [boardMatches]);

  // Every filter lives in the URL, so a reload or a shared link opens the same
  // view. Defaults are omitted to keep the address short.
  useEffect(() => {
    const params = new URLSearchParams();
    if (sort !== "remaining") params.set("sort", sort);
    if (then) params.set("then", then);
    if (search.trim()) params.set("q", search.trim());
    if (onlyRecorded) params.set("recorded", "1");
    if (onlyPlayed) params.set("played", "1");
    if (!onlyPriced) params.set("priced", "0");
    if (onlySide !== "none") params.set("side", onlySide);
    if (onlyFollowed) params.set("followed", "1");
    if (todayOnly) params.set("today", "1");
    if (competitionFilter) params.set("competition", competitionFilter);
    if (rowsFilter !== "all") params.set("rows", rowsFilter);
    const next = params.toString();
    // history.replaceState keeps the address shareable without a Next
    // navigation: a router.replace on a query-only change scrolls the board
    // back to the top, which throws away the card someone was reading.
    window.history.replaceState(null, "", next ? `${pathname}?${next}` : pathname);
  }, [
    sort,
    then,
    search,
    onlyRecorded,
    onlyPlayed,
    onlyPriced,
    onlySide,
    onlyFollowed,
    todayOnly,
    competitionFilter,
    rowsFilter,
    pathname,
  ]);

  // One place handles "show me this match": a value alert, a notification or a
  // ?event=<id> link. If the current filters hide the card, they clear so the
  // match can be shown rather than silently doing nothing.
  const [focusRequest, setFocusRequest] = useState<number | null>(() => {
    const raw = Number(searchParams.get("event"));
    return Number.isFinite(raw) && raw > 0 ? raw : null;
  });
  useEffect(() => {
    const onFocusRequest = (event: Event) => {
      const eventId = Number((event as CustomEvent<number>).detail);
      if (Number.isFinite(eventId) && eventId > 0) setFocusRequest(eventId);
    };
    window.addEventListener("oddsvault:focus-match", onFocusRequest);
    return () =>
      window.removeEventListener("oddsvault:focus-match", onFocusRequest);
  }, []);
  useEffect(() => {
    if (focusRequest === null || matches.length === 0) return;
    if (focusMatch(focusRequest)) {
      setFocusRequest(null);
      return;
    }
    if (onlyPriced || onlyRecorded || onlyPlayed || onlyFollowed || search.trim()) {
      setOnlyPriced(false);
      setOnlyRecorded(false);
      setOnlyPlayed(false);
      setOnlyFollowed(false);
      setSearch("");
    }
  }, [
    focusRequest,
    matches.length,
    onlyPriced,
    onlyRecorded,
    onlyPlayed,
    onlyFollowed,
    search,
    focusMatch,
  ]);

  useEffect(() => {
    if (!pickNotice) return;
    const timer = setTimeout(() => {
      setPickNotice(null);
      setPickNoticeAt(null);
    }, 6000);
    return () => clearTimeout(timer);
  }, [pickNotice]);

  // Reset restores the board's true defaults (priced view on, no date
  // filters, default sort), which the URL effect then writes as a clean
  // http://localhost:3000/corners/ address.
  function resetFilters() {
    setTodayOnly(false);
    setCompetitionFilter("");
    setOnlyPriced(true);
    setOnlyRecorded(false);
    setOnlyPlayed(false);
    setOnlyFollowed(false);
    setOnlySide("none");
    setRowsFilter("all");
    setSearch("");
    setSort("remaining");
    setThen("");
  }


  function openEditor(match: LiveCornerMatch) {
    const current = match.total_corners ?? 0;
    const existing = alerts.watches.find(
      (watch) => watch.eventId === match.event_id,
    );
    const paceLine = match.pace_line ?? BOARD_LINE;
    setDraft(String(existing?.threshold ?? Math.max(paceLine, current + 1)));
    setEditingId(match.event_id);
  }

  return (
    <>
      <SiteHeader />
      <main className={`w-full px-4 py-8 sm:px-6 lg:px-8 ${slipLegs.length > 0 ? "pb-40" : ""}`}>
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <p className="font-mono text-[11px] tracking-widest text-turf-300 uppercase">
              Live · Corners
            </p>
            <h1 className="mt-2 text-3xl font-bold tracking-tight">
              Corner pace board
            </h1>
            <p className="mt-2 max-w-2xl text-sm leading-relaxed text-mist-300">
              Corner counts refresh from the live provider every 30 seconds.
              Pace and projection are arithmetic from the current count, blended
              with each team&apos;s last-five corner totals, so a read exists from
              kickoff instead of waiting for the 15th minute. Matches whose
              provider publishes no corner count are not listed. The board opens
              on priced games you have not recorded yet; a recorded pick moves to
              the Recorded view.
            </p>
          </div>
        </div>

        <div className="mt-3 flex flex-wrap items-center gap-3">
          <p className="font-mono text-[10px] tracking-widest text-mist-500 uppercase">
            {data?.generated_at ? formatAge(data.generated_at) : "not loaded"} ·{" "}
            {visible.length !== boardMatches.length
              ? `${visible.length} of ${boardMatches.length} matches`
              : `${boardMatches.length} live ${boardMatches.length === 1 ? "match" : "matches"}`}
          </p>
          <span className="font-mono text-[10px] text-mist-500">
            {alerts.watches.length} watched · use the bell on a match to add one
          </span>
          {recommendationNotifications !== "granted" ? (
            <button
              type="button"
              onClick={() => void enableRecommendationNotifications()}
              disabled={recommendationNotifications === "loading" || recommendationNotifications === "unsupported" || recommendationNotifications === "denied"}
              title={recommendationNotifications === "unsupported" ? "This browser does not support notifications" : recommendationNotifications === "denied" ? "Allow notifications for OddsVault in your browser settings" : "Notify when a qualifying 2-game recommendation is available"}
              className="inline-flex items-center gap-1.5 rounded-lg border border-turf-400/30 px-2.5 py-1 font-mono text-[10px] tracking-widest text-turf-300 uppercase disabled:opacity-50"
            >
              <FontAwesomeIcon icon={faBell} className="size-2.5" />
              {recommendationNotifications === "denied" ? "allow notifications in browser" : recommendationNotifications === "unsupported" ? "notifications unavailable" : "notify me about recommendations"}
            </button>
          ) : null}
        </div>

        <div className="mt-3 rounded-xl border border-line bg-ink-900/60 p-3">
          <div className="flex flex-wrap items-center gap-2">
            {(
              [
                {
                  key: "today",
                  label: "Live",
                  icon: faCalendarDay,
                  active: todayOnly,
                  hint: "Show only matches kicking off today",
                  onToggle: () => setTodayOnly((value) => !value),
                },

              ] as const
            ).map((pill) => (
              <button
                key={pill.key}
                type="button"
                onClick={pill.onToggle}
                aria-pressed={pill.active}
                title={pill.hint}
                className={`inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-semibold transition ${
                  pill.active
                    ? "border-turf-400/60 bg-turf-500 text-ink-950"
                    : "border-line text-mist-200 hover:border-turf-400/40"
                }`}
              >
                <FontAwesomeIcon icon={pill.icon} className="size-3" />
                {pill.label}
              </button>
            ))}
            <span className="ml-auto flex gap-2">

              <button
                type="button"
                onClick={() => resetFilters()}
                className="inline-flex items-center gap-1.5 rounded-lg bg-loss-500 px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-loss-400"
              >
                <FontAwesomeIcon icon={faFilterCircleXmark} className="size-3" />
                Reset filters
              </button>
            </span>
          </div>
          <div className="mt-3 grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-7">
            <FilterCard
              label="All"
              value={boardMatches.length}
              icon={faLayerGroup}
              active={!onlyPriced && !onlyRecorded && !onlyPlayed && !onlyFollowed && onlySide === "none" && !todayOnly}
              hint="Show every live match"
              onToggle={() => {
                setOnlyPriced(false);
                setOnlyRecorded(false);
                setOnlyPlayed(false);
                setOnlyFollowed(false);
                setOnlySide("none");
                setTodayOnly(false);
              }}
            />
            <FilterCard
              label="Priced"
              value={pricedCount}
              icon={faCoins}
              active={onlyPriced}
              hint={onlyPriced ? "Show every live match again" : "Show only priced matches you have not recorded yet"}
              onToggle={() => {
                const next = !onlyPriced;
                if (next && onlyRecorded) setOnlyRecorded(false);
                setOnlyPriced(next);
              }}
            />
            <FilterCard
              label="Recorded"
              value={recordedCount}
              icon={faFilePen}
              active={onlyRecorded}
              hint={onlyRecorded ? "Show every live match again" : "Show only matches with a recorded paper pick"}
              onToggle={() => {
                const next = !onlyRecorded;
                if (next && onlyPriced) setOnlyPriced(false);
                setOnlyRecorded(next);
              }}
            />
            <FilterCard
              label="Over lines"
              value={overLineCount}
              icon={faFlag}
              active={onlySide === "over"}
              hint="Show only matches where the range clears an over line"
              onToggle={() => setOnlySide((value) => (value === "over" ? "none" : "over"))}
            />
            <FilterCard
              label="Under lines"
              value={underLineCount}
              icon={faBullseye}
              active={onlySide === "under"}
              hint="Show only matches where the range clears an under line"
              onToggle={() => setOnlySide((value) => (value === "under" ? "none" : "under"))}
            />
            <FilterCard
              label="Played"
              value={playedCount}
              icon={faClockRotateLeft}
              active={onlyPlayed}
              hint="Show only matches where your journal has a corner leg on this league or either team"
              onToggle={() => setOnlyPlayed((value) => !value)}
            />
            <FilterCard
              label="Following"
              value={liveFollowed}
              icon={faStar}
              active={onlyFollowed}
              hint={onlyFollowed ? "Show every live match again" : "Show only the matches you follow"}
              onToggle={() => setOnlyFollowed((value) => !value)}
            />
          </div>
          <div className="mt-3 flex flex-wrap items-end gap-2">
            <div className="relative flex flex-col gap-1">
              <span className="font-mono text-[10px] tracking-widest text-mist-500 uppercase">Competition</span>
              <input
                value={competitionQuery}
                onChange={(event) => {
                  setCompetitionQuery(event.target.value);
                  setCompetitionOpen(true);
                }}
                onFocus={() => setCompetitionOpen(true)}
                onBlur={() => setTimeout(() => setCompetitionOpen(false), 150)}
                placeholder={competitionFilter || "All competitions — type to search"}
                aria-label="Competition"
                className="w-[240px] rounded-lg border border-line bg-ink-950 px-2 py-1.5 text-xs text-mist-100 outline-none placeholder:text-mist-500"
              />
              {competitionOpen ? (
                <ul className="absolute top-full z-30 mt-1 max-h-56 w-[240px] overflow-auto rounded-lg border border-line bg-ink-900 py-1 shadow-xl">
                  <li>
                    <button
                      type="button"
                      onClick={() => {
                        setCompetitionFilter("");
                        setCompetitionQuery("");
                        setCompetitionOpen(false);
                      }}
                      className="block w-full px-2.5 py-1.5 text-left text-xs text-mist-200 hover:bg-raised"
                    >
                      All competitions
                    </button>
                  </li>
                  {boardCompetitions
                    .filter((name) =>
                      !competitionQuery ||
                      name.toLowerCase().includes(competitionQuery.toLowerCase()),
                    )
                    .map((name) => (
                      <li key={name}>
                        <button
                          type="button"
                          onClick={() => {
                            setCompetitionFilter(name);
                            setCompetitionQuery("");
                            setCompetitionOpen(false);
                          }}
                          className="block w-full truncate px-2.5 py-1.5 text-left text-xs text-mist-200 hover:bg-raised"
                          title={name}
                        >
                          {name}
                        </button>
                      </li>
                    ))}
                </ul>
              ) : null}
            </div>
            <label className="flex flex-col gap-1">
              <span className="font-mono text-[10px] tracking-widest text-mist-500 uppercase">Rows</span>
              <select
                value={rowsFilter}
                onChange={(event) => setRowsFilter(event.target.value)}
                className="rounded-lg border border-line bg-ink-950 px-2 py-1.5 text-xs text-mist-100 outline-none"
              >
                <option value="all" className="bg-ink-900">All rows</option>
                <option value="10" className="bg-ink-900">10 rows</option>
                <option value="25" className="bg-ink-900">25 rows</option>
                <option value="50" className="bg-ink-900">50 rows</option>
              </select>
            </label>
          </div>
          <div className="flex w-full flex-wrap items-center gap-2 sm:w-auto">
            <label className="flex items-center gap-2 rounded-xl border border-line bg-ink-900 px-3 py-2">
              <span className="flex items-center gap-1.5 font-mono text-[10px] tracking-widest text-mist-500 uppercase">
                <FontAwesomeIcon icon={faArrowDownWideShort} className="size-3" />
                Sort
              </span>
              <select
                value={sort}
                onChange={(event) => setSort(event.target.value as CornerSort)}
                className="bg-transparent font-mono text-sm text-mist-100 outline-none"
              >
                <option value="remaining" className="bg-ink-900">Most time left</option>
                <option value="remaining_asc" className="bg-ink-900">Least time left</option>
                <option value="projection" className="bg-ink-900">Highest projection</option>
                <option value="pace" className="bg-ink-900">Highest pace</option>
                <option value="corners" className="bg-ink-900">Most corners</option>
                <option value="competition" className="bg-ink-900">Competition A-Z</option>
                <option value="played" className="bg-ink-900">Most journal legs</option>
                <option value="played_league" className="bg-ink-900">Leagues I have played first</option>
                <option value="played_teams" className="bg-ink-900">Teams I have played first</option>
              </select>
            </label>
            <label className="flex items-center gap-2 rounded-xl border border-line bg-ink-900 px-3 py-2">
              <span className="flex items-center gap-1.5 font-mono text-[10px] tracking-widest text-mist-500 uppercase">
                <FontAwesomeIcon icon={faLayerGroup} className="size-3" />
                Then
              </span>
              <select
                value={then}
                onChange={(event) =>
                  setThen(event.target.value as CornerSort | "")
                }
                className="bg-transparent font-mono text-sm text-mist-100 outline-none"
              >
                <option value="" className="bg-ink-900">None</option>
                <option value="remaining" className="bg-ink-900">Most time left</option>
                <option value="remaining_asc" className="bg-ink-900">Least time left</option>
                <option value="projection" className="bg-ink-900">Highest projection</option>
                <option value="pace" className="bg-ink-900">Highest pace</option>
                <option value="corners" className="bg-ink-900">Most corners</option>
                <option value="competition" className="bg-ink-900">Competition A-Z</option>
                <option value="played" className="bg-ink-900">Most journal legs</option>
                <option value="played_league" className="bg-ink-900">Leagues I have played first</option>
                <option value="played_teams" className="bg-ink-900">Teams I have played first</option>
              </select>
            </label>
            <div className="relative w-full sm:w-auto sm:min-w-[200px] sm:flex-1">
              <FontAwesomeIcon
                icon={faMagnifyingGlass}
                className="pointer-events-none absolute top-1/2 left-3 size-3 -translate-y-1/2 text-mist-500"
              />
              <input
                value={search}
                onChange={(event) => setSearch(event.target.value)}
                placeholder="Search team or competition"
                aria-label="Search live matches"
                className="w-full rounded-xl border border-line bg-ink-900 py-2 pr-9 pl-9 text-sm text-mist-100 placeholder:text-mist-500 focus:border-turf-400/50 focus:outline-none"
              />
              {search && (
                <button
                  type="button"
                  onClick={() => setSearch("")}
                  aria-label="Clear search"
                  className="absolute top-1/2 right-2 grid size-6 -translate-y-1/2 place-items-center rounded-md text-mist-500 hover:bg-raised hover:text-mist-200"
                >
                  <FontAwesomeIcon icon={faXmark} className="size-2.5" />
                </button>
              )}
            </div>
            <button
              type="button"
              onClick={reload}
              title="Refresh corners"
              className="grid size-10 place-items-center rounded-xl border border-line text-mist-400 transition hover:border-white/20 hover:text-mist-100"
            >
              <FontAwesomeIcon icon={faArrowsRotate} className="size-3.5" />
            </button>
          </div>
        </div>

        {error && cachedAt ? (
          <div
            className="mt-3 flex flex-wrap items-center gap-3 rounded-xl border border-flag-400/30 bg-flag-400/[0.04] px-3 py-2"
            aria-busy={loading}
          >
            <FontAwesomeIcon
              icon={faCircleInfo}
              className="size-3 text-flag-400"
            />
            <div className="min-w-0 flex-1">
              <p className="text-xs leading-relaxed text-mist-300">
                Live updates paused. This is the board saved in this browser,{" "}
                {formatAge(cachedAt)}. It is reconnecting on its own; counts and
                prices are as old as that stamp.
              </p>
              <p className="mt-1 font-mono text-[10px] leading-relaxed text-flag-300/80">
                {loading
                  ? "checking the API now..."
                  : `last attempt: ${error}${attempts > 0 ? ` (retry ${attempts})` : ""}`}
              </p>
              <p className="mt-0.5 text-[10px] leading-relaxed text-mist-500">
                This is a server-side outage: retry succeeds once the API tunnel
                is back.
              </p>
            </div>
            <button
              type="button"
              onClick={reload}
              disabled={loading}
              className="rounded-lg border border-flag-400/40 px-2.5 py-1 font-mono text-[10px] tracking-widest text-flag-400 uppercase transition hover:bg-flag-400/10 disabled:cursor-wait disabled:opacity-60"
            >
              {loading ? "retrying..." : "retry now"}
            </button>
          </div>
        ) : null}

        {showRecommendation ? (
          <section className="mt-4 rounded-2xl border border-turf-400/30 bg-turf-500/[0.04] p-4">
            {(() => {
              const pairOdds = recommendationOdds;
              const pairReturn = stake * pairOdds;
              return (
                <div className="mb-3 flex flex-wrap items-center gap-x-5 gap-y-2 rounded-xl border border-turf-400/20 bg-ink-950/40 px-3 py-2.5">
                  <div>
                    <p className="font-mono text-[9px] tracking-widest text-mist-500 uppercase">2-leg combined odds</p>
                    <p className="font-mono text-sm font-bold tabular-nums text-turf-200">{pairOdds.toFixed(3)}×</p>
                  </div>
                  <div>
                    <p className="font-mono text-[9px] tracking-widest text-mist-500 uppercase">stake</p>
                    <p className="font-mono text-sm font-bold tabular-nums text-mist-100">{formatMoney(stake)}</p>
                  </div>
                  <div>
                    <p className="font-mono text-[9px] tracking-widest text-mist-500 uppercase">potential return</p>
                    <p className="font-mono text-sm font-bold tabular-nums text-turf-200">{formatMoney(pairReturn)}</p>
                  </div>
                  <div>
                    <p className="font-mono text-[9px] tracking-widest text-mist-500 uppercase">potential winnings</p>
                    <p className="font-mono text-sm font-bold tabular-nums text-turf-200">{formatMoney(pairReturn - stake)}</p>
                  </div>
                  <p className="ml-auto text-[9px] text-mist-500">Live prices · returns are estimates, not settled results</p>
                </div>
              );
            })()}
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div>
                <p className="font-mono text-[10px] tracking-widest text-turf-300 uppercase">
                  Emife slip profile · 2 legs · minimum 1.80 combined odds
                </p>
                <p className="mt-1 max-w-2xl text-xs leading-relaxed text-mist-400">
                  Two matches ranked by model chance, targeting combined odds around 2.00. This recommendation is shown only while fresh prices total at least 1.80. Model probabilities do not guarantee a win. Add both to build a 2-game slip.
                </p>
              </div>
              <button
                type="button"
                onClick={() => recommendedPicks.forEach(addBestPickToSlip)}
                disabled={slipLegs.length + recommendedPicks.length > 5}
                className="inline-flex shrink-0 items-center gap-1.5 rounded-lg border border-turf-400/50 bg-turf-500/10 px-3 py-1.5 font-mono text-[10px] tracking-widest text-turf-200 uppercase transition hover:bg-turf-500/20 disabled:cursor-not-allowed disabled:opacity-50"
              >
                <FontAwesomeIcon icon={faPlus} className="size-2.5" />
                add both to slip
              </button>
            </div>
            <div className="mt-3 grid gap-2 sm:grid-cols-2">
              {recommendedPicks.map((pick) => {
                const key = `${pick.event_id}:${pick.side}:${pick.line}`;
                const inSlip = slipLegs.some(
                  (l) => `${l.eventId}:${l.side}:${l.line}` === key,
                );
                return (
                  <div
                    key={key}
                    className="rounded-xl border border-line bg-ink-900/60 p-3"
                  >
                    <p className="truncate text-xs font-semibold text-mist-100">
                      {pick.home} v {pick.away}
                    </p>
                    <p className="mt-0.5 truncate font-mono text-[9px] tracking-widest text-mist-500 uppercase">
                      {pick.competition}
                    </p>
                    <div className="mt-2 flex flex-wrap items-baseline gap-2">
                      <span className="font-mono text-sm font-bold text-turf-200 uppercase">
                        {pick.side} {pick.line}
                      </span>
                      <span className="font-mono text-xs text-mist-300">
                        @ {pick.odds.toFixed(3)}
                      </span>
                      <span className="ml-auto font-mono text-sm font-bold text-turf-100">
                        {Math.round(pick.model_probability * 100)}%
                      </span>
                    </div>
                    <p className="mt-1 font-mono text-[9px] leading-relaxed text-mist-500">
                      n={pick.form_sample} ·{" "}
                      {pick.prior_source === "neutral"
                        ? "neutral prior, no form sample"
                        : "form matches"}{" "}
                      · {pick.minute ?? "?"}&apos; · {pick.total_corners ?? "?"}{" "}
                      corners ·{" "}
                      {pick.price_captured_at
                        ? formatAge(pick.price_captured_at)
                        : "no capture"}{" "}
                      · {pick.freshness}
                      {pick.model_risk ? " · early read" : ""}
                    </p>
                    <button
                      type="button"
                      onClick={() => addBestPickToSlip(pick)}
                      className={`mt-2 rounded-lg border px-2.5 py-1 font-mono text-[9px] tracking-widest uppercase transition ${
                        inSlip
                          ? "border-flag-400/40 text-flag-400 hover:bg-flag-400/10"
                          : "border-line text-mist-300 hover:border-turf-400/50 hover:text-turf-200"
                      }`}
                    >
                      {inSlip ? "remove from slip" : "add to slip"}
                    </button>
                  </div>
                );
              })}
            </div>
          </section>
        ) : null}

        {(!cachedAt && error) || (!loading && data === null && !cachedAt) ? (
          <div className="mt-6 rounded-2xl border border-flag-400/30 bg-flag-400/[0.04] p-6">
            <p className="text-sm font-medium text-flag-400">
              Unable to load live corners.
            </p>
            <p className="mt-1 text-xs text-mist-400">
              {error ?? "The API did not respond. This is usually the tunnel or the network, not an empty board."}
            </p>
            <button
              type="button"
              onClick={reload}
              disabled={loading}
              className="mt-3 inline-flex items-center gap-2 rounded-lg border border-flag-400/40 px-3 py-1.5 text-xs font-semibold text-flag-400 transition hover:bg-flag-400/10 disabled:cursor-wait disabled:opacity-60"
            >
              <FontAwesomeIcon icon={faArrowsRotate} className="size-3" />
              {loading ? "retrying..." : "Try again"}
            </button>
          </div>
        ) : loading && !data ? (
          <LoadingNote label="Reading live matches…" />
        ) : boardMatches.length === 0 ? (
          <div className="mt-6 rounded-2xl border border-line bg-ink-900/60 p-6">
            <p className="text-sm font-medium text-mist-100">
              No football matches are live right now.
            </p>
            <p className="mt-1 max-w-2xl text-xs leading-relaxed text-mist-400">
              This board only lists matches the live provider is covering. It
              fills in as games kick off; nothing is simulated in the meantime.
            </p>
          </div>
        ) : onlySide !== "none" && visible.length === 0 ? (
          <div className="mt-6 rounded-2xl border border-line bg-ink-900/60 p-6">
            <p className="text-sm font-medium text-mist-100">
              No live match clears an {onlySide} line right now.
            </p>
            <p className="mt-1 max-w-2xl text-xs leading-relaxed text-mist-400">
              Every projection range is crossing the standard {onlySide} lines.
              That is a pass, not a gap: widen the range only when the minute and
              corner count justify it.
            </p>
            <button
              type="button"
              onClick={() => setOnlySide("none")}
              className="mt-3 rounded-lg border border-line px-3 py-1.5 text-xs font-semibold text-mist-200 hover:border-white/20 hover:text-mist-100"
            >
              Show all live matches
            </button>
          </div>
        ) : !needle && onlyPriced && visible.length === 0 ? (
          <div className="mt-6 rounded-2xl border border-line bg-ink-900/60 p-6">
            <p className="text-sm font-medium text-mist-100">
              {pricedRecordedCount > 0
                ? "Every priced match already has a recorded pick."
                : "No live match has a usable corner price right now."}
            </p>
            <p className="mt-1 max-w-2xl text-xs leading-relaxed text-mist-400">
              {pricedRecordedCount > 0
                ? "Those games now live in Recorded, where you can edit or check the pick. A recorded match leaves this view so the board only shows what is still waiting on you."
                : "1xBet has not quoted corners for the games on this board yet, or the last capture is stale. Prices are captured on a timer and only count here while they are fresh."}
            </p>
            <button
              type="button"
              onClick={() => {
                setOnlyPriced(false);
                if (pricedRecordedCount > 0) setOnlyRecorded(true);
              }}
              className="mt-3 rounded-lg border border-line px-3 py-1.5 text-xs font-semibold text-mist-200 hover:border-white/20 hover:text-mist-100"
            >
              {pricedRecordedCount > 0 ? "Show recorded matches" : "Show all live matches"}
            </button>
          </div>
        ) : onlyRecorded && visible.length === 0 ? (
          <div className="mt-6 rounded-2xl border border-line bg-ink-900/60 p-6">
            <p className="text-sm font-medium text-mist-100">
              No live match has a recorded paper pick right now.
            </p>
            <p className="mt-1 max-w-2xl text-xs leading-relaxed text-mist-400">
              Record one with the record button on a card, or open the paper
              picks page to see settled ones.
            </p>
            <button
              type="button"
              onClick={() => setOnlyRecorded(false)}
              className="mt-3 rounded-lg border border-line px-3 py-1.5 text-xs font-semibold text-mist-200 hover:border-white/20 hover:text-mist-100"
            >
              Show all live matches
            </button>
          </div>
        ) : onlyPlayed && visible.length === 0 ? (
          <div className="mt-6 rounded-2xl border border-line bg-ink-900/60 p-6">
            <p className="text-sm font-medium text-mist-100">
              No live match has a corner leg from your journal.
            </p>
            <p className="mt-1 max-w-2xl text-xs leading-relaxed text-mist-400">
              Nothing is linked to a live league or team right now. The board
              shows only legs already imported into the journal, not games you
              watched.
            </p>
            <button
              type="button"
              onClick={() => setOnlyPlayed(false)}
              className="mt-3 rounded-lg border border-line px-3 py-1.5 text-xs font-semibold text-mist-200 hover:border-white/20 hover:text-mist-100"
            >
              Show all live matches
            </button>
          </div>
        ) : onlyFollowed && visible.length === 0 ? (
          <div className="mt-6 rounded-2xl border border-line bg-ink-900/60 p-6">
            <p className="text-sm font-medium text-mist-100">
              None of your followed matches is live right now.
            </p>
            <p className="mt-1 max-w-2xl text-xs leading-relaxed text-mist-400">
              Followed matches are stored in this browser and only appear while
              the match is live. Once it leaves the live board it drops off the
              card list.
            </p>
            <button
              type="button"
              onClick={() => setOnlyFollowed(false)}
              className="mt-3 rounded-lg border border-line px-3 py-1.5 text-xs font-semibold text-mist-200 hover:border-white/20 hover:text-mist-100"
            >
              Show all live matches
            </button>
          </div>
        ) : visible.length === 0 ? (
          <div className="mt-6 rounded-2xl border border-line bg-ink-900/60 p-6">
            <p className="text-sm font-medium text-mist-100">
              {searched.length === 0
                ? `No live match matches “${search.trim()}”.`
                : `No match matches “${search.trim()}” with the current filters.`}
            </p>
            <p className="mt-1 text-xs text-mist-400">
              {searched.length === 0
                ? `The search covers team and competition names on the board only. Clear it to see all ${boardMatches.length} matches.`
                : "The search found matches, but the active filters hide them. Clear the search or switch a filter off to see them."}
            </p>
            <button
              type="button"
              onClick={() => setSearch("")}
              className="mt-3 rounded-lg border border-line px-3 py-1.5 text-xs font-semibold text-mist-200 hover:border-white/20 hover:text-mist-100"
            >
              Clear search
            </button>
          </div>
        ) : (
          <div className="mt-6 space-y-3">
            {orderedVisible.map((match) => (
              <MatchCard
                key={match.event_id}
                match={match}
                highlighted={highlightId === match.event_id}
                line={match.pace_line ?? BOARD_LINE}
                watched={alerts.isWatched(match.event_id)}
                followed={favorites.isFollowed(match.event_id)}
                onToggleFollow={() => favorites.toggle(match)}
                threshold={
                  alerts.watches.find((watch) => watch.eventId === match.event_id)
                    ?.threshold ?? null
                }
                editing={editingId === match.event_id}
                draft={draft}
                onOpenEditor={() => openEditor(match)}
                onDraft={setDraft}
                onClose={() => setEditingId(null)}
                onSave={() => {
                  void alerts.setWatch(match, Number(draft));
                  setEditingId(null);
                }}
                onRemove={() => {
                  alerts.removeWatch(match.event_id);
                  setEditingId(null);
                }}
                recording={recordingId === match.event_id}
                onOpenRecord={() =>
                  setRecordingId((value) =>
                    value === match.event_id ? null : match.event_id,
                  )
                }
                onCloseRecord={() => setRecordingId(null)}
                onPickSaved={(message) => {
                  setPickNotice(message);
                  reload();
                }}
                onDeletePick={async (id) => {
                  if (!window.confirm("Delete this recorded paper pick?")) return;
                  const deleted = await deletePaperPick(id);
                  if (!deleted) {
                    setPickNotice("Could not delete this paper pick. Please try again.");
                    return;
                  }
                  setPickNotice("Paper pick deleted.");
                  reload();
                }}
                onAddToSlip={addMatchToSlip}
              />
            ))}
          </div>
        )}

        <section className="mt-8 rounded-2xl border border-line bg-ink-900/50 p-5">
          <h2 className="text-sm font-semibold text-mist-100">How to pick a line</h2>
          <p className="mt-1 text-xs text-mist-500">
            The board narrows the market to a shortlist; it does not place a bet.
            Work in this order.
          </p>
          <ol className="mt-3 grid gap-2 text-xs leading-relaxed text-mist-300 sm:grid-cols-2">
            <li>
              <strong className="text-mist-100">1. Start with the card&apos;s pick.</strong>{" "}
              The Over line or Under line tile is the one line the whole likely
              range clears. If both read pass, the board has no pick: the range
              still spans the market.
            </li>
            <li>
              <strong className="text-mist-100">2. Compare price with chance.</strong>{" "}
              1 divided by the decimal odds is the chance the market is asking
              for. At 1.80 that is 56%. A line is only worth taking when the
              model chance is clearly above it; a 2 or 3 point gap is noise. The
              model chance is an extrapolation from the current count, not a
              fitted forecast.
            </li>
            <li>
              <strong className="text-mist-100">3. Check the flags first.</strong>{" "}
              Early pace, early projection, a stale price or a match with no
              corner counted means the model has little to work with. Watch
              those, do not play them.
            </li>
            <li>
              <strong className="text-mist-100">4. A high chance is not value.</strong>{" "}
              Under 4.5 at 1.04 wins almost every time and gives back the lot on
              the one that does not. The book&apos;s margin lives in short prices.
            </li>
          </ol>
        </section>

        <section className="mt-8 rounded-2xl border border-line bg-ink-900/50 p-5">
          <h2 className="text-sm font-semibold text-mist-100">Line guide</h2>
          <p className="mt-1 text-xs text-mist-500">
            Base rates from 338 finished matches with final corner counts. This
            is the neutral reference, before any team or live read.
          </p>
          <div className="mt-3 grid grid-cols-3 gap-1.5 sm:grid-cols-6">
            {[
              { line: 8.5, over: 61 },
              { line: 9.5, over: 48 },
              { line: 10.5, over: 38 },
              { line: 11.5, over: 30 },
              { line: 12.5, over: 22 },
              { line: 13.5, over: 16 },
            ].map((row) => (
              <div
                key={row.line}
                className="rounded-lg border border-line bg-ink-950/40 px-2 py-1.5"
              >
                <p className="font-mono text-[9px] tracking-widest text-mist-500 uppercase">
                  {row.line}
                </p>
                <p className="font-mono text-sm tabular-nums text-mist-100">
                  {row.over}%
                </p>
                <p className="font-mono text-[9px] text-mist-500 uppercase">
                  over
                </p>
              </div>
            ))}
          </div>
          <ul className="mt-3 space-y-1 text-[11px] leading-relaxed text-mist-300">
            <li>
              <strong className="text-mist-100">Overs</strong> are priced sensibly
              at 8.5 or 9.5; over 10.5 lands only 38% of the time.
            </li>
            <li>
              <strong className="text-mist-100">Unders</strong> belong at 11.5 or
              12.5. Line 10 is the median, so it carries no edge either way.
            </li>
            <li>
              <strong className="text-mist-100">At 60 minutes:</strong> if the
              favourite leads, unders are the side (21% of those matches went over
              10.5); if it is level or behind, overs (62% went over 9.5).
            </li>
          </ul>
        </section>

        <section className="mt-8 rounded-2xl border border-line bg-ink-900/50 p-5">
          <h2 className="flex items-center gap-2 text-sm font-semibold text-mist-100">
            <FontAwesomeIcon icon={faCircleInfo} className="size-3 text-mist-500" />
            How to read the pace
          </h2>
          <ul className="mt-3 grid gap-2 text-xs leading-relaxed text-mist-300 sm:grid-cols-2">
            <li>
              <strong className="text-mist-100">Projected</strong> blends the
              rate this match is setting with each team&apos;s last-five corner
              totals, then projects it to 90. It is an extrapolation, not a
              prediction.
            </li>
            <li>
              <strong className="text-mist-100">Prior</strong> is the historical
              total the blend started from: the two teams&apos; recent averages,
              or a neutral 9.5 when neither has three finished matches on file.
            </li>
            <li>
              <strong className="text-mist-100">Above pace</strong> means the
              match is adding corners faster than the card&apos;s own read line
              requires. Below pace is the reverse.
            </li>
            <li>
              Before the 15th the read leans on the prior and is labelled early,
              because the live sample is still thin. A missing corner count is
              never treated as zero.
            </li>
          </ul>
        </section>
      {slipLegs.length > 0 ? (
        <div className="fixed inset-x-0 bottom-0 z-40 border-t border-turf-400/40 bg-ink-900/95 px-4 py-3 shadow-2xl backdrop-blur">
          <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-x-4 gap-y-2">
            <div className="flex min-w-0 flex-1 flex-wrap items-center gap-1.5">
              <span className="font-mono text-[10px] tracking-widest text-turf-300 uppercase">
                slip · {slipLegs.length} {slipLegs.length === 1 ? "leg" : "legs"}
              </span>
              {slipLegs.map((leg) => (
                <span
                  key={`${leg.eventId}:${leg.side}:${leg.line}`}
                  className="inline-flex max-w-full items-center gap-1.5 rounded-md border border-line bg-ink-950/60 px-2 py-1 font-mono text-[10px] text-mist-200"
                >
                  <span className="max-w-[9rem] truncate">
                    {leg.home} v {leg.away}
                  </span>
                  <span className="text-turf-200 uppercase">
                    {leg.side} {leg.line}
                  </span>
                  <span className="text-mist-400">@ {leg.odds.toFixed(3)}</span>
                  <span className="text-mist-500">
                    {leg.capturedAt ? formatAge(leg.capturedAt) : "no capture"}
                  </span>
                  <button
                    type="button"
                    onClick={() => addSlipLeg(leg)}
                    aria-label="Remove this leg from the slip"
                    title="Remove this leg"
                    className="grid size-4 place-items-center rounded text-mist-500 hover:text-flag-400"
                  >
                    <FontAwesomeIcon icon={faXmark} className="size-2.5" />
                  </button>
                </span>
              ))}
            </div>
            <div className="flex flex-wrap items-center gap-3">
              <div className="text-right">
                <p className="font-mono text-[9px] tracking-widest text-mist-500 uppercase">
                  combined odds
                </p>
                <p className="font-mono text-sm font-bold text-turf-100">
                  {combinedOdds.toFixed(3)}
                </p>
              </div>
              <div className="text-right">
                <p className="font-mono text-[9px] tracking-widest text-mist-500 uppercase">
                  at {formatMoney(stake)}
                </p>
                <p className="font-mono text-sm font-bold text-mist-100">
                  {formatMoney(stake * combinedOdds)}
                </p>
              </div>
              <button
                type="button"
                onClick={() => void recordSlip()}
                disabled={slipLegs.length < 2 || slipSaving}
                className="inline-flex items-center gap-1.5 rounded-lg border border-turf-400/50 bg-turf-500/15 px-3 py-1.5 font-mono text-[10px] tracking-widest text-turf-100 uppercase transition hover:bg-turf-500/25 disabled:cursor-not-allowed disabled:opacity-50"
              >
                <FontAwesomeIcon icon={faPlus} className="size-2.5" />
                {slipSaving ? "recording..." : "record slip"}
              </button>
              <button
                type="button"
                onClick={() => setSlipLegs([])}
                className="inline-flex items-center gap-1.5 rounded-lg border border-line px-2.5 py-1.5 font-mono text-[10px] tracking-widest text-mist-400 uppercase transition hover:text-mist-100"
              >
                <FontAwesomeIcon icon={faTrashCan} className="size-2.5" />
                clear
              </button>
            </div>
          </div>
          <p className="mx-auto mt-1 max-w-6xl font-mono text-[9px] leading-relaxed text-mist-500">
            {slipLegs.length < 2
              ? "Add one more line to record the slip. "
              : ""}
            Prices are frozen again when you record. The flat stake is a
            reading aid, not a placed bet, and slips settle separately from
            single picks.
          </p>
        </div>
      ) : null}

        {(pickNotice || slipNotice || alerts.notice || valueAlerts.alert) && (
          // Toasts sit at the top, clear of the sticky mobile header and of the
          // sidebar layout above lg. The stack grows downward so a recorded pick
          // and a corner alert can show together without covering each other.
          <div className="pointer-events-none fixed inset-x-4 top-20 z-50 mx-auto flex max-w-md flex-col gap-2 lg:top-4">
            {valueAlerts.alert ? (
              <div className="pointer-events-auto flex items-start gap-3 rounded-xl border border-turf-400/40 bg-ink-900 px-4 py-3 shadow-2xl">
                <FontAwesomeIcon
                  icon={faBullseye}
                  className="mt-0.5 size-3.5 text-turf-300"
                />
                <button
                  type="button"
                  onClick={() => {
                    const target = valueAlerts.alert;
                    valueAlerts.dismiss();
                    if (target) focusMatch(target.eventId);
                  }}
                  title="Show this match on the board"
                  className="flex-1 text-left text-xs leading-relaxed text-mist-200 transition hover:text-turf-100"
                >
                  <span className="font-mono text-[9px] tracking-widest text-turf-300 uppercase">
                    {valueAlerts.alert.title}
                  </span>
                  <span className="mt-0.5 block">{valueAlerts.alert.body}</span>
                  {toastAge(valueAlertAt, nowTick) ? (
                    <span className="mt-1 block font-mono text-[9px] tracking-widest text-mist-500 uppercase">
                      {toastAge(valueAlertAt, nowTick)}
                    </span>
                  ) : null}
                </button>
                <button
                  type="button"
                  onClick={valueAlerts.dismiss}
                  aria-label="Dismiss notification"
                  title="Dismiss notification"
                  className="grid size-6 shrink-0 place-items-center rounded text-mist-500 transition hover:text-mist-200"
                >
                  <FontAwesomeIcon icon={faXmark} className="size-3" aria-hidden="true" />
                </button>
              </div>
            ) : null}
            {pickNotice ? (
              <div className="pointer-events-auto flex items-start gap-3 rounded-xl border border-turf-400/40 bg-ink-900 px-4 py-3 shadow-2xl">
                <FontAwesomeIcon
                  icon={faFilePen}
                  className="mt-0.5 size-3.5 text-turf-300"
                />
                <div className="flex-1">
                  <p className="text-xs leading-relaxed text-mist-200">{pickNotice}</p>
                  {toastAge(pickNoticeAt, nowTick) ? (
                    <p className="mt-1 font-mono text-[9px] tracking-widest text-mist-500 uppercase">
                      {toastAge(pickNoticeAt, nowTick)}
                    </p>
                  ) : null}
                </div>
                <button
                  type="button"
                  onClick={() => {
                    setPickNotice(null);
                    setPickNoticeAt(null);
                  }}
                  aria-label="Dismiss notification"
                  title="Dismiss notification"
                  className="grid size-6 shrink-0 place-items-center rounded text-mist-500 transition hover:text-mist-200"
                >
                  <FontAwesomeIcon icon={faXmark} className="size-3" aria-hidden="true" />
                </button>
              </div>
            ) : null}
            {slipNotice ? (
              <div className="pointer-events-auto flex items-start gap-3 rounded-xl border border-turf-400/40 bg-ink-900 px-4 py-3 shadow-2xl">
                <FontAwesomeIcon
                  icon={faLayerGroup}
                  className="mt-0.5 size-3.5 text-turf-300"
                />
                <div className="flex-1">
                  <p className="text-xs leading-relaxed text-mist-200">
                    {slipNotice}
                    {autoPlayedSlipId !== null ? (
                      <> <Link href="/my-bets/?view=slips" className="ml-2 font-semibold text-turf-300 underline">view paper slips</Link></>
                    ) : null}
                  </p>
                  {toastAge(slipNoticeAt, nowTick) ? (
                    <p className="mt-1 font-mono text-[9px] tracking-widest text-mist-500 uppercase">
                      {toastAge(slipNoticeAt, nowTick)}
                    </p>
                  ) : null}
                </div>
                <button
                  type="button"
                  onClick={() => {
                    setSlipNotice(null);
                    setSlipNoticeAt(null);
                  }}
                  aria-label="Dismiss notification"
                  title="Dismiss notification"
                  className="grid size-6 shrink-0 place-items-center rounded text-mist-500 transition hover:text-mist-200"
                >
                  <FontAwesomeIcon icon={faXmark} className="size-3" aria-hidden="true" />
                </button>
              </div>
            ) : null}
            {alerts.notice ? (
              <div className="pointer-events-auto flex items-start gap-3 rounded-xl border border-turf-400/40 bg-ink-900 px-4 py-3 shadow-2xl">
                <FontAwesomeIcon icon={faBell} className="mt-0.5 size-3.5 text-turf-300" />
                <div className="flex-1">
                  <p className="text-xs leading-relaxed text-mist-200">{alerts.notice}</p>
                  {toastAge(alertsNoticeAt, nowTick) ? (
                    <p className="mt-1 font-mono text-[9px] tracking-widest text-mist-500 uppercase">
                      {toastAge(alertsNoticeAt, nowTick)}
                    </p>
                  ) : null}
                </div>
                <button
                  type="button"
                  onClick={alerts.dismissNotice}
                  aria-label="Dismiss notification"
                  title="Dismiss notification"
                  className="grid size-6 shrink-0 place-items-center rounded text-mist-500 transition hover:text-mist-200"
                >
                  <FontAwesomeIcon icon={faXmark} className="size-3" aria-hidden="true" />
                </button>
              </div>
            ) : null}
          </div>
        )}
      </main>
    </>
  );
}

function toastAge(atMs: number | null, nowMs: number): string | null {
  if (atMs == null) return null;
  const sec = Math.max(0, Math.floor((nowMs - atMs) / 1000));
  if (sec < 5) return "just now";
  if (sec < 60) return `${sec}s ago`;
  const min = Math.floor(sec / 60);
  if (min < 60) return `${min}m ago`;
  const hr = Math.floor(min / 60);
  return `${hr}h ago`;
}

function kickoffClock(iso: string): string {
  const at = new Date(iso);
  if (Number.isNaN(at.valueOf())) return "-";
  return at.toLocaleTimeString("en-GB", {
    hour: "2-digit",
    minute: "2-digit",
  });
}

function MatchCard({
  match,
  highlighted = false,
  line,
  watched,
  followed,
  onToggleFollow,
  threshold,
  editing,
  draft,
  onOpenEditor,
  onDraft,
  onClose,
  onSave,
  onRemove,
  recording,
  onOpenRecord,
  onCloseRecord,
  onPickSaved,
  onDeletePick,
  onAddToSlip,
}: {
  match: LiveCornerMatch;
  highlighted?: boolean;
  line: number;
  watched: boolean;
  followed: boolean;
  onToggleFollow: () => void;
  threshold: number | null;
  editing: boolean;
  draft: string;
  onOpenEditor: () => void;
  onDraft: (value: string) => void;
  onClose: () => void;
  onSave: () => void;
  onRemove: () => void;
  recording: boolean;
  onOpenRecord: () => void;
  onCloseRecord: () => void;
  onPickSaved: (message: string) => void;
  onDeletePick: (id: number) => Promise<void>;
  onAddToSlip: (match: LiveCornerMatch, side: "over" | "under", line: number) => void;
}) {
  const [editingPickId, setEditingPickId] = useState<number | null>(null);
  // A line clicked in the model strip opens the form on that exact side and
  // line. Null means the record button's usual recommendation.
  const [recordPreset, setRecordPreset] = useState<{
    side: "over" | "under";
    line: number;
  } | null>(null);
  // The recorder is a sheet over the board: it slides up from the bottom
  // instead of pushing the card down, so the numbers it refers to stay put.
  const sheetOpen = recording || editingPickId !== null;

  function closeSheet() {
    setEditingPickId(null);
    setRecordPreset(null);
    onCloseRecord();
  }

  useEffect(() => {
    if (!sheetOpen) return;
    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") closeSheet();
    };
    window.addEventListener("keydown", onKey);
    return () => {
      document.body.style.overflow = previousOverflow;
      window.removeEventListener("keydown", onKey);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sheetOpen]);

  function openRecord(preset: { side: "over" | "under"; line: number } | null) {
    setRecordPreset(preset);
    setEditingPickId(null);
    // When the recorder is already open, a second line click swaps the form
    // instead of toggling it closed.
    if (!recording) onOpenRecord();
  }
  const editingPick =
    match.paper_picks?.find((pick) => pick.id === editingPickId) ?? null;
  // A reported zero and a missing count are different facts. The backend
  // publishes total_corners only when both sides were reported, so null means
  // the count never arrived and 0 means the match has genuinely had none.
  const noCount = match.total_corners === 0;
  const countMissing = match.total_corners === null;
  // The side the card reads. When both sides qualify the range is narrow, so
  // pace tone stays neutral rather than picking one.
  const readSide =
    match.rec_over_line !== null && match.rec_under_line === null
      ? "over"
      : match.rec_under_line !== null && match.rec_over_line === null
        ? "under"
        : null;
  const tone =
    match.pace === "above"
      ? "border-turf-400/40 bg-turf-500/[0.06]"
      : match.pace === "below"
        ? "border-flag-400/30 bg-flag-400/[0.04]"
        : "border-line";

  return (
    <article
      data-corner-event={match.event_id}
      className={`rounded-2xl border ${tone} transition-shadow ${
        highlighted
          ? "ring-2 ring-turf-400/70 shadow-[0_0_0_4px_rgba(52,211,153,0.12)]"
          : followed
            ? "ring-1 ring-turf-400/25"
            : ""
      }`}
    >
      <header className="flex flex-wrap items-center justify-between gap-2 border-b border-line px-4 py-2.5">
        <div className="flex items-center gap-2">
          <span className="flex items-center gap-1.5 rounded bg-white/[0.06] px-1.5 py-0.5 font-mono text-[9px] tracking-wider text-mist-400 uppercase">
            <CompetitionMark
              logo={match.competition_logo}
              iso={match.competition_country}
              name={match.competition}
            />
            {match.competition}
          </span>
          {match.event_status === "finished" ? (
            <span className="font-mono text-[11px] tracking-widest text-mist-400 uppercase">
              finished
            </span>
          ) : (
            <span className="flex items-center gap-1.5 font-mono text-[11px] text-red-300">
              <span className="size-1.5 animate-pulse rounded-full bg-red-400" />
              {match.clock || "live"}
            </span>
          )}
          <span className="font-mono text-[10px] text-mist-500">
            kickoff {kickoffClock(match.kickoff)}
          </span>
          {match.event_status !== "finished" && !recording && !editingPick ? (
            <button
              type="button"
              onClick={() => openRecord(null)}
              title="Record a paper pick: side, line and odds, settled at full time"
              className="inline-flex items-center gap-1.5 rounded-md border border-line px-2 py-1 font-mono text-[9px] tracking-widest text-mist-400 uppercase transition hover:border-turf-400/40 hover:text-turf-200"
            >
              <FontAwesomeIcon icon={faFilePen} className="size-2.5" />
              record
            </button>
          ) : null}
        </div>
        <div className="flex items-center gap-2">
          <span className="font-mono text-[10px] text-mist-500">
            {countMissing ? "no corner count" : `corners ${formatAge(match.captured_at)}`}
          </span>
          <button
            type="button"
            onClick={onToggleFollow}
            aria-pressed={followed}
            title={
              followed
                ? "Stop following this match"
                : "Follow this match so it keeps its place on this board"
            }
            className={`grid size-7 place-items-center rounded-md border transition ${
              followed
                ? "border-turf-400/50 bg-turf-500/10 text-turf-300"
                : "border-line text-mist-500 hover:border-turf-400/40 hover:text-turf-200"
            }`}
          >
            <FontAwesomeIcon icon={faStar} className="size-3" />
          </button>
          <button
            type="button"
            onClick={onOpenEditor}
            aria-pressed={watched}
            title={
              watched
                ? `Alert at ${threshold} corners. Click to stop watching.`
                : "Alert me when the total corners reaches the line"
            }
            className={`inline-flex items-center gap-1.5 rounded-md border px-2 py-1 font-mono text-[9px] tracking-widest uppercase transition ${
              watched
                ? "border-turf-400/40 bg-turf-500/10 text-turf-300"
                : "border-line text-mist-400 hover:border-turf-400/40 hover:text-turf-200"
            }`}
          >
            <FontAwesomeIcon
              icon={watched ? faBell : faBellSlash}
              className="size-2.5"
            />
            {watched && threshold !== null ? `alert ${threshold}` : "notify"}
          </button>
        </div>
      </header>

      {editing && (
        <div className="flex flex-wrap items-center gap-2 border-b border-line bg-ink-950/40 px-4 py-2">
          <span className="font-mono text-[10px] tracking-widest text-mist-500 uppercase">
            Alert at
          </span>
          <input
            type="number"
            min={1}
            max={40}
            value={draft}
            onChange={(event) => onDraft(event.target.value)}
            aria-label="Corner threshold"
            className="w-16 rounded-md border border-line bg-ink-900 px-2 py-1 font-mono text-sm text-mist-100 outline-none focus:border-turf-400/50"
          />
          <span className="font-mono text-[10px] text-mist-500 uppercase">corners</span>
          <button
            type="button"
            onClick={onSave}
            className="rounded-md border border-turf-400/40 bg-turf-500/10 px-2.5 py-1 font-mono text-[10px] tracking-widest text-turf-200 uppercase hover:bg-turf-500/20"
          >
            {watched ? "update" : "save"}
          </button>
          {watched && (
            <button
              type="button"
              onClick={onRemove}
              className="rounded-md border border-loss-400/30 px-2.5 py-1 font-mono text-[10px] tracking-widest text-loss-300 uppercase hover:bg-loss-400/10"
            >
              remove
            </button>
          )}
          <button
            type="button"
            onClick={onClose}
            className="rounded-md border border-line px-2.5 py-1 font-mono text-[10px] tracking-widest text-mist-400 uppercase hover:text-mist-200"
          >
            cancel
          </button>
          <span className="text-[10px] text-mist-500">
            Defaults to the board line, or the next corner if the match is already past it.
          </span>
        </div>
      )}

      {sheetOpen && (
        <div
          className="fixed inset-0 z-50 flex items-end justify-center"
          role="dialog"
          aria-modal="true"
          aria-label="Record a paper pick"
        >
          <button
            type="button"
            aria-label="Close recorder"
            onClick={closeSheet}
            className="absolute inset-0 bg-ink-950/70 backdrop-blur-sm"
          />
          <div className="relative max-h-[88vh] w-full max-w-2xl overflow-y-auto rounded-t-2xl border border-line bg-ink-900 px-3 pt-2 pb-[max(1rem,env(safe-area-inset-bottom))] shadow-2xl sm:mb-3 sm:rounded-2xl">
            <div className="mx-auto mb-2 h-1 w-10 rounded-full bg-white/15 sm:hidden" />
            <div className="mb-1 flex items-center justify-between gap-2 px-1">
              <span className="truncate font-mono text-[9px] tracking-widest text-mist-500 uppercase">
                record · {match.home.name} v {match.away.name}
              </span>
              <button
                type="button"
                onClick={closeSheet}
                className="shrink-0 font-mono text-[10px] tracking-widest text-mist-500 uppercase hover:text-mist-200"
              >
                close
              </button>
            </div>
            <PaperPickForm
            key={`${match.event_id}:${editingPick?.id ?? "new"}:${
              recordPreset ? `${recordPreset.side}-${recordPreset.line}` : "default"
            }`}
            eventId={match.event_id}
            cornerOdds={match.corner_odds}
            defaultLine={line}
            initialSide={recordPreset?.side}
            initialLine={recordPreset?.line}
            recOverLine={match.rec_over_line}
            recUnderLine={match.rec_under_line}
            projectedTotal={match.projected_total}
            modelOver={match.model_over}
            minute={match.minute}
            totalCorners={match.total_corners}
            editing={
              editingPick
                ? {
                    id: editingPick.id,
                    provider_slug: editingPick.provider_slug,
                    side: editingPick.side,
                    line: editingPick.line,
                    odds: editingPick.odds,
                  }
                : null
            }
              onCancel={closeSheet}
              onSaved={(_pick, message) => {
                // Close the form so the chip and the toast carry the result,
                // instead of leaving a recorder open that has already saved.
                closeSheet();
                onPickSaved(message);
              }}
            />
          </div>
        </div>
      )}

      <MatchSnapshot
        match={match}
        line={line}
        detailHref={`/corners/detail?id=${match.event_id}&line=${line}`}
        onSelectLine={(side, presetLine) => openRecord({ side, line: presetLine })}
        onAddToSlip={(side, selectedLine) => onAddToSlip(match, side, selectedLine)}
        activePickId={editingPickId}
        onSelectPick={(id) => {
          onCloseRecord();
          setEditingPickId((current) => (current === id ? null : id));
        }}
        onDeletePick={onDeletePick}
      />

      <footer className="flex flex-wrap items-center justify-between gap-2 border-t border-line px-4 py-2">
        <span className="flex flex-wrap items-center gap-2">
          {match.bet_history ? (
            <Link
              href={`/corners/detail?id=${match.event_id}&line=${line}`}
              title={`${match.bet_history.legs} linked corner legs from your journal and paper slips on this league or these teams. Over ${match.bet_history.over_won}W-${match.bet_history.over_lost}L, Under ${match.bet_history.under_won}W-${match.bet_history.under_lost}L.`}
              className="inline-flex items-center gap-1.5 rounded border border-line px-1.5 py-0.5 font-mono text-[9px] font-bold tracking-widest text-mist-200 uppercase transition hover:border-turf-400/40 hover:text-turf-100"
            >
              <FontAwesomeIcon
                icon={faClockRotateLeft}
                className="size-2.5 text-mist-500"
              />
              played {match.bet_history.won}W-{match.bet_history.lost}L
              {match.bet_history.open + match.bet_history.unsettled > 0
                ? ` · ${match.bet_history.open + match.bet_history.unsettled} open`
                : ""}
            </Link>
          ) : null}
          <PaceBadge
            pace={match.pace}
            line={line}
            early={match.early_pace}
            noCount={noCount}
            missing={countMissing}
            readSide={readSide}
          />
          {match.model_risk && (
            <span
              className="inline-flex items-center gap-1 rounded border border-flag-400/40 px-1.5 py-0.5 font-mono text-[9px] tracking-widest text-flag-400 uppercase"
              title={match.model_risk_reason}
            >
              <FontAwesomeIcon icon={faTriangleExclamation} className="size-2.5" />
              early projection
            </span>
          )}
        </span>
        <span className="flex items-center gap-3 font-mono text-[10px] text-mist-500">
          <Link
            href={`/corners/detail?id=${match.event_id}&line=${line}`}
            className="text-turf-300 hover:text-turf-200"
          >
            details
          </Link>
          <span>
          {watched && threshold !== null ? `alert at ${threshold} corners · ` : ""}
          {match.total_corners === null
            ? "corners not published by provider"
            : match.remaining_minutes !== null
              ? `${match.remaining_minutes} min left`
              : "clock unavailable"}
          </span>
        </span>
      </footer>
    </article>
  );
}

function CompetitionMark({
  logo,
  iso,
  name,
}: {
  logo: string | null;
  iso: string | null;
  name: string;
}) {
  const logoSrc = logo ? absoluteAsset(logo) : null;
  if (logoSrc) {
    return (
      // eslint-disable-next-line @next/next/no-img-element
      <img
        src={logoSrc}
        alt=""
        width={16}
        height={16}
        title={name}
        className="size-4 shrink-0 object-contain"
      />
    );
  }
  const src = flagUrl(iso);
  if (src) {
    return (
      // eslint-disable-next-line @next/next/no-img-element
      <img
        src={src}
        alt=""
        width={18}
        height={12}
        title={`${name}${iso ? ` · ${iso}` : ""}`}
        className="h-3 w-[18px] shrink-0 rounded-[2px] object-cover ring-1 ring-white/20"
      />
    );
  }
  // No crest and no country on file: still leave a marker so a league chip can
  // never look like plain text, and the card is scannable at a glance.
  return (
    <FontAwesomeIcon
      icon={faFutbol}
      title={name}
      className="size-3 shrink-0 text-mist-500"
    />
  );
}

function PaceBadge({
  pace,
  line,
  early,
  noCount,
  missing,
  readSide,
}: {
  pace: LiveCornerMatch["pace"];
  line: number;
  early: boolean;
  noCount: boolean;
  missing: boolean;
  readSide: "over" | "under" | null;
}) {
  if (missing) {
    return (
      <span className="font-mono text-[10px] tracking-widest text-mist-400 uppercase">
        corner count missing
      </span>
    );
  }
  if (noCount) {
    return (
      <span className="font-mono text-[10px] tracking-widest text-mist-400 uppercase">
        0 corners so far
      </span>
    );
  }
  if (early) {
    return (
      <span className="font-mono text-[10px] tracking-widest text-mist-400 uppercase">
        early read
      </span>
    );
  }
  if (pace === "above" || pace === "below") {
    // Pace is only good or bad relative to the side being read: below the rate
    // supports an under, above it supports an over. With no clear side, both
    // are neutral.
    const good =
      readSide === "under"
        ? pace === "below"
        : readSide === "over"
          ? pace === "above"
          : null;
    const tone =
      good === null
        ? "text-mist-400"
        : good
          ? "text-turf-300"
          : "text-flag-400";
    return (
      <span className={`flex items-center gap-1.5 font-mono text-[10px] tracking-widest uppercase ${tone}`}>
        <FontAwesomeIcon
          icon={good === false ? faTriangleExclamation : faFlag}
          className="size-2.5"
        />
        {pace} the rate needed for {line}
      </span>
    );
  }
  if (pace === "on_pace") {
    return (
      <span className="font-mono text-[10px] tracking-widest text-mist-400 uppercase">
        on the rate needed for {line}
      </span>
    );
  }
  return (
    <span className="font-mono text-[10px] tracking-widest text-mist-500 uppercase">
      pace unavailable
    </span>
  );
}

// before the click.
function FilterCard({
  label,
  value,
  icon,
  active,
  hint,
  onToggle,
}: {
  label: string;
  value: number;
  icon: IconDefinition;
  active: boolean;
  hint: string;
  onToggle: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onToggle}
      aria-pressed={active}
      title={hint}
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
      <span
        className={`mt-0.5 block font-mono text-lg tabular-nums ${
          active ? "text-turf-100" : "text-mist-100"
        }`}
      >
        {value}
      </span>
    </button>
  );
}

// hasAvailableOdds is true only when a card carries a price you could take now:
// a fresh capture with at least one line still quoting a decimal odds value. An
// empty quote list, a suspended market or a stale capture does not count.
function hasAvailableOdds(match: LiveCornerMatch): boolean {
  const odds = match.corner_odds;
  if (!odds || odds.status !== "available" || odds.freshness === "stale") {
    return false;
  }
  return (
    odds.quotes?.some(
      (quote) => quote.status === "available" && quote.decimal_odds !== null,
    ) ?? false
  );
}

// The followed list lives in localStorage; the board request only needs the
// ids so finished fixtures can be returned with their final corners.
function readFollowedIds(): number[] {
  if (typeof window === "undefined") return [];
  try {
    const raw = window.localStorage.getItem("oddsvault.corners.following.v1");
    if (!raw) return [];
    const parsed = JSON.parse(raw) as Record<string, unknown>;
    const ids: number[] = [];
    for (const value of Object.values(parsed)) {
      const id = Number((value as { eventId?: unknown } | null)?.eventId);
      if (Number.isFinite(id) && id > 0 && !ids.includes(id)) ids.push(id);
      if (ids.length === 20) break;
    }
    return ids;
  } catch {
    return [];
  }
}
