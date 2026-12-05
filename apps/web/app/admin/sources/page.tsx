"use client";

import { SiteHeader } from "@/components/site-header";
import { LoadingNote } from "@/components/loading-note";
import { formatAge, getAdminSources, type SourceCoverage } from "@/lib/api";
import { useApiData } from "@/lib/use-api";

const ROLE_TONE: Record<string, string> = {
  primary: "border-turf-400/30 bg-turf-500/10 text-turf-200",
  secondary: "border-flag-400/30 bg-flag-400/10 text-flag-300",
  historical: "border-line-strong bg-ink-950 text-mist-300",
  candidate: "border-loss-400/25 bg-loss-500/[0.06] text-loss-300",
};

export default function SourcesPage() {
  const { data, loading } = useApiData<SourceCoverage[] | null>(
    "admin-sources",
    getAdminSources,
  );

  return (
    <>
      <SiteHeader />
      <main className="mx-auto max-w-6xl px-6 py-12">
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <p className="font-mono text-[11px] tracking-widest text-turf-300 uppercase">
              Admin · Sources
            </p>
            <h1 className="mt-2 text-3xl font-bold tracking-tight">
              Where the numbers come from
            </h1>
            <p className="mt-2 max-w-2xl text-sm leading-relaxed text-mist-400">
              Every source is listed with its access position and the coverage
              it has actually produced. A candidate stayed a candidate because
              a public page is not a permitted API, not because it was skipped.
            </p>
          </div>
          <a
            href="/admin/health"
            className="rounded-lg border border-white/10 px-3 py-1.5 text-xs text-mist-300 transition hover:border-white/25 hover:bg-white/5"
          >
            Data health
          </a>
        </div>

        {loading && <LoadingNote label="Reading source coverage…" />}

        {!loading && data === null && (
          <div className="panel mt-8 border-flag-400/30 p-5">
            <p className="text-sm font-medium text-flag-400">
              Source coverage endpoint unreachable
            </p>
            <p className="mt-1 text-xs text-mist-400">
              The API is down, or this deployment is not proxying{" "}
              <code className="font-mono">/api/v1/admin/sources</code>.
            </p>
          </div>
        )}

        {data && data.length === 0 && (
          <p className="mt-8 text-sm text-mist-400">No sources registered.</p>
        )}

        {data && data.length > 0 && (
          <div className="mt-8 space-y-3">
            {data.map((source) => (
              <article
                key={source.name}
                className="rounded-2xl border border-line bg-ink-900/60 p-4"
              >
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <h2 className="text-base font-semibold tracking-tight">
                        {source.name}
                      </h2>
                      <span
                        className={`rounded-full border px-2 py-0.5 font-mono text-[9px] tracking-widest uppercase ${ROLE_TONE[source.role] ?? ROLE_TONE.candidate}`}
                      >
                        {source.role}
                      </span>
                      <span className="font-mono text-[10px] text-mist-500">
                        {source.integrated ? "integrated" : "not integrated"}
                      </span>
                      <span
                        className={`font-mono text-[10px] ${source.permitted ? "text-turf-300" : "text-loss-300"}`}
                      >
                        {source.permitted
                          ? "programmatic use permitted"
                          : "automated use not permitted"}
                      </span>
                    </div>
                    <p className="mt-1 text-[11px] text-mist-500">
                      {source.access} · {source.competitions}
                    </p>
                    <p className="mt-1 text-[11px] leading-relaxed text-mist-400">
                      {source.fields}
                    </p>
                    <p className="mt-1 max-w-3xl text-[11px] leading-relaxed text-mist-500">
                      {source.notes}
                    </p>
                  </div>
                  <p className="shrink-0 font-mono text-[10px] text-mist-500">
                    {source.last_success
                      ? `last success ${formatAge(source.last_success)}`
                      : "no successful run yet"}
                  </p>
                </div>

                <div className="mt-3 grid grid-cols-2 gap-2 sm:grid-cols-4 lg:grid-cols-7">
                  <Metric label="Matched" value={source.fixtures_matched} />
                  <Metric label="FT corners" value={source.verified_full_time_corners} />
                  <Metric label="1H corners" value={source.verified_first_half_corners} />
                  <Metric label="2H corners" value={source.verified_second_half_corners} />
                  <Metric label="Picks settled" value={source.recovered_picks} />
                  <Metric
                    label="Conflicts"
                    value={source.conflicts}
                    tone={source.conflicts > 0 ? "bad" : undefined}
                  />
                  <Metric
                    label="Rate limits"
                    value={source.rate_limit_failures}
                    tone={source.rate_limit_failures > 0 ? "bad" : undefined}
                  />
                </div>
              </article>
            ))}
          </div>
        )}
      </main>
    </>
  );
}

function Metric({
  label,
  value,
  tone,
}: {
  label: string;
  value: number;
  tone?: "bad";
}) {
  return (
    <div className="rounded-lg border border-line bg-ink-950/40 px-3 py-2">
      <p className="font-mono text-[9px] tracking-widest text-mist-500 uppercase">
        {label}
      </p>
      <p
        className={`mt-0.5 font-mono text-base tabular-nums ${
          tone === "bad" && value > 0 ? "text-loss-300" : "text-mist-100"
        }`}
      >
        {value}
      </p>
    </div>
  );
}
