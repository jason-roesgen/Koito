import type { WrappedRanking, WrappedYear } from "../../api/wrapped";

export type SongStory = {
  kind: "award" | "repeat" | "day" | "chart" | "discovery" | "trend" | "plays";
  headline: string;
  evidence: string;
};

const date = (value: string, timezone: string) => new Intl.DateTimeFormat(undefined, {
  day: "numeric", month: "long", timeZone: timezone,
}).format(new Date(value));

const monthLabel = (value: string | Date) => new Intl.DateTimeFormat(undefined, {
  month: "long", timeZone: "UTC",
}).format(new Date(value));

const number = (value: number) => value.toLocaleString();

function candidates(report: WrappedYear, track: WrappedRanking): SongStory[] {
  const song = report.song_details[track.id];
  if (!song) return [];
  const zone = report.period.timezone;
  const stories: { weight: number; story: SongStory }[] = [];
  const add = (weight: number, kind: SongStory["kind"], headline: string, evidence: string) =>
    stories.push({ weight, story: { kind, headline, evidence } });
  const primary = song.awards[report.rank_by];
  const secondary = song.awards[report.rank_by === "plays" ? "time" : "plays"];
  const notable = [primary.highest, secondary.highest];
  const award = notable.find(item => item?.tier === "diamond") ?? notable.find(item => item?.tier === "platinum") ??
    notable.find(item => item !== null);
  if (award?.reached_at) {
    const tier = award.tier[0].toUpperCase() + award.tier.slice(1);
    const label = award.multiple > 1 ? `${number(award.multiple)}× ${tier}` : tier;
    add(75 + (award.tier === "diamond" ? 25 : 0), "award", `It earned ${label}`,
      `It crossed a ${award.seconds ? "listening-time" : "play-count"} threshold on ${date(award.reached_at, zone)}.`);
  }

  const monthly = report.historical_charts.monthly;
  const wins = monthly.periods.filter(period => period.tracks[0]?.id === track.id).length;
  const peak = monthly.track_highlights.peaks[track.id];
  const climb = monthly.track_highlights.top_climbs.find(item => item.id === track.id);
  const weeklyPeak = report.historical_charts.weekly.track_highlights.peaks[track.id];
  if (wins > 0) {
    add(68 + Math.min(wins, 6) * 5, "chart", wins === 1 ? "A month at number one" : `Number one in ${wins} months`,
      `It led your monthly song chart by ${report.rank_by === "time" ? "estimated listening time" : "plays"}.`);
  } else if (weeklyPeak?.rank === 1) {
    add(70, "chart", "A week at number one", `It led the chart for the period starting ${date(weeklyPeak.period_start + "T00:00:00Z", "UTC")}.`);
  } else if (climb && climb.from_rank - climb.to_rank >= 3) {
    add(57, "chart", `From #${climb.from_rank} to #${climb.to_rank}`, "It made one of the year's biggest month-to-month climbs.");
  } else if (peak && peak.rank <= 5) {
    add(42, "chart", `It peaked at #${peak.rank}`, `Its best monthly chart position was in ${monthLabel(peak.period_start + "T00:00:00Z")}.`);
  }

  const repeat = song.longest_repeat;
  if (repeat) {
    add(39 + Math.min(repeat.plays, 15) * 4, "repeat", `${number(repeat.plays)} plays in a row`,
      `Its longest recorded run began on ${date(repeat.started_at, zone)}.`);
  }
  const day = song.biggest_day;
  if (day && day.plays >= 3) {
    add(38 + Math.min(day.plays, 30) * 2, "day", `${number(day.plays)} plays in one day`,
      `Its busiest listening day was ${date(day.date + "T00:00:00Z", "UTC")}.`);
  }

  const first = song.first_recorded_at;
  if (first && Date.parse(first) >= Date.parse(report.period.start)) {
    add(56, "discovery", "New to your recorded history", `Its first recorded play was on ${date(first, zone)}.`);
  }
  const busiest = song.months.reduce((best, month) => month.plays > best.plays ? month : best, { month: 1, plays: 0 });
  if (busiest.plays >= 3 && busiest.plays >= track.plays * .45 && busiest.plays < track.plays) {
    const month = monthLabel(new Date(Date.UTC(2024, busiest.month - 1, 1)));
    add(48, "trend", `${month} was its moment`,
      `${Math.round(busiest.plays / track.plays * 100)}% of its recorded plays this year fell in that month.`);
  }
  return stories.sort((a, b) => b.weight - a.weight).map(({ story }) => story);
}

export function wrappedSongStories(report: WrappedYear): Map<number, SongStory> {
  const tracks = report.top_tracks;
  const options = new Map(tracks.map(track => [track.id, candidates(report, track)]));
  const owner = new Map<SongStory["kind"], number>();
  const chosen = new Map<number, SongStory>();

  // Find distinct angles wherever possible. A later song may use a category
  // already claimed if the earlier song has another supported story.
  function assign(id: number, visited: Set<SongStory["kind"]>): boolean {
    const available = options.get(id) ?? [];
    for (const story of available) {
      if (visited.has(story.kind)) continue;
      const previous = owner.get(story.kind);
      if (previous !== undefined) continue;
      owner.set(story.kind, id);
      chosen.set(id, story);
      return true;
    }
    for (const story of available) {
      if (visited.has(story.kind)) continue;
      visited.add(story.kind);
      const previous = owner.get(story.kind);
      if (previous !== undefined && assign(previous, visited)) {
        owner.set(story.kind, id);
        chosen.set(id, story);
        return true;
      }
    }
    return false;
  }

  for (const track of tracks) assign(track.id, new Set());
  for (const track of tracks) {
    if (!chosen.has(track.id)) {
      chosen.set(track.id, options.get(track.id)?.[0] ?? {
        kind: "plays", headline: `${number(track.plays)} recorded ${track.plays === 1 ? "play" : "plays"}`,
        evidence: "Counted within the selected recap year.",
      });
    }
  }
  return chosen;
}
