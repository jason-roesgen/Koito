import { useQuery } from "@tanstack/react-query";
import { fetchAnalytics, type AnalyticsRankings } from "api/analytics";
import ListeningMilestones from "~/components/ListeningMilestones";
import ListeningByHour from "~/components/ListeningByHour";
import type { Route } from "./+types/Home";
import TopTracks from "~/components/TopTracks";
import LastPlayed from "~/components/LastPlayed";
import ActivityGrid from "~/components/ActivityGrid";
import TopArtistsCard from "~/components/TopArtistsCard";
import AllTimeStats from "~/components/AllTimeStats";
import { useState } from "react";
import { useAppContext } from "~/providers/AppProvider";
import { sectionKeys } from "~/hooks/useDashboardPreferences";
import PeriodSelector from "~/components/PeriodSelector";
import TopAlbumsCard from "~/components/TopAlbumsCard";

export function meta({}: Route.MetaArgs) {
  return [{ title: "Koito" }, { name: "description", content: "Koito" }];
}

export default function Home() {
  const [overviewPeriod, setOverviewPeriod] = useState("all_time");
  const [period, setPeriod] = useState("week");
  const { dashboard, analytics } = useAppContext();
  const { visible, ready, rankBy } = dashboard;

  const showRankings = visible.artists || visible.albums || visible.tracks;
  const personal = analytics.current.id !== "legacy";
  const showOverviewControls = visible.stats || (personal && (visible.activity || visible.recent || visible.hourly || showRankings));
  const rankingMode = rankBy === "time" ? analytics.duration : "estimated";
  const scopedRanks = useQuery({
    queryKey: ["analytics", "rankings", analytics.key, analytics.current.id, overviewPeriod, rankBy, rankingMode],
    queryFn: async ({ signal }) => {
      const result = await fetchAnalytics<AnalyticsRankings>("rankings", analytics.current,
        new URLSearchParams({ period: overviewPeriod, rank_by: rankBy, duration_mode: rankingMode }), signal);
      if (result.rank_by !== rankBy || result.duration_mode !== rankingMode) throw new Error("The returned ranking did not match the selection.");
      return result;
    },
    enabled: personal && ready && analytics.ready && showRankings,
  });
  function rankingCard(kind: "artists" | "albums" | "tracks", limit: number) {
    if (!personal) return undefined;
    const result = scopedRanks.data;
    const page = result?.rankings[kind];
    const chartHref = result && `/chart/top/${kind}?from=${result.from}&to=${result.to}&rank_by=${rankBy}`;
    return {
      isPending: scopedRanks.isPending, isError: scopedRanks.isError, error: scopedRanks.error,
      chartHref,
      data: page ? { ...page, items: page.items.slice(0, limit) } : undefined,
    };
  }
  const showAny = sectionKeys.some(key => visible[key]);

  return (
    <main className="flex grow justify-center pb-4 w-full">
      <div className="flex-1 flex flex-col items-center gap-10 md:gap-12 min-h-0 mt-8 sm:mt-10 mx-4 sm:mx-10">
        {ready && analytics.ready && (
          <>
            {!showAny && (
              <p role="status" className="text-(--color-fg-secondary) text-center">
                All sections are hidden. Open Settings → Dashboard in the sidebar to show a section or reset to defaults.
              </p>
            )}
            {personal && visible.milestones && (
              <p className="text-sm text-(--color-fg-secondary)">Milestones use instance-wide history.</p>
            )}
            {(showOverviewControls || visible.activity) && (
              <div className="flex flex-col lg:flex-row gap-10 md:gap-20">
                {showOverviewControls && <AllTimeStats period={overviewPeriod} setPeriod={setOverviewPeriod} showStats={visible.stats} />}
                {visible.activity && <ActivityGrid configurable analyticsPeriod={overviewPeriod} />}
              </div>
            )}
            {visible.milestones && <ListeningMilestones />}
            {(!personal && (showRankings || visible.hourly)) && (
              <div>
                <PeriodSelector setter={setPeriod} current={period} />
              </div>
            )}
            {visible.hourly && <ListeningByHour period={period} analyticsPeriod={overviewPeriod} metric={rankBy} />}
            {personal && showRankings && <p className="text-sm text-(--color-fg-secondary)">Top artists, albums and tracks · {analytics.current.label}</p>}
            {(showRankings || visible.recent) && (
              <div className="container justify-center flex flex-wrap gap-10">
                {visible.artists && <TopArtistsCard rankBy={rankBy} period={period} scoped={rankingCard("artists", 5)} />}
                {visible.albums && <TopAlbumsCard rankBy={rankBy} period={period} scoped={rankingCard("albums", 5)} />}
                {visible.tracks && (
                  <TopTracks
                    rankBy={rankBy}
                    scoped={rankingCard("tracks", 10)}
                    period={period}
                    limit={10}
                    className="min-w-[350px] w-full max-w-[750px] 2xl:max-w-[450px]"
                  />
                )}
                {visible.recent && <LastPlayed showNowPlaying limit={28} showSeeMore analyticsPeriod={overviewPeriod} />}
              </div>
            )}
          </>
        )}
      </div>
    </main>
  );
}
