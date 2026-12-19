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
  const showAny = sectionKeys.some(key => visible[key]);

  return (
    <main className="flex grow justify-center pb-4 w-full">
      <div className="flex-1 flex flex-col items-center gap-10 md:gap-12 min-h-0 mt-8 sm:mt-10 mx-4 sm:mx-10">
        {ready && (
          <>
            {!showAny && (
              <p role="status" className="text-(--color-fg-secondary) text-center">
                All sections are hidden. Open Settings → Dashboard in the sidebar to show a section or reset to defaults.
              </p>
            )}
            {analytics.current.id !== "legacy" && (
              <p className="text-sm text-(--color-fg-secondary)">Rankings, milestones and listening by hour use instance-wide history.</p>
            )}
            {(visible.stats || visible.activity || (analytics.current.id !== "legacy" && visible.recent)) && (
              <div className="flex flex-col lg:flex-row gap-10 md:gap-20">
                {(visible.stats || (analytics.current.id !== "legacy" && (visible.activity || visible.recent))) && <AllTimeStats period={overviewPeriod} setPeriod={setOverviewPeriod} showStats={visible.stats} />}
                {visible.activity && <ActivityGrid configurable analyticsPeriod={overviewPeriod} />}
              </div>
            )}
            {visible.milestones && <ListeningMilestones />}
            {(showRankings || visible.hourly) && <PeriodSelector setter={setPeriod} current={period} />}
            {visible.hourly && <ListeningByHour period={period} metric={rankBy} />}
            {(showRankings || visible.recent) && (
              <div className="container justify-center flex flex-wrap gap-10">
                {visible.artists && <TopArtistsCard rankBy={rankBy} period={period} />}
                {visible.albums && <TopAlbumsCard rankBy={rankBy} period={period} />}
                {visible.tracks && (
                  <TopTracks
                    rankBy={rankBy}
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
