import { useEffect, useState } from "react";
import { Link } from "react-router";
import { ArrowLeft, ArrowRight, Disc3 } from "lucide-react";
import type { WrappedYear } from "api/wrapped";
import type { WrappedChartEntity, WrappedChartEntry } from "api/wrappedCharts";
import type { WrappedComparisonSide, WrappedEncounter, WrappedMemories, WrappedMemoryFavorite } from "api/wrappedMemories";
import type { ExportSelection } from "../../utils/wrappedExport";
import { durationLabel } from "./Highlights";

const number = (value: number) => value.toLocaleString();

export function memoryDate(value: string, timeZone: string) {
  return new Intl.DateTimeFormat(undefined, { dateStyle: "long", timeZone }).format(new Date(value));
}

export function MemoryArtwork({ entity, className = "" }: { entity?: WrappedChartEntity; className?: string }) {
  const [failed, setFailed] = useState("");
  const source = entity?.image;
  return <span className={`wrapped-memory-art ${className}`} aria-hidden="true">
    {source && failed !== source ? <img src={source} alt="" onError={() => setFailed(source)} /> : <Disc3 />}
  </span>;
}

export function TimeMachine({ report, onSelect }: { report: WrappedYear; onSelect: (selection: ExportSelection) => void }) {
  const years = report.memories.years;
  const [year, setYear] = useState(() => years.find(item => item.year === report.period.year)?.year ?? years.at(-1)?.year);
  const position = Math.max(0, years.findIndex(item => item.year === year));
  const entry = years[position];
  useEffect(() => onSelect({ year }), [year, onSelect]);
  if (!entry) return <p>There are no recorded years to revisit.</p>;
  const memories = report.memories;
  const portrait = (rank: WrappedChartEntry | null, kind: "track" | "artist" | "album", label: string,
    catalog: Record<number, WrappedChartEntity>) => {
    const entity = rank ? catalog[rank.id] : undefined;
    return <article>
      <MemoryArtwork entity={entity} />
      <p>{label}</p>
      {rank ? <Link to={`/${kind}/${rank.id}`}>{entity?.name || "Unknown"}</Link> : <strong>No ranking available</strong>}
    </article>;
  };
  return <div className="wrapped-time-machine">
    <div className="wrapped-timeline-controls">
      <button type="button" className="wrapped-action" aria-label="Older listening year" disabled={position === 0}
        onClick={() => setYear(years[position - 1].year)}><ArrowLeft size={17} /></button>
      <label>Listening year
        <select value={entry.year} onChange={event => setYear(Number(event.target.value))}>
          {years.map(item => <option key={item.year} value={item.year}>{item.year}{item.partial ? " · in progress" : ""}</option>)}
        </select>
      </label>
      <button type="button" className="wrapped-action" aria-label="Newer listening year" disabled={position === years.length - 1}
        onClick={() => setYear(years[position + 1].year)}><ArrowRight size={17} /></button>
    </div>
    <div className="wrapped-timeline-year" key={entry.year}>
      <div className="wrapped-timeline-date">
        <p aria-live="polite">{entry.year}</p>
        <span>{number(entry.totals.plays)} plays · {entry.totals.active_days} active days{entry.partial ? " · in progress" : ""}</span>
      </div>
      <div className="wrapped-timeline-gallery">
        {portrait(entry.top_track, "track", "Defining song", memories.track_catalog)}
        {portrait(entry.top_artist, "artist", "Defining artist", memories.artist_catalog)}
        {portrait(entry.top_album, "album", "Defining album", memories.album_catalog)}
      </div>
      {entry.year !== report.period.year && <Link className="wrapped-action" to={`/wrapped?year=${entry.year}&rank_by=${report.rank_by}`}>
        Open {entry.year} recap <ArrowRight size={17} />
      </Link>}
    </div>
  </div>;
}

