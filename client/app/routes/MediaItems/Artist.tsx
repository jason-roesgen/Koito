import { EntityChartHistory } from "~/components/charts/EntityChartHistory";
import { EntityActivity, EntityRecent, EntityStats, useEntityDetail } from "./EntityListening";
import CertificationBoard from "~/components/CertificationBoard";
import { useAppContext } from "~/providers/AppProvider";
import { useLoaderData, type LoaderFunctionArgs } from "react-router";
import TopTracks from "~/components/TopTracks";
import { mergeArtists, type Artist } from "api/api";
import MediaLayout from "./MediaLayout";
import ArtistAlbums from "~/components/ArtistAlbums";

export async function clientLoader({ params, request }: LoaderFunctionArgs) {
  const res = await fetch(`/apis/web/v1/artist/${params.id}`, { signal: request.signal });
  if (!res.ok) {
    throw new Response("Failed to load artist", { status: 500 });
  }
  const artist: Artist = await res.json();
  return artist;
}

export default function Artist() {
  const { dashboard: { rankBy } } = useAppContext();
  const artist = useLoaderData() as Artist;
  const detail = useEntityDetail("artist", artist.id);
  const personal = detail.active;

  return (
    <MediaLayout
      type="Artist"
      title={artist.name}
      img={artist.image}
      id={artist.id}
      rank={artist.all_time_rank}
      musicbrainzId={artist.musicbrainz_id}
      timeListened={artist.time_listened}
      listenCount={artist.listen_count}
      firstListen={artist.first_listen}
      imgItemId={artist.id}
      mergeFunc={mergeArtists}
      mergeCleanerFunc={(r, id) => {
        r.albums = [];
        r.tracks = [];
        for (let i = 0; i < r.artists.length; i++) {
          if (r.artists[i].id === id) {
            r.artists.splice(i, 1);
          }
        }
        return r;
      }}
      listeningStats={personal ? <EntityStats detail={detail} /> : undefined}
      subContent={<></>}
    >
      <div className="flex flex-col gap-14">
        <EntityChartHistory kind="artists" id={artist.id} />
        <CertificationBoard type="artist" id={artist.id} />
        <div className="flex flex-col gap-10 md:gap-12 mt-8 max-w-[1400px]">
          <div className="flex gap-10 md:gap-20 flex-wrap xl:flex-nowrap items-start">
            <TopTracks
              scoped={personal ? detail.ranking("tracks", 8) : undefined}
              rankBy={rankBy}
              limit={8}
              period="all_time"
              artistId={artist.id}
              showSeeMore
              className="max-w-[750px] lg:max-w-[450px]"
            />
            <EntityRecent detail={detail} kind="artist" id={artist.id} />
          </div>
          <EntityActivity detail={detail} kind="artist" id={artist.id} />
        </div>
        <ArtistAlbums
          artistId={artist.id}
          name={artist.name}
          scoped={personal ? detail.ranking("albums", 99) : undefined}
          period="all_time"
        />
      </div>
    </MediaLayout>
  );
}
