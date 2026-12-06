import { useEffect, useState } from "react";
import { Music } from "lucide-react";
import type { ExportSelection } from "../../utils/wrappedExport";
import type { SoundtrackTrack } from "./Soundtrack";
import { Link } from "react-router";
import { certificationLabel, type CertificationMetric } from "api/certifications";
import type { WrappedAwards, WrappedYear } from "api/wrapped";

const tiers = ["gold", "platinum", "diamond"] as const;

export function durationLabel(seconds: number) {
  const hours = Math.floor(seconds / 3600);
  const minutes = Math.floor(seconds / 60) % 60;
  return hours ? `${hours.toLocaleString()}h ${minutes}m` : minutes ? `${minutes}m` : `${seconds}s`;
}

export function listeningMinutesLabel(seconds: number) {
  return `${Math.floor(seconds / 60).toLocaleString()} min`;
}

function speedLabel(seconds: number) {
  const days = Math.floor(seconds / 86400);
  return days ? `${days.toLocaleString()}d ${Math.floor(seconds / 3600) % 24}h` : durationLabel(seconds);
}

export function EvolutionHighlights({ evolution, timezone, onSoundtrack }: {
  evolution: WrappedYear["listening_evolution"]; timezone: string; onSoundtrack?: (track: SoundtrackTrack) => void;
}) {
  const { top_repeat_sessions: repeats, top_daily_loops: loops } = evolution;
  const format = new Intl.DateTimeFormat(undefined, { timeZone: timezone, day: "numeric", month: "short" });
  const calendarDate = new Intl.DateTimeFormat(undefined, { timeZone: "UTC", day: "numeric", month: "short" });
  return (
    <div className="wrapped-evolution">
      <section>
        <h3>Repeat Sessions</h3>
        <p className="wrapped-caption">{evolution.repeat_overview.session_count.toLocaleString()} sessions · {evolution.repeat_minimum_plays}+ consecutive plays</p>
        {repeats.length ? <ol className="wrapped-highlight-list">
          {repeats.map(item => (
            <li key={`${item.track.id}:${item.started_at}`}>
              <Link to={`/track/${item.track.id}`}>{item.track.title}</Link>
              {onSoundtrack && <button className="wrapped-story-audio" type="button" aria-label={`Use ${item.track.title} as soundtrack`}
                onClick={() => onSoundtrack({ id: item.track.id, name: item.track.title })}><Music size={14} /></button>}
              <span><strong>{item.play_count} plays</strong> · {format.format(new Date(item.started_at))}
                {item.estimated_seconds !== null && ` · ${durationLabel(item.estimated_seconds)} estimated`}</span>
            </li>
          ))}
        </ol> : <p>No qualifying sessions this year.</p>}
      </section>
      <section>
        <h3>Daily Loops</h3>
        <p className="wrapped-caption">{evolution.daily_overview.total_loops.toLocaleString()} loops · {evolution.daily_minimum_plays}+ plays in one day</p>
        {loops.length ? <ol className="wrapped-highlight-list">
          {loops.map((item, index) => (
            <li key={`${item.track.id}:${item.first_play}:${index}`}>
              <Link to={`/track/${item.track.id}`}>{item.track.title}</Link>
              {onSoundtrack && <button className="wrapped-story-audio" type="button" aria-label={`Use ${item.track.title} as soundtrack`}
                onClick={() => onSoundtrack({ id: item.track.id, name: item.track.title })}><Music size={14} /></button>}
              <span><strong>{item.play_count} plays</strong> · {calendarDate.format(new Date(`${item.date}T00:00:00Z`))}</span>
            </li>
          ))}
        </ol> : <p>No qualifying days this year.</p>}
      </section>
    </div>
  );
}

