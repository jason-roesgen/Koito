import { useState } from "react";
import { Link } from "react-router";
import { AudioLines, MoonStar, Repeat2, Sun, Sunrise, Sunset } from "lucide-react";
import type { WrappedYear } from "api/wrapped";
import type { IdentitySignal } from "api/wrappedIdentity";
import { durationLabel } from "./Highlights";
import { MemoryArtwork } from "./Memories";
import { ProfileIdentityNotes } from "./MusicalWorld";
import type { ExportSelection } from "../../utils/wrappedExport";
import type { SoundtrackTrack } from "./Soundtrack";

const parts = [
  { title: "Morning", hours: "05:00–11:59", icon: Sunrise },
  { title: "Afternoon", hours: "12:00–16:59", icon: Sun },
  { title: "Evening", hours: "17:00–21:59", icon: Sunset },
  { title: "Night", hours: "22:00–04:59", icon: MoonStar },
];
const fmt = (n: number) => n.toLocaleString();
export const identityPercent = (ratio: number) => new Intl.NumberFormat(undefined, {
  style: "percent", maximumFractionDigits: ratio < .001 || ratio > .999 ? 2 : 1,
}).format(ratio);
export const identityValue = (signal: IdentitySignal, threshold = false) => {
  const value = threshold ? signal.threshold : signal.value;
  return signal.unit === "share" ? identityPercent(value) : `${value.toFixed(2)}×`;
};
export const identityMonth = (month: number) =>
  new Intl.DateTimeFormat(undefined, { month: "long", timeZone: "UTC" }).format(new Date(Date.UTC(2024, month - 1, 1)));
const civil = (date: string) => new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeZone: "UTC" }).format(new Date(date + "T00:00:00Z"));

export function MusicalIdentity({ report }: { report: WrappedYear }) {
  const data = report.musical_identity;
  const top = report.top_tracks[0];
  const profiles = [data.dominant, ...data.characteristics].filter(row => row !== null);
  return (
    <div className="wrapped-identity">
      <div className="wrapped-identity-pass">
        <MemoryArtwork entity={top} />
        <div>
          <p>Listening profile · {report.period.year}</p>
          <h3>{data.dominant?.label ?? "No dominant pattern"}</h3>
          <span>{data.dominant ? `${identityValue(data.dominant)} · ${data.dominant.measure}`
            : report.totals.plays < 30 ? "30 recorded plays needed for a profile label." : "None of the profile thresholds were met."}</span>
        </div>
      </div>
      <dl className="wrapped-identity-metrics">
        <div><dt>First recorded plays</dt><dd>{identityPercent(data.first_share)}</dd></div>
        <div><dt>Repeat plays</dt><dd>{identityPercent(data.repeat_share)}</dd></div>
        <div><dt>Returning artist credits</dt><dd>{identityPercent(data.returning_artist_share)}</dd></div>
        <div><dt>Leading artist’s share</dt><dd>{identityPercent(data.leading_artist_share)}</dd></div>
        <div><dt>Plays of top five songs</dt><dd>{identityPercent(data.top_five_track_share)}</dd></div>
        <div><dt>Effective songs / artists</dt><dd>{data.effective_tracks.toFixed(1)} / {data.effective_artists.toFixed(1)}</dd></div>
      </dl>
      <ProfileIdentityNotes data={report.musical_profile} />
      <details>
        <summary>Profile evidence and definitions</summary>
        {profiles.length > 0 && <ul>{profiles.map(signal => <li key={signal.label}>
          <strong>{signal.label}</strong> · {signal.measure} · {identityValue(signal)} (minimum {identityValue(signal, true)})
        </li>)}</ul>}
        <p>One first recorded play per song can count as discovery. Incomplete history can hide earlier plays.</p>
        <p>Returning artist credits count acts already heard before January 1. Collaborations give a credit to every credited artist.</p>
        <p>Effective diversity is the number of equally played songs or equally credited artists that would give the same concentration.</p>
      </details>
    </div>
  );
}

