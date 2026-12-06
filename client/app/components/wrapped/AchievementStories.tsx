import { useEffect, useState, type CSSProperties } from "react";
import { Disc3 } from "lucide-react";
import { achievementAmount, achievementCards, achievementDate, achievementDuration, achievementKey, achievementMonth, tierTotal, type AchievementSummary } from "api/achievements";
import { certificationLabel, type CertificationMetric } from "api/certifications";
import type { WrappedYear } from "api/wrapped";
import { AchievementLeaders, AchievementTimeline, AchievementTrack, AwardProgressList, AwardTotals } from "../AchievementLists";
import type { ExportSelection } from "../../utils/wrappedExport";

export type AchievementTheme = "achievement-timeline" | "achievement-collectible" | "award-progress";

export function AchievementStories({ report, theme, onSelect }: {
  report: WrappedYear; theme: AchievementTheme; onSelect: (selection: ExportSelection) => void;
}) {
  const [metric, setMetric] = useState<CertificationMetric>(report.certifications.plays.achievements?.earned &&
    tierTotal(report.certifications.plays.achievements.earned) === 0 && report.certifications.time.achievements ? "time" : "plays");
  const data = report.certifications[metric].achievements;
  return <>
    <div className="wrapped-award-switch" role="group" aria-label="Achievement metric">
      {(["plays", "time"] as const).map(value => <button key={value} type="button" className="wrapped-action"
        aria-pressed={metric === value} onClick={() => setMetric(value)}>{value === "plays" ? "Plays" : "Listening time"}</button>)}
    </div>
    {data && <AchievementContent key={metric} report={report} data={data} metric={metric} theme={theme} onSelect={onSelect} />}
  </>;
}

