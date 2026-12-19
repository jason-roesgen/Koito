import { useQuery } from "@tanstack/react-query";
import { apiFetch, type Stats } from "api/api";
import { analyticsPeriods, durationLabels, getAnalyticsOverview, type DurationBreakdown, type AnalyticsOverview } from "api/analytics";
import { useAppContext } from "~/providers/AppProvider";
import CardHeader from "./primitives/CardHeader";

const getStats = (period: string) =>
  apiFetch<Stats>("/apis/web/v1/stats", { period });

export default function AllTimeStats({ period, setPeriod, showStats = true }: {
  period?: string; setPeriod?: (period: string) => void; showStats?: boolean;
}) {
  const { analytics } = useAppContext();
  const { current } = analytics;
  const personal = period !== undefined && current.id !== "legacy";
  const { isPending, isError, data, error } = useQuery<Stats | AnalyticsOverview>({
    // Keep private data out of other scopes' and accounts' query entries.
    queryKey: personal ? ["analytics", "overview", analytics.key, current.id, period, analytics.duration] : ["stats", "all_time"],
    queryFn: ({ signal }) => personal ? getAnalyticsOverview(current, period, analytics.duration, signal) : getStats("all_time"),
    enabled: analytics.ready && showStats,
  });

  const periodLabels: Record<string, string> = {
    all_time: "All time", day: "Past day", week: "Past week", month: "Past month", year: "Past year",
  };
  if (!analytics.ready) return <AllTimeStatsSkeleton />;
  const heading = (
    <>
      <CardHeader>{personal ? "Listening overview" : "All time stats"}</CardHeader>
      {personal && (
        <div className="flex flex-wrap items-center gap-2 text-sm">
          <span>{current.label}</span>
          <label className="flex items-center gap-2">
            <span>Overview period</span>
            <select className="rounded-(--border-radius) border border-(--color-border) bg-primary px-2 py-1"
              value={period} onChange={event => setPeriod?.(event.target.value)}>
              {analyticsPeriods.map(value => <option key={value} value={value}>{periodLabels[value]}</option>)}
            </select>
          </label>
        </div>
      )}
    </>
  );

  if (!showStats) return <section>{heading}</section>;
  if (isPending) return <section>{heading}<p role="status" className="mt-4">Loading listening statistics…</p></section>;
  if (isError) return <section>{heading}<p role="alert" className="error">{error.message}</p></section>;

  const numberClasses = "header-font font-bold text-xl";

  return (
    <section>
      {heading}
      {personal && data.listen_count === 0 && <p className="mt-3">No listens in this source and period.</p>}
      <div className="flex flex-wrap gap-x-6 gap-y-1">
        <div>
          <div className="mt-6">
            {"duration" in data && personal
              ? <OverviewDuration duration={data.duration} />
              : <><span className={numberClasses} title={Math.floor(data.minutes_listened / 60) + " hours"}>{data.minutes_listened}</span> Minutes</>}
          </div>
          <div>
            <span className={numberClasses}>{data.listen_count}</span> Plays
          </div>
          <div>
            <span className={numberClasses}>{data.track_count}</span> Tracks
          </div>
          <div>
            <span className={numberClasses}>{data.album_count}</span> Albums
          </div>
          <div>
            <span className={numberClasses}>{data.artist_count}</span> Artists
          </div>
        </div>
        <div>
          <div className="mt-6">
            <span className={numberClasses}>{data.days_active}</span> Days
            Active
          </div>
          <div>
            <span className={numberClasses}>{data.longest_streak}</span> Longest
            Streak
          </div>
          <div>
            <span className={numberClasses}>
              {data.avg_daily_plays.toFixed(1)}
            </span>{" "}
            Avg. Daily Plays
          </div>
          <div>
            <span className={numberClasses}>
              {data.tracks_per_artist.toFixed(1)}
            </span>{" "}
            Avg. Tracks / Artist
          </div>
          <div>
            <span className={numberClasses}>
              {data.albums_per_artist.toFixed(1)}
            </span>{" "}
            Avg. Albums / Artist
          </div>
        </div>
      </div>
    </section>
  );
}

function displayDuration(value: string | null): string {
  if (value === null) return "Unavailable";
  const ms = BigInt(value);
  const minutes = ms / 60_000n;
  const seconds = Number(ms % 60_000n) / 1000;
  if (minutes === 0n) return `${seconds.toLocaleString(undefined, { maximumFractionDigits: 3 })} s`;
  return `${minutes.toLocaleString()} min ${seconds.toLocaleString(undefined, { maximumFractionDigits: 3 })} s`;
}

function OverviewDuration({ duration }: { duration: DurationBreakdown }) {
  const { mode, measured_coverage_percent: percent, events, measured_events: measured, fallback_events: fallback, estimated_events: estimated } = duration;
  return (
    <div className="mb-3 max-w-xs">
      <div>{durationLabels[mode]} listening time</div>
      <strong className="header-font text-xl">{displayDuration(duration.selected_ms)}</strong>
      {percent !== null && (
        <p className="text-sm text-(--color-fg-secondary)">
          {measured.toLocaleString()} of {events.toLocaleString()} plays measured ({percent.toLocaleString(undefined, { maximumFractionDigits: 1 })}%).
        </p>
      )}
      {mode === "measured" && measured < events && <p className="text-sm">Includes only recorded playback measurements.</p>}
      {mode === "estimated" && estimated < events && <p className="text-sm">{(events - estimated).toLocaleString()} plays have no catalog estimate.</p>}
      {mode === "hybrid" && events > 0 && (
        <div className="text-sm">
          <p>Measured: {displayDuration(duration.measured_ms)} · Catalog fallback: {duration.fallback_ms === null ? "None" : displayDuration(duration.fallback_ms)}</p>
          {measured + fallback < events && <p>{(events - measured - fallback).toLocaleString()} plays have neither duration.</p>}
        </div>
      )}
    </div>
  );
}

export function AllTimeStatsSkeleton() {
  const barWidths = [80, 60, 70, 50, 60];
  return (
    <div>
      <CardHeader>All time stats</CardHeader>
      <div className="flex flex-wrap gap-x-6 gap-y-1">
        <div className="mt-6 flex flex-col gap-2">
          {barWidths.map((w, i) => (
            <div key={i} className="flex items-center gap-2">
              <div
                className="h-5 bg-secondary animate-pulse rounded-(--border-radius)"
                style={{ width: 40 }}
              />
              <div
                className="h-3 bg-secondary animate-pulse rounded-(--border-radius)"
                style={{ width: w }}
              />
            </div>
          ))}
        </div>
        <div className="mt-6 flex flex-col gap-2">
          {barWidths.map((w, i) => (
            <div key={i} className="flex items-center gap-2">
              <div
                className="h-5 bg-secondary animate-pulse rounded-(--border-radius)"
                style={{ width: 40 }}
              />
              <div
                className="h-3 bg-secondary animate-pulse rounded-(--border-radius)"
                style={{ width: w }}
              />
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
