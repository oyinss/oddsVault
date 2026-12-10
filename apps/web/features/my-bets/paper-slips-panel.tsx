"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import {
  faLayerGroup,
  faTrashCan,
  faCircleInfo,
  faTrophy,
  faCircleXmark,
  faClock,
  faEquals,
  faBan,
  faCircleCheck,
  faTicket,
  faUpRightFromSquare,
  faCopy,
  faCheck,
} from "@fortawesome/free-solid-svg-icons";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";

import { LoadingNote } from "@/components/loading-note";
import {
  MatchHeader,
  MatchHeaderSummary,
  MatchSnapshot,
} from "@/features/corners/match-snapshot";
import { useAuthUser } from "@/features/auth/use-auth-user";
import {
  deletePaperSlip,
  formatAge,
  formatMoney,
  getLiveCornerMatch,
  getLiveCorners,
  getPaperSlips,
  setManualSlipLegFinal,
  type LiveCornerMatch,
  type PaperSlip,
  type PaperSlipLeg,
  type PaperSlipStatus,
  type PaperSlips,
} from "@/lib/api";
import { useApiData } from "@/lib/use-api";

const STATUS_TONE: Record<PaperSlipStatus, string> = {
  pending: "text-mist-100",
  needs_data: "text-flag-400",
  won: "text-turf-300",
  lost: "text-loss-300",
  push: "text-mist-100",
  void: "text-mist-400",
};

const STATUS_LABEL: Record<PaperSlipStatus, string> = {
  pending: "pending",
  needs_data: "needs data",
  won: "won",
  lost: "lost",
  push: "push",
  void: "void",
};

const STATUS_ICON = {
  pending: faClock,
  needs_data: faCircleInfo,
  won: faTrophy,
  lost: faCircleXmark,
  push: faEquals,
  void: faBan,
};

function legSettlementSummary(leg: PaperSlipLeg): string {
  const date = leg.kickoff
    ? " · " +
      new Intl.DateTimeFormat("en-GB", {
        day: "numeric",
        month: "short",
        year: "numeric",
      }).format(new Date(leg.kickoff))
    : "";
  const total = leg.final_total;
  if (
    (leg.status === "won" || leg.status === "lost" || leg.status === "push") &&
    total !== null
  ) {
    if (leg.status === "push") {
      return String(total) + " total corners · exactly the " + leg.line + " line" + date;
    }
    const resultWord =
      leg.status === "won"
        ? leg.side === "under"
          ? "below"
          : "above"
        : leg.side === "under"
          ? "above"
          : "below";
    return String(total) + " total corners · " + resultWord + " the " + leg.side + " " + leg.line + " line" + date;
  }
  if (leg.status === "won" || leg.status === "lost" || leg.status === "push") {
    return STATUS_LABEL[leg.status] + " · verified final corner total unavailable";
  }
  if (leg.status === "void") {
    return "Voided · this leg does not count as a win or loss";
  }
  if (leg.status === "needs_data") {
    return "Outcome not verified yet · this leg remains unsettled";
  }
  return "Waiting for a verified final corner total";
}

// PaperSlipsPanel shows recorded accumulators separately from single paper
// picks. The flat stake is the same reading aid used by the paper-picks panel;
// it is not a placed bet and never enters the journal totals.
const VALID_SLIP_STATUS = new Set<string>([
  "pending",
  "needs_data",
  "won",
  "lost",
  "push",
  "void",
]);

