"use client";

import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import {
  faArrowsRotate,
  faBullseye,
  faChartLine,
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
  setManualFinal,
  type PaperPick,
  type PaperPicks,
} from "@/lib/api";
import { useApiData } from "@/lib/use-api";

import { buildPaperTickets, ticketTotals } from "@/features/my-bets/tickets";

type RangeKey = "today" | "week" | "month" | "all";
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

  // 50 is enough for the week/status views this panel renders; the full
  // 200-row payload (~530KB) made the tab feel stuck on slow connections.
  const { data, loading, error, reload, cachedAt, attempts } = useApiData<PaperPicks | null>(
    "my-bets-paper",
    () => getPaperPicks(50),
    { refreshMs: 60000 },
  );

  const [status, setStatus] = useState<"all" | PaperPick["status"]>(
    () => (searchParams.get("pstatus") as PaperPick["status"]) ?? "all",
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
    return value === "today" || value === "month" || value === "all" ? value : "week";
  });
  const [week, setWeek] = useState(() => {
    const value = searchParams.get("pweek");
    if (value && /^\d{4}-\d{2}-\d{2}$/.test(value)) return value;
    return "";
  });

  const { user } = useAuthUser();
  const stake = user?.paper_stake && user.paper_stake > 0 ? user.paper_stake : 1000;

  const picks = data?.picks ?? [];
  const books = useMemo(
    () => [...new Set(picks.map((pick) => pick.provider))].sort(),
    [picks],
  );
  const competitions = useMemo(
    () => [...new Set(picks.map((pick) => pick.competition))].sort(),
    [picks],
  );

  const recordedWeeks = useMemo(() => {
    const counts = new Map<string, number>();
    for (const pick of picks) {
      const created = new Date(pick.created_at);
      if (Number.isNaN(created.getTime())) continue;
      const key = localDayKey(weekStartFor(created));
      counts.set(key, (counts.get(key) ?? 0) + 1);
    }
    const current = localDayKey(weekStartFor(new Date()));
    if (!counts.has(current)) counts.set(current, 0);
    return [...counts.entries()].sort((a, b) => b[0].localeCompare(a[0]));
  }, [picks]);

  const currentWeekKey = localDayKey(weekStartFor(new Date()));
  const previousWeekDate = new Date();
  previousWeekDate.setDate(previousWeekDate.getDate() - 7);
  const lastWeekKey = localDayKey(weekStartFor(previousWeekDate));
  const lastWeekCount =
    recordedWeeks.find(([key]) => key === lastWeekKey)?.[1] ?? 0;

  const needle = query.trim().toLowerCase();
  const rangeStart = rangeStartFor(range);
  const weekBounds = weekBoundsFor(week);
  const matchesDate = (createdAt: string) => {
    const at = Date.parse(createdAt);
    if (weekBounds) return at >= weekBounds.start && at < weekBounds.end;
    return !rangeStart || at >= rangeStart;
  };

  // Summary follows date range but ignores status filter so tiles don't collapse.
  const rangeScoped = picks.filter((pick) => matchesDate(pick.created_at));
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

  const visible = picks
    .filter((pick) => {
      if (!matchesDate(pick.created_at)) return false;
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
  }, [range, week, status, patternOnly, book, competition, query, pathname, router, searchParams]);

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
          Hand-recorded corner picks. Only verified final results qualify for
          training. Unverified picks stay pending; the last live corner count is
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

      {data ? (
        <div className="mt-4 grid grid-cols-2 gap-2 sm:grid-cols-6">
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
        </div>
      ) : null}

      <div className="mt-4 flex flex-wrap items-center gap-2">
        <div
          className="flex overflow-hidden rounded-xl border border-line"
          role="group"
          aria-label="Recorded"
        >
          {(
            [
              { key: "today", label: "Today" },
              { key: "week", label: "This week" },
              { key: "month", label: "This month" },
              { key: "all", label: "All" },
            ] as const
          ).map((option) => (
            <button
              key={option.key}
              type="button"
              onClick={() => {
                setWeek("");
                setRange(option.key);
              }}
              aria-pressed={!week && range === option.key}
              title={`Show picks recorded ${option.label.toLowerCase()}`}
              className={`px-2.5 py-2 font-mono text-[10px] tracking-widest uppercase transition ${
                !week && range === option.key
                  ? "bg-turf-500/15 text-turf-200"
                  : "text-mist-400 hover:text-mist-100"
              }`}
            >
              {option.label}
            </button>
          ))}
        </div>
        <select
          value={week}
          onChange={(event) => setWeek(event.target.value)}
          aria-label="Recorded week"
          title="Show picks recorded in one week"
          className="rounded-xl border border-line bg-ink-900 px-3 py-2 text-[12px] text-mist-100"
        >
          <option value="">{rangePlaceholder(range)}</option>
          {recordedWeeks
            .filter(
              ([value]) =>
                !(range === "week" && value === localDayKey(weekStartFor(new Date()))),
            )
            .map(([value, count]) => (
              <option key={value} value={value}>
                {weekOptionLabel(value, count)}
              </option>
            ))}
        </select>
        <select
          value={status}
          onChange={(event) => setStatus(event.target.value as typeof status)}
          aria-label="Status"
          className="rounded-xl border border-line bg-ink-900 px-3 py-2 text-[12px] text-mist-100"
        >
          <option value="all">All statuses</option>
          <option value="pending">Pending</option>
          <option value="needs_data">Needs data</option>
          <option value="won">Won</option>
          <option value="lost">Lost</option>
          <option value="push">Push</option>
          <option value="void">Void</option>
        </select>
        <label
          className={`inline-flex cursor-pointer items-center gap-1.5 rounded-xl border px-3 py-2 font-mono text-[10px] tracking-widest uppercase transition ${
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
        <input
          type="search"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          placeholder="Search team, side, book…"
          className="min-w-[200px] flex-1 rounded-xl border border-line bg-ink-900 px-3 py-2 text-[12px] text-mist-100 placeholder:text-mist-500"
        />
        <span className="font-mono text-[10px] tracking-widest text-mist-500 uppercase">
          {visible.length} of {picks.length}
        </span>
      </div>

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

      {visible.length === 0 ? (
        <div className="mt-4 rounded-xl border border-line bg-ink-900/50 p-5 text-sm text-mist-400">
          <p>No paper picks match these filters.</p>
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
          {visible.map((pick) => (
            <div key={pick.id}>
              {editing?.id === pick.id ? (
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
                  }}
                />
              ) : null}
              <PaperPickCard
                pick={pick}
                onEdit={(target) => setEditing(target)}
                onDelete={(id) => setDeleting(picks.find((item) => item.id === id) ?? null)}
                onSettle={(target) => setSettling(target)}
              />
            </div>
          ))}
        </div>
      )}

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
        active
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
      await setManualFinal(pick.id, homeCount, awayCount, source.trim(), user?.username ?? "");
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
  if (range === "week") {
    const offset = (start.getDay() + 6) % 7;
    start.setDate(start.getDate() - offset);
  } else if (range === "month") {
    start.setDate(1);
  }
  return start.getTime();
}
