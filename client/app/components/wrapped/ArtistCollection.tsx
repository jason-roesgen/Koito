import { formatListeningDuration } from "~/utils/formatListeningDuration";
import { wrappedDurationCoverage, wrappedDurationLabel, wrappedRankingMethod } from "~/utils/wrappedMetric";
import { useEffect, useRef, useState } from "react";
import { Link } from "react-router";
import { ArrowLeft, ArrowRight, RotateCw, Sparkles } from "lucide-react";
import type { WrappedRanking, WrappedYear } from "api/wrapped";
import type { WrappedArtistCard, WrappedArtistPeak } from "api/wrappedMemories";
import type { ExportSelection } from "../../utils/wrappedExport";
import { durationLabel } from "./Highlights";
import { MemoryArtwork, memoryDate } from "./Memories";

function peakLabel(peak: WrappedArtistPeak | null, kind: "month" | "year", rankBy: WrappedYear["rank_by"]) {
  if (!peak) return "Unavailable";
  const period = kind === "month" ? new Intl.DateTimeFormat(undefined, { month: "long", year: "numeric", timeZone: "UTC" })
    .format(new Date(peak.period + "-01T00:00:00Z")) : peak.period;
  const amount = rankBy === "time" ? `${durationLabel(peak.estimated_seconds)} estimated` : `${peak.plays.toLocaleString()} plays`;
  return `${period} · ${amount}`;
}

export function ArtistCollection({ report, onSelect }: { report: WrappedYear; onSelect: (selection: ExportSelection) => void }) {
  const [index, setIndex] = useState(0);
  const [flipped, setFlipped] = useState(false);
  const swipe = useRef<{ x: number; y: number } | null>(null);
  const collection = report.memories.artist_cards;
  const size = collection.length;
  const entry = collection[size - 1 - index];
  const artistID = entry?.artist_id;
  useEffect(() => onSelect({ artistID, back: flipped }), [artistID, flipped, onSelect]);
  const artist = report.top_artists.find(row => row.id === entry?.artist_id);
  if (!artist || !entry) return <p>No artist cards for this recap.</p>;

  function move(change: number) {
    const next = index + change;
    if (next < 0 || next >= size) return;
    setFlipped(false);
    setIndex(next);
  }
  return <div className="wrapped-collection" role="group" aria-label="Artist card stack"
    onKeyDown={event => {
      if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
      if (event.key === "ArrowLeft" || event.key === "ArrowRight") {
        event.preventDefault();
        event.stopPropagation();
        move(event.key === "ArrowLeft" ? -1 : 1);
      }
    }}>
    <div className="wrapped-collection-controls">
      <button type="button" className="wrapped-action" aria-label="Previous artist card" disabled={index === 0} onClick={() => move(-1)}><ArrowLeft size={17} /></button>
      <p className="wrapped-collection-count" aria-live="polite">{index + 1} of {size} · {artist.name}</p>
      <button type="button" className="wrapped-action" aria-label="Next artist card" disabled={index === size - 1} onClick={() => move(1)}><ArrowRight size={17} /></button>
      <button type="button" className="wrapped-action" aria-pressed={flipped} onClick={() => setFlipped(value => !value)}>
        <RotateCw size={17} />{flipped ? "Show annual stats" : "Flip to lifetime stats"}
      </button>
    </div>
    <div className="wrapped-collection-stack"
      onTouchStart={event => {
        event.stopPropagation();
        const touch = event.touches[0];
        swipe.current = event.touches.length === 1 ? { x: touch.clientX, y: touch.clientY } : null;
      }}
      onTouchCancel={event => { event.stopPropagation(); swipe.current = null; }}
      onTouchEnd={event => {
        event.stopPropagation();
        const start = swipe.current;
        const end = event.changedTouches[0];
        swipe.current = null;
        if (!start || !end) return;
        const dx = end.clientX - start.x, dy = end.clientY - start.y;
        if (Math.abs(dx) >= 55 && Math.abs(dx) > Math.abs(dy) * 1.5) move(dx < 0 ? 1 : -1);
      }}>
      <ArtistCard key={entry.artist_id} artist={artist} card={entry} report={report} flipped={flipped} />
    </div>
  </div>;
}