export function PaperSlipsPanel() {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const statusFromUrl = searchParams.get("slipStatus");
  const statusFilter: PaperSlipStatus | null =
    statusFromUrl && VALID_SLIP_STATUS.has(statusFromUrl)
      ? (statusFromUrl as PaperSlipStatus)
      : null;
  // 100 newest matches the list pagination (10/page, Show more) without
  // shipping the full 500-slip / ~870KB payload on every load and refresh.
  // The status tiles count the whole table server-side regardless.
  const { data, loading, error, reload } = useApiData<PaperSlips | null>(
    `my-bets-paper-slips-${statusFilter ?? "all"}`,
    () => getPaperSlips(100, statusFilter ?? undefined),
    { refreshMs: 60000 },
  );
  const { data: liveData } = useApiData(
    "my-bets-live-corner-counts",
    () => getLiveCorners(9.5),
    { refreshMs: 30000 },
  );
  const { user } = useAuthUser();
  const stake = user?.paper_stake && user.paper_stake > 0 ? user.paper_stake : 1000;
  const [removing, setRemoving] = useState<number | null>(null);
  const [settlingLeg, setSettlingLeg] = useState<PaperSlipLeg | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const query = searchParams.get("slipQ") ?? "";
  const [visible, setVisible] = useState(10);
  const [preview, setPreview] = useState<{
    eventId: number;
    line: number;
    home: string;
    away: string;
  } | null>(null);

  function setStatusFilter(next: PaperSlipStatus | null) {
    const params = new URLSearchParams(searchParams.toString());
    if (next) params.set("slipStatus", next);
    else params.delete("slipStatus");
    const qs = params.toString();
    router.replace(qs ? `${pathname}?${qs}` : pathname, { scroll: false });
  }

  function setQuery(next: string) {
    const params = new URLSearchParams(searchParams.toString());
    if (next) params.set("slipQ", next);
    else params.delete("slipQ");
    const qs = params.toString();
    router.replace(qs ? `${pathname}?${qs}` : pathname, { scroll: false });
  }

  useEffect(() => {
    setVisible(10);
  }, [statusFilter, query]);

  async function removeSlip(id: number) {
    setRemoving(id);
    try {
      await deletePaperSlip(id);
      setNotice(`Slip #${id} removed.`);
      reload();
    } catch (cause) {
      setNotice(cause instanceof Error ? cause.message : "Could not remove the slip.");
    } finally {
      setRemoving(null);
    }
  }

  if (loading && !data) return <LoadingNote label="Reading paper slips…" />;
  if (error || !data) {
    return (
      <div className="mt-6 rounded-xl border border-flag-400/30 bg-flag-400/[0.04] p-6">
        <p className="text-sm font-medium text-flag-400">Unable to load paper slips.</p>
        <p className="mt-1 text-xs text-mist-400">
          {error ?? "The API did not respond."}
        </p>
      </div>
    );
  }

  const summary = data.summary;
  const slips = data.slips;
  // Your own settled legs on each fixture, newest first, so a live leg shows
  // how past bets on the same game finished without opening the snapshot.
  const legHistory = (() => {
    const map = new Map<number, PaperSlipLeg[]>();
    for (const slip of slips) {
      for (const leg of slip.legs) {
        if (leg.event_id === null) continue;
        if (
          leg.status !== "won" &&
          leg.status !== "lost" &&
          leg.status !== "push" &&
          leg.status !== "void"
        )
          continue;
        const list = map.get(leg.event_id) ?? [];
        list.push(leg);
        map.set(leg.event_id, list);
      }
    }
    for (const list of map.values()) {
      list.sort((a, b) =>
        (b.kickoff ?? "").localeCompare(a.kickoff ?? ""),
      );
    }
    return map;
  })();
  const q = query.trim().toLowerCase();
  const filteredSlips = slips.filter((slip) => {
    if (statusFilter && slip.status !== statusFilter) return false;
    if (!q) return true;
    if (String(slip.id).includes(q)) return true;
    return slip.legs.some((leg) => {
      const hay = [
        leg.home,
        leg.away,
        leg.competition,
        leg.side,
        leg.provider,
        leg.provider_slug,
      ]
        .join(" ")
        .toLowerCase();
      return hay.includes(q);
    });
  });

  return (
    <div className="mt-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 className="text-sm font-semibold text-mist-100">Paper slips</h2>
          <p className="mt-1 max-w-2xl text-xs leading-relaxed text-mist-400">
            Two or more corner lines recorded as one accumulator. Each slip is
            one bet: all legs must win, and a single losing leg loses the slip.
            Single paper picks keep their own won/lost tally; these legs do not
            add to it.
          </p>
        </div>
        <button
          type="button"
          onClick={reload}
          className="rounded-lg border border-line px-2.5 py-1.5 font-mono text-[10px] tracking-widest text-mist-400 uppercase hover:text-mist-100"
        >
          refresh
        </button>
      </div>

      {notice ? (
        <p className="mt-3 rounded-lg border border-line bg-ink-900/60 px-3 py-2 font-mono text-[10px] text-mist-300">
          {notice}
        </p>
      ) : null}

      <div className="mt-4 flex flex-wrap items-center gap-2">
        <input
          type="search"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          placeholder="Search team, side, provider, slip…"
          className="min-w-[200px] flex-1 rounded-xl border border-line bg-ink-900 px-3 py-2 text-[12px] text-mist-100 placeholder:text-mist-500"
        />
        <span className="font-mono text-[10px] tracking-widest text-mist-500 uppercase">
          {filteredSlips.length} of {slips.length}
        </span>
      </div>

      <div className="mt-4 grid grid-cols-3 gap-2 sm:grid-cols-6">
        {(
          [
            "pending",
            "needs_data",
            "won",
            "lost",
            "push",
            "void",
          ] as PaperSlipStatus[]
        ).map((key) => (
          <button
            type="button"
            key={key}
            onClick={() => setStatusFilter(statusFilter === key ? null : key)}
            aria-pressed={statusFilter === key}
            title={`Show only ${STATUS_LABEL[key]} slips`}
            className={`rounded-xl border px-3 py-2.5 text-left transition ${
              statusFilter === key
                ? "border-turf-400/60 bg-turf-500/10"
                : "border-line bg-ink-900/50 hover:border-turf-400/40"
            }`}
          >
            <span className="flex items-center justify-between gap-2 font-mono text-[9px] tracking-widest text-mist-500 uppercase">
              {STATUS_LABEL[key]}
              <FontAwesomeIcon
                icon={STATUS_ICON[key]}
                className={`size-4 ${statusFilter === key ? "text-turf-300" : STATUS_TONE[key]}`}
                aria-hidden="true"
              />
            </span>
            <span className={`mt-0.5 block font-mono text-lg tabular-nums ${statusFilter === key ? "text-turf-100" : STATUS_TONE[key]}`}>
              {summary[key]}
            </span>
          </button>
        ))}
      </div>

      <p className="mt-3 font-mono text-[10px] text-mist-400">
        {summary.won}W · {summary.lost}L slips · flat {formatMoney(stake)} reading aid
      </p>

      {statusFilter === "needs_data" ? (
        <p className="mt-3 rounded-lg border border-flag-400/30 bg-flag-400/[0.04] px-3 py-2 text-[11px] leading-relaxed text-mist-300">
          These slips have finished games with no verified final corner pair. Open a slip and use <span className="font-mono text-[10px] text-turf-200">Settle final</span> on the leg marked “needs data”, then enter the full-time home/away corner counts and the source you checked.
        </p>
      ) : null}

      {filteredSlips.length === 0 ? (
        <div className="mt-4 rounded-xl border border-line bg-ink-900/50 p-6">
          {slips.length === 0 ? (
            <>
              <p className="text-sm font-medium text-mist-100">No slips recorded yet.</p>
              <p className="mt-1 text-xs leading-relaxed text-mist-400">
                On the corner board, use the plus button beside a priced line to add
                it to a slip, then record the slip once it has at least two legs.
              </p>
            </>
          ) : (
            <>
              <p className="text-sm font-medium text-mist-100">No matching slips.</p>
              <button
                type="button"
                onClick={() => {
                  setStatusFilter(null);
                  setQuery("");
                }}
                className="mt-2 font-mono text-[10px] tracking-widest text-turf-300 uppercase hover:text-turf-200"
              >
                clear filters
              </button>
            </>
          )}
        </div>
      ) : (
        <div className="mt-4 space-y-3">
          {filteredSlips.slice(0, visible).map((slip) => (
            <SlipCard
              key={slip.id}
              slip={slip}
              legHistory={legHistory}
              liveMatches={liveData?.matches ?? []}
              stake={stake}
              removing={removing === slip.id}
              onRemove={() => void removeSlip(slip.id)}
              settlingLegId={settlingLeg?.id ?? null}
              onSettleLeg={(leg) => setSettlingLeg(leg)}
              onCancelSettle={() => setSettlingLeg(null)}
              onSettled={() => {
                setSettlingLeg(null);
                reload();
              }}
              onPreviewLeg={(leg) => {
                if (leg.event_id === null) return;
                setPreview({
                  eventId: leg.event_id,
                  line: leg.line,
                  home: leg.home,
                  away: leg.away,
                });
              }}
            />
          ))}
          {visible < filteredSlips.length ? (
            <button
              type="button"
              onClick={() => setVisible((value) => value + 10)}
              className="mt-2 w-full rounded-xl border border-line-strong px-3 py-2 text-xs text-mist-200 transition hover:bg-raised"
            >
              Show {Math.min(10, filteredSlips.length - visible)} more
              <span className="ml-2 text-mist-500">
                {filteredSlips.length - visible} left
              </span>
            </button>
          ) : null}
        </div>
      )}
      {preview ? (
        <CornerMatchPreviewModal
          eventId={preview.eventId}
          line={preview.line}
          title={`${preview.home} v ${preview.away}`}
          onClose={() => setPreview(null)}
        />
      ) : null}
    </div>
  );
}