const favorites = [
  { key: "rediscovered", label: "Rediscovered", caption: "At least three plays this year after a gap of at least 180 days." },
  { key: "evergreens", label: "Evergreens", caption: "At least five plays in each of three or more recorded years." },
  { key: "in_rotation", label: "Still in rotation", caption: "Played before this year and at least three times in the last 90 days of the recap." },
  { key: "forgotten", label: "Forgotten favorites", caption: "At least ten lifetime plays and a gap of at least 365 days by recap cutoff." },
] as const;

export function MusicalMemories({ report, onSelect }: { report: WrappedYear; onSelect: (selection: ExportSelection) => void }) {
  const [view, setView] = useState<"encounters" | "favorites">("encounters");
  const [kind, setKind] = useState<"track" | "artist">("track");
  const [category, setCategory] = useState<(typeof favorites)[number]["key"]>("rediscovered");
  useEffect(() => onSelect({ memoryView: view, memoryKind: kind, memoryCategory: category }), [view, kind, category, onSelect]);
  const memories = report.memories;
  const tracks = kind === "track";
  const newEntries = tracks ? memories.first_recorded_tracks : memories.first_recorded_artists;
  const favoriteEntries = tracks ? memories.favorite_tracks : memories.favorite_artists;
  const catalog = tracks ? memories.track_catalog : memories.artist_catalog;
  const timezone = report.period.timezone;
  return <div className="wrapped-memories">
    <div className="wrapped-memory-switch" role="group" aria-label="Memory view">
      <button type="button" className="wrapped-action" aria-pressed={view === "encounters"} onClick={() => setView("encounters")}>First recorded</button>
      <button type="button" className="wrapped-action" aria-pressed={view === "favorites"} onClick={() => setView("favorites")}>Favorites over time</button>
    </div>
    {view === "encounters" ? <>
      <div className="wrapped-memory-switch" role="group" aria-label="Encounter type">
        <button type="button" className="wrapped-action" aria-pressed={tracks} onClick={() => setKind("track")}>Songs</button>
        <button type="button" className="wrapped-action" aria-pressed={!tracks} onClick={() => setKind("artist")}>Artists</button>
      </div>
      <p className="wrapped-caption">Dates reflect your earliest stored plays. Earlier listening may be missing.</p>
      <div className="wrapped-memory-sheets">
        <EncounterList title={tracks ? "Newly recorded songs" : "Newly recorded artists"}
          entries={newEntries} kind={kind} catalog={catalog} timezone={timezone} />
        <EncounterList title={tracks ? "First plays of your top songs" : "First plays of your top artists"}
          entries={favoriteEntries} kind={kind} catalog={catalog} timezone={timezone} />
      </div>
    </> : <>
      <div className="wrapped-memory-switch" role="group" aria-label="Favorite category">
        {favorites.map(item => <button key={item.key} type="button" className="wrapped-action" aria-pressed={category === item.key}
          onClick={() => setCategory(item.key)}>{item.label}</button>)}
      </div>
      <p className="wrapped-caption">{favorites.find(item => item.key === category)?.caption}</p>
      {memories[category].length ? <ul className="wrapped-memory-list wrapped-favorite-list">
        {memories[category].map(item => <MemoryRow key={item.id} id={item.id} kind="track" entity={memories.track_catalog[item.id]}
          note={favoriteNote(item, category, timezone)} />)}
      </ul> : <p>No songs matched this category for the recap.</p>}
    </>}
  </div>;
}

function favoriteNote(item: WrappedMemoryFavorite, category: keyof Pick<WrappedMemories, "rediscovered" | "evergreens" | "in_rotation" | "forgotten">, zone: string) {
  if (category === "rediscovered" && item.returned_at) return `Returned ${memoryDate(item.returned_at, zone)} after ${item.gap_days} days · ${number(item.plays)} plays this year`;
  if (category === "evergreens") return `${item.years} qualifying years · ${number(item.plays)} recorded plays`;
  if (category === "in_rotation") return `${number(item.plays)} plays in the recap’s last 90 days`;
  return item.last_played_at ? `Last played ${memoryDate(item.last_played_at, zone)} · ${number(item.plays)} recorded plays` : "";
}

