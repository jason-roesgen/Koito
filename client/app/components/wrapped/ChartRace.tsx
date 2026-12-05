import { useEffect, useState, type CSSProperties } from "react";
import { Link } from "react-router";
import { ArrowLeft, ArrowRight, Pause, Play } from "lucide-react";
import type { WrappedYear } from "api/wrapped";
import type { WrappedChartEntity, WrappedChartHighlights, WrappedChartPeriod } from "api/wrappedCharts";
import type { ExportSelection } from "../../utils/wrappedExport";
import { durationLabel } from "./Highlights";

const civilDate = (date: string) => new Date(date + "T00:00:00Z");
const monthFormat = new Intl.DateTimeFormat(undefined, { month: "long", timeZone: "UTC" });
const weekFormat = new Intl.DateTimeFormat(undefined, { day: "numeric", month: "short", timeZone: "UTC" });

function periodLabel(frame: WrappedChartPeriod, frequency: "monthly" | "weekly") {
  if (frequency === "monthly") return monthFormat.format(civilDate(frame.start));
  const last = new Date(civilDate(frame.end_exclusive).getTime() - 86_400_000);
  return weekFormat.formatRange(civilDate(frame.start), last);
}

export function ChartRace({ report, onSelect }: { report: WrappedYear; onSelect: (selection: ExportSelection) => void }) {
  const [kind, setKind] = useState<"tracks" | "artists">("tracks");
  const [frequency, setFrequency] = useState<"monthly" | "weekly">("monthly");
  const [position, setPosition] = useState({ previous: 0, current: 0 });
  const [playing, setPlaying] = useState(false);
  const charts = report.historical_charts;
  const series = charts[frequency];
  const frames = series.periods;
  const index = Math.min(position.current, frames.length - 1);
  const frame = frames[index];
  const catalog = kind === "tracks" ? charts.track_catalog : charts.artist_catalog;
  const highlights = kind === "tracks" ? series.track_highlights : series.artist_highlights;
  const maximum = frames.length - 1;
  useEffect(() => {
    if (!playing) return;
    if (index >= maximum) {
      setPlaying(false);
      return;
    }
    const timer = window.setTimeout(() => setPosition({ previous: index, current: index + 1 }), 1350);
    return () => window.clearTimeout(timer);
  }, [playing, index, maximum]);

  const chartStart = frame?.start;
  useEffect(() => onSelect({ chartFrequency: frequency, chartStart, chartKind: kind }), [frequency, chartStart, kind, onSelect]);
  if (!frame) return <p>No chart periods available.</p>;

  function jump(next: number) {
    setPlaying(false);
    setPosition({ previous: index, current: next });
  }

  const rows = frame[kind];
  const oldRows = frames[position.previous]?.[kind] ?? [];
  const previousPositions = new Map(oldRows.map((row, i) => [row.id, i]));
  const currentIDs = new Set(rows.map(row => row.id));
  const departing = oldRows.filter(row => !currentIDs.has(row.id));
  const byTime = report.rank_by === "time";
  const value = (row: typeof rows[number]) => byTime ? row.estimated_seconds : row.plays;
  const maximumValue = Math.max(1, ...rows.map(value));
  const name = (id: number) => catalog[id]?.name || "Unknown";
  const label = periodLabel(frame, frequency);
  const raceLength = Math.max(rows.length, oldRows.length);
  return (
    <div className="wrapped-race">
      <div className="wrapped-race-controls">
        <label>Chart
          <select value={kind} onChange={event => {
            setPlaying(false);
            setPosition({ previous: index, current: index });
            setKind(event.target.value === "artists" ? "artists" : "tracks");
          }}><option value="tracks">Songs</option><option value="artists">Artists</option></select>
        </label>
        <label>Period
          <select value={frequency} onChange={event => {
            setPlaying(false);
            setPosition({ previous: 0, current: 0 });
            setFrequency(event.target.value === "weekly" ? "weekly" : "monthly");
          }}><option value="monthly">Monthly</option><option value="weekly">Weekly</option></select>
        </label>
        <button type="button" className="wrapped-action" disabled={index === 0} onClick={() => jump(index - 1)} aria-label="Previous chart period"><ArrowLeft size={17} /></button>
        <button type="button" className="wrapped-action" disabled={maximum <= 0} onClick={() => {
          if (!playing && index >= maximum) setPosition({ previous: 0, current: 0 });
          setPlaying(!playing);
        }}>{playing ? <Pause size={17} /> : <Play size={17} />}{playing ? "Pause race" : "Play race"}</button>
        <button type="button" className="wrapped-action" disabled={index >= maximum} onClick={() => jump(index + 1)} aria-label="Next chart period"><ArrowRight size={17} /></button>
        <label className="wrapped-race-range">Chart timeline
          <input type="range" min={0} max={maximum} value={index} disabled={maximum <= 0} aria-valuetext={label} onChange={event => jump(Number(event.target.value))} />
        </label>
      </div>
      <p className="wrapped-race-period" aria-live={playing ? "off" : "polite"}>{label}{frame.partial && <small> In progress</small>}</p>
      <div className="wrapped-race-layout">
        <div>
          <ol className="wrapped-race-lanes" aria-label={`Top ${kind === "tracks" ? "songs" : "artists"} for ${label}`} style={{ "--lanes": rows.length } as CSSProperties}>
            {[...rows, ...departing].map((row, i) => {
              const leaving = i >= rows.length;
              const oldRank = previousPositions.get(row.id);
              const activeRank = leaving ? Math.min(oldRank ?? i, raceLength - 1) : i;
              const peak = highlights.peaks[row.id];
              const entity = catalog[row.id];
              return <li key={`${kind}:${row.id}`} data-leaving={leaving} data-entering={!leaving && oldRank === undefined}
                aria-hidden={leaving || undefined} style={{
                  "--lane": activeRank, "--bar": leaving ? "0%" : `${value(row) / maximumValue * 100}%`,
                } as CSSProperties}>
                <div className="wrapped-race-lane-content">
                  <span className="wrapped-race-fill" aria-hidden="true" />
                  <span className="wrapped-race-rank" aria-hidden="true">#{i + 1}</span>
                  {entity?.image && <img src={entity.image} alt="" />}
                  <Link tabIndex={leaving ? -1 : undefined} to={`/${kind === "tracks" ? "track" : "artist"}/${row.id}`} title={peak ? `Peak #${peak.rank}` : undefined}>{name(row.id)}</Link>
                  {peak && <span className="wrapped-race-peak">Peak #{peak.rank}</span>}
                  <span className="wrapped-race-value">{byTime ? durationLabel(row.estimated_seconds) : row.plays.toLocaleString()}</span>
                </div>
              </li>;
            })}
          </ol>
          {!rows.length && <p>No qualifying {byTime ? "listening-time estimates" : "plays"} in this period.</p>}
          <p className="wrapped-caption">Ranked by {byTime ? "estimated listening time" : "recorded plays"}.</p>
        </div>
        <ChartHighlights highlights={highlights} catalog={catalog} frames={frames} kind={kind} monthly={frequency === "monthly"} />
      </div>
    </div>
  );
}

function ChartHighlights({ highlights, catalog, frames, kind, monthly }: {
  highlights: WrappedChartHighlights;
  catalog: Record<number, WrappedChartEntity>;
  frames: WrappedChartPeriod[];
  kind: "tracks" | "artists";
  monthly: boolean;
}) {
  const { longest_reign: reign, top_climbs: climbs, leader_changes: changes } = highlights;
  const [climb] = climbs;
  const name = (id: number) => catalog[id]?.name || "Unknown";
  const date = (start: string) => (monthly ? monthFormat : weekFormat).format(civilDate(start));
  const change = changes.at(-1);
  return (
    <aside className="wrapped-race-highlights" aria-label="Chart highlights">
      {frames.at(-1)?.partial && <small className="wrapped-caption">Includes standings for the period in progress.</small>}
      {reign && <p><strong>Longest reign</strong>{name(reign.id)} led {reign.periods} {monthly
        ? (reign.periods === 1 ? "month" : "months") : (reign.periods === 1 ? "chart week" : "chart weeks")} in a row.</p>}
      {climb && <p><strong>Biggest climb</strong>{name(climb.id)} rose from #{climb.from_rank} to #{climb.to_rank} in {date(climb.period_start)}.</p>}
      {change && <p><strong>Latest change at #1</strong>{name(change.new_id)} took over from {name(change.previous_id)} in {date(change.period_start)}.</p>}
      <details>
        <summary>{monthly ? "Monthly number ones" : "Weekly number ones"}</summary>
        <ul>{frames.map(frame => <li key={frame.start}>
          {date(frame.start)} · {frame[kind][0] ? name(frame[kind][0].id) : "No leader"}
        </li>)}</ul>
      </details>
      {climbs.length > 1 && <details>
        <summary>Top chart climbs</summary>
        <ul>{climbs.map(item => <li key={`${item.id}:${item.period_start}`}>
          {date(item.period_start)} · {name(item.id)} rose from #{item.from_rank} to #{item.to_rank}
        </li>)}</ul>
      </details>}
      {changes.length > 1 && <details>
        <summary>All changes at number one</summary>
        <ul>{changes.map(change => <li key={change.period_start}>
          {date(change.period_start)} · {name(change.new_id)} took over from {name(change.previous_id)}
        </li>)}</ul>
      </details>}
    </aside>
  );
}