export function ListeningRhythm({ report, onSelect }: { report: WrappedYear; onSelect: (selection: ExportSelection) => void }) {
  const data = report.musical_identity;
  const [part, setPart] = useState(0);
  const selected = data.dayparts[part];
  const song = selected.top_track;
  const artist = selected.top_artist;
  const artwork = song && data.track_catalog[song.id];
  const maximum = Math.max(1, ...data.hourly_plays);
  const maxDay = data.most_played_day?.plays ?? 1;
  const firstDay = new Date(data.days[0]?.date + "T00:00:00Z").getUTCDay();
  return <div className="wrapped-rhythm">
    <div className="wrapped-daypart-buttons" role="group" aria-label="Time of day">
      {parts.map(({ title, hours, icon: Icon }, index) => <button key={title} type="button" className="wrapped-action"
        aria-pressed={part === index} onClick={() => { setPart(index); onSelect({ identityPart: index }); }}>
        <Icon size={19} aria-hidden="true" /><span>{title}<small>{hours}</small></span>
        <strong>{identityPercent(report.totals.plays ? data.dayparts[index].plays / report.totals.plays : 0)}</strong>
      </button>)}
    </div>
    <div className="wrapped-rhythm-highlight" data-part={selected.key}>
      <MemoryArtwork entity={artwork || undefined} />
      <div><h3>{parts[part].title} listening</h3>
        <p>{fmt(selected.plays)} plays · {selected.estimated_seconds ? durationLabel(selected.estimated_seconds) + " estimated" : "No time estimate"}</p>
        {song && <Link to={`/track/${song.id}`}>Top song · {artwork?.name ?? "Unknown"}</Link>}
        {artist && <Link to={`/artist/${artist.id}`}>Top artist · {data.artist_catalog[artist.id]?.name ?? "Unknown"}</Link>}
        {selected.plays === 0 && <p>No recorded plays during these hours.</p>}
      </div>
    </div>
    <details>
      <summary>Activity and annual records</summary>
      <h3>Plays by local hour</h3>
      <ol className="wrapped-identity-hours" aria-label="Plays by hour">
        {data.hourly_plays.map((plays, hour) => <li key={hour} title={`${hour}:00 · ${fmt(plays)} plays`}>
          <i style={{ height: `${plays / maximum * 100}%` }} aria-hidden="true" />
          <span className="wrapped-sr-only">{hour}:00 · {plays} plays</span>
        </li>)}
      </ol>
      <div className="wrapped-identity-ticks" aria-hidden="true"><span>00:00</span><span>06:00</span><span>12:00</span><span>18:00</span><span>23:00</span></div>
      <h3>Daily activity</h3>
      <div className="wrapped-identity-heat" role="img" aria-label={`Daily activity for ${report.totals.active_days} active days`}>
        {Array.from({ length: (firstDay + 6) % 7 }, (_, i) => <i key={i} style={{ opacity: 0 }} />)}
        {data.days.map(row => <i key={row.date} title={`${row.date} · ${row.plays} plays`} style={{ opacity: row.plays ? .35 + .65 * row.plays / maxDay : .12 }} />)}
      </div>
      <dl className="wrapped-identity-records">
        {data.longest_streak && <div><dt>Longest streak</dt><dd>{data.longest_streak.days} days · {civil(data.longest_streak.start)} – {civil(data.longest_streak.end)}</dd></div>}
        {data.most_played_day && <div><dt>Most plays in a day</dt><dd>{fmt(data.most_played_day.plays)} · {civil(data.most_played_day.date)}</dd></div>}
        {data.longest_listening_day && <div><dt>Longest estimated listening day</dt><dd>{durationLabel(data.longest_listening_day.estimated_seconds)} · {civil(data.longest_listening_day.date)}</dd></div>}
        {report.totals.plays_with_known_duration > 0 && <div><dt>Average estimated listening per calendar day</dt>
          <dd>{durationLabel(Math.floor(data.average_estimated_seconds_per_day))}</dd></div>}
        {data.busiest_month && <div><dt>Most active month</dt><dd>{identityMonth(data.busiest_month.month)} · {fmt(data.busiest_month.plays)} plays</dd></div>}
      </dl>
    </details>
  </div>;
}

