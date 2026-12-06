import type { Album, Artist, Track } from "./api/api";
import type { WrappedRanking, WrappedYear } from "./api/wrapped";
import type { WrappedChartEntry, WrappedChartEntity } from "./api/wrappedCharts";
import type {
  WrappedArtistAwards, WrappedArtistCard, WrappedArtistPeak, WrappedComparisonSide, WrappedEncounter,
  WrappedMemories, WrappedMemoryFavorite, WrappedMemoryTotals,
} from "./api/wrappedMemories";

type Listen = { track: Track; time: string };
type Counts = { plays: number; estimated_seconds: number };
type Bucket = {
  totals: Counts & { plays_with_known_duration: number };
  days: Set<string>;
  tracks: Map<number, Counts>;
  artists: Map<number, Counts>;
  albums: Map<number, Counts>;
};

const day = 86_400_000;
const civilShift = (date: string, days: number) => new Date(Date.parse(date + "T00:00:00Z") + days * day).toISOString().slice(0, 10);
const gap = (from: string, to: string) => (Date.parse(to + "T00:00:00Z") - Date.parse(from + "T00:00:00Z")) / day;

function add<K>(map: Map<K, Counts>, key: K, seconds: number) {
  const count = map.get(key) ?? { plays: 0, estimated_seconds: 0 };
  count.plays++;
  count.estimated_seconds += seconds;
  map.set(key, count);
}

function bucket(): Bucket {
  return {
    totals: { plays: 0, estimated_seconds: 0, plays_with_known_duration: 0 },
    days: new Set(), tracks: new Map(), artists: new Map(), albums: new Map(),
  };
}

function addListen(bucket: Bucket, track: Track, date: string, seconds: number) {
  bucket.days.add(date);
  bucket.totals.plays++;
  bucket.totals.estimated_seconds += seconds;
  bucket.totals.plays_with_known_duration += Number(seconds > 0);
  add(bucket.tracks, track.id, seconds);
  add(bucket.albums, track.album_id, seconds);
  for (const artist of track.artists) add(bucket.artists, artist.id, seconds);
}

function totals(bucket: Bucket): WrappedMemoryTotals {
  return {
    ...bucket.totals, active_days: bucket.days.size,
    unique_tracks: bucket.tracks.size, unique_artists: bucket.artists.size,
  };
}

type TimelineParams = {
  rows: Listen[];
  tracks: Track[];
  artists: Artist[];
  albums: Album[];
  year: number;
  start: Date;
  end: Date;
  asOf: Date;
  localDates: Intl.DateTimeFormat;
  rankBy: WrappedYear["rank_by"];
  duration: (track: Track) => number;
  topTracks: WrappedRanking[];
  topArtists: WrappedRanking[];
};

