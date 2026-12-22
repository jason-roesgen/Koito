import type { Artist, Track } from "./api/api";
import type { WrappedRanking, WrappedYear } from "./api/wrapped";
import type {
  WrappedChartEntry, WrappedChartHighlights, WrappedChartPeriod, WrappedChartSeries, WrappedSongMonth,
} from "./api/wrappedCharts";

const chartSize = 10;
const dayMs = 86_400_000;
type Counts = Map<number, WrappedChartEntry>;
type Listen = { track: Track; time: string };
type Bucket = Pick<WrappedChartPeriod, "start" | "end_exclusive"> & { tracks: Counts; artists: Counts };

const civil = (milliseconds: number) => new Date(milliseconds).toISOString().slice(0, 10);
const count = (rows: Counts, id: number, seconds: number) => {
  const item = rows.get(id) ?? { id, plays: 0, estimated_seconds: 0 };
  item.plays++;
  item.estimated_seconds += seconds;
  rows.set(id, item);
};

function ranking(counts: Counts, rankBy: WrappedYear["rank_by"]) {
  const byTime = rankBy === "time";
  return [...counts.values()].filter(row => !byTime || row.estimated_seconds > 0).sort((a, b) =>
    (byTime ? b.estimated_seconds - a.estimated_seconds : b.plays - a.plays) || a.id - b.id,
  );
}

function chartHighlights(rowsByPeriod: WrappedChartEntry[][], frames: WrappedChartPeriod[], featured: WrappedRanking[]) {
  const result: WrappedChartHighlights = { peaks: {}, longest_reign: null, top_climbs: [], leader_changes: [] };
  const features = new Set(featured.map(row => row.id));
  let previous = new Map<number, number>();
  let leader: number | undefined, reign = 0, first = "";
  rowsByPeriod.forEach((rows, frame) => {
    const start = frames[frame].start;
    rows.forEach((row, i) => {
      const rank = i + 1;
      const peak = result.peaks[row.id];
      if ((rank <= chartSize || features.has(row.id)) && (!peak || rank < peak.rank)) {
        result.peaks[row.id] = { rank, period_start: start };
      }
      const from = previous.get(row.id);
      if (rank <= chartSize && from && from > rank) {
        result.top_climbs.push({ id: row.id, from_rank: from, to_rank: rank, period_start: start });
        result.top_climbs.sort((a, b) => (b.from_rank - b.to_rank) - (a.from_rank - a.to_rank) ||
          a.period_start.localeCompare(b.period_start) || a.to_rank - b.to_rank || a.id - b.id);
        result.top_climbs.length = Math.min(result.top_climbs.length, 5);
      }
    });
    previous = new Map(rows.map((row, i) => [row.id, i + 1]));
    const next = rows[0]?.id;
    if (next === undefined) {
      leader = undefined;
      reign = 0;
      return;
    }
    if (next === leader) reign++;
    else {
      if (leader !== undefined) result.leader_changes.push({ previous_id: leader, new_id: next, period_start: start });
      first = start;
      reign = 1;
    }
    leader = next;
    if (!result.longest_reign || reign > result.longest_reign.periods) {
      result.longest_reign = { id: leader, periods: reign, first_period_start: first, last_period_start: start };
    }
  });
  return result;
}

