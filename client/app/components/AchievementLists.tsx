import { Link } from "react-router";
import { achievementAmount, achievementDate, achievementDuration, achievementKey, tiers, type AchievementEvent, type AchievementProgress, type AchievementSummary, type TierTotals } from "api/achievements";
import { certificationLabel, type CertificationMetric } from "api/certifications";
import { AwardBadge } from "./CertificationBoard";

export function AwardTotals({ totals, label }: { totals: TierTotals; label: string }) {
  return <dl className="grid grid-cols-3 gap-2" aria-label={label}>
    {tiers.map(tier => <div key={tier} className="rounded-lg border border-current/15 p-2 sm:p-3 min-w-0">
      <dt className="text-sm">{certificationLabel({ tier, multiple: 1 })}</dt>
      <dd className="text-xl sm:text-2xl font-semibold">{totals[tier].toLocaleString()}</dd>
    </div>)}
  </dl>;
}

export function AchievementTrack({ id, data }: { id: number; data: AchievementSummary }) {
  return <Link className="hover:underline break-words" to={`/track/${id}`}>{data.track_catalog[id]?.name ?? "Unknown track"}</Link>;
}

export function AchievementTimeline({ events, data, timezone, onSelect }: {
  events: AchievementEvent[]; data: AchievementSummary; timezone: string; onSelect?: (event: AchievementEvent) => void;
}) {
  return <ol className="divide-y divide-current/15">
    {events.map(event => <li key={achievementKey(event)} className="flex flex-wrap items-baseline justify-between gap-x-5 gap-y-1 py-2">
      <strong className="min-w-0"><AchievementTrack id={event.track_id} data={data} /></strong>
      <span className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm">
        {onSelect ? <button type="button" className="wrapped-action" onClick={() => onSelect(event)}>{certificationLabel(event.award)}</button> : <AwardBadge award={event.award} />}
        <time dateTime={event.award.reached_at}>{achievementDate(event.award.reached_at, timezone)}</time>
      </span>
    </li>)}
  </ol>;
}

export function AwardProgressList({ title, items, data, metric }: {
  title: string; items: AchievementProgress[]; data: AchievementSummary; metric: CertificationMetric;
}) {
  return <section className="min-w-0">
    <h3 className="font-semibold">{title}</h3>
    {items.length ? <ol className="space-y-3 mt-3">
      {items.map(item => {
        const remaining = (metric === "time" ? item.target.seconds ?? 0 : item.target.plays) - item.current;
        const target = certificationLabel(item.target);
        return <li key={item.track_id} className="min-w-0">
          <AchievementTrack id={item.track_id} data={data} />
          <progress className="block w-full h-2 my-1 accent-current" max={1} value={item.ratio}
            aria-label={`Progress toward ${target} for ${data.track_catalog[item.track_id]?.name ?? "track"}`} />
          <p className="text-sm">{target} · {achievementAmount(remaining, metric)} to go</p>
        </li>;
      })}
    </ol> : <p className="mt-2 text-sm">No qualifying tracks at this cutoff.</p>}
  </section>;
}

export function AchievementLeaders({ data }: { data: AchievementSummary }) {
  return <>
    <section className="min-w-0">
      <h3 className="font-semibold">Most decorated artists</h3>
      {data.artists.length ? <ol className="mt-2 space-y-2">
        {data.artists.map(artist => <li key={artist.artist_id}>
          <Link className="hover:underline break-words" to={`/artist/${artist.artist_id}`}>{data.artist_catalog[artist.artist_id]?.name ?? "Unknown artist"}</Link>
          <p className="text-sm">{artist.songs} {artist.songs === 1 ? "song" : "songs"} · {artist.events} {artist.events === 1 ? "award" : "awards"}</p>
        </li>)}
      </ol> : <p className="mt-2 text-sm">No artists earned awards in this period.</p>}
    </section>
    <section className="min-w-0">
      <h3 className="font-semibold">Fastest tier upgrades</h3>
      {(["platinum", "diamond"] as const).map(tier => <div className="mt-2" key={tier}>
        <h4 className="text-sm capitalize">{tier === "platinum" ? "Gold to Platinum" : "Platinum to Diamond"}</h4>
        {data.upgrades[tier].length ? <ol className="space-y-1">
          {data.upgrades[tier].map(upgrade => <li key={achievementKey(upgrade)} className="flex flex-wrap justify-between gap-x-4">
            <AchievementTrack id={upgrade.track_id} data={data} /><span>{achievementDuration(upgrade.elapsed_seconds)}</span>
          </li>)}
        </ol> : <p className="text-sm">No first upgrades in this period.</p>}
      </div>)}
    </section>
  </>;
}
