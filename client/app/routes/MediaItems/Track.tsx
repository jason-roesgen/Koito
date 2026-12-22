import { EntityChartHistory } from "~/components/charts/EntityChartHistory";
import { EntityActivity, EntityRecent, EntityStats, useEntityDetail } from "./EntityListening";
import CertificationBoard from "~/components/CertificationBoard";
import { Link, useLoaderData, type LoaderFunctionArgs } from "react-router";
import { mergeTracks, type Album, type Artist, type Track } from "api/api";
import MediaLayout from "./MediaLayout";

export async function clientLoader({ params, request }: LoaderFunctionArgs) {
  let res = await fetch(`/apis/web/v1/track/${params.id}`, { signal: request.signal });
  if (!res.ok) {
    throw new Response("Failed to load track", { status: res.status });
  }
  const track: Track = await res.json();
  res = await fetch(`/apis/web/v1/album/${track.album_id}`, { signal: request.signal });
  if (!res.ok) {
    throw new Response("Failed to load album for track", {
      status: res.status,
    });
  }
  const album: Album = await res.json();
  return { track: track, album: album };
}

export default function Track() {
  const { track, album } = useLoaderData();
  const detail = useEntityDetail("track", track.id);
  const personal = detail.active;

  return (
    <MediaLayout
      type="Track"
      title={track.title}
      img={track.image}
      id={track.id}
      rank={track.all_time_rank}
      musicbrainzId={track.musicbrainz_id}
      timeListened={track.time_listened}
      listenCount={track.listen_count}
      firstListen={track.first_listen}
      imgItemId={track.album_id}
      mergeFunc={mergeTracks}
      mergeCleanerFunc={(r, id) => {
        r.albums = [];
        r.artists = [];
        for (let i = 0; i < r.tracks.length; i++) {
          if (r.tracks[i].id === id) {
            r.tracks.splice(i, 1);
          }
        }
        return r;
      }}
      listeningStats={personal ? <EntityStats detail={detail} /> : undefined}
      subContent={
        <>
          {track.artists.length > 0 && (
            <p>
              By{" "}
              {track.artists.map((artist: Artist, i: number) => (
                <span key={artist.id}>
                  {i > 0 && i !== track.artists.length - 1 && ", "}
                  {i === track.artists.length - 1 && track.artists.length > 1
                    ? " and "
                    : ""}
                  <Link className="hover:underline" to={`/artist/${artist.id}`}>
                    {artist.name}
                  </Link>
                </span>
              ))}
            </p>
          )}
          <p>
            Appears on{" "}
            <Link className="hover:underline" to={`/album/${track.album_id}`}>
              {album.title}
            </Link>
          </p>
        </>
      }
    >
      <div className="flex flex-col gap-10 md:gap-20 mt-14">
        <EntityChartHistory kind="songs" id={track.id} />
        <CertificationBoard type="track" id={track.id} />
        <EntityRecent detail={detail} kind="track" id={track.id} />
        <EntityActivity detail={detail} kind="track" id={track.id} />
      </div>
    </MediaLayout>
  );
}