export function wrappedDemoCharts(
  rows: Listen[], tracks: Track[], artists: Artist[], year: number, asOf: Date,
  dates: Intl.DateTimeFormat, rankBy: WrappedYear["rank_by"], duration: (track: Track) => number,
  featured?: { tracks: WrappedRanking[]; artists: WrappedRanking[] },
) {
  const january = new Date(0);
  january.setUTCFullYear(year, 0, 1);
  const end = new Date(january);
  end.setUTCFullYear(year + 1);
  const asOfDate = dates.format(asOf);
  const asOfExclusiveDate = dates.format(new Date((Math.floor(asOf.getTime() / 1000) + 1) * 1000));
  const monthDate = (month: number) => {
    const date = new Date(january);
    date.setUTCMonth(month);
    return date.getTime();
  };
  const offset = (january.getUTCDay() + 6) % 7;
  const bucket = (from: number, to: number): Bucket => ({
    start: civil(from), end_exclusive: civil(to), tracks: new Map(), artists: new Map(),
  });
  const monthly = Array.from({ length: 12 }, (_, i) => bucket(monthDate(i), monthDate(i + 1)));
  const weekly: Bucket[] = [];
  for (let from = january.getTime(); from < end.getTime();) {
    const daysToMonday = 7 - (new Date(from).getUTCDay() + 6) % 7;
    const to = Math.min(end.getTime(), from + daysToMonday * dayMs);
    weekly.push(bucket(from, to));
    from = to;
  }

  const trackTotals: Counts = new Map(), artistTotals: Counts = new Map();
  for (const { track, time } of rows) {
    const localDate = dates.format(new Date(time));
    const local = new Date(localDate + "T00:00:00Z");
    const day = (local.getTime() - january.getTime()) / dayMs;
    const month = monthly[local.getUTCMonth()];
    const week = weekly[Math.floor((day + offset) / 7)];
    const seconds = duration(track);
    count(trackTotals, track.id, seconds);
    count(month.tracks, track.id, seconds);
    count(week.tracks, track.id, seconds);
    for (const artist of track.artists) {
      count(artistTotals, artist.id, seconds);
      count(month.artists, artist.id, seconds);
      count(week.artists, artist.id, seconds);
    }
  }

  const trackCatalog = new Map(tracks.map(track => [track.id, { name: track.title, image: track.image.large }]));
  const artistCatalog = new Map(artists.map(artist => [artist.id, { name: artist.name, image: artist.image.large }]));
  const top = (counts: Counts, catalog: typeof trackCatalog) => ranking(counts, rankBy).slice(0, 5).map(row => ({
    ...row, ...(catalog.get(row.id) ?? { name: "Unknown", image: "" }),
  }));
  const topTracks = featured?.tracks ?? top(trackTotals, trackCatalog), topArtists = featured?.artists ?? top(artistTotals, artistCatalog);
  const trackIDs = new Set(topTracks.map(track => track.id)), artistIDs = new Set(topArtists.map(artist => artist.id));

  function buildSeries(buckets: Bucket[]): WrappedChartSeries {
    const trackFrames: WrappedChartEntry[][] = [], artistFrames: WrappedChartEntry[][] = [];
    const periods = buckets.filter(frame => frame.start <= asOfDate).map(frame => {
      const tracks = ranking(frame.tracks, rankBy);
      const artists = ranking(frame.artists, rankBy);
      trackFrames.push(tracks);
      artistFrames.push(artists);
      for (const row of tracks.slice(0, chartSize)) trackIDs.add(row.id);
      for (const row of artists.slice(0, chartSize)) artistIDs.add(row.id);
      return {
        start: frame.start, end_exclusive: frame.end_exclusive, partial: asOfExclusiveDate < frame.end_exclusive,
        tracks: tracks.slice(0, chartSize), artists: artists.slice(0, chartSize),
      };
    });
    return {
      periods, track_highlights: chartHighlights(trackFrames, periods, topTracks),
      artist_highlights: chartHighlights(artistFrames, periods, topArtists),
    };
  }

  const monthChart = buildSeries(monthly), weekChart = buildSeries(weekly);
  const bookend = (index: number) => {
    const boundary = rows[index];
    if (!boundary) return null;
    const at = Math.floor(Date.parse(boundary.time) / 1000);
    const trackID = rows.reduce((id, row) => Math.floor(Date.parse(row.time) / 1000) === at ? Math.min(id, row.track.id) : id, boundary.track.id);
    trackIDs.add(trackID);
    return { track_id: trackID, played_at: new Date(at * 1000).toISOString() };
  };
  const bookends = { first: bookend(rows.length - 1), last: bookend(0) };
  const charts: WrappedYear["historical_charts"] = {
    limit: chartSize, monthly: monthChart, weekly: weekChart,
    track_catalog: Object.fromEntries([...trackCatalog].filter(([id]) => trackIDs.has(id))),
    artist_catalog: Object.fromEntries([...artistCatalog].filter(([id]) => artistIDs.has(id))),
  };
  const monthsForTrack = (id: number): WrappedSongMonth[] => monthly.map((bucket, month) => {
    const count = bucket.tracks.get(id);
    return { month: month + 1, plays: count?.plays ?? 0, estimated_seconds: count?.estimated_seconds ?? 0 };
  });
  return { charts, bookends, monthsForTrack, topTracks, topArtists };
}
