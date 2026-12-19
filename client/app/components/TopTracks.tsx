import type { AnalyticsRankingItem, RankingCardQuery } from "api/analytics";
import { fetchRankingPeriod, rankingLinkParams } from "~/utils/chartCalendar";
import { useQuery } from "@tanstack/react-query";
import {
  apiFetch,
  type PaginatedResponse,
  type Ranked,
  type Track,
} from "api/api";
import { Link } from "react-router";
import TopItemList, { TopItemListSkeleton } from "./TopItemList";
import CardHeader from "./primitives/CardHeader";

interface Props {
  scoped?: RankingCardQuery;
  rankBy?: "plays" | "time";
  limit: number;
  period: string;
  className?: string;
  showSeeMore?: boolean;
  artistId?: Number;
  albumId?: Number;
}

const getTopTracks = (args: {
  limit: number;
  period: string;
  artist_id?: number;
  album_id?: number;
  page: number;
}) =>
  fetchRankingPeriod(args.period, timeframe =>
    apiFetch<PaginatedResponse<Ranked<Track>>>("/apis/web/v1/top/tracks", { ...args, ...timeframe }));

const TopTracks = (props: Props) => {
  const { scoped } = props;
  const args = {
    limit: props.limit,
    period: props.period,
    artist_id: props.artistId as number | undefined,
    album_id: props.albumId as number | undefined,
    page: 0,
    rank_by: props.rankBy ?? "plays",
  };
  const legacy = useQuery({
    enabled: !scoped,
    queryKey: ["top/tracks", args],
    queryFn: () => getTopTracks(args),
  });

  const { isPending, isError, data, error } = scoped ?? legacy;
  const header = "Top tracks";

  if (isPending) {
    return (
      <div className={props.className}>
        <CardHeader isOffset>{header}</CardHeader>
        <div className="mt-7">
          <TopItemListSkeleton count={props.limit} ranked type="track" />
        </div>
      </div>
    );
  } else if (isError) {
    return (
      <div className={props.className}>
        <CardHeader isOffset>{header}</CardHeader>
        <p role="alert" className="error">Error: {error?.message}</p>
      </div>
    );
  }
  if (!data?.items) return;

  const params = rankingLinkParams({ ...args, ...legacy.data?.timeframe });
  const chartLink = `/chart/top/tracks?${params}`;
  params.set("limit", "100");
  const slug = `/chart/top/tracks?${params}`;

  if (!data.items[0]) {
    return (
      <div className={props.className}>
        <CardHeader
          isOffset
          to={scoped ? scoped.chartHref : chartLink}
        >
          {header}
        </CardHeader>
        <p className="ml-6 mt-6">No listens match this source and period.</p>
      </div>
    );
  }

  return (
    <div className={props.className}>
      <CardHeader
        isOffset
        to={scoped ? scoped.chartHref : chartLink}
      >
        {header}
      </CardHeader>
      <div className="mt-7">
        <TopItemList<Ranked<Track | AnalyticsRankingItem>>
          rankBy={props.rankBy}
          ranked
          type="track"
          data={data}
          separators
          slug={scoped ? scoped.chartHref : slug}
          showSeeMore={props.showSeeMore}
        />
      </div>
    </div>
  );
};

export default TopTracks;
