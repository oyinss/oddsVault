"use client";

import type { ReactNode } from "react";
import {
  faCalendarDay,
  faCalendarDays,
  faCalendarWeek,
  faCalendarAlt,
  faFileCsv,
  faFilterCircleXmark,
  faLayerGroup,
} from "@fortawesome/free-solid-svg-icons";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";

import { MONTHS } from "./derive";

// FilterPanel is the PISOL-style filter bar shared by the My Bets tabs:
// preset pills on top, then Month / Year / Rows selects and a search box,
// with Export to CSV and Reset filters on the right.
export function FilterPanel({
  preset,
  onPreset,
  month,
  onMonth,
  year,
  onYear,
  startDate,
  onStartDate,
  endDate,
  onEndDate,
  rows,
  onRows,
  weeks,
  weekValue,
  onWeekChange,
  query,
  onQuery,
  searchPlaceholder,
  onExport,
  onReset,
  extra,
}: {
  preset: "all" | "today" | "month" | "lastmonth" | "week" | "custom";
  onPreset: (preset: "all" | "today" | "month" | "lastmonth" | "week" | "custom") => void;
  month: string;
  onMonth: (month: string) => void;
  year: string;
  onYear: (year: string) => void;
  startDate: string;
  onStartDate: (value: string) => void;
  endDate: string;
  onEndDate: (value: string) => void;
  rows: string;
  onRows?: (rows: string) => void;
  weeks?: Array<{ value: string; label: string }>;
  weekValue?: string;
  onWeekChange?: (value: string) => void;
  query: string;
  onQuery: (query: string) => void;
  searchPlaceholder?: string;
  onExport?: () => void;
  onReset: () => void;
  extra?: ReactNode;
}) {
  const presets = [
    { key: "all", label: "All", icon: faLayerGroup },
    { key: "today", label: "Today", icon: faCalendarDay },
    { key: "week", label: "This week", icon: faCalendarWeek },
    { key: "month", label: "This Month", icon: faCalendarDays },
    { key: "custom", label: "Custom Range", icon: faCalendarAlt },
  ] as const;
  const selectClass =
    "rounded-lg border border-line-strong bg-ink-950 px-2 py-1.5 text-xs text-mist-100 outline-none";
  const labelClass =
    "font-mono text-[10px] tracking-widest text-mist-500 uppercase";
  return (
    <div className="rounded-xl border border-line bg-ink-900/60 p-3">
      <div className="flex flex-wrap items-center gap-2">
        {presets.map((item) => (
          <button
            key={item.key}
            type="button"
            onClick={() => onPreset(item.key)}
            aria-pressed={preset === item.key}
            className={`inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-semibold transition ${
              preset === item.key
                ? "border-turf-400/60 bg-turf-500 text-ink-950"
                : "border-line text-mist-200 hover:border-turf-400/40"
            }`}
          >
            {"icon" in item && item.icon ? (
              <FontAwesomeIcon icon={item.icon} className="size-3" />
            ) : null}
            {item.label}
          </button>
        ))}
        <span className="ml-auto flex gap-2">
          {onExport ? (
            <button
              type="button"
              onClick={onExport}
              className="inline-flex items-center gap-1.5 rounded-lg bg-turf-500 px-3 py-1.5 text-xs font-semibold text-ink-950 transition hover:bg-turf-400"
            >
              <FontAwesomeIcon icon={faFileCsv} className="size-3" />
              Export to CSV
            </button>
          ) : null}
          <button
            type="button"
            onClick={onReset}
            className="inline-flex items-center gap-1.5 rounded-lg bg-loss-500 px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-loss-400"
          >
            <FontAwesomeIcon icon={faFilterCircleXmark} className="size-3" />
            Reset filters
          </button>
        </span>
      </div>
      <div className="mt-3 flex flex-wrap items-end gap-2">
        {preset === "week" && weeks && onWeekChange ? (
          <label className="flex flex-col gap-1">
            <span className={labelClass}>Week</span>
            <select value={weekValue ?? ""} onChange={(e) => onWeekChange(e.target.value)} className={selectClass}>
              <option value="" className="bg-ink-900">This week</option>
              {weeks.map((week) => (
                <option key={week.value} value={week.value} className="bg-ink-900">
                  {week.label}
                </option>
              ))}
            </select>
          </label>
        ) : preset === "month" || preset === "lastmonth" ? (
          <>
            <label className="flex flex-col gap-1">
              <span className={labelClass}>Month</span>
              <select value={month} onChange={(e) => onMonth(e.target.value)} className={selectClass}>
                <option value="" className="bg-ink-900">All months</option>
                {MONTHS.map((name, i) => (
                  <option key={name} value={String(i + 1).padStart(2, "0")} className="bg-ink-900">
                    {name}
                  </option>
                ))}
              </select>
            </label>
            <label className="flex flex-col gap-1">
              <span className={labelClass}>Year</span>
              <select value={year} onChange={(e) => onYear(e.target.value)} className={selectClass}>
                <option value="" className="bg-ink-900">All years</option>
                {[2025, 2026, 2027].map((value) => (
                  <option key={value} value={String(value)} className="bg-ink-900">
                    {value}
                  </option>
                ))}
              </select>
            </label>
          </>
        ) : preset === "today" ? (
          <label className="flex flex-col gap-1">
            <span className={labelClass}>Date</span>
            <input
              type="date"
              value={startDate}
              onChange={(e) => {
                onStartDate(e.target.value);
                onEndDate(e.target.value);
              }}
              className={selectClass}
            />
          </label>
        ) : preset !== "all" ? (
          <>
            <label className="flex flex-col gap-1">
              <span className={labelClass}>Start date</span>
              <input
                type="date"
                value={startDate}
                onChange={(e) => onStartDate(e.target.value)}
                className={selectClass}
              />
            </label>
            <label className="flex flex-col gap-1">
              <span className={labelClass}>End date</span>
              <input
                type="date"
                value={endDate}
                onChange={(e) => onEndDate(e.target.value)}
                className={selectClass}
              />
            </label>
          </>
        ) : null}
        {onRows ? (
          <label className="flex flex-col gap-1">
            <span className={labelClass}>Rows</span>
            <select value={rows} onChange={(e) => onRows(e.target.value)} className={selectClass}>
              <option value="all" className="bg-ink-900">All rows</option>
              <option value="10" className="bg-ink-900">10 rows</option>
              <option value="25" className="bg-ink-900">25 rows</option>
              <option value="50" className="bg-ink-900">50 rows</option>
            </select>
          </label>
        ) : null}
        {extra}
        <label className="flex min-w-0 flex-1 flex-col gap-1">
          <span className={labelClass}>Search</span>
          <input
            type="search"
            value={query}
            onChange={(e) => onQuery(e.target.value)}
            placeholder={searchPlaceholder ?? "Search…"}
            className="w-full rounded-lg border border-line-strong bg-ink-950 px-2.5 py-1.5 text-xs text-mist-100 outline-none placeholder:text-mist-500"
          />
        </label>
      </div>
    </div>
  );
}

export function downloadCsv(filename: string, lines: string[]) {
  const blob = new Blob([lines.join("\n")], { type: "text/csv" });
  const url = URL.createObjectURL(blob);
  const area = document.createElement("a");
  area.href = url;
  area.download = filename;
  area.click();
  URL.revokeObjectURL(url);
}
