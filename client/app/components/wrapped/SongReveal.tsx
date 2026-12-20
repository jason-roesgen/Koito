import { formatListeningDuration } from "~/utils/formatListeningDuration";
import { wrappedDurationCoverage, wrappedDurationLabel } from "~/utils/wrappedMetric";
import { useState } from "react";
import { Link } from "react-router";
import { Music } from "lucide-react";
import { certificationLabel } from "api/certifications";
import type { WrappedRanking, WrappedYear } from "api/wrapped";
import type { WrappedSongDetail, WrappedTrackMoment } from "api/wrappedCharts";
import type { SongStory } from "../../utils/wrappedStories";
import { durationLabel } from "./Highlights";

const dateLabel = (timestamp: string, timeZone: string) => new Intl.DateTimeFormat(undefined, {
  day: "numeric", month: "short", year: "numeric", timeZone,
}).format(new Date(timestamp));
const civilLabel = (date: string) => dateLabel(date + "T00:00:00Z", "UTC");

export function SongReveal({ track, rank, story, report }: {
  track: WrappedRanking; rank: number; story: SongStory; report: WrappedYear;
}) {
  const song = report.song_details[track.id];
  return (
    <div className="wrapped-song" data-rank={rank} data-story={story.kind}>
      {track.image && <img className="wrapped-song-background" aria-hidden="true" alt="" src={track.image} />}
      <div className="wrapped-song-art">
        <span className="wrapped-song-rank" aria-hidden="true">#{rank}</span>
        {track.image ? <img alt="" src={track.image} /> : <Music aria-hidden="true" />}
      </div>
      <div className="wrapped-song-copy">
        <p className="wrapped-song-placement">#{rank} by {report.rank_by === "time" ? (track.duration ? wrappedDurationLabel(track.duration).toLowerCase() : "estimated listening time") : "plays"}</p>
        <h2 className="wrapped-song-title" id="wrapped-chapter-title"><Link to={`/track/${track.id}`}>{track.name}</Link></h2>
        <p className="wrapped-song-story">{story.headline}</p>
        <p className="wrapped-song-evidence">{story.evidence}</p>
        {song && <details className="wrapped-song-details">
          <summary>Song stats and monthly listening</summary>
          <SongDetails track={track} detail={song} report={report} />
        </details>}
      </div>
    </div>
  );
}

function SongDetails({ track, detail, report }: { track: WrappedRanking; detail: WrappedSongDetail; report: WrappedYear }) {
  const [byTime, setByTime] = useState(report.rank_by === "time");
  const zone = report.period.timezone;
  const monthlyPeak = report.historical_charts.monthly.track_highlights.peaks[track.id];
  const weeklyPeak = report.historical_charts.weekly.track_highlights.peaks[track.id];
  const value = (month: WrappedSongDetail["months"][number]) => byTime ? month.estimated_seconds : month.plays;
  const maximum = Math.max(1, ...detail.months.map(value));
  const monthFormat = new Intl.DateTimeFormat(undefined, { month: "short", timeZone: "UTC" });
  const monthlyCount = report.historical_charts.monthly.periods.length;
  return (
    <div className="wrapped-song-details-body">
      <dl className="wrapped-song-facts">
        <div><dt>Recorded plays</dt><dd>{track.plays.toLocaleString()}</dd></div>
        {track.duration ? <div><dt>{wrappedDurationLabel(track.duration)}</dt>
          <dd>{formatListeningDuration(track.duration.selected_ms)}</dd>
          <dd className="wrapped-caption">{wrappedDurationCoverage(track.duration)}</dd></div>
          : <div><dt>Estimated listening</dt><dd>{track.estimated_seconds ? durationLabel(track.estimated_seconds) : "Unavailable"}</dd></div>}
        {detail.first_recorded_at && <div><dt>First recorded play</dt><dd>{dateLabel(detail.first_recorded_at, zone)}</dd></div>}
        {detail.longest_repeat && <div><dt>Longest repeat</dt><dd>{detail.longest_repeat.plays} plays · {dateLabel(detail.longest_repeat.started_at, zone)}</dd></div>}
        {detail.biggest_day && <div><dt>Biggest day</dt><dd>{detail.biggest_day.plays} plays · {civilLabel(detail.biggest_day.date)}</dd></div>}
        {monthlyPeak && <div><dt>Monthly peak</dt><dd>#{monthlyPeak.rank} · {civilLabel(monthlyPeak.period_start)}</dd></div>}
        {weeklyPeak && <div><dt>Weekly peak</dt><dd>#{weeklyPeak.rank} · {civilLabel(weeklyPeak.period_start)}</dd></div>}
        {(["plays", "time"] as const).map(metric => {
          const awards = detail.awards[metric];
          return awards.latest?.reached_at && <div key={metric}>
            <dt>{metric === "plays" ? "Play-count" : "Listening-time"} awards</dt>
            <dd>{awards.count} earned · Latest {certificationLabel(awards.latest)} on {dateLabel(awards.latest.reached_at, zone)}</dd>
          </div>;
        })}
      </dl>
      <div className="wrapped-award-switch" role="group" aria-label="Monthly distribution metric">
        <button type="button" className="wrapped-action" aria-pressed={!byTime} onClick={() => setByTime(false)}>Plays</button>
        <button type="button" className="wrapped-action" aria-pressed={byTime} onClick={() => setByTime(true)}>Listening time</button>
      </div>
      {byTime && !track.estimated_seconds && <p className="wrapped-caption">No duration estimate is available for this song.</p>}
      <ol className="wrapped-song-distribution" aria-label={byTime ? "Monthly estimated listening time" : "Monthly play counts"}>
        {detail.months.map((month, i) => {
          const label = monthFormat.format(new Date(Date.UTC(2024, month.month - 1, 1)));
          const metric = i >= monthlyCount ? "Outside recap" : byTime ? durationLabel(value(month)) : value(month).toLocaleString();
          return <li key={month.month} data-future={i >= monthlyCount}>
            <span className="wrapped-song-distribution-bar" title={`${label}: ${metric}`} aria-hidden="true">
              <i style={{ height: `${value(month) / maximum * 100}%` }} />
            </span>
            <span>{label}</span>
            <span className={i >= monthlyCount ? "wrapped-sr-only" : undefined}>{metric}</span>
          </li>;
        })}
      </ol>
    </div>
  );
}

export function BookendSongs({ report }: { report: WrappedYear }) {
  function moment(entry: WrappedTrackMoment | null, label: string) {
    if (!entry) return null;
    const track = report.historical_charts.track_catalog[entry.track_id];
    const timestamp = new Intl.DateTimeFormat(undefined, {
      timeZone: report.period.timezone, dateStyle: "long", timeStyle: "short",
    }).format(new Date(entry.played_at));
    return <article>
      {track?.image && <img src={track.image} alt="" />}
      <div><p>{label}</p><Link to={`/track/${entry.track_id}`}>{track?.name || "Unknown track"}</Link>
        <time dateTime={entry.played_at}>{timestamp}</time></div>
    </article>;
  }
  return <div className="wrapped-bookends">
    {moment(report.bookends.first, "First recorded song")}
    {moment(report.bookends.last, "Last recorded song")}
  </div>;
}