function CornerMatchPreviewModal({
  eventId,
  line,
  title,
  onClose,
}: {
  eventId: number;
  line: number;
  title: string;
  onClose: () => void;
}) {
  const { data, loading, error } = useApiData<LiveCornerMatch | null>(
    `paper-slip-preview:${eventId}:${line}`,
    () => getLiveCornerMatch(eventId, line),
    { refreshMs: 30000 },
  );

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  return (
    <div
      className="fixed inset-0 z-50 flex items-end justify-center bg-ink-950/70 p-3 backdrop-blur-[2px] sm:items-center sm:p-6"
      role="dialog"
      aria-modal="true"
      aria-label={`Corner match preview: ${title}`}
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose();
      }}
    >
      <div className="max-h-[90vh] w-full max-w-5xl overflow-auto rounded-2xl border border-line-strong bg-ink-900 shadow-2xl">
        <div className="flex items-start justify-between gap-3 border-b border-line px-4 py-3">
          <div className="min-w-0">
            <p className="font-mono text-[10px] tracking-widest text-turf-300 uppercase">
              Match snapshot
            </p>
            <h3 className="mt-1 truncate text-sm font-semibold text-mist-100">
              {title}
            </h3>
            <p className="mt-0.5 font-mono text-[10px] text-mist-500">
              Same card as the corner board and detail page.
            </p>
          </div>
          <div className="flex shrink-0 items-center gap-2">
            <Link
              href={`/corners/detail/?id=${encodeURIComponent(String(eventId))}&line=${encodeURIComponent(String(line))}`}
              className="inline-flex items-center gap-1.5 rounded-lg border border-line px-2.5 py-1.5 font-mono text-[10px] tracking-widest text-mist-300 uppercase transition hover:border-turf-400/40 hover:text-turf-200"
            >
              <FontAwesomeIcon icon={faUpRightFromSquare} className="size-2.5" />
              open page
            </Link>
            <button
              type="button"
              onClick={onClose}
              className="inline-flex items-center gap-1.5 rounded-lg border border-line px-2.5 py-1.5 font-mono text-[10px] tracking-widest text-mist-300 uppercase transition hover:border-loss-400/40 hover:text-loss-200"
            >
              <FontAwesomeIcon icon={faCircleXmark} className="size-3" />
              close
            </button>
          </div>
        </div>

        <div className="p-3 sm:p-4">
          {loading && !data ? (
            <LoadingNote label="Loading match snapshot…" />
          ) : error || !data ? (
            <div className="rounded-xl border border-flag-400/30 bg-flag-400/[0.04] p-4">
              <p className="text-sm font-medium text-flag-400">
                Match snapshot unavailable
              </p>
              <p className="mt-1 text-xs text-mist-400">
                {error ?? "The API did not return this match."}
              </p>
              <Link
                href={`/corners/detail/?id=${encodeURIComponent(String(eventId))}&line=${encodeURIComponent(String(line))}`}
                className="mt-3 inline-flex items-center gap-1.5 font-mono text-[10px] tracking-widest text-turf-300 uppercase hover:text-turf-200"
              >
                <FontAwesomeIcon icon={faUpRightFromSquare} className="size-2.5" />
                open full detail page
              </Link>
            </div>
          ) : (
            <section className="overflow-hidden rounded-2xl border border-line bg-ink-900/30">
              <MatchSnapshot match={data} line={line} />
            </section>
          )}
        </div>
      </div>
    </div>
  );
}