function ArtistCard({ artist, card, report, flipped }: {
  artist: WrappedRanking; card: WrappedArtistCard; report: WrappedYear; flipped: boolean;
}) {
  const awards = Object.values(card.certified_songs);
  const finish = awards.some(row => row.diamond) ? "diamond" : awards.some(row => row.platinum) ? "platinum"
    : awards.some(row => row.gold) ? "gold" : "matte";
  const favorite = card.favorite_track;
  const zone = report.period.timezone;
  const through = new Date(Date.parse(report.memories.lifetime_end_exclusive) - 1000).toISOString();
  const entity = report.memories.artist_catalog[artist.id] ?? artist;
  return <div className="wrapped-artist-card" data-finish={finish} data-flipped={flipped}
    onPointerMove={event => {
      if (event.pointerType === "touch" || window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
      const bounds = event.currentTarget.getBoundingClientRect();
      event.currentTarget.style.setProperty("--shine-x", `${(event.clientX - bounds.left) / bounds.width * 100}%`);
      event.currentTarget.style.setProperty("--shine-y", `${(event.clientY - bounds.top) / bounds.height * 100}%`);
    }}>
    <div className="wrapped-artist-face wrapped-artist-front" aria-hidden={flipped} inert={flipped}>
      <div className="wrapped-artist-card-header"><span>Koito Wrapped · {report.period.year}</span><Sparkles size={17} aria-hidden="true" /></div>
      <div className="wrapped-artist-portrait">
        <MemoryArtwork entity={entity} />
        <span aria-hidden="true">#{card.rank}</span>
      </div>
      <div className="wrapped-artist-card-title">
        <small>Personal rank #{card.rank} by {wrappedRankingMethod(report.rank_by, report.generation?.duration_mode)}</small>
        <h3><Link to={`/artist/${artist.id}`}>{artist.name}</Link></h3>
      </div>
      <dl className="wrapped-artist-annual">
        <div><dt>Recorded plays</dt><dd>{artist.plays.toLocaleString()}</dd></div>
        {artist.duration ? <div><dt>{wrappedDurationLabel(artist.duration)}</dt>
          <dd>{formatListeningDuration(artist.duration.selected_ms)}</dd>
          <dd className="wrapped-caption">{wrappedDurationCoverage(artist.duration)}</dd></div>
          : <div><dt>Estimated listening</dt><dd>{artist.estimated_seconds ? durationLabel(artist.estimated_seconds) : "Unavailable"}</dd></div>}
      </dl>
    </div>
    <div className="wrapped-artist-face wrapped-artist-back" aria-hidden={!flipped} inert={!flipped}>
      <div className="wrapped-artist-card-header"><span>Recorded through {memoryDate(through, zone)}</span><DiscFinish finish={finish} /></div>
      <h3><Link to={`/artist/${artist.id}`}>{artist.name}</Link></h3>
      <dl className="wrapped-artist-annual">
        <div><dt>Lifetime plays</dt><dd>{card.lifetime_plays.toLocaleString()}</dd></div>
        <div><dt>Lifetime estimated listening</dt><dd>{card.lifetime_estimated_seconds ? durationLabel(card.lifetime_estimated_seconds) : "Unavailable"}</dd></div>
      </dl>
      <dl className="wrapped-artist-lifetime">
        <div><dt>First recorded play</dt><dd>{card.first_recorded_at ? memoryDate(card.first_recorded_at, zone) : "Unavailable"}</dd></div>
        <div><dt>Peak month</dt><dd>{peakLabel(card.peak_month, "month", report.rank_by)}</dd></div>
        <div><dt>Biggest year</dt><dd>{peakLabel(card.peak_year, "year", report.rank_by)}</dd></div>
        {favorite && <div><dt>Lifetime favorite song</dt><dd><Link to={`/track/${favorite.id}`}>
          {report.memories.track_catalog[favorite.id]?.name ?? "Unknown track"}
        </Link></dd></div>}
      </dl>
      <div className="wrapped-artist-awards">
        <h4>Certified songs</h4>
        {(["plays", "time"] as const).map(metric => {
          const tiers = card.certified_songs[metric];
          return <div key={metric}>
            <strong>{metric === "plays" ? "Play count" : "Listening time"}</strong>
            <span>{tiers.gold} Gold · {tiers.platinum} Platinum · {tiers.diamond} Diamond</span>
          </div>;
        })}
      </div>
    </div>
  </div>;
}

function DiscFinish({ finish }: { finish: string }) {
  return <span className="wrapped-card-finish" aria-hidden="true" data-finish={finish} />;
}
