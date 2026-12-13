"use client";

import {
  RANGE_LABELS,
  type Filters,
  type PlayedByKey,
  type RangeKey,
  type SortKey,
  type StatusKey,
  type TypeKey,
} from "./derive";
import { Icon, type IconName } from "./icons";
import { FilterPanel } from "./filter-panel";

export function FilterBar({
  filters,
  onChange,
  onReset,
  dirty,
  bookmakers,
  competitions,
  onExport,
}: {
  filters: Filters;
  onChange: (patch: Partial<Filters>) => void;
  onReset: () => void;
  dirty: boolean;
  bookmakers: string[];
  competitions: string[];
  onExport?: () => void;
}) {
  const preset = (
    ["all", "today", "7d", "month", "lastmonth"] as const
  ).includes(filters.range as "all" | "today" | "7d" | "month" | "lastmonth")
    ? ((filters.range === "7d" ? "week" : filters.range) as "all" | "today" | "month" | "lastmonth" | "week")
    : "custom";
  return (
    <>
      <div className="mt-4">
        <FilterPanel
          preset={preset}
          onPreset={(next) => {
            const now = new Date();
            const key = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
            if (next === "today") {
              onChange({ range: "today", month: "", year: "", startDate: key(now), endDate: key(now) });
            } else if (next === "week") {
              const monday = new Date(now);
              monday.setDate(monday.getDate() - ((monday.getDay() + 6) % 7));
              const sunday = new Date(monday);
              sunday.setDate(sunday.getDate() + 6);
              onChange({ range: "7d", month: "", year: "", startDate: key(monday), endDate: key(sunday) });
            } else if (next === "month") {
              onChange({ range: "month", month: "", year: "", startDate: "", endDate: "" });
            } else if (next === "lastmonth") {
              onChange({ range: "lastmonth", month: "", year: "", startDate: "", endDate: "" });
            } else if (next === "all") {
              onChange({ range: "all", month: "", year: "", startDate: "", endDate: "" });
            } else {
              onChange({ startDate: key(now), endDate: key(now) });
            }
          }}
          month={filters.month}
          onMonth={(month) => onChange({ month })}
          year={filters.year}
          onYear={(year) => onChange({ year })}
          startDate={filters.startDate}
          onStartDate={(startDate) => onChange({ startDate })}
          endDate={filters.endDate}
          onEndDate={(endDate) => onChange({ endDate })}
          rows="all"
          query={filters.query}
          onQuery={(query) => onChange({ query })}
          searchPlaceholder="Search bets, markets, teams…"
          onExport={onExport}
          onReset={onReset}
        />
      </div>
    <div className="mt-2 rounded-xl border border-line bg-ink-900/50 p-2">
      <div className="flex flex-wrap items-center gap-1">
        <Divider />

        <Select
          icon="book"
          label="Bookmaker"
          value={filters.bookmaker}
          onChange={(value) => onChange({ bookmaker: value })}
        >
          <option value="">All bookmakers</option>
          {bookmakers.map((name) => (
            <option key={name} value={name}>
              {name}
            </option>
          ))}
        </Select>

        <Divider />

        <Select
          icon="ball"
          label="Competition"
          value={filters.competition}
          onChange={(value) => onChange({ competition: value })}
        >
          <option value="">All competitions</option>
          {competitions.map((name) => (
            <option key={name} value={name}>
              {name}
            </option>
          ))}
        </Select>

        <Divider />

        <Select
          icon="layers"
          label="Status"
          value={filters.status}
          onChange={(value) => onChange({ status: value as StatusKey })}
        >
          <option value="all">All statuses</option>
          <option value="won">Won</option>
          <option value="lost">Lost</option>
          <option value="pending">Pending</option>
        </Select>

        <Divider />

        <Select
          icon="layers"
          label="Played by"
          value={filters.playedBy}
          onChange={(value) => onChange({ playedBy: value as PlayedByKey })}
        >
          <option value="all">Everyone</option>
          <option value="emife">Emife</option>
          <option value="oyins">Oyins</option>
          <option value="agent">Agent</option>
        </Select>

        <div className="ml-auto flex w-full flex-1 items-center gap-2 sm:w-auto sm:min-w-[320px]">
          <Select
            icon="sort"
            label="Sort by"
            value={filters.sort}
            onChange={(value) => onChange({ sort: value as SortKey })}
          >
            <option value="date">Newest</option>
            <option value="stake">Stake (high → low)</option>
            <option value="profit">Profit (high → low)</option>
            <option value="odds">Odds (high → low)</option>
          </Select>
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2 px-2 pt-2 pb-1">
        <TypePill
          active={filters.betType === "all"}
          onClick={() => onChange({ betType: "all" })}
        >
          All types
        </TypePill>
        <TypePill
          active={filters.betType === "accumulator"}
          onClick={() => onChange({ betType: "accumulator" })}
        >
          Accumulators
        </TypePill>
        <TypePill
          active={filters.betType === "single"}
          onClick={() => onChange({ betType: "single" })}
        >
          Singles
        </TypePill>

        {dirty && (
          <button
            type="button"
            onClick={onReset}
            className="ml-auto font-mono text-[10px] tracking-widest text-mist-500 uppercase transition hover:text-mist-200"
          >
            Clear filters
          </button>
        )}
      </div>
    </div>
    </>
  );
}

function TypePill({
  active,
  onClick,
  children,
}: {
  active: boolean;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={`rounded-full border px-3 py-1 text-[11px] transition ${
        active
          ? "border-turf-400/30 bg-turf-500/10 text-turf-300"
          : "border-line-strong text-mist-400 hover:border-line-strong hover:text-mist-200"
      }`}
    >
      {children}
    </button>
  );
}

function Divider() {
  return <span className="mx-1 hidden h-8 w-px bg-raised sm:block" />;
}

function Select({
  icon,
  label,
  value,
  onChange,
  children,
}: {
  icon: IconName;
  label: string;
  value: string;
  onChange: (value: string) => void;
  children: React.ReactNode;
}) {
  return (
    <label className="flex min-w-0 items-center gap-2 rounded-lg px-2 py-1.5 transition hover:bg-hover">
      <Icon name={icon} className="size-4 shrink-0 text-mist-500" />
      <span className="min-w-0">
        <span className="block font-mono text-[8px] tracking-widest text-mist-500 uppercase">
          {label}
        </span>
        <span className="relative block">
          <select
            value={value}
            onChange={(event) => onChange(event.target.value)}
            className="w-full max-w-[10rem] cursor-pointer appearance-none truncate bg-transparent pr-4 text-[12px] text-mist-100 outline-none"
          >
            {children}
          </select>
          <Icon
            name="chevron"
            className="pointer-events-none absolute top-1/2 right-0 size-3 -translate-y-1/2 text-mist-500"
          />
        </span>
      </span>
    </label>
  );
}