function ManualSlipLegFinalForm({
  leg,
  onCancel,
  onSaved,
}: {
  leg: PaperSlipLeg;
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
      await setManualSlipLegFinal(
        leg.id,
        homeCount,
        awayCount,
        source.trim(),
        user?.username ?? "",
      );
      onSaved();
    } catch (cause) {
      setError(
        cause instanceof Error ? cause.message : "Could not save the final.",
      );
      setSaving(false);
    }
  }

  return (
    <div className="mt-2 rounded-xl border border-turf-400/40 bg-ink-950/40 px-3 py-2">
      <p className="font-mono text-[10px] tracking-widest text-mist-500 uppercase">
        final corners · {leg.home} v {leg.away}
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
        Enter the full-time count only after the match has ended, and name where
        you read it. The result is stored as manually verified, with that source,
        not as a provider result.
      </p>
      {error ? <p className="mt-1 text-[10px] text-flag-400">{error}</p> : null}
    </div>
  );
}

// CopyFixtureButton copies "Home vs Away - 9 Dec 2026" so the fixture can be
// pasted straight into a search. It sits after the odds on each leg row.
function CopyFixtureButton({ text }: { text: string }) {
  const [copied, setCopied] = useState(false);
  const timer = useRef<number | null>(null);

  useEffect(
    () => () => {
      if (timer.current !== null) window.clearTimeout(timer.current);
    },
    [],
  );

  async function copy() {
    try {
      await navigator.clipboard.writeText(text);
    } catch {
      const area = document.createElement("textarea");
      area.value = text;
      area.style.position = "fixed";
      area.style.opacity = "0";
      document.body.appendChild(area);
      area.select();
      try {
        document.execCommand("copy");
      } finally {
        area.remove();
      }
    }
    setCopied(true);
    if (timer.current !== null) window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setCopied(false), 1500);
  }

  return (
    <button
      type="button"
      onClick={() => void copy()}
      title={copied ? "Copied" : `Copy ${text}`}
      aria-label={`Copy ${text}`}
      className={`ml-auto grid size-5 shrink-0 place-items-center rounded border transition ${
        copied
          ? "border-turf-400/40 bg-turf-500/10 text-turf-300"
          : "border-line text-mist-500 hover:border-turf-400/40 hover:text-turf-200"
      }`}
    >
      <FontAwesomeIcon icon={copied ? faCheck : faCopy} className="size-2.5" />
    </button>
  );
}

