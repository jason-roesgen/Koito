import { wrappedDurationLabel, wrappedRankingMethod, wrappedWholeMinutes } from "~/utils/wrappedMetric";
import { useState, type CSSProperties } from "react";
import { AudioLines, ChevronLeft, ChevronRight, Disc3, RotateCcw, Shield, Sparkles } from "lucide-react";
import { Link, useLoaderData, type LoaderFunctionArgs } from "react-router";
import { certificationLabel } from "api/certifications";
import { tiers } from "api/achievements";
import type { WrappedYear } from "api/wrapped";
import { loadWrappedView, wrappedViewQuery } from "api/wrappedArchive";
import { Soundtrack, useSoundtrackAvailability } from "~/components/wrapped/Soundtrack";
import "./wrapped.css";
import "./wrapped-playground.css";
export { ErrorBoundary } from "./WrappedPage";

const directions = [
  { id: "cosmic", name: "Cosmic" },
  { id: "editorial", name: "Kinetic editorial" },
  { id: "prestige", name: "Prestige" },
  { id: "soundscape", name: "Digital soundscape" },
] as const;
const chapters = [
  { id: "intro", name: "Introduction" },
  { id: "song", name: "Top song" },
  { id: "totals", name: "Listening totals" },
  { id: "artists", name: "Artist collectibles" },
  { id: "awards", name: "Achievements" },
  { id: "identity", name: "Musical Identity" },
] as const;

type Chapter = typeof chapters[number]["id"];
type Scene = {
  label: string;
  title: string;
  note?: string;
  art?: string;
  number?: string;
  figures?: { label: string; value: string }[];
  ranking?: { name: string; image: string }[];
};

const number = (value: number) => value.toLocaleString();
const percent = (value: number) => value.toLocaleString(undefined, { style: "percent", maximumFractionDigits: 0 });

function scenesFor(report: WrappedYear): Record<Chapter, Scene> {
  const { totals, top_tracks: songs, top_artists: artists, musical_identity: identity } = report;
  const song = songs[0];
  const artist = artists[0];
  const awards = report.certifications[report.rank_by];
  const winner = awards.achievements?.highest_diamond;
  const winnerTrack = winner && awards.achievements?.track_catalog[winner.track_id];
  const awardFigures = tiers.map(tier => ({
    label: certificationLabel({ tier, multiple: 1 }),
    value: number(awards.months.reduce((sum, month) => sum + month[tier], 0)),
  }));
  const artistCard = report.memories.artist_cards.find(card => card.artist_id === artist?.id);
  return {
    intro: { label: "Koito Wrapped", title: "A year in rotation", number: String(report.period.year),
      art: song?.image, note: totals.plays ? "The music you came back to." : "This year has no recorded plays." },
    song: { label: "Top song", title: song?.name ?? "No song ranked", number: song ? "#1" : undefined,
      note: song ? `${number(song.plays)} plays · Ranked by ${wrappedRankingMethod(report.rank_by, report.generation?.duration_mode)}` : undefined,
      art: song?.image, ranking: songs.slice(1, 4) },
    totals: { label: "Listening totals", title: "Time in rotation", number: number(totals.plays), note: "Recorded plays",
      figures: [{ label: "Active days", value: number(totals.active_days) },
        { label: "Songs", value: number(totals.unique_tracks) },
        report.duration ? { label: wrappedDurationLabel(report.duration), value: wrappedWholeMinutes(report.duration.selected_ms) }
          : { label: "Estimated hours", value: number(Math.round(totals.estimated_seconds / 3600)) }] },
    artists: { label: "Artist collectible", title: artist?.name ?? "No artist ranked", number: artist ? "#1" : undefined,
      art: artist?.image, note: artist ? `${number(artist.plays)} plays this year` : undefined,
      figures: artistCard ? [{ label: "Lifetime plays through cutoff", value: number(artistCard.lifetime_plays) }] : undefined,
      ranking: artists.slice(1, 4) },
    awards: { label: report.rank_by === "time" ? "Listening-time achievements" : "Play-count achievements",
      title: winner ? certificationLabel(winner.award) : "Certifications earned", note: winnerTrack?.name, art: winnerTrack?.image,
      figures: awardFigures },
    identity: { label: "Musical Identity", title: identity.dominant?.label ?? "Your listening patterns",
      number: totals.plays ? percent(identity.repeat_share) : undefined, note: totals.plays ? "Repeat plays" : "This year has no recorded plays.",
      figures: [{ label: "First recorded plays", value: percent(identity.first_share) },
        { label: "Leading artist’s share", value: percent(identity.leading_artist_share) }] },
  };
}

export async function clientLoader({ request }: LoaderFunctionArgs) {
  return loadWrappedView(request);
}

function Rhythm({ report, chapter }: { report: WrappedYear; chapter: Chapter }) {
  const values = chapter === "awards"
    ? report.certifications[report.rank_by].months.map(month => month.gold + month.platinum + month.diamond)
    : chapter === "identity" ? report.musical_identity.hourly_plays
      : report.musical_identity.months.map(month => month.plays);
  const label = chapter === "awards" ? "Certifications by month" : chapter === "identity" ? "Plays by hour" : "Plays by month";
  const max = Math.max(1, ...values);
  return <figure className="playground-rhythm">
    <div aria-hidden="true">{values.map((value, i) => <i key={i} style={{ "--part": value / max, "--step": i } as CSSProperties} />)}</div>
    <figcaption>{label}</figcaption>
    <span className="playground-sr">{values.map(number).join(", ")}</span>
  </figure>;
}

