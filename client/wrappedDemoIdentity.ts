import type { Artist, Track } from "./api/api";
import type { WrappedChartEntry } from "./api/wrappedCharts";
import type { IdentityDaypart, IdentitySignal, WrappedIdentity } from "./api/wrappedIdentity";
import type { WrappedMemories } from "./api/wrappedMemories";
import type { RepeatSession } from "./api/repeatSessions";

type Listen = { track: Track; time: string };
type Counts = Map<number, WrappedChartEntry>;
const day = 86_400_000;
const dateOnly = (time: number) => new Date(time).toISOString().slice(0, 10);
const ratio = (value: number, total: number) => total ? value / total : 0;
const parts = ["morning", "afternoon", "evening", "night"] as const;

export function demoIdentity(
  rows: Listen[], all: Listen[], tracks: Track[], artists: Artist[], duration: (track: Track) => number,
  year: number, asOf: Date, localDates: Intl.DateTimeFormat, rankBy: "time" | "plays",
  repeats: RepeatSession[], memories: WrappedMemories,
): WrappedIdentity {
  const formatHour = new Intl.DateTimeFormat("en-GB", { hour: "2-digit", hourCycle: "h23", timeZone: localDates.resolvedOptions().timeZone });
  const start = new Date(0), end = new Date(0);
  start.setUTCFullYear(year, 0, 1);
  end.setUTCFullYear(year + 1, 0, 1);
  const localToday = Date.parse(localDates.format(asOf) + "T00:00:00Z");
  const covered = (Math.min(localToday, end.getTime() - day) - start.getTime()) / day + 1;
  const completed = covered - Number(localToday < end.getTime());
  const dates = Array.from({ length: covered }, (_, i) => ({ date: dateOnly(start.getTime() + i * day), plays: 0, estimated_seconds: 0 }));
  const months = Array.from({ length: 12 }, (_, i) => ({ month: i + 1, plays: 0, estimated_seconds: 0, obsession_days: 0 }));
  const hourly = Array<number>(24).fill(0);
  const trackDays = new Map<number, Map<number, number>>();
  const trackCounts: Counts = new Map(), artistCounts: Counts = new Map();
  const partCounts = parts.map(() => ({ tracks: new Map<number, WrappedChartEntry>(), artists: new Map<number, WrappedChartEntry>() }));
  const firstTracks = new Map<number, string>(), firstArtists = new Map<number, string>();
  // The demo's rows are newest first.
  for (const { track, time } of all) {
    firstTracks.set(track.id, time);
    for (const artist of track.artists) firstArtists.set(artist.id, time);
  }
  const returningArtists = new Set([...firstArtists]
    .filter(([, first]) => localDates.format(new Date(first)) < dates[0].date).map(([id]) => id));
  const firstInYear = new Set<number>();
  const increment = (counts: Counts, id: number, seconds: number) => {
    const row = counts.get(id) ?? { id, plays: 0, estimated_seconds: 0 };
    row.plays++;
    row.estimated_seconds += seconds;
    counts.set(id, row);
  };
  let returning = 0, credited = 0;
  for (const {track, time} of rows) {
    const at = new Date(time);
    const date = localDates.format(at);
    const index = (Date.parse(date + "T00:00:00Z") - start.getTime()) / day;
    const hour = Number(formatHour.format(at));
    const part = hour >= 5 && hour < 12 ? 0 : hour >= 12 && hour < 17 ? 1 : hour >= 17 && hour < 22 ? 2 : 3;
    const seconds = duration(track);
    hourly[hour]++;
    dates[index].plays++;
    dates[index].estimated_seconds += seconds;
    const dayCounts = trackDays.get(track.id) ?? new Map<number, number>();
    dayCounts.set(index, (dayCounts.get(index) ?? 0) + 1);
    trackDays.set(track.id, dayCounts);
    if (time === firstTracks.get(track.id)) firstInYear.add(track.id);
    increment(trackCounts, track.id, seconds);
    increment(partCounts[part].tracks, track.id, seconds);
    for (const artist of track.artists) {
      credited++;
      if (returningArtists.has(artist.id)) returning++;
      increment(artistCounts, artist.id, seconds);
      increment(partCounts[part].artists, artist.id, seconds);
    }
  }
  const by = (counts: Counts, metric: "time" | "plays") => [...counts.values()]
    .filter(row => metric === "plays" || row.estimated_seconds > 0)
    .sort((a, b) => (metric === "time" ? b.estimated_seconds - a.estimated_seconds : b.plays - a.plays) || a.id - b.id);
  const dayparts: IdentityDaypart[] = parts.map((key, index) => {
    const counts = partCounts[index];
    const totals = [...counts.tracks.values()].reduce((s, row) => ({ plays: s.plays + row.plays,
      estimated_seconds: s.estimated_seconds + row.estimated_seconds }), { plays: 0, estimated_seconds: 0 });
    return { key, ...totals, top_track: by(counts.tracks, rankBy)[0] ?? null, top_artist: by(counts.artists, rankBy)[0] ?? null };
  });
  const effective = (counts: Counts) => {
    const plays = [...counts.values()].map(row => row.plays);
    return ratio(plays.reduce((sum, n) => sum + n, 0) ** 2, plays.reduce((sum, n) => sum + n ** 2, 0));
  };
  const effectiveTracks = effective(trackCounts), effectiveArtists = effective(artistCounts);
  const first = firstInYear.size;
  const leading = ratio(by(artistCounts, "plays")[0]?.plays ?? 0, rows.length);
  const repeatPlays = repeats.reduce((n, item) => n + item.play_count, 0);
  const signal = (label: string, measure: string, value: number, threshold: number, unit: IdentitySignal["unit"] = "share") =>
    ({ label, measure, value, threshold, unit });
  const qualifies = rows.length >= 30 ? [
    signal("Explorer", "First recorded plays", ratio(first, rows.length), .30),
    signal("Loyalist", "Plays credited to the leading artist", leading, .35),
    signal("On Repeat", "Plays in qualifying Repeat Sessions", ratio(repeatPlays, rows.length), .15),
    signal("Night Listener", "Plays from 22:00 to 04:59", ratio(dayparts[3].plays, rows.length), .35),
    signal("Wide Rotation", "Effective diversity against 18 songs and 6 artists", Math.min(effectiveTracks / 18, effectiveArtists / 6), 1, "ratio"),
  ].filter(item => item.value >= item.threshold) : [];
  const obsessions: WrappedIdentity["obsessions"] = [], mostDays: WrappedIdentity["most_days"] = [], emerging: WrappedIdentity["emerging"] = [];
  const monthOf = (date: string) => months[Number(date.slice(5, 7)) - 1];
  for (const [id, counts] of trackDays) {
    mostDays.push({ id, days: counts.size, plays: trackCounts.get(id)!.plays });
    const dense = [...counts].filter(([, plays]) => plays >= 2).map(([index]) => index).sort((a, b) => a - b);
    for (let a = 0; a < dense.length;) {
      let z = a + 1, plays = counts.get(dense[a])!;
      while (z < dense.length && dense[z] === dense[z - 1] + 1) plays += counts.get(dense[z++])!;
      if (z - a >= 3 && plays >= 9) {
        obsessions.push({ track_id: id, start: dates[dense[a]].date, end: dates[dense[z - 1]].date, days: z - a, plays });
        for (const index of dense.slice(a, z)) monthOf(dates[index].date).obsession_days++;
      }
      a = z;
    }
    if (completed >= 180) {
      let recent = 0, previous = 0;
      for (const [index, plays] of counts) {
        if (index >= completed) continue;
        if (index >= completed - 90) recent += plays;
        else if (index >= completed - 180) previous += plays;
      }
      if (recent >= 5 && recent >= 2 * previous) emerging.push({ id, recent_plays: recent, previous_plays: previous });
    }
  }
  let longest: WrappedIdentity["longest_streak"] = null, startRun = 0;
  for (const [index, row] of dates.entries()) {
    const month = monthOf(row.date);
    month.plays += row.plays; month.estimated_seconds += row.estimated_seconds;
    if (!row.plays) startRun = index + 1;
    else if (!longest || index - startRun + 1 > longest.days) {
      longest = { start: dates[startRun].date, end: row.date, days: index - startRun + 1 };
    }
  }
  function best<T>(items: T[], value: (item: T) => number): T | null {
    return items.reduce<T | null>((prior, row) => value(row) > (prior ? value(prior) : 0) ? row : prior, null);
  }
  obsessions.sort((a, b) => b.plays - a.plays || b.days - a.days || a.start.localeCompare(b.start) || a.track_id - b.track_id);
  mostDays.sort((a, b) => b.days - a.days || b.plays - a.plays || a.id - b.id);
  emerging.sort((a, b) => (b.recent_plays - b.previous_plays) - (a.recent_plays - a.previous_plays) || b.recent_plays - a.recent_plays || a.id - b.id);
  const candidates = memories.forgotten;
  const ids = new Set([...obsessions.slice(0, 5).map(row => row.track_id), ...mostDays.slice(0, 5).map(row => row.id),
    ...emerging.slice(0, 5).map(row => row.id), ...candidates.map(row => row.id), ...dayparts.map(part => part.top_track?.id)]);
  const artistIDs = new Set(dayparts.map(part => part.top_artist?.id));
  return {
    average_estimated_seconds_per_day: ratio(dates.reduce((sum, row) => sum + row.estimated_seconds, 0), covered),
    dominant: qualifies[0] ?? null, characteristics: qualifies.slice(1), first_plays: first, repeat_plays: rows.length - first,
    first_share: ratio(first, rows.length), repeat_share: ratio(rows.length - first, rows.length), returning_artist_share: ratio(returning, credited),
    leading_artist_share: leading, top_five_track_share: ratio(by(trackCounts, "plays").slice(0, 5).reduce((sum, row) => sum + row.plays, 0), rows.length),
    effective_tracks: effectiveTracks, effective_artists: effectiveArtists, repeat_session_plays: repeatPlays,
    dayparts, hourly_plays: hourly, days: dates, months, longest_streak: longest,
    most_played_day: best(dates, row => row.plays), longest_listening_day: best(dates, row => row.estimated_seconds),
    busiest_month: best(months, row => row.plays), obsession_count: obsessions.length, obsessions: obsessions.slice(0, 5),
    most_obsessive_month: best(months, row => row.obsession_days), most_days: mostDays.slice(0, 5),
    emerging_window_days: completed >= 180 ? 90 : 0, emerging: emerging.slice(0, 5), rediscovery_candidates: candidates,
    track_catalog: Object.fromEntries(tracks.filter(track => ids.has(track.id)).map(track => [track.id, { name: track.title, image: track.image.large }])),
    artist_catalog: Object.fromEntries(artists.filter(artist => artistIDs.has(artist.id)).map(artist => [artist.id, { name: artist.name, image: artist.image.large }])),
  };
}