export function AwardHighlights({ awards, timezone, fastest, onSelect }: {
  awards: WrappedYear["certifications"]; timezone: string; fastest?: boolean; onSelect: (selection: ExportSelection) => void;
}) {
  const [metric, setMetric] = useState<CertificationMetric>("plays");
  const [tier, setTier] = useState<(typeof tiers)[number]>("gold");
  useEffect(() => onSelect({ metric, tier: fastest ? tier : undefined }), [metric, tier, fastest, onSelect]);
  return (
    <>
      <div className="wrapped-award-switch" role="group" aria-label="Certification metric">
        <button type="button" className="wrapped-action" aria-pressed={metric === "plays"} onClick={() => setMetric("plays")}>Plays</button>
        <button type="button" className="wrapped-action" aria-pressed={metric === "time"} onClick={() => setMetric("time")}>Listening time</button>
      </div>
      {fastest ? <FastestAwards awards={awards[metric]} timezone={timezone} tier={tier} setTier={setTier} /> : <MonthlyAwards awards={awards[metric]} />}
    </>
  );
}

function MonthlyAwards({ awards }: { awards: WrappedAwards }) {
  const format = new Intl.DateTimeFormat(undefined, { month: "short", timeZone: "UTC" });
  const total = (month: WrappedAwards["months"][number]) => month.gold + month.platinum + month.diamond;
  const highest = Math.max(1, ...awards.months.map(total));
  return (
    <>
      <ul className="wrapped-award-chart" aria-label="Certifications earned each month">
        {awards.months.map(month => {
          const label = format.format(new Date(Date.UTC(2024, month.month - 1, 1)));
          const description = `${label}: ${month.gold} Gold, ${month.platinum} Platinum, ${month.diamond} Diamond`;
          return (
            <li key={month.month} title={description}>
              <span className="wrapped-sr-only">{description}</span>
              <span className="wrapped-award-bar" aria-hidden="true">
                {tiers.map(tier => <i key={tier} data-tier={tier} style={{ height: `${month[tier] / highest * 100}%` }} />)}
              </span>
              <span aria-hidden="true">{label}</span>
            </li>
          );
        })}
      </ul>
      <ul className="wrapped-award-legend" aria-label="Award chart legend">
        {tiers.map(tier => <li key={tier}><i data-tier={tier} aria-hidden="true" />{certificationLabel({ tier, multiple: 1 })}</li>)}
      </ul>
      <details className="wrapped-award-details">
        <summary>Monthly breakdown</summary>
        <ul>{awards.months.filter(month => total(month) > 0).map(month => (
          <li key={month.month}>{format.format(new Date(Date.UTC(2024, month.month - 1, 1)))} · {month.gold} Gold · {month.platinum} Platinum · {month.diamond} Diamond</li>
        ))}</ul>
        {!awards.months.some(total) && <p>No certifications earned this year.</p>}
      </details>
    </>
  );
}

function FastestAwards({ awards, timezone, tier, setTier }: {
  awards: WrappedAwards; timezone: string; tier: (typeof tiers)[number]; setTier: (tier: (typeof tiers)[number]) => void;
}) {
  const format = new Intl.DateTimeFormat(undefined, { timeZone: timezone, day: "numeric", month: "short", year: "numeric" });
  return (
    <>
      <label className="wrapped-tier">Tier
        <select value={tier} onChange={event => {
          const next = tiers.find(item => item === event.target.value);
          if (next) setTier(next);
        }}>
          {tiers.map(item => <option key={item} value={item}>{certificationLabel({ tier: item, multiple: 1 })}</option>)}
        </select>
      </label>
      {awards.fastest[tier].length ? <ol className="wrapped-highlight-list wrapped-speed">
        {awards.fastest[tier].map(item => (
          <li key={item.track_id}>
            <Link to={`/track/${item.track_id}`}>{item.title}</Link>
            <span><strong>{speedLabel(item.elapsed_seconds)}</strong> · {format.format(new Date(item.award.reached_at))}</span>
          </li>
        ))}
      </ol> : <p>No songs first reached this tier this year.</p>}
      <p className="wrapped-caption">Elapsed time from the first recorded play to the first award in this tier.</p>
    </>
  );
}