function AchievementContent({ report, data, metric, theme, onSelect }: {
  report: WrappedYear; data: AchievementSummary; metric: CertificationMetric;
  theme: AchievementTheme; onSelect: (selection: ExportSelection) => void;
}) {
  const { period } = report;
  const lastMonth = period.calendar_year_complete ? 12 : Number(new Intl.DateTimeFormat("en", { month: "numeric", timeZone: period.timezone }).format(new Date(period.as_of)));
  const [month, setMonth] = useState(data.gold_rush_month ?? 1);
  const [track, setTrack] = useState<number>();
  const [replaying, setReplaying] = useState(false);
  const [cardIndex, setCardIndex] = useState(0);
  const [back, setBack] = useState(false);
  const cards = achievementCards(data);
  const card = cards[cardIndex];
  useEffect(() => {
    onSelect({ metric, achievementMonth: month, achievementCard: cardIndex, achievementTrack: track, back });
  }, [metric, month, cardIndex, track, back, onSelect]);
  useEffect(() => {
    if (!replaying || month >= lastMonth) return;
    const timer = window.setTimeout(() => {
      setTrack(undefined);
      setMonth(month + 1);
      if (month + 1 === lastMonth) setReplaying(false);
    }, 850);
    return () => window.clearTimeout(timer);
  }, [month, lastMonth, replaying]);

  if (theme === "award-progress") return <div className="wrapped-achievement-grid">
    <AwardProgressList title="Road to first Diamond" items={data.road_to_diamond} data={data} metric={metric} />
    <AwardProgressList title="Closest upcoming awards" items={data.upcoming} data={data} metric={metric} />
    <p className="wrapped-caption">Progress uses recorded listening through the recap cutoff, with each track compared to its own target.</p>
  </div>;

  if (theme === "achievement-collectible") {
    if (!card) return <p>No new awards to collect for this metric.</p>;
    const { event } = card;
    const song = data.track_catalog[event.track_id];
    const value = achievementAmount(metric === "time" ? event.award.seconds ?? 0 : event.award.plays, metric);
    return <div className="wrapped-achievement-collection">
      <article key={`${achievementKey(event)}:${back}`} className="wrapped-achievement-card" data-tier={event.award.tier}>
        {song?.image ? <img src={song.image} alt="" /> : <Disc3 aria-hidden="true" />}
        <div>
          <p className="wrapped-kicker">{back ? "Achievement card" : "Song collectible"} · {card.story}</p>
          <h3><AchievementTrack id={event.track_id} data={data} /></h3>
          <strong>{certificationLabel(event.award)}</strong>
          {back && <p>{value} · {achievementDate(event.award.reached_at, period.timezone)}
            {card.elapsed !== undefined && ` · Upgrade in ${achievementDuration(card.elapsed)}`}</p>}
        </div>
      </article>
      <div className="wrapped-award-switch" aria-label="Collectible controls">
        <button type="button" className="wrapped-action" disabled={cardIndex === 0}
          onClick={() => { setCardIndex(cardIndex - 1); setBack(false); }}>Previous card</button>
        <button type="button" className="wrapped-action" onClick={() => setBack(!back)}>{back ? "Show song card" : "Show achievement card"}</button>
        <button type="button" className="wrapped-action" disabled={cardIndex + 1 === cards.length}
          onClick={() => { setCardIndex(cardIndex + 1); setBack(false); }}>Next card</button>
      </div>
      <p className="wrapped-caption">Card {cardIndex + 1} of {cards.length} · Export either face from Export images.</p>
    </div>;
  }

  const frame = data.months[month - 1];
  const maxAwards = Math.max(1, ...data.months.map(row => tierTotal(row.counts)));
  return <div className="wrapped-achievement-timeline">
    <AwardTotals totals={data.earned} label="Awards earned during this year" />
    <div className="wrapped-achievement-grid">
      <p><strong>Gold Rush</strong> · {data.gold_rush_month ? `${achievementMonth(data.gold_rush_month)} · ${tierTotal(data.months[data.gold_rush_month - 1].counts)} awards` : "No awards earned this year"}</p>
      {data.first && <p><strong>First award</strong> · <AchievementTrack id={data.first.track_id} data={data} /> · {achievementDate(data.first.award.reached_at, period.timezone)}</p>}
      {data.highest_diamond && <p><strong>Highest Diamond earned</strong> · <AchievementTrack id={data.highest_diamond.track_id} data={data} /> · {certificationLabel(data.highest_diamond.award)}</p>}
    </div>
    <div className="wrapped-achievement-months" role="group" aria-label="Certification months">
      {data.months.slice(0, lastMonth).map(row => <button type="button" key={row.month}
        aria-label={`${achievementMonth(row.month)}, ${tierTotal(row.counts)} awards`} aria-pressed={month === row.month}
        onClick={() => { setMonth(row.month); setTrack(undefined); setReplaying(false); }}>
        <span className="wrapped-achievement-bar" style={{ "--award-height": `${2.8 * tierTotal(row.counts) / maxAwards}rem` } as CSSProperties} />
        <span>{achievementMonth(row.month, "short")}</span>
      </button>)}
    </div>
    <button className="wrapped-action" type="button" aria-pressed={replaying} disabled={lastMonth <= 1}
      onClick={() => {
        if (replaying) setReplaying(false);
        else { setMonth(1); setTrack(undefined); setReplaying(true); }
      }}>{replaying ? "Pause timeline" : "Replay timeline"}</button>
    <p aria-live={replaying ? "off" : "polite"}><strong>{achievementMonth(month)}</strong> · {tierTotal(frame.counts)} awards</p>
    <AchievementTimeline events={frame.events} data={data} timezone={period.timezone} onSelect={event => setTrack(event.track_id)} />
    {tierTotal(frame.counts) > frame.events.length && <p className="wrapped-caption">First three crossings shown. Browse the full month in Hall of Fame.</p>}
    <details>
      <summary>Certifications held at the start of the year</summary>
      <AwardTotals totals={data.held_at_start} label="Certifications held at the start of the year" />
    </details>
    <div className="wrapped-achievement-grid"><AchievementLeaders data={data} /></div>
  </div>;
}