function SlipCard({
  slip,
  liveMatches,
  stake,
  removing,
  onRemove,
  settlingLegId,
  onSettleLeg,
  onCancelSettle,
  onSettled,
  onPreviewLeg,
  legHistory,
}: {
  slip: PaperSlip;
  liveMatches: LiveCornerMatch[];
  legHistory: Map<number, PaperSlipLeg[]>;
  stake: number;
  removing: boolean;
  onRemove: () => void;
  settlingLegId: number | null;
  onSettleLeg: (leg: PaperSlipLeg) => void;
  onCancelSettle: () => void;
  onSettled: () => void;
  onPreviewLeg: (leg: PaperSlipLeg) => void;
}) {
  const settled =
    slip.status === "won" ||
    slip.status === "lost" ||
    slip.status === "push" ||
    slip.status === "void";
  return (
    <article className="relative rounded-2xl border border-line bg-ink-900/50 p-4">
      <div className="flex items-start justify-between gap-3">
        <div className="flex min-w-0 flex-1 items-start gap-3">
          <span className="grid size-9 shrink-0 place-items-center rounded-lg border border-turf-400/25 bg-turf-500/10 text-turf-300">
            <FontAwesomeIcon icon={faLayerGroup} className="size-4" />
          </span>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2 font-mono text-[10px] tracking-widest uppercase">
              <span className="inline-flex items-center gap-1.5 rounded-full border border-turf-400/20 bg-turf-500/10 px-2.5 py-1 text-turf-300">
                <FontAwesomeIcon icon={faTicket} className="size-3 shrink-0" />
                slip #{slip.id}
              </span>
              <span className="inline-flex items-center gap-1.5 rounded-full border border-mist-400/20 bg-mist-500/10 px-2.5 py-1 text-mist-200">
                <FontAwesomeIcon icon={faLayerGroup} className="size-3 shrink-0" />
                {slip.leg_count} legs
              </span>
              <span className="inline-flex items-center gap-1.5 rounded-full border border-flag-400/20 bg-flag-500/10 px-2.5 py-1 text-flag-300">
                <FontAwesomeIcon icon={faClock} className="size-3 shrink-0" />
                {formatAge(slip.created_at)}
              </span>
            </div>
            <div className="mt-1 flex flex-wrap items-baseline gap-3">
              <span className="font-mono text-lg font-bold text-turf-100">
                {slip.combined_odds.toFixed(3)}
              </span>
              <span className="font-mono text-[10px] text-mist-400">
                {formatMoney(stake)} → {formatMoney(stake * slip.combined_odds)}
              </span>
            </div>
          </div>
        </div>
      </div>
      <span
        className={`absolute right-4 top-4 inline-flex items-center gap-2 rounded-lg border border-current/25 bg-current/5 px-3 py-1.5 font-mono text-sm font-bold tracking-widest uppercase sm:text-base ${STATUS_TONE[slip.status]}`}
      >
        <FontAwesomeIcon
          icon={STATUS_ICON[slip.status]}
          className="size-4 shrink-0"
          aria-hidden="true"
        />
        {STATUS_LABEL[slip.status]}
      </span>

      <ul className="mt-3 space-y-2">
        {slip.legs.map((leg) => (
          (() => {
            const live = leg.event_id === null
              ? undefined
              : liveMatches.find((match) => match.event_id === leg.event_id);
            const isLive = live?.event_status === "live";
            const kickoffAt = live ? Date.parse(live.kickoff) : Number.NaN;
            const minutesToKickoff = Math.ceil((kickoffAt - Date.now()) / 60_000);
            const finalOutcomeKnown =
              leg.final_total !== null &&
              (leg.status === "won" || leg.status === "lost" || leg.status === "push");
            const playedAt = leg.kickoff ?? live?.kickoff ?? null;
            const playedDate = playedAt
              ? new Intl.DateTimeFormat("en-GB", {
                  day: "numeric",
                  month: "short",
                  year: "numeric",
                  hour: "2-digit",
                  minute: "2-digit",
                }).format(new Date(playedAt))
              : null;
            const timeLabel = isLive
              ? live.remaining_minutes !== null
                ? `${live.remaining_minutes} min left`
                : live.clock || "clock unavailable"
              : finalOutcomeKnown || leg.event_status === "finished" || live?.event_status === "finished"
                ? playedDate ? `finished · ${playedDate}` : "finished"
                : minutesToKickoff > 0
                  ? `kickoff in ${minutesToKickoff} min · ${new Intl.DateTimeFormat("en-GB", {
                      hour: "2-digit",
                      minute: "2-digit",
                    }).format(new Date(live!.kickoff))}`
                  : playedDate ?? live?.clock ?? "time unavailable";
            return (
          <li
            key={leg.id}
            className={`rounded-xl border border-line bg-ink-950/40 px-3 py-2 ${
              leg.event_id !== null
                ? "cursor-pointer transition hover:border-turf-400/35 hover:bg-ink-900/70"
                : ""
            }`}
            onClick={(event) => {
              if (leg.event_id === null) return;
              const target = event.target as HTMLElement | null;
              if (target?.closest("a, button, input, select, textarea, label")) return;
              onPreviewLeg(leg);
            }}
            onKeyDown={(event) => {
              if (leg.event_id === null) return;
              if (event.key !== "Enter" && event.key !== " ") return;
              const target = event.target as HTMLElement | null;
              if (target?.closest("a, button, input, select, textarea, label")) return;
              event.preventDefault();
              onPreviewLeg(leg);
            }}
            role={leg.event_id !== null ? "button" : undefined}
            tabIndex={leg.event_id !== null ? 0 : undefined}
            aria-label={
              leg.event_id !== null
                ? `Open corner snapshot for ${leg.home} v ${leg.away}`
                : undefined
            }
          >
            <div className="flex flex-wrap items-baseline gap-2">
              <span className="font-mono text-[9px] text-mist-500">
                {leg.leg_number}
              </span>
              {live ? (
                <MatchHeader match={live} detailHref={null} />
              ) : leg.event_id !== null ? (
                <MatchHeaderSummary
                  home={{ name: leg.home, crestUrl: leg.home_crest_url }}
                  away={{ name: leg.away, crestUrl: leg.away_crest_url }}
                  homeScore={leg.home_score}
                  awayScore={leg.away_score}
                  detailHref={null}
                />
              ) : (
                <span className="min-w-0 flex-1 truncate text-xs text-mist-100">
                  {leg.home} v {leg.away}
                </span>
              )}
              <span className="font-mono text-[10px] text-turf-200 uppercase">
                {leg.side} {leg.line}
              </span>
              {(() => {
                const implied = 1 / leg.odds;
                const poorValue =
                  leg.model_probability !== null && implied >= leg.model_probability;
                return (
                  <span
                    className={`font-mono text-[10px] ${
                      poorValue ? "text-loss-300" : "text-mist-300"
                    }`}
                    title={
                      poorValue && leg.model_probability !== null
                        ? `Not profitable: price implies ${(implied * 100).toFixed(1)}% but model is ${(leg.model_probability * 100).toFixed(0)}%`
                        : undefined
                    }
                  >
                    @ {leg.odds.toFixed(3)}
                    {poorValue ? " · not profitable" : ""}
                  </span>
                );
              })()}
              {(() => {
                const raw = leg.kickoff ?? live?.kickoff ?? null;
                if (!raw) return null;
                const parsed = new Date(raw);
                if (Number.isNaN(parsed.getTime())) return null;
                const date = new Intl.DateTimeFormat("en-GB", {
                  day: "numeric",
                  month: "short",
                  year: "numeric",
                }).format(parsed);
                return (
                  <CopyFixtureButton
                    text={`${leg.home} vs ${leg.away} - ${date}`}
                  />
                );
              })()}
            </div>
            <div className="mt-1 flex flex-wrap items-center justify-between gap-x-3 gap-y-1 font-mono text-[9px] tracking-widest uppercase">
              <p className="min-w-0 truncate text-mist-500">
                {live?.competition || leg.competition}
              </p>
              <p className={`inline-flex shrink-0 items-center gap-1 ${isLive ? "text-turf-300" : "text-mist-500"}`}>
                <FontAwesomeIcon icon={faClock} className="size-2.5" aria-hidden="true" />
                {timeLabel}
              </p>
            </div>
            <p className={"mt-2 flex items-center justify-between gap-3 rounded-md border border-line bg-ink-900/40 px-2.5 py-1.5 font-mono text-[10px] font-semibold " + STATUS_TONE[leg.status]}>
              <span>{legSettlementSummary(leg)}</span>
              <span className="inline-flex shrink-0 items-center">
                {(() => {
                  const history = (leg.event_id !== null
                    ? (legHistory.get(leg.event_id) ?? [])
                    : []
                  ).filter((h) => h.id !== leg.id);
                  if (history.length === 0) return null;
                  const fmt = (h: PaperSlipLeg) => {
                    const day = h.kickoff
                      ? new Intl.DateTimeFormat("en-GB", {
                          day: "numeric",
                          month: "short",
                        }).format(new Date(h.kickoff))
                      : "?";
                    const total =
                      h.final_total !== null ? ` · ${h.final_total}` : "";
                    return `${day} · ${h.side === "over" ? "O" : "U"} ${h.line} @${h.odds.toFixed(2)}${total} · ${h.status.toUpperCase()}`;
                  };
                  return (
                    <span
                      className="ml-3 inline-flex max-w-[55%] items-center gap-1 truncate text-[9px] font-normal text-mist-400"
                      title={history.slice(0, 5).map(fmt).join(" | ")}
                    >
                      <FontAwesomeIcon icon={faClock} className="size-2 shrink-0" aria-hidden="true" />
                      <span className="truncate">
                        {history.slice(0, 2).map(fmt).join(" · ")}
                        {history.length > 2 ? ` · +${history.length - 2} more` : ""}
                      </span>
                    </span>
                  );
                })()}
                <FontAwesomeIcon
                  icon={STATUS_ICON[leg.status]}
                  className="size-3 shrink-0"
                  aria-hidden="true"
                />
              </span>
            </p>
            <p className={`mt-1 font-mono text-[10px] font-semibold ${isLive ? "text-turf-300" : "text-mist-500"}`}>
              {isLive
                ? `LIVE · ${live.home_score ?? "?"}–${live.away_score ?? "?"} · ${live.home_corners ?? "?"}–${live.away_corners ?? "?"} corners${live.total_corners !== null ? ` (${live.total_corners} total)` : ""}${live.minute !== null ? ` · ${live.minute}'` : ""}`
                : leg.status === "won" || leg.status === "lost" || leg.status === "push" || leg.status === "void"
                  ? null
                  : "Current live score and corners unavailable"}
            </p>
            {settlingLegId === leg.id ? (
              <ManualSlipLegFinalForm
                leg={leg}
                onCancel={onCancelSettle}
                onSaved={onSettled}
              />
            ) : leg.status === "pending" || leg.status === "needs_data" ? (
              <button
                type="button"
                onClick={() => onSettleLeg(leg)}
                className="mt-2 inline-flex items-center gap-1.5 rounded-lg border border-line px-2.5 py-1.5 font-mono text-[10px] tracking-widest text-mist-300 uppercase transition hover:border-turf-400/40 hover:text-turf-200"
              >
                <FontAwesomeIcon icon={faCircleCheck} className="size-2.5" />
                settle final
              </button>
            ) : null}
            <p className="mt-1 font-mono text-[9px] leading-relaxed text-mist-500">
              {leg.model_probability !== null
                ? `${Math.round(leg.model_probability * 100)}% · n=${leg.form_sample}${
                    leg.prior_source === "neutral"
                      ? " · neutral prior, no form sample"
                      : " · form matches"
                  }`
                : "model probability not recorded"}{" "}
              ·{" "}
              {leg.price_captured_at
                ? `price ${formatAge(leg.price_captured_at)}`
                : "no verified price capture"}{" "}
              · {leg.minute ?? "?"}&apos; · {leg.total_corners ?? "?"} corners at
              pick
            </p>
          </li>
            );
          })()
        ))}
      </ul>

      {slip.status === "needs_data" ? (
        <p className="mt-2 flex items-start gap-2 rounded-lg border border-flag-400/30 bg-flag-400/[0.04] px-3 py-2 text-[10px] leading-relaxed text-flag-300">
          <FontAwesomeIcon icon={faCircleInfo} className="mt-0.5 size-3" />
          <span>
            A leg has no verified final corner pair yet. Nothing is guessed from
            the last live count; the slip stays open until the fixture outcome
            is verified.
          </span>
        </p>
      ) : null}
      {slip.settlement_detail ? (
        <p className="mt-2 font-mono text-[9px] leading-relaxed text-mist-500">
          {slip.settlement_detail}
        </p>
      ) : null}
      <p className="mt-2 flex items-center gap-1.5 font-mono text-[9px] text-mist-500">
        <FontAwesomeIcon icon={faLayerGroup} className="size-2.5" />
        one bet · source {slip.source} · decision frozen{" "}
        {formatAge(slip.data_cutoff_at)}
      </p>
      {!settled ? (
        <div className="mt-3 flex justify-end">
          <button
            type="button"
            onClick={onRemove}
            disabled={removing}
            className="inline-flex items-center gap-1.5 rounded-lg border border-loss-400/30 px-2.5 py-1.5 font-mono text-[10px] tracking-widest text-loss-300 uppercase transition hover:border-loss-400/50 hover:bg-loss-500/10 hover:text-loss-200 disabled:opacity-50"
          >
            <FontAwesomeIcon icon={faTrashCan} className="size-2.5" />
            {removing ? "removing..." : "delete"}
          </button>
        </div>
      ) : null}
    </article>
  );
}