const views = ["Obsessions", "Most days", "Emerging", "Revisit"] as const;
export type IdentityPattern = 0 | 1 | 2 | 3;
export function ListeningPatterns({ report, onSelect, onSoundtrack }: {
  report: WrappedYear; onSelect: (selection: ExportSelection) => void; onSoundtrack?: (track: SoundtrackTrack) => void;
}) {
  const data = report.musical_identity;
  const [view, setView] = useState<IdentityPattern>(0);
  const rows = [
    data.obsessions.map(row => ({
      id: row.track_id, key: `${row.track_id}:${row.start}`,
      value: `${row.days} days · ${fmt(row.plays)} plays`, note: `${civil(row.start)} – ${civil(row.end)}`,
    })),
    data.most_days.map(row => ({ id: row.id, key: row.id, value: `${row.days} distinct days`, note: `${fmt(row.plays)} annual plays` })),
    data.emerging.map(row => ({ id: row.id, key: row.id, value: `${fmt(row.recent_plays)} recent plays`, note: `${fmt(row.previous_plays)} in the prior 90 days` })),
    data.rediscovery_candidates.map(row => ({ id: row.id, key: row.id, value: `${fmt(row.plays)} earlier plays`, note: row.last_played_at
      ? `Last recorded ${new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeZone: report.period.timezone }).format(new Date(row.last_played_at))}` : "" })),
  ][view];
  const caption = [
    "At least two plays per day on three or more consecutive local dates, and at least nine plays across the period. Plays can be interrupted by other songs.",
    "Ranked by the number of local calendar days on which the song was played.",
    "At least five plays in the latest 90 completed days and at least double the previous 90. Both windows fall inside this recap year.",
    "Revisit an old favorite from Musical Memories. Suggestions use your recorded history.",
  ][view];
  return <div className="wrapped-patterns">
    <div className="wrapped-memory-switch" role="group" aria-label="Listening pattern">
      {views.map((title, i) => <button key={title} type="button" className="wrapped-action" aria-pressed={view === i}
        onClick={() => { setView(i as IdentityPattern); onSelect({ identityPattern: i as IdentityPattern }); }}><span>{title}</span></button>)}
    </div>
    <p className="wrapped-caption">{caption}</p>
    {view === 0 && data.most_obsessive_month && <div className="wrapped-pattern-feature">
      <Repeat2 size={26} aria-hidden="true" /><div>
        <strong>{identityMonth(data.most_obsessive_month.month)}</strong>
        <span>Most obsessive month · {data.most_obsessive_month.obsession_days} qualifying song-days · {data.obsession_count} periods this year</span>
      </div>
    </div>}
    {rows.length ? <ol className="wrapped-pattern-list">{rows.map(row => {
      const entity = data.track_catalog[row.id];
      return <li key={row.key}>
        <MemoryArtwork entity={entity} />
        <div><Link to={`/track/${row.id}`}>{entity?.name ?? "Unknown track"}</Link><span>{row.note}</span></div>
        <strong>{row.value}</strong>
        {onSoundtrack && entity && <button className="wrapped-story-audio" type="button" aria-label={`Use ${entity.name} for soundtrack`}
          onClick={() => onSoundtrack({ id: row.id, name: entity.name })}><AudioLines size={17} /></button>}
      </li>;
    })}</ol> : <p>{view === 2 && !data.emerging_window_days ? "Emerging favorites need 180 completed days." : "No songs qualified for this view."}</p>}
  </div>;
}