function EncounterList({ title, entries, kind, catalog, timezone }: {
  title: string; entries: WrappedEncounter[]; kind: "track" | "artist"; catalog: Record<number, WrappedChartEntity>; timezone: string;
}) {
  return <section>
    <h3>{title}</h3>
    {entries.length ? <ul className="wrapped-memory-list">
      {entries.map(row => <MemoryRow key={row.id} id={row.id} kind={kind} entity={catalog[row.id]}
        note={`First recorded ${memoryDate(row.first_recorded_at, timezone)}`} />)}
    </ul> : <p>No matching recorded listens.</p>}
  </section>;
}

function MemoryRow({ id, kind, entity, note }: { id: number; kind: "track" | "artist"; entity?: WrappedChartEntity; note: string }) {
  return <li>
    <MemoryArtwork entity={entity} />
    <div><Link to={`/${kind}/${id}`}>{entity?.name || "Unknown"}</Link><span>{note}</span></div>
  </li>;
}

export function PastYou({ report }: { report: WrappedYear }) {
  const { comparison, track_catalog: tracks, artist_catalog: artists } = report.memories;
  if (!comparison) return <p>No recorded plays from the previous calendar year in the comparison window.</p>;
  const { selected, previous } = comparison;
  const difference = (current: number, before: number) => `${current > before ? "+" : ""}${number(current - before)}`;
  const formatSide = (side: WrappedComparisonSide) => <article>
    <MemoryArtwork entity={artists[side.top_artists[0]]} />
    <div>
      <h3>{side.year}</h3>
      <dl>
        <div><dt>Recorded plays</dt><dd>{number(side.totals.plays)}</dd></div>
        <div><dt>Estimated listening</dt><dd>{side.totals.plays_with_known_duration ? durationLabel(side.totals.estimated_seconds) : "Unavailable"}</dd></div>
        <div><dt>Top artist</dt><dd>{artists[side.top_artists[0]]?.name ?? "Unavailable"}</dd></div>
      </dl>
    </div>
  </article>;
  const shared = (label: string, ids: number[], kind: "track" | "artist", catalog: Record<number, WrappedChartEntity>) => <section>
    <h3>{label}</h3>
    {ids.length ? <ul>{ids.map(id => <li key={id}><Link to={`/${kind}/${id}`}>{catalog[id]?.name || "Unknown"}</Link></li>)}</ul> : <p>No overlap in the top five.</p>}
  </section>;
  return <div className="wrapped-past-you">
    <div className="wrapped-past-years">{formatSide(previous)}{formatSide(selected)}</div>
    <p className="wrapped-caption">{comparison.matched_days
      ? `Same number of completed calendar days, through ${memoryDate(new Date(Date.parse(previous.end_exclusive + "T00:00:00Z") - 86400000).toISOString(), "UTC")} and ${memoryDate(new Date(Date.parse(selected.end_exclusive + "T00:00:00Z") - 86400000).toISOString(), "UTC")}.`
      : "Comparison uses both full calendar years."}</p>
    <div className="wrapped-past-deltas">
      <span><strong>{difference(selected.totals.plays, previous.totals.plays)}</strong> plays</span>
      <span><strong>{difference(selected.totals.active_days, previous.totals.active_days)}</strong> active days</span>
      <span><strong>{difference(selected.totals.unique_tracks, previous.totals.unique_tracks)}</strong> unique songs</span>
      <span><strong>{difference(selected.totals.unique_artists, previous.totals.unique_artists)}</strong> unique artists</span>
    </div>
    <div className="wrapped-past-shared">
      {shared("Shared top songs", comparison.shared_tracks, "track", tracks)}
      {shared("Shared top artists", comparison.shared_artists, "artist", artists)}
    </div>
  </div>;
}
