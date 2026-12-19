import type { RankingCardQuery } from "api/analytics";
import { fetchRankingPeriod, rankingLinkParams } from "~/utils/chartCalendar";
import { rankingLabel } from "~/utils/ranking";
import {
  apiFetch,
  type PaginatedResponse,
  type Ranked,
  type Album,
} from "api/api";
import { useQuery } from "@tanstack/react-query";
import CardHeader from "./primitives/CardHeader";
import ArtistLinks from "./ArtistLinks";
import MediaItem from "./primitives/MediaItem";
import { Link } from "react-router";
import { TopCardSkeleton } from "./skeletons/TopCardSkeleton";

interface Props {
  scoped?: RankingCardQuery;
  rankBy?: "plays" | "time";
  period: string;
}

const getTopAlbums = (args: { limit: number; period: string; page: number }) =>
  fetchRankingPeriod(args.period, timeframe =>
    apiFetch<PaginatedResponse<Ranked<Album>>>("/apis/web/v1/top/albums", { ...args, ...timeframe }));

export default function TopAlbumsCard({ period, rankBy = "plays", scoped }: Props) {
  const numItems = 5;

  const args = { limit: numItems, period, page: 0, rank_by: rankBy };
  const legacy = useQuery({
    enabled: !scoped,
    queryKey: ["top/albums", args],
    queryFn: () => getTopAlbums(args),
  });

  const { isPending, isError, data, error } = scoped ?? legacy;
  const chartLink = `/chart/top/albums?${rankingLinkParams({ ...args, ...legacy.data?.timeframe })}`;

  const header = "Top albums";

  if (isPending) {
    return <TopCardSkeleton header={header} numItems={numItems} />;
  } else if (isError) {
    return (
      <div className="w-[350px]">
        <CardHeader to={scoped ? scoped.chartHref : chartLink} isOffset>
          {header}
        </CardHeader>
        <p role="alert" className="error">Error: {error?.message}</p>
      </div>
    );
  }

  if (!data?.items[0]) {
    return (
      <div className="w-[350px]">
        <CardHeader to={scoped ? scoped.chartHref : chartLink} isOffset>
          {header}
        </CardHeader>
        <p className="ml-6 mt-6">No listens match this source and period.</p>
      </div>
    );
  }

  return (
    <div>
      <CardHeader to={scoped ? scoped.chartHref : chartLink} isOffset>
        {header}
      </CardHeader>
      <div className="max-w-[350px] card">
        <div className="relative">
          <img
            src={data.items[0]?.item.image?.xl}
            srcSet={`${data.items[0]?.item.image?.large} 640w, ${data.items[0]?.item.image?.xl} 1000w`}
            sizes="348px"
            style={{
              borderRadius: "var(--border-radius) var(--border-radius) 0 0",
            }}
            width={350}
            height={350}
            alt={data.items[0]?.item.title}
          />
          <div
            className="absolute inset-0 bg-linear-to-t"
            style={{
              // eased with https://larsenwork.com/easing-gradients/
              backgroundImage: `linear-gradient(to top,
              var(--color-bg-secondary) 0%,
              color-mix(in srgb, var(--color-bg-secondary) 99%, transparent) 5%,
              color-mix(in srgb, var(--color-bg-secondary) 95%, transparent) 12%,
              color-mix(in srgb, var(--color-bg-secondary) 86%, transparent) 20%,
              color-mix(in srgb, var(--color-bg-secondary) 72%, transparent) 28%,
              color-mix(in srgb, var(--color-bg-secondary) 55%, transparent) 36%,
              color-mix(in srgb, var(--color-bg-secondary) 37%, transparent) 44%,
              color-mix(in srgb, var(--color-bg-secondary) 22%, transparent) 51%,
              color-mix(in srgb, var(--color-bg-secondary) 11%, transparent) 57%,
              color-mix(in srgb, var(--color-bg-secondary) 4%, transparent) 61%,
              color-mix(in srgb, var(--color-bg-secondary) 1%, transparent) 63.5%,
              transparent 65%
              )`,
              borderRadius: "var(--border-radius) var(--border-radius) 0 0",
            }}
          />
          <div className="absolute bottom-8 left-5">
            <Link to={`/album/${data.items[0].item.id}`} className="">
              <h5 className="text-3xl font-semibold line-clamp-3 wrap-anywhere text-shadow-lg">
                {data.items[0]?.item.title}
              </h5>
            </Link>
            <div>
              <ArtistLinks
                artists={
                  data.items[0]?.item.artists?.length
                    ? data.items[0].item.artists.slice(0, 1)
                    : [{ id: 0, name: "Unknown Artist" }]
                }
              />
              <div className="color-fg-secondary">
                {rankingLabel(data.items[0].item, rankBy)}
              </div>
            </div>
          </div>
        </div>
        <div className="flex flex-col items-start">
          {data.items.slice(1).map((i) => (
            <div
              className="px-6 pb-6"
              key={`top_albums_card_${i.rank}_${i.item.title}`}
            >
              <MediaItem
                image={i.item.image}
                size="md"
                link={`/album/${i.item.id}`}
                title={i.item.title}
                alt={i.item.title}
                subtitle={<ArtistLinks artists={i.item.artists.slice(0, 1)} />}
                meta={rankingLabel(i.item, rankBy)}
              />
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