export function buildWrappedDemoMemories({
  rows, tracks, artists, albums, year, start, end, asOf, localDates, rankBy, duration, topTracks, topArtists,
}: TimelineParams): WrappedMemories {
  const startMS = start.getTime();
  const throughMS = Math.min(end.getTime(), (Math.floor(asOf.getTime() / 1000) + 1) * 1000);
  const cutoffDate = localDates.format(new Date(throughMS - 1000));
  const recentFrom = civilShift(cutoffDate, -89);
  const nowDate = localDates.format(asOf);
  const stamp = (value: string) => localDates.format(new Date(value));
  const newYear = (year: number) => `${String(year).padStart(4, "0")}-01-01`;
  const years = new Map<number, Bucket>();
  const comparisons = { selected: bucket(), previous: bucket() };
  const partial = asOf < end;
  const elapsedDays = gap(newYear(year), nowDate);
  const selectedEnd = partial ? nowDate : newYear(year + 1);
  const previousStart = newYear(year - 1);
  const previousEnd = partial ? civilShift(previousStart, elapsedDays) : newYear(year);
  const firstArtists = new Map<number, string>();
  const trackHistory = new Map<number, {
    first: string; prior?: string; current?: string; last?: string; lastDate?: string; returned?: string; returnGap: number;
    plays: number; seconds: number; recent: number; years: Map<number, number>;
  }>();
  const cards = new Map(topArtists.map(artist => [artist.id, {
    years: new Map<string, Counts>(), months: new Map<string, Counts>(), tracks: new Map<number, Counts>(),
  }]));
  const emptyAwards = (): WrappedArtistAwards => ({ gold: 0, platinum: 0, diamond: 0 });
  for (let i = rows.length - 1; i >= 0; i--) {
    const { track, time } = rows[i];
    const at = Date.parse(time);
    if (at > asOf.getTime()) continue;
    const date = stamp(time);
    const playedYear = Number(date.slice(0, 4));
    let box = years.get(playedYear);
    if (!box) {
      box = bucket();
      years.set(playedYear, box);
    }
    const seconds = duration(track);
    addListen(box, track, date, seconds);
    if (date >= newYear(year) && date < selectedEnd) addListen(comparisons.selected, track, date, seconds);
    if (date >= previousStart && date < previousEnd) addListen(comparisons.previous, track, date, seconds);
    let history = trackHistory.get(track.id);
    if (!history) {
      history = { first: time, plays: 0, seconds: 0, recent: 0, returnGap: 0, years: new Map() };
      trackHistory.set(track.id, history);
    }
    for (const artist of track.artists) {
      if (!firstArtists.has(artist.id)) firstArtists.set(artist.id, time);
      const card = cards.get(artist.id);
      if (card && at < throughMS) {
        add(card.months, date.slice(0, 7), seconds);
        add(card.years, date.slice(0, 4), seconds);
        add(card.tracks, track.id, seconds);
      }
    }
    if (at >= throughMS) continue;
    if (at >= startMS && history.lastDate) {
      const days = gap(history.lastDate, date);
      if (days >= 180 && days > history.returnGap) {
        history.returnGap = days;
        history.returned = time;
      }
    }
    history.last = time;
    history.lastDate = date;
    history.plays++;
    history.seconds += seconds;
    history.years.set(playedYear, (history.years.get(playedYear) ?? 0) + 1);
    if (at < startMS) history.prior = time;
    else history.current ??= time;
    if (date >= recentFrom) history.recent++;
  }

  const metric = (row: Counts) => rankBy === "time" ? row.estimated_seconds : row.plays;
  const ordered = (counts: Map<number, Counts>): WrappedChartEntry[] => [...counts].map(([id, count]) => ({ id, ...count }))
    .filter(row => metric(row) > 0).sort((a, b) => metric(b) - metric(a) || a.id - b.id);

  const trackIDs = new Set<number>(), artistIDs = new Set<number>(), albumIDs = new Set<number>();
  const leading = (counts: Map<number, Counts>, ids: Set<number>) => {
    const head = ordered(counts)[0] ?? null;
    if (head) ids.add(head.id);
    return head;
  };
  const timeline = [...years].sort(([a], [b]) => a - b).map(([year, counts]) => ({
    year, partial: year === Number(nowDate.slice(0, 4)), totals: totals(counts),
    top_track: leading(counts.tracks, trackIDs), top_artist: leading(counts.artists, artistIDs), top_album: leading(counts.albums, albumIDs),
  }));

  const peak = (counts: Map<string, Counts>): WrappedArtistPeak | null => {
    const best = [...counts].filter(([, count]) => metric(count) > 0)
      .sort(([a, x], [b, y]) => metric(y) - metric(x) || a.localeCompare(b))[0];
    return best ? { period: best[0], ...best[1] } : null;
  };
  const artistCards: WrappedArtistCard[] = topArtists.map((artist, i) => {
    const card = cards.get(artist.id)!;
    const playAwards = emptyAwards(), timeAwards = emptyAwards();
    let plays = 0, seconds = 0;
    for (const count of card.tracks.values()) {
      plays += count.plays;
      seconds += count.estimated_seconds;
      const threshold = Math.floor(count.plays / 200) * 200;
      if (threshold) playAwards[threshold % 1000 === 0 ? "diamond" : threshold % 400 === 0 ? "platinum" : "gold"]++;
      const time = count.estimated_seconds;
      if (time >= 30_000) timeAwards[time >= 150_000 ? "diamond" : time >= 60_000 ? "platinum" : "gold"]++;
    }
    return {
      artist_id: artist.id, rank: i + 1, lifetime_plays: plays, lifetime_estimated_seconds: seconds,
      first_recorded_at: firstArtists.get(artist.id) ?? null, peak_month: peak(card.months), peak_year: peak(card.years),
      favorite_track: leading(card.tracks, trackIDs), certified_songs: { plays: playAwards, time: timeAwards },
    };
  });

  function encounters(ranking: WrappedChartEntry[], first: (id: number) => string | undefined, ids: Set<number>, newOnly = false) {
    const result: WrappedEncounter[] = [];
    for (const row of ranking) {
      const firstRecordedAt = first(row.id);
      if (!firstRecordedAt || (newOnly && Date.parse(firstRecordedAt) < startMS)) continue;
      ids.add(row.id);
      result.push({ id: row.id, plays: row.plays, estimated_seconds: row.estimated_seconds, first_recorded_at: firstRecordedAt });
      if (result.length === 5) break;
    }
    return result;
  }

  const annual = years.get(year) ?? bucket();
  const trackFirst = (id: number) => trackHistory.get(id)?.first;
  const artistFirst = (id: number) => firstArtists.get(id);
  const evergreens: WrappedMemoryFavorite[] = [], inRotation: WrappedMemoryFavorite[] = [];
  const forgotten: WrappedMemoryFavorite[] = [], rediscovered: WrappedMemoryFavorite[] = [];
  for (const [id, track] of trackHistory) {
    if (!track.last) continue;
    const activeYears = [...track.years.values()].filter(plays => plays >= 5).length;
    const record = { id, last_played_at: track.last };
    if (activeYears >= 3) evergreens.push({ ...record, plays: track.plays, years: activeYears });
    if (track.prior && track.current && track.recent >= 3) inRotation.push({ ...record, plays: track.recent });
    if (!track.current && track.plays >= 10 && gap(stamp(track.last), cutoffDate) >= 365) forgotten.push({ ...record, plays: track.plays });
    if (track.returned) {
      const plays = annual.tracks.get(id)?.plays ?? 0;
      if (plays >= 3) rediscovered.push({ ...record, plays, gap_days: track.returnGap, returned_at: track.returned });
    }
  }
  function favorites(list: WrappedMemoryFavorite[]) {
    const top = list.sort((a, b) => (b.years ?? 0) - (a.years ?? 0) || (b.gap_days ?? 0) - (a.gap_days ?? 0)
      || b.plays - a.plays || a.id - b.id).slice(0, 5);
    for (const row of top) trackIDs.add(row.id);
    return top;
  }

  function side(counts: Bucket, year: number, end: string): WrappedComparisonSide {
    const best = (scores: Map<number, Counts>, ids: Set<number>) => ordered(scores).slice(0, 5).map(row => {
      ids.add(row.id);
      return row.id;
    });
    return { year, end_exclusive: end, totals: totals(counts), top_tracks: best(counts.tracks, trackIDs), top_artists: best(counts.artists, artistIDs) };
  }

  const shared = (a: number[], b: number[]) => a.filter(id => b.includes(id));
  let comparison: WrappedMemories["comparison"] = null;
  if (comparisons.previous.totals.plays) {
    const selected = side(comparisons.selected, year, selectedEnd), previous = side(comparisons.previous, year - 1, previousEnd);
    comparison = {
      matched_days: partial, selected, previous, shared_tracks: shared(selected.top_tracks, previous.top_tracks),
      shared_artists: shared(selected.top_artists, previous.top_artists),
    };
  }
  const favoriteTracks = encounters(topTracks, trackFirst, trackIDs);
  const favoriteArtists = encounters(topArtists, artistFirst, artistIDs);
  const newTracks = encounters(ordered(annual.tracks), trackFirst, trackIDs, true);
  const newArtists = encounters(ordered(annual.artists), artistFirst, artistIDs, true);
  const catalog = <T extends Track | Artist | Album>(items: T[], ids: Set<number>): Record<number, WrappedChartEntity> =>
    Object.fromEntries(items.filter(item => ids.has(item.id)).map(item => [item.id, {
      name: "name" in item ? item.name : item.title, image: item.image.large,
    }]));
  const topEvergreens = favorites(evergreens), topRotation = favorites(inRotation);
  const topForgotten = favorites(forgotten), topRediscovered = favorites(rediscovered);
  return {
    lifetime_end_exclusive: new Date(throughMS).toISOString(), years: timeline, favorite_tracks: favoriteTracks, favorite_artists: favoriteArtists,
    first_recorded_tracks: newTracks, first_recorded_artists: newArtists,
    evergreens: topEvergreens, in_rotation: topRotation, forgotten: topForgotten, rediscovered: topRediscovered,
    comparison, artist_cards: artistCards, track_catalog: catalog(tracks, trackIDs), artist_catalog: catalog(artists, artistIDs),
    album_catalog: catalog(albums, albumIDs),
  };
}