export default function WrappedPlayground() {
  const { report, edition, preview } = useLoaderData<typeof clientLoader>();
  const [direction, setDirection] = useState<typeof directions[number]["id"]>("cosmic");
  const [chapterIndex, setChapter] = useState(0);
  const [revision, replay] = useState(0);
  const [playing, setPlaying] = useState(false);
  const soundtrackAvailable = useSoundtrackAvailability();
  const chapter = chapters[chapterIndex];
  const scene = scenesFor(report)[chapter.id];
  const track = report.top_tracks[0];
  const move = (offset: number) => setChapter(index => (index + offset + chapters.length) % chapters.length);
  const studio = `/wrapped/studio${wrappedViewQuery(report, edition, undefined, preview)}`;
  return <main className="playground">
    <header className="playground-header">
      <div><h1>Wrapped playground</h1><p>{report.period.year} · {edition ? edition.name : preview ? "Reviewed personal preview" : report.dataset === "synthetic" ? "Synthetic recap" : "Live recap"}</p></div>
      <Link to={studio}>Back to Studio</Link>
    </header>
    <nav aria-label="Visual directions" className="playground-directions">
      {directions.map(option => <button key={option.id} type="button" aria-pressed={option.id === direction}
        data-direction={option.id} onClick={() => setDirection(option.id)}><i aria-hidden="true" />{option.name}</button>)}
    </nav>
    <nav aria-label="Sample chapters" className="playground-chapters">
      {chapters.map((option, index) => <button key={option.id} type="button" aria-pressed={index === chapterIndex}
        onClick={() => setChapter(index)}>{option.name}</button>)}
    </nav>
    <section key={`${direction}:${chapter.id}:${revision}`} className="playground-stage" data-direction={direction}
      data-chapter={chapter.id} data-playing={playing} aria-labelledby="playground-title"
      onPointerMove={event => {
        if (event.pointerType !== "mouse" || !window.matchMedia("(prefers-reduced-motion: no-preference)").matches) return;
        const bounds = event.currentTarget.getBoundingClientRect();
        event.currentTarget.style.setProperty("--pointer-x", String(2 * (event.clientX - bounds.left) / bounds.width - 1));
        event.currentTarget.style.setProperty("--pointer-y", String(2 * (event.clientY - bounds.top) / bounds.height - 1));
      }} onPointerLeave={event => {
        event.currentTarget.style.removeProperty("--pointer-x");
        event.currentTarget.style.removeProperty("--pointer-y");
      }}>
      <div className="playground-atmosphere" aria-hidden="true"><i /><i /><i /></div>
      <div className="playground-copy">
        <p className="playground-label">{scene.label}</p>
        <h2 id="playground-title">{scene.title}</h2>
        {scene.number && <strong className="playground-number">{scene.number}</strong>}
        {scene.note && <p className="playground-note">{scene.note}</p>}
      </div>
      <div className="playground-visual">
        {scene.art ? <div className="playground-cover" data-artwork>
          <img src={scene.art} alt="" draggable={false} />
        </div> : <div className="playground-cover playground-emblem" aria-hidden="true">
          {chapter.id === "awards" ? <Shield /> : chapter.id === "identity" ? <Sparkles /> : chapter.id === "totals" ? <AudioLines /> : <Disc3 />}
        </div>}
      </div>
      {scene.figures && <dl className="playground-figures">
        {scene.figures.map((figure, i) => <div key={figure.label} style={{ "--step": i } as CSSProperties}>
          <dt>{figure.label}</dt><dd>{figure.value}</dd>
        </div>)}
      </dl>}
      {scene.ranking && scene.ranking.length > 0 && <ol className="playground-ranking" start={2}>
        {scene.ranking.map((item, i) => <li key={i} style={{ "--step": i } as CSSProperties}>
          {item.image && <img src={item.image} alt="" />}<span>{item.name}</span>
        </li>)}
      </ol>}
      <Rhythm report={report} chapter={chapter.id} />
    </section>
    <footer className="playground-footer">
      <div className="playground-controls" aria-label="Chapter controls">
        <button type="button" onClick={() => move(-1)}><ChevronLeft size={16} aria-hidden="true" />Previous</button>
        <button type="button" onClick={() => replay(value => value + 1)}><RotateCcw size={16} aria-hidden="true" />Replay motion</button>
        <button type="button" onClick={() => move(1)}>Next<ChevronRight size={16} aria-hidden="true" /></button>
      </div>
      {soundtrackAvailable && track && <div onPlayingCapture={() => setPlaying(true)}
        onPauseCapture={() => setPlaying(false)} onEndedCapture={() => setPlaying(false)} onErrorCapture={() => setPlaying(false)}>
        <Soundtrack track={{ id: track.id, name: track.name }} synthetic={report.dataset === "synthetic"} />
      </div>}
    </footer>
  </main>;
}
