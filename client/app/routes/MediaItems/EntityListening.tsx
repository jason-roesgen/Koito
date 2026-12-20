import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import {
  analyticsPeriods, durationLabels, fetchAnalytics, selectedDurationMS,
  type AnalyticsEntityKind, type AnalyticsEntityReport, type AnalyticsRankings, type RankingCardQuery,
} from "api/analytics";
import ActivityGrid from "~/components/ActivityGrid";
import InterestGraph from "~/components/InterestGraph";
import LastPlayed from "~/components/LastPlayed";
import { useAppContext } from "~/providers/AppProvider";
import { formatListeningDuration } from "~/utils/formatListeningDuration";

const periodLabels = {
  all_time: "All time", day: "Past day", week: "Past week", month: "Past month", year: "Past year",
};

export function useEntityDetail(kind: AnalyticsEntityKind, id: number) {
  const { analytics, dashboard: { rankBy } } = useAppContext();
  const [period, setPeriod] = useState<(typeof analyticsPeriods)[number]>("all_time");
  const active = !analytics.ready || analytics.current.id !== "legacy";
  const entity = { [`${kind}_id`]: String(id) };
  const key = ["analytics", "entity", analytics.key, analytics.current.id, kind, id, period];
  const report = useQuery({
    queryKey: key,
    enabled: analytics.ready && analytics.current.id !== "legacy",
    queryFn: async ({ signal }) => {
      const result = await fetchAnalytics<AnalyticsEntityReport>("entity", analytics.current,
        new URLSearchParams({ ...entity, period }), signal);
      if (result.entity?.kind !== kind || result.entity.id !== id) throw new Error("Wrong entity in analytics response");
      return result;
    },
  });

  const timeMode = rankBy === "time" ? analytics.duration : "estimated";
  const bounds = report.data;
  const related = useQuery({
    queryKey: [...key, "related", bounds?.from, bounds?.to, rankBy, timeMode],
    enabled: active && !!bounds && kind !== "track",
    queryFn: async ({ signal }) => {
      const result = await fetchAnalytics<AnalyticsRankings>("rankings", analytics.current, new URLSearchParams({
        ...entity, from: String(bounds!.from), to: String(bounds!.to),
        kind: kind === "artist" ? "tracks,albums" : "tracks",
        limit: kind === "artist" ? "99" : "8", rank_by: rankBy, duration_mode: timeMode,
      }), signal);
      if (result.rank_by !== rankBy || result.duration_mode !== timeMode) throw new Error("Wrong ranking metric in analytics response");
      return result;
    },
  });
  function ranking(group: "tracks" | "albums", limit: number): RankingCardQuery {
    const page = related.data?.rankings[group];
    return {
      data: page && { ...page, items: page.items.slice(0, limit) },
      isPending: related.isPending && !report.isError,
      isError: related.isError || report.isError,
      error: related.error ?? report.error,
    };
  }
  return { active, report, ranking, period, setPeriod, analytics };
}

export function EntityStats({ detail, instanceWide }: {
  detail: ReturnType<typeof useEntityDetail>;
  instanceWide?: string;
}) {
  const { analytics, report, period, setPeriod } = detail;
  if (!analytics.ready) return <p role="status">Loading analytics preferences…</p>;
  const data = report.data;
  return (
    <section aria-label="Personal listening statistics" className="mt-2 flex flex-col gap-2">
      <p className="font-medium">{analytics.current.label}</p>
      <label className="flex flex-wrap items-center gap-2">
        Listening period
        <select value={period} className="border rounded px-2 py-1 bg-secondary"
          onChange={event => {
            const next = analyticsPeriods.find(value => value === event.target.value);
            if (next) setPeriod(next);
          }}>
          {analyticsPeriods.map(value => <option key={value} value={value}>{periodLabels[value]}</option>)}
        </select>
      </label>
      {report.isPending && <p role="status">Loading personal listening statistics…</p>}
      {report.isError && <p role="alert">{report.error.message}</p>}
      {data && !report.isError && (
        <div aria-live="polite">
          <p>{data.duration.events.toLocaleString()} recorded plays</p>
          <p>{durationLabels[analytics.duration]} time: {formatListeningDuration(selectedDurationMS(data.duration, analytics.duration))}</p>
          <p className="text-sm text-(--color-fg-secondary)">
            Measured coverage: {data.duration.measured_events.toLocaleString()} of {data.duration.events.toLocaleString()} plays
          </p>
          {data.first_listen && <p>First recorded listen: <time dateTime={data.first_listen}>{new Date(data.first_listen).toLocaleString()}</time></p>}
          {data.last_listen && <p>Last recorded listen: <time dateTime={data.last_listen}>{new Date(data.last_listen).toLocaleString()}</time></p>}
          {!data.duration.events && <p>No listens match this source and period.</p>}
        </div>
      )}
      {instanceWide && <p className="text-sm text-(--color-fg-secondary)">{instanceWide}</p>}
    </section>
  );
}

type EntityListeningProps = {
  detail: ReturnType<typeof useEntityDetail>;
  kind: AnalyticsEntityKind;
  id: number;
};

function entityIDs(kind: AnalyticsEntityKind, id: number) {
  return {
    trackId: kind === "track" ? id : undefined,
    albumId: kind === "album" ? id : undefined,
    artistId: kind === "artist" ? id : undefined,
  };
}

export function EntityRecent({ detail, kind, id }: EntityListeningProps) {
  const { active, report } = detail;
  if (active && (!report.data || report.isError)) return null;
  return (
    <div className="w-full sm:min-w-[350px] flex-1">
      <LastPlayed limit={11} {...entityIDs(kind, id)} analyticsBounds={active ? report.data : undefined}
        showNowPlaying showSeeMore={active || kind !== "track"} />
    </div>
  );
}

export function EntityActivity({ detail, kind, id }: EntityListeningProps) {
  const { active, report } = detail;
  if (active && (!report.data || report.isError)) return null;
  const data = active ? report.data : undefined;
  return (
    <div className="flex flex-wrap gap-10">
      <InterestGraph type={kind} id={id} scoped={data?.interest} />
      <ActivityGrid {...entityIDs(kind, id)} scoped={data?.activity} configurable />
    </div>
  );
}
