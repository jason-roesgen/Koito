import type { ImageList, Ranked, RewindStats } from "api/api";
import { durationLabels, selectedDurationMS, type AnalyticsTrends, type DurationBreakdown, type DurationMode } from "api/analytics";
import { formatListeningDuration } from "~/utils/formatListeningDuration";
import RewindStatText from "./RewindStatText";
import { RewindTopItem } from "./RewindTopItem";

type SummaryItem = { id: number; image: ImageList; listen_count: number; time_listened: number; duration?: DurationBreakdown };
export type RewindDisplayStats = Omit<RewindStats, "top_artists" | "top_albums" | "top_tracks"> & {
  top_artists: Ranked<SummaryItem & { name: string }>[];
  top_albums: Ranked<SummaryItem & { title: string }>[];
  top_tracks: Ranked<SummaryItem & { title: string }>[];
};

interface Props {
  stats: RewindDisplayStats;
  personal?: AnalyticsTrends;
  mode?: DurationMode;
  includeTime?: boolean;
  rankBy?: "plays" | "time";
}

export default function Rewind(props: Props) {
  const artistimg = props.stats.top_artists[0]?.item.image;
  const albumimg = props.stats.top_albums[0]?.item.image;
  const trackimg = props.stats.top_tracks[0]?.item.image;
  if (
    props.personal ? !props.personal.duration.events :
      !props.stats.top_artists[0] || !props.stats.top_albums[0] || !props.stats.top_tracks[0]
  ) {
    return <p>No recorded plays for this Rewind period.</p>;
  }
  const mode = props.mode ?? "estimated";
  return (
    <div className="w-full min-w-0 flex flex-col gap-7 card pt-4 sm:pt-6 pb-8 sm:pb-12 px-4 sm:px-8">
      <div className="w-full text-start shrink-0 sm:ml-6">
        <span
          className="
            relative inline-block
            text-2xl md:text-4xl font-semibold
          "
        >
          <span
            className="
              absolute inset-0
              sm:-translate-x-6 translate-y-9 sm:translate-y-11
              bg-(--color-primary)
              z-0
              h-0.5
            "
            aria-hidden
          />
          <h5 className="mb-2">{props.stats.title}</h5>
        </span>
      </div>
      <RewindTopItem
        title="Top Artist"
        imageSrc={artistimg?.medium}
        items={props.stats.top_artists}
        getLabel={(a) => a.name}
        rankBy={props.rankBy} mode={props.mode}
        includeTime={props.includeTime}
      />

      <RewindTopItem
        title="Top Album"
        imageSrc={albumimg?.medium}
        items={props.stats.top_albums}
        getLabel={(a) => a.title}
        rankBy={props.rankBy} mode={props.mode}
        includeTime={props.includeTime}
      />

      <RewindTopItem
        title="Top Track"
        imageSrc={trackimg?.medium}
        items={props.stats.top_tracks}
        getLabel={(t) => t.title}
        rankBy={props.rankBy} mode={props.mode}
        includeTime={props.includeTime}
      />

      <div className="grid grid-cols-1 sm:grid-cols-3 gap-y-5">
        <RewindStatText
          figure={props.personal ? formatListeningDuration(selectedDurationMS(props.personal.duration, mode)) : `${props.stats.minutes_listened}`}
          text={props.personal ? `${durationLabels[mode]} time` : "Minutes"}
        />
        <RewindStatText figure={`${props.stats.unique_tracks}`} text="Tracks" />
        <RewindStatText
          figure={`${props.stats.new_tracks}`}
          text={props.personal ? "First recorded tracks" : "New tracks"}
        />
        <RewindStatText figure={`${props.stats.plays}`} text="Plays" />
        <RewindStatText figure={`${props.stats.unique_albums}`} text="Albums" />
        <RewindStatText
          figure={`${props.stats.new_albums}`}
          text={props.personal ? "First recorded albums" : "New albums"}
        />
        <RewindStatText
          figure={`${props.stats.avg_plays_per_day.toFixed(1)}`}
          text="Plays / day"
        />
        <RewindStatText
          figure={`${props.stats.unique_artists}`}
          text="Artists"
        />
        <RewindStatText
          figure={`${props.stats.new_artists}`}
          text={props.personal ? "First recorded artists" : "New artists"}
        />
      </div>
      {props.personal && (
        <section aria-label="Listening trends" className="min-w-0">
          <h3>Listening trends</h3>
          <p className="text-sm">Recorded dates · {props.personal.timezone} · Measured coverage: {props.personal.duration.measured_events.toLocaleString()} of {props.personal.duration.events.toLocaleString()} plays</p>
          <table className="mt-3 w-full text-left text-sm">
            <thead><tr><th>Period starting</th><th>Plays</th><th>{durationLabels[mode]} time</th><th>Measured plays</th></tr></thead>
            <tbody>
              {props.personal.buckets.map(({ start, duration }) => (
                <tr className="border-t border-(--color-bg-tertiary)" key={start}>
                  <td><time dateTime={start}>{start}</time></td>
                  <td>{duration.events.toLocaleString()}</td>
                  <td>{formatListeningDuration(selectedDurationMS(duration, mode))}</td>
                  <td>{duration.measured_events.toLocaleString()} / {duration.events.toLocaleString()}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}
    </div>
  );
}
