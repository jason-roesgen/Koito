import { EntityChartHistory } from "~/components/charts/EntityChartHistory";
import { EntityActivity, EntityRecent, EntityStats, useEntityDetail } from "./EntityListening";
import { useAppContext } from "~/providers/AppProvider";
import { Link, useLoaderData, type LoaderFunctionArgs } from "react-router";
import TopTracks from "~/components/TopTracks";
import { mergeAlbums, type Album } from "api/api";
import MediaLayout from "./MediaLayout";
import CertificationBoard from "~/components/CertificationBoard";
import { AlbumScoreCard } from "~/components/AlbumScore";

export async function clientLoader({ params, request }: LoaderFunctionArgs) {
  const res = await fetch(`/apis/web/v1/album/${params.id}`, { signal: request.signal });
  if (!res.ok) {
    throw new Response("Failed to load album", { status: 500 });
  }
  const album: Album = await res.json();
  return album;
}

export default function Album() {
  const { dashboard: { rankBy } } = useAppContext();
  const album = useLoaderData() as Album;
  const detail = useEntityDetail("album", album.id);
  const personal = detail.active;

  return (
    <MediaLayout
      type="Album"
      title={album.title}
      img={album.image}
      id={album.id}
      rank={album.all_time_rank}
      musicbrainzId={album.musicbrainz_id}
      timeListened={album.time_listened}
      listenCount={album.listen_count}
      firstListen={album.first_listen}
      imgItemId={album.id}
      mergeFunc={mergeAlbums}
      mergeCleanerFunc={(r, id) => {
        r.artists = [];
        r.tracks = [];
        for (let i = 0; i < r.albums.length; i++) {
          if (r.albums[i].id === id) {
            r.albums.splice(i, 1);
          }
        }
        return r;
      }}
      listeningStats={personal ? <EntityStats detail={detail} instanceWide="Album Score uses instance-wide listening history." /> : undefined}
      subContent={
        <>
          {album.artists.length > 0 && !album.is_various_artists && (
            <p>
              By{" "}
              {
                <span key={album.artists[0].id}>
                  <Link
                    className="hover:underline"
                    to={`/artist/${album.artists[0].id}`}
                  >
                    {album.artists[0].name}
                  </Link>
                </span>
              }
            </p>
          )}
          {album.is_various_artists && <p>By Various Artists</p>}
        </>
      }
    >
      <div className="flex flex-col gap-10 md:gap-12 mt-8 max-w-[1400px]">
        {personal && detail.analytics.ready && <CertificationBoard type="album" id={album.id} />}
        <EntityChartHistory kind="albums" id={album.id} />
        <AlbumScoreCard key={album.id} albumID={album.id} />
        <div className="flex gap-10 md:gap-20 flex-wrap xl:flex-nowrap items-start">
          <TopTracks
            scoped={personal ? detail.ranking("tracks", 8) : undefined}
            rankBy={rankBy}
            limit={8}
            period="all_time"
            albumId={album.id}
            showSeeMore
            className="max-w-[750px] lg:max-w-[450px]"
          />
          <EntityRecent detail={detail} kind="album" id={album.id} />
        </div>
        <EntityActivity detail={detail} kind="album" id={album.id} />
      </div>
    </MediaLayout>
  );
}
