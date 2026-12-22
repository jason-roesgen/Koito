import { useQuery } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { useSearchParams } from "react-router";
import { fetchAnalytics, type AnalyticsRankingItem, type AnalyticsRankings } from "api/analytics";
import { useAppContext } from "~/providers/AppProvider";
import { chartApiParams } from "~/utils/chartCalendar";
import type { Album, Artist, Track, Ranked, PaginatedResponse } from "api/api";
import TopItemList from "~/components/TopItemList";
import ChartCalendarControls from "~/components/ChartCalendarControls";
import ChartLayout from "./ChartLayout";

const charts = {
  track: { title: "Top Tracks", plural: "tracks", label: "Track" },
  album: { title: "Top Albums", plural: "albums", label: "Album" },
  artist: { title: "Top Artists", plural: "artists", label: "Artist" },
} as const;

type Page = PaginatedResponse<Ranked<Track | Album | Artist | AnalyticsRankingItem>>;
const empty: Page = { items: [], items_per_page: 20, total_record_count: 0, current_page: 1, has_next_page: false };

export default function RankedChart({ type }: { type: keyof typeof charts }) {
  const chart = charts[type];
  const { analytics } = useAppContext();
  const [search, setSearch] = useSearchParams();
  const personal = analytics.current.id !== "legacy";
  const rankBy = search.get("rank_by") === "time" ? "time" : "plays";
  const mode = rankBy === "time" ? analytics.duration : "estimated";
  const scopeKey = `${analytics.key ?? ""}:${analytics.current.id}:${personal ? mode : ""}`;
  const [previousScope, setPreviousScope] = useState<string>();
  const changing = previousScope !== undefined && previousScope !== scopeKey;
  useEffect(() => {
    if (!analytics.ready) return;
    if (changing && search.has("page")) {
      const next = new URLSearchParams(search);
      next.set("page", "1");
      setSearch(next, { replace: true });
    }
    setPreviousScope(scopeKey);
  }, [analytics.ready, changing, scopeKey, search, setSearch]);

  const query = useQuery<Page>({
    queryKey: ["analytics", "full-ranking", type, scopeKey, search.toString()],
    enabled: analytics.ready && !changing,
    queryFn: async ({ signal }) => {
      const calendar = chartApiParams(search);
      if (!personal) {
        const response = await fetch(`/apis/web/v1/top/${chart.plural}?${calendar}`, { signal });
        if (!response.ok) throw new Error(`Could not load ${chart.plural}.`);
        return response.json();
      }
      const filters = new URLSearchParams({ kind: chart.plural, rank_by: rankBy, duration_mode: mode, limit: "20" });
      if (calendar.has("from") && calendar.has("to")) {
        filters.set("from", calendar.get("from")!);
        filters.set("to", calendar.get("to")!);
      } else filters.set("period", "all_time");
      for (const name of ["artist_id", "album_id", "track_id", "page"]) {
        const value = calendar.get(name);
        if (value) filters.set(name, value);
      }
      const limit = Number(calendar.get("limit"));
      if (Number.isInteger(limit) && limit > 0) filters.set("limit", String(Math.min(100, limit)));
      const result = await fetchAnalytics<AnalyticsRankings>("rankings", analytics.current, filters, signal);
      if (result.rank_by !== rankBy || result.duration_mode !== mode || !result.rankings[chart.plural]) {
        throw new Error("The returned ranking did not match the selection.");
      }
      return result.rankings[chart.plural]!;
    },
  });
  useEffect(() => {
    if (personal || !query.data || query.data.items.length > 0 || query.data.current_page <= 1) return;
    const next = new URLSearchParams(search);
    next.set("page", "1");
    setSearch(next, { replace: true });
  }, [personal, query.data, search, setSearch]);
  return (
    <ChartLayout
      title={chart.title}
      managed
      initialData={query.data ?? empty}
      endpoint={`chart/top/${chart.plural}`}
      controls={<ChartCalendarControls />}
      render={({ data, page, onNext, onPrev }) => (
        <div className="flex flex-col gap-5 text-sm md:text-[16px] w-11/12 max-w-[1000px]">
          <p>{analytics.current.label}</p>
          <label className="self-start">Rank by{" "}
            <select value={rankBy} className="border rounded px-2 py-1 bg-secondary" onChange={event => {
              const next = new URLSearchParams(search);
              next.set("rank_by", event.target.value);
              next.set("page", "1");
              setSearch(next);
            }}>
              <option value="plays">Plays</option><option value="time">Listening time</option>
            </select>
          </label>
          {changing || query.isPending ? <p role="status">Loading rankings…</p> : query.isError
            ? <p role="alert">{query.error.message}</p>
            : data.items.length === 0 ? <p role="status">No {chart.plural} listened to in this period.</p>
            : <TopItemList ranked separators data={data} rankBy={rankBy} className="w-full" type={type} slug="" />}
          <nav aria-label={`${chart.label} result pages`} className="flex flex-wrap items-center justify-center gap-3 sm:gap-6">
            <button className="default" onClick={onPrev} disabled={page <= 1}>
              Previous page
            </button>
            <span aria-live="polite">
              Page {page} of {Math.max(1, Math.ceil(data.total_record_count / data.items_per_page))}
            </span>
            <button className="default" onClick={onNext} disabled={!data.has_next_page}>
              Next page
            </button>
          </nav>
        </div>
      )}
    />
  );
}
