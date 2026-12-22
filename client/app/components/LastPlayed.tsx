import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  apiFetch,
  deleteListen,
  type Listen,
  type NowPlaying,
  type PaginatedResponse,
} from "api/api";
import { Link } from "react-router";
import CardHeader from "./primitives/CardHeader";
import { fetchAnalytics, type AnalyticsHistory } from "api/analytics";
import { useAppContext } from "~/providers/AppProvider";
import ListensTable from "./ListensTable";

interface Props {
  limit: number;
  artistId?: Number;
  albumId?: Number;
  trackId?: number;
  hideArtists?: boolean;
  showNowPlaying?: boolean;
  showSeeMore?: boolean;
  analyticsPeriod?: string;
  analyticsBounds?: { from: number; to: number };
}

const getLastListens = (args: {
  limit: number;
  period: string;
  artist_id?: number;
  album_id?: number;
  track_id?: number;
  page: number;
}) => apiFetch<PaginatedResponse<Listen>>("/apis/web/v1/listens", args);

const getNowPlaying = () => apiFetch<NowPlaying>("/apis/web/v1/now-playing");

const sizeClasses = "w-full max-w-[750px] lg:max-w-[1200px]";

export default function LastPlays(props: Props) {
  const { analytics } = useAppContext();
  const personal = (props.analyticsPeriod !== undefined || props.analyticsBounds !== undefined) && analytics.current.id !== "legacy";
  const queryClient = useQueryClient();
  const args = {
    limit: props.limit,
    period: "all_time",
    artist_id: props.artistId as number | undefined,
    album_id: props.albumId as number | undefined,
    track_id: props.trackId,
    page: 0,
  };
  const filters = personal && props.analyticsBounds
    ? new URLSearchParams({ from: String(props.analyticsBounds.from), to: String(props.analyticsBounds.to) })
    : new URLSearchParams({ period: personal ? (props.analyticsPeriod ?? "all_time") : "all_time" });
  if (args.artist_id) filters.set("artist_id", String(args.artist_id));
  if (args.album_id) filters.set("album_id", String(args.album_id));
  if (args.track_id) filters.set("track_id", String(args.track_id));
  const historyLink = `/listens?${filters}`;
  filters.set("limit", String(props.limit));
  const { isPending, isError, data, error } = useQuery({
    queryKey: personal ? ["analytics", "history", analytics.key, analytics.current.id, filters.toString()] : ["last-listens", args],
    queryFn: ({ signal }) => personal
      ? fetchAnalytics<AnalyticsHistory>("history", analytics.current,
        filters, signal)
      : getLastListens(args),
    enabled: props.analyticsPeriod === undefined || analytics.ready,
  });
  const { data: npData } = useQuery({
    queryKey: ["now-playing"],
    queryFn: () => getNowPlaying(),
    enabled: !personal && !!props.showNowPlaying,
  });

  const header = "Last played";


  const handleDelete = async (listen: Listen) => {
    if (!data) return;
    try {
      const res = await deleteListen(listen);
      if (res.ok || (res.status >= 200 && res.status < 300)) {
        await Promise.all(["analytics", "stats", "last-listens", "listens-history", "listen-activity"].map(key =>
          queryClient.invalidateQueries({ queryKey: [key] })));
      } else {
        console.error("Failed to delete listen:", res.status);
      }
    } catch (err) {
      console.error("Error deleting listen:", err);
    }
  };

  const showNP = (): boolean => {
    if (personal || !props.showNowPlaying || !npData?.currently_playing) return false;

    const { albumId, artistId, trackId } = props;
    const track = npData.track;

    if (!albumId && !artistId && !trackId) return true;

    if (albumId) return track.album_id === albumId;
    if (artistId) return track.artists.some((a) => a.id === artistId);
    if (trackId) return track.id === trackId;

    return false;
  };

  if (isPending) {
    return <LastPlaysSkeleton limit={props.limit} />;
  } else if (isError) {
    return (
      <div className={`${sizeClasses}`}>
        <h3>{header}</h3>
        <p className="error">Error: {error.message}</p>
      </div>
    );
  }

  const listens = data.items;
  const link = historyLink;

  return (
    <div className={`text-[13px] sm:text-[15px] ${sizeClasses}`}>
      <CardHeader to={link}>{header}</CardHeader>

      {listens.length < 1 ? (
        "No listens in this period."
      ) : (
        <ListensTable
          listens={listens}
          npData={npData}
          showNP={showNP()}
          hideArtists={props.hideArtists}
          onDelete={handleDelete}
        />
      )}
      {props.showSeeMore && data.has_next_page && (
        <div className="flex items-center w-full mt-2">
          <Link
            to={link}
            className="inline-block w-fit mx-auto text-(--color-fg-secondary) hover:text-(--color-fg) hover:cursor-pointer"
          >
            SEE MORE →
          </Link>
        </div>
      )}
    </div>
  );
}

interface LastPlaysSkeleton {
  limit: number;
}

export function LastPlaysSkeleton({ limit }: LastPlaysSkeleton) {
  return (
    <div className={`text-[13px] sm:text-[15px] ${sizeClasses}`}>
      <CardHeader>Last played</CardHeader>
      <div className="flex flex-col mt-6">
        {Array.from({ length: limit }).map((_, i) => (
          <div
            key={i}
            className="flex items-center gap-3.5 py-2 last:border-none"
          >
            {/* Thumbnail */}
            <div className="w-10 h-10 shrink-0 bg-secondary animate-pulse rounded-(--border-radius)" />
            {/* Track + artist */}
            <div className="flex flex-col gap-1.5 flex-1 min-w-0">
              <div className="h-3.5 w-40 bg-secondary animate-pulse rounded-(--border-radius)" />
            </div>
            {/* Timestamp */}
            <div className="h-3 w-16 shrink-0 bg-secondary animate-pulse rounded-(--border-radius)" />
          </div>
        ))}
      </div>
    </div>
  );
}
