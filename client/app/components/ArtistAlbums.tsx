import { useAppContext } from "~/providers/AppProvider";
import type { RankingCardQuery } from "api/analytics";
import { rankingLabel } from "~/utils/ranking";
import { useQuery } from "@tanstack/react-query";
import {
  apiFetch,
  type PaginatedResponse,
  type Ranked,
  type Album,
} from "api/api";
import MediaItem from "./primitives/MediaItem";
import CardHeader from "./primitives/CardHeader";

const getArtistAlbums = (artistId: number, rankBy: "plays" | "time") =>
  apiFetch<PaginatedResponse<Ranked<Album>>>("/apis/web/v1/top/albums", {
    period: "all_time",
    limit: 99,
    artist_id: artistId,
    rank_by: rankBy,
  });

interface Props {
  artistId: number;
  name: string;
  period: string;
  scoped?: RankingCardQuery;
}

export default function ArtistAlbums({ artistId, name, scoped }: Props) {
  const { dashboard: { rankBy } } = useAppContext();
  const legacy = useQuery({
    enabled: !scoped,
    queryKey: ["artist-albums", artistId, rankBy],
    queryFn: () => getArtistAlbums(artistId, rankBy),
  });

  const { isPending, isError, data, error } = scoped ?? legacy;
  const heading = scoped ? "Albums with credited tracks" : `Albums featuring ${name}`;
  if (isPending) {
    return (
      <div>
        <CardHeader>{heading}</CardHeader>
        <p>Loading...</p>
      </div>
    );
  }
  if (isError) {
    return (
      <div>
        <CardHeader>{heading}</CardHeader>
        <p className="error">Error:{error?.message}</p>
      </div>
    );
  }

  return (
    <div>
      <CardHeader>{heading}</CardHeader>
      <div className="flex flex-wrap gap-8 mt-8">
        {!data?.items.length && "Nothing to show"}
        {data?.items.map((item) => (
          <div className="w-[330px] max-w-full" key={item.item.id}>
            <MediaItem
              image={item.item.image}
              size="lg"
              link={`/album/${item.item.id}`}
              alt={item.item.title}
              alignTop
              title={item.item.title}
              meta={rankingLabel(item.item, rankBy)}
            />
          </div>
        ))}
      </div>
    </div>
  );
}
