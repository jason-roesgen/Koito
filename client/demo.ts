import { personalChartsDemo } from "./personalChartsDemo";
import { readDurationMode, type DurationMode } from "./api/analytics";
import { analyticsPeriods, analyticsSources, type AnalyticsSource } from "./api/analytics";
import { syntheticPortableRestore } from "./portableRestoreDemo";
import { buildDemoProfile } from "./musicalProfileDemo";
import { demoIdentity } from "./wrappedDemoIdentity";
import { wrappedDemoAudio } from "./wrappedDemoAudio";
import { buildWrappedDemoMemories } from "./wrappedDemoMemories";
import { wrappedDemoCharts } from "./wrappedDemoCharts";
import { demoAchievementPeriod, demoAchievements } from "./wrappedDemoAchievements";
import type { PersonalWrappedOptions } from "./api/wrappedPersonalArchive";
import { syntheticWrappedArchive } from "./wrappedDemoArchive";
import { spotifyDemoAccounts } from "./api/spotifyPreview";
import { demoSpotifyHistory, syntheticSpotifyPlans } from "./spotifyHistoryDemo";
import type { SpotifyPlanGroup, SpotifyPolicy } from "./api/spotifyPreview";
import { syntheticListeningSources } from "./listeningSourcesDemo";
import { demoHallOfFame } from "./app/utils/hallOfFame";
import type { Plugin } from "vite";
import type { DailyLoop, DailyLoopPage, RepeatSession, RepeatSessionPage } from "./api/repeatSessions";
import type { Album, Artist, Track, ImageList } from "./api/api";
import type { WrappedYear, WrappedRanking, WrappedAwards } from "./api/wrapped";
import type { WrappedAlbumScores } from "./api/albumScore";
import type { Certification, CertificationMetric, TrackCertifications, MilestoneHistory } from "./api/certifications";
import { minuteMilestones, playMilestones } from "./app/utils/milestones";

// In-memory fixtures used only by the explicitly enabled Vite development server.
export function demoDataPlugin(): Plugin {
  const now = new Date();
  const day = 86400000;
  const names = ["Neon Orchard", "Paper Satellites", "Juniper Coast", "Velvet Transit", "Lunar Arcade", "Amber Current", "Quiet Atlas", "Glass Meadow"];
  const titles = ["Afterglow", "Soft Signals", "Tidal Patterns", "Night Windows", "Parallel Skies", "Golden Static", "Slow Maps", "Morning Geometry"];
  const artwork = (i: number): ImageList => {
    const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="300" height="300"><rect width="300" height="300" fill="hsl(${i * 43},45%,23%)"/><circle cx="${80 + i * 12}" cy="120" r="85" fill="hsl(${i * 43 + 45},65%,65%)"/><path d="M0 230L300 120V300H0Z" fill="hsl(${i * 43 + 90},50%,40%)"/></svg>`;
    const url = `data:image/svg+xml,${encodeURIComponent(svg)}`;
    return { xs: url, small: url, medium: url, large: url, xl: url };
  };
  const base = { listen_count: 0, time_listened: 0, first_listen: 0, all_time_rank: 0, musicbrainz_id: "" };
  const artists: Artist[] = names.map((name, i) => ({ ...base, id: i + 1, name, image: artwork(i), aliases: [], is_primary: true }));
  const albums: Album[] = titles.map((title, i) => ({ ...base, id: i + 1, title, image: artwork(i), artists: [{ id: i + 1, name: names[i] }], is_various_artists: false }));
  const tracks: Track[] = albums.flatMap((album, i) => ["First Light", "Side Streets", "Drift", "Open Water", "Homeward", "Last Train"].map((name, j) => ({ ...base, id: i * 6 + j + 1, title: `${name} (${album.title})`, image: album.image, artists: album.artists, album_id: album.id })));
  tracks[30].artists = [...tracks[30].artists, { id: artists[2].id, name: artists[2].name }];
  const duration = (track: Track) => track.id === 48 ? 0 : 150 + (track.id * 37) % 210;
  let history: { time: string; track: Track }[] = [];
  for (let d = 450; d >= 0; d--) {
    if (d > 7 && d % 13 === 0) continue;
    const date = new Date(now);
    date.setDate(date.getDate() - d);
    const count = 12 + (d * 17) % 57;
    for (let j = 0; j < count; j++) {
      const at = new Date(date);
      at.setHours(7 + Math.floor(j / count * 16), (j * 7) % 60, 0, 0);
      if (at > now) continue;
      history.push({ time: at.toISOString(), track: tracks[(d * 7 + j * j + j) % tracks.length] });
    }
  }
  // Certification examples: below Gold, Gold, Platinum, multi-Gold/Platinum,
  // Diamond, and the transition from Diamond to 3× Platinum.
  const showcase = [199, 200, 400, 600, 800, 1000, 1200, 2000];
  history = history.filter(listen => listen.track.id > showcase.length);
  showcase.forEach((plays, index) => {
    for (let play = 0; play < plays; play++) {
      const time = new Date(now.getTime() - 400 * day + Math.floor(play * 399 * day / plays));
      history.push({ time: time.toISOString(), track: tracks[index] });
    }
  });
  // Seed complete, separated runs before the regular fixture window.
  for (let index = 0; index < 42; index++) {
    const track = tracks[showcase.length + (29 + index * 17) % (tracks.length - showcase.length)];
    const playCount = [58, 32, 24, 19][index] ?? 3 + (index * 7) % 15;
    const start = now.getTime() - (493 - index) * day;
    const step = duration(track) || 180;
    for (let play = 0; play < playCount; play++) {
      history.push({ time: new Date(start + play * step * 1000).toISOString(), track });
    }
  }
  // Historical fixture days outside the normal demo window. Berlin sees
  // 20 + 30 plays on one day, a 49-play day, and 25 plays on either side of midnight.
  const seedDailyPlays = (track: Track, start: string, count: number) => {
    for (let play = 0; play < count; play++) {
      history.push({ track, time: new Date(Date.parse(start) + play * 60_000).toISOString() });
    }
  };
  seedDailyPlays(tracks[20], "2024-02-01T07:00:00Z", 20);
  seedDailyPlays(tracks[20], "2024-02-01T17:00:00Z", 30);
  seedDailyPlays(tracks[21], "2024-02-02T07:00:00Z", 49);
  seedDailyPlays(tracks[22], "2024-02-03T22:34:00Z", 25);
  seedDailyPlays(tracks[22], "2024-02-03T23:00:00Z", 25);
  seedDailyPlays(tracks[20], "2024-10-27T00:00:00Z", 27);
  seedDailyPlays(tracks[20], "2024-10-27T01:00:00Z", 29);
  // Enough qualifying days to try pagination, with varied peaks and repeated songs.
  for (let index = 0; index < 21; index++) {
    const track = tracks[20 + index % 10];
    const date = `2024-03-${String(index + 1).padStart(2, "0")}`;
    seedDailyPlays(track, `${date}T06:35:00Z`, 10 + index % 9);
    seedDailyPlays(track, `${date}T12:15:00Z`, 16 + index % 4);
    seedDailyPlays(track, `${date}T17:40:00Z`, 24 + index);
  }
  // Recent fixtures give annual recaps at least one Daily Loop and long repeat run.
  const recentLoop = new Date(now.getTime() - 3 * day);
  recentLoop.setUTCHours(1, 0, 0, 0);
  const recentTrack = tracks[29];
  for (let play = 0; play < 58; play++) {
    history.push({ track: recentTrack, time: new Date(recentLoop.getTime() + play * duration(recentTrack) * 1000).toISOString() });
  }
  // Give the recap distinct chart eras, including a late arrival with no earlier history.
  const recapYear = now.getUTCFullYear();
  const lateArrival = tracks[42];
  const forgotten = tracks[35], returned = tracks[16];
  const debut = Date.UTC(recapYear, 6, 1);
  const comeback = Date.UTC(recapYear, 3, 1);
  history = history.filter(row => row.track.id !== lateArrival.id && row.track.id !== forgotten.id &&
    (row.track.artists[0].id !== lateArrival.artists[0].id || Date.parse(row.time) >= debut) &&
    (row.track.id !== returned.id || Date.parse(row.time) >= comeback));

  // Vintage rotations, long absences and recurring tracks for the Time Machine.
  for (let era = 0; era < 5; era++) {
    const year = recapYear - 5 + era;
    const favorite = [tracks[13], forgotten, returned, tracks[25], tracks[30]][era];
    for (let month = 0; month < 12; month++) {
      for (let index = 0; index < 65 + era * 11; index++) {
        const track = index % 7 === 0 ? tracks[24] : index % 5 === 0 ? tracks[30] : favorite;
        const time = new Date(Date.UTC(year, month, 1 + index % 25, 7 + index % 15, index * 13 % 60, era + 32));
        history.push({ track, time: time.toISOString() });
      }
    }
  }
  for (const [track, months, plays, skip, offset] of [
    [tracks[30], [0, 1, 2], 32, 1, 11],
    [tracks[16], [3, 4], 32, 1, 23],
    [tracks[24], [3, 4, 5, 6, 7, 8, 9], 18, 2, 37],
    [lateArrival, [6, 7, 8], 33, 2, 49],
  ] as const) {
    for (const month of months) {
      for (let date = 1; date <= 28; date += skip) {
        const first = Date.UTC(recapYear, month, date, 3, 8, offset);
        for (let play = 0; play < plays; play++) {
          const time = new Date(first + play * (26 + play % 3) * 60_000);
          if (time <= now) history.push({ track, time: time.toISOString() });
        }
      }
    }
  }
  for (let play = 0; play < 43; play++) {
    const time = new Date(Date.UTC(recapYear, 6, 11, 0, 2, 17) + play * duration(tracks[24]) * 1000);
    if (time <= now) history.push({ track: tracks[24], time: time.toISOString() });
  }
  // Distinct late-night and multi-day patterns, including a run across a month boundary.
  for (const [index, startDay, count] of [[11, 0, 6], [37, 3, 5], [29, 13, 4]] as const) {
    for (let d = 0; d < count; d++) {
      for (let play = 0; play < 5; play++) {
        const time = new Date(Date.UTC(recapYear, 8, 29 + startDay + d, 22, play * 9, 41 + startDay));
        if (time <= now) history.push({ track: tracks[index], time: time.toISOString() });
      }
    }
  }
  history.sort((a, b) => b.time.localeCompare(a.time) || a.track.id - b.track.id);
  const listensByTrack = new Map<number, string[]>();
  for (const row of [...history].reverse()) {
    const list = listensByTrack.get(row.track.id) ?? [];
    if (!listensByTrack.has(row.track.id)) listensByTrack.set(row.track.id, list);
    list.push(row.time);
  }
  const repeatSessions = wrappedRepeats(history);
  type Listen = typeof history[number];
  const matches = (l: Listen, p: URLSearchParams) =>
    (!Number(p.get("artist_id")) || l.track.artists[0].id === Number(p.get("artist_id"))) &&
    (!Number(p.get("album_id")) || l.track.album_id === Number(p.get("album_id"))) &&
    (!Number(p.get("track_id")) || l.track.id === Number(p.get("track_id")));
  function select(p: URLSearchParams) {
    let start = 0, end = now.getTime() + 1;
    const period = p.get("period");
    const days = { day: 1, week: 7, month: 30, year: 365 }[period ?? ""];
    if (days) start = now.getTime() - days * day;
    const year = Number(p.get("year")), month = Number(p.get("month"));
    if (year) {
      start = new Date(year, month ? month - 1 : 0, 1).getTime();
      end = new Date(year + (month ? 0 : 1), month || 0, 1).getTime();
    }
    const week = Number(p.get("week"));
    if (year && week) {
      const first = new Date(year, 0, 4);
      first.setDate(first.getDate() - (first.getDay() + 6) % 7 + (week - 1) * 7);
      start = first.getTime();
      const last = new Date(first); last.setDate(last.getDate() + 7);
      end = last.getTime();
    }
    if (Number(p.get("from"))) start = Number(p.get("from")) * 1000;
    // The API uses inclusive integer-second endpoints; select() uses an exclusive end.
    if (Number(p.get("to"))) end = (Number(p.get("to")) + 1) * 1000;
    return history.filter(l => matches(l, p) && Date.parse(l.time) >= start && Date.parse(l.time) < end);
  }
  const entityId = (l: Listen, kind: string) => kind === "artists" ? l.track.artists[0].id : kind === "albums" ? l.track.album_id : l.track.id;
  function ranked(kind: string, rows: Listen[], byTime = false) {
    const entities = kind === "artists" ? artists : kind === "albums" ? albums : tracks;
    return entities.map(entity => {
      const plays = rows.filter(l => entityId(l, kind) === entity.id);
      return { item: { ...entity, listen_count: plays.length, time_listened: plays.reduce((sum, l) => sum + duration(l.track), 0), first_listen: plays.length ? Date.parse(plays[plays.length - 1].time) / 1000 : 0 }, rank: 0 };
    }).filter(r => r.item.listen_count > 0).sort((a, b) => (byTime ? b.item.time_listened - a.item.time_listened : b.item.listen_count - a.item.listen_count) || a.item.id - b.item.id).map((r, i) => ({ ...r, rank: i + 1, item: { ...r.item, all_time_rank: i + 1 } }));
  }
  function dailyLoopCounts(rows: Listen[], timezone: string, format: Intl.DateTimeFormat, minimum = 50): DailyLoop[] {
    const hourFormat = new Intl.DateTimeFormat("en-GB", { timeZone: timezone, hour: "2-digit", hourCycle: "h23" });
    const counts = new Map<string, DailyLoop>();
    for (const { track, time } of rows) {
      const at = new Date(time);
      const date = format.format(at);
      const key = `${track.id}:${date}`;
      let loop = counts.get(key);
      if (!loop) {
        loop = { track, date, play_count: 0, first_play: time, last_play: time, hours: Array<number>(24).fill(0) };
        counts.set(key, loop);
      }
      loop.play_count++;
      loop.hours[Number(hourFormat.format(at))]++;
      // History is in descending timestamp order.
      loop.first_play = time;
    }
    return [...counts.values()].filter(loop => loop.play_count >= minimum)
      .sort((a, b) => b.play_count - a.play_count || b.date.localeCompare(a.date) || a.track.id - b.track.id);
  }
  function wrappedRepeats(rows: Listen[], minimum = 3): RepeatSession[] {
    const sessions: RepeatSession[] = [];
    let track: Track | undefined, started = 0, ended = 0, count = 0;
    const finish = () => {
      if (track && count >= minimum) {
        sessions.push({
          track, started_at: new Date(started).toISOString(), ended_at: new Date(ended).toISOString(),
          play_count: count, estimated_seconds: count * duration(track), elapsed_seconds: (ended - started) / 1000,
        });
      }
      count = 0;
    };
    for (let i = rows.length - 1; i >= 0; i--) {
      const row = rows[i];
      const at = Math.floor(Date.parse(row.time) / 1000) * 1000;
      if ([rows[i - 1], rows[i + 1]].some(neighbor => neighbor && Math.floor(Date.parse(neighbor.time) / 1000) * 1000 === at)) {
        finish();
        continue;
      }
      if (!count || track?.id !== row.track.id || at - ended > (duration(row.track) + 300) * 1000) {
        finish();
        track = row.track;
        started = at;
      }
      ended = at;
      count++;
    }
    finish();
    return sessions.sort((a, b) => b.play_count - a.play_count || b.started_at.localeCompare(a.started_at) || a.track.id - b.track.id);
  }
  function summarizeDemoRepeats(sessions: RepeatSession[]): RepeatSessionPage["overview"] {
    return {
      session_count: sessions.length, sessions_with_estimates: sessions.length,
      longest_session: sessions[0] ?? null,
      estimated_seconds: sessions.reduce((sum, session) => sum + (session.estimated_seconds ?? 0), 0),
    };
  }
  function wrappedAwards(metric: CertificationMetric, start: Date, end: Date, timezone: string, firstPlays: Map<number, number>, grouped = listensByTrack): WrappedAwards {
    const months = Array.from({ length: 12 }, (_, i) => ({ month: i + 1, gold: 0, platinum: 0, diamond: 0 }));
    const fastest: WrappedAwards["fastest"] = { gold: [], platinum: [], diamond: [] };
    let representative: WrappedAwards["representative"];
    const tiers = ["gold", "platinum", "diamond"] as const;
    const monthFormat = new Intl.DateTimeFormat("en", { timeZone: timezone, month: "numeric" });
    const snapshots = tracks.map(track => trackCertifications(track, metric, end.getTime(), grouped));
    for (const track of snapshots) {
      const first = firstPlays.get(track.track_id);
      if (first === undefined) continue;
      const seen = new Set<Certification["tier"]>();
      for (const award of track.history) {
        const at = Date.parse(award.reached_at);
        if (at >= start.getTime() && at < end.getTime()) {
          months[Number(monthFormat.format(at)) - 1][award.tier]++;
          const tier = tiers.indexOf(award.tier), bestTier = representative ? tiers.indexOf(representative.award.tier) : -1;
          if (!representative || tier > bestTier || (tier === bestTier && award.reached_at > representative.award.reached_at)) {
            representative = { track_id: track.track_id, title: track.title, award };
          }
          if (!seen.has(award.tier)) fastest[award.tier].push({
            track_id: track.track_id, title: track.title, elapsed_seconds: Math.floor(at / 1000) - Math.floor(first / 1000), award,
          });
        }
        seen.add(award.tier);
      }
    }
    for (const tier of ["gold", "platinum", "diamond"] as const) {
      fastest[tier] = fastest[tier].sort((a, b) => a.elapsed_seconds - b.elapsed_seconds || a.track_id - b.track_id).slice(0, 5);
    }
    return { months, fastest, representative, achievements: demoAchievements(snapshots, tracks, artists, start, timezone, metric).result };
  }
  function demoAlbumScores(rows: Listen[], onlyAlbum?: number): WrappedAlbumScores["top"] {
    const counts = new Map<number, number>();
    for (const { track } of rows) counts.set(track.id, (counts.get(track.id) ?? 0) + 1);
    // The last fictional album has no verified edition. The first two editions include unheard tracks.
    return albums.slice(0, -1).flatMap(album => {
      if (onlyAlbum !== undefined && album.id !== onlyAlbum) return [];
      const editionTracks = album.id <= 2 ? 8 : 6;
      const played = tracks.filter(track => track.album_id === album.id)
        .map(track => counts.get(track.id) ?? 0).filter(count => count > 0);
      if (!played.length) return [];
      const plays = played.reduce((sum, count) => sum + count, 0);
      const squares = played.reduce((sum, count) => sum + count * count, 0);
      const frequency = Math.min(1, plays / (3 * editionTracks));
      const coverage = played.length / editionTracks;
      const balance = Math.min(coverage, plays * plays / (squares * editionTracks));
      return [{ album_id: album.id, name: album.title, image: album.image.large, methodology: "album_score" as const,
        revision: 1, score: Math.round(10 * (35 * frequency + 40 * coverage + 25 * balance)) / 10,
        plays, edition_tracks: editionTracks, played_tracks: played.length, frequency, coverage, balance }];
    }).sort((a, b) => b.score - a.score || b.plays - a.plays || a.album_id - b.album_id);
  }

  function wrapped(params: URLSearchParams, personal?: PersonalWrappedOptions): WrappedYear | null {
    let timezone = params.get("tz") || "UTC";
    let yearFormat: Intl.DateTimeFormat;
    try {
      yearFormat = new Intl.DateTimeFormat("en", { timeZone: timezone, year: "numeric" });
    } catch {
      timezone = "UTC";
      yearFormat = new Intl.DateTimeFormat("en", { timeZone: timezone, year: "numeric" });
    }
    const now = new Date();
    const currentYear = Number(yearFormat.format(now));
    const year = Number(params.get("year") || currentYear);
    const rankBy = params.get("rank_by") || "plays";
    if (!Number.isInteger(year) || year < 1 || year > currentYear || !["plays", "time"].includes(rankBy)) return null;

    // Locate the first instant of the requested local year in the selected timezone.
    const yearBoundary = (target: number) => {
      const pivot = new Date(0);
      pivot.setUTCFullYear(target, 0, 1);
      let low = Math.floor(pivot.getTime() / 1000) - 2 * 86400;
      let high = low + 4 * 86400;
      while (low < high) {
        const mid = Math.floor((low + high) / 2);
        if (Number(yearFormat.format(new Date(mid * 1000))) >= target) high = mid;
        else low = mid + 1;
      }
      return new Date(low * 1000);
    };
    const start = yearBoundary(year), end = yearBoundary(year + 1);
    const observed = new Date(Math.floor(now.getTime() / 1000) * 1000);
    const cutoff = new Date(Math.min(end.getTime(), observed.getTime() + 1000));
    const sourceHistory = personal?.sources.length
      ? history.filter(row => personal.sources.includes(sourceByListen.get(row)!)) : history;
    const lookback = sourceHistory.filter(row => Date.parse(row.time) < cutoff.getTime());
    const rows = lookback.filter(row => {
      const at = Date.parse(row.time);
      return at >= start.getTime();
    });
    const byTime = rankBy === "time";
    const top = (kind: string): WrappedRanking[] => ranked(kind, rows, byTime).slice(0, 5).map(({ item }) => ({
      id: item.id, name: "name" in item ? item.name : item.title, image: item.image.large,
      plays: item.listen_count, estimated_seconds: item.time_listened,
    }));
    const dateFormat = new Intl.DateTimeFormat("sv-SE", { timeZone: timezone, dateStyle: "short" });
    const runs = wrappedRepeats(rows, 2);
    const sessions = runs.filter(row => row.play_count >= 3);
    const songDays = dailyLoopCounts(rows, timezone, dateFormat, 1);
    const loops = songDays.filter(row => row.play_count >= 50);
    const firstPlays = new Map<number, number>();
    const grouped = new Map<number, string[]>();
    for (const row of lookback) {
      firstPlays.set(row.track.id, Date.parse(row.time));
      const group = grouped.get(row.track.id) ?? [];
      group.push(row.time);
      grouped.set(row.track.id, group);
    }
    for (const group of grouped.values()) group.reverse();
    const mode = personal?.duration_mode ?? "estimated";
    const estimate = durationSummary(rows, mode);
    const rankedPersonal = (kind: "track" | "artist" | "album") => {
      const groups = new Map<number, Listen[]>();
      for (const row of rows) {
        const ids = kind === "track" ? [row.track.id] : kind === "album" ? [row.track.album_id] : row.track.artists.map(artist => artist.id);
        for (const id of new Set(ids)) {
          const group = groups.get(id) ?? [];
          group.push(row);
          groups.set(id, group);
        }
      }
      const catalog = kind === "track" ? tracks : kind === "album" ? albums : artists;
      return [...groups].map(([id, group]) => {
        const item = catalog.find(item => item.id === id)!;
        const evidence = durationSummary(group, mode);
        return { id, name: "name" in item ? item.name : item.title, image: item.image.large,
          plays: group.length, estimated_seconds: Number(evidence.estimated_ms ?? 0) / 1000, duration: evidence };
      }).filter(item => !byTime || item.duration.selected_ms !== null)
        .sort((a, b) => (byTime ? Number(BigInt(b.duration.selected_ms!) - BigInt(a.duration.selected_ms!)) : b.plays - a.plays) || a.id - b.id)
        .slice(0, 5);
    };
    const personalTracks = personal && rankedPersonal("track");
    const personalArtists = personal && rankedPersonal("artist");
    const { charts, bookends, monthsForTrack, topTracks, topArtists } = wrappedDemoCharts(
      rows, tracks, artists, year, now, dateFormat, byTime ? "time" : "plays", duration,
      personalTracks && personalArtists ? { tracks: personalTracks, artists: personalArtists } : undefined,
    );
    const songDetails: WrappedYear["song_details"] = {};
    for (const row of topTracks) {
      const track = tracks.find(track => track.id === row.id)!;
      const repeat = runs.filter(run => run.track.id === row.id)
        .sort((a, b) => b.play_count - a.play_count || a.started_at.localeCompare(b.started_at))[0];
      const biggest = songDays.filter(day => day.track.id === row.id)
        .sort((a, b) => b.play_count - a.play_count || a.date.localeCompare(b.date))[0];
      const awards = (metric: CertificationMetric) => {
        const events = trackCertifications(track, metric, cutoff.getTime(), grouped).history.filter(award => {
          const earned = Date.parse(award.reached_at);
          return earned >= start.getTime() && earned < end.getTime();
        });
        const tiers = ["gold", "platinum", "diamond"] as const;
        const highest = events.reduce<Certification | null>((best, event) =>
          !best || tiers.indexOf(event.tier) > tiers.indexOf(best.tier) ||
          (event.tier === best.tier && event.multiple > best.multiple) ? event : best, null);
        return { count: events.length, latest: events.at(-1) ?? null, highest };
      };
      songDetails[row.id] = {
        track_id: row.id, months: monthsForTrack(row.id),
        first_recorded_at: new Date(firstPlays.get(row.id)!).toISOString(),
        longest_repeat: repeat ? { plays: repeat.play_count, started_at: repeat.started_at } : null,
        biggest_day: biggest ? { plays: biggest.play_count, date: biggest.date } : null,
        awards: { plays: awards("plays"), time: awards("time") },
      };
    }
    const memories = buildWrappedDemoMemories({
      rows: lookback, tracks, artists, albums, year, start, end, asOf: now, localDates: dateFormat,
      rankBy: byTime ? "time" : "plays", duration, topTracks, topArtists,
    });
    const albumScores = demoAlbumScores(rows);
    return {
      schema_version: 1, dataset: "synthetic", history_coverage: "unknown", duration_basis: "catalog_duration_estimate",
      rank_by: byTime ? "time" : "plays",
      ...(personal && {
        sources: personal.sources, duration: estimate, generation: {
          scope: "personal" as const, cutoff_exclusive: cutoff.toISOString(), duration_mode: mode,
          chapter_time_basis: "catalog_duration_estimate", methodologies: { wrapped_annual: 1, listening_duration: 1 },
        },
      }),
      period: { year, current_year: currentYear, timezone, start: start.toISOString(), end_exclusive: end.toISOString(), as_of: now.toISOString(),
        calendar_year_complete: now >= end },
      totals: {
        plays: rows.length, plays_with_known_duration: rows.length,
        estimated_seconds: rows.reduce((sum, row) => sum + duration(row.track), 0),
        active_days: new Set(rows.map(row => dateFormat.format(new Date(row.time)))).size,
        unique_tracks: new Set(rows.map(row => row.track.id)).size,
        unique_artists: new Set(rows.flatMap(row => row.track.artists.map(artist => artist.id))).size,
        unique_albums: new Set(rows.map(row => row.track.album_id)).size,
      },
      top_tracks: topTracks, top_artists: topArtists, top_albums: personal ? rankedPersonal("album") : top("albums"),
      album_scores: albumScores.length ? { eligible_albums: albumScores.length, top: albumScores.slice(0, 5) } : undefined,
      historical_charts: charts, bookends, song_details: songDetails,
      memories,
      musical_profile: buildDemoProfile(rows,new URLSearchParams({range:"year",year:String(year),tz:timezone,rank_by:rankBy}),duration,now) ?? undefined,
      musical_identity: demoIdentity(rows, lookback, tracks, artists, duration, year, now, dateFormat, byTime ? "time" : "plays", sessions, memories),
      listening_evolution: {
        repeat_minimum_plays: 3, daily_minimum_plays: 50,
        repeat_overview: summarizeDemoRepeats(sessions),
        daily_overview: { total_loops: loops.length, unique_songs: new Set(loops.map(loop => loop.track.id)).size, record: loops[0] ?? null },
        top_repeat_sessions: sessions.slice(0, 5), top_daily_loops: loops.slice(0, 5),
      },
      certifications: {
        plays: wrappedAwards("plays", start, cutoff, timezone, firstPlays, grouped),
        time: wrappedAwards("time", start, cutoff, timezone, firstPlays, grouped),
      },
    };
  }
  function page<T>(items: T[], p: URLSearchParams) {
    const limit = Math.max(1, Math.min(100, Number(p.get("limit")) || 20));
    const currentPage = Math.max(1, Number(p.get("page")) || 1);
    const index = currentPage - 1;
    return { items: items.slice(index * limit, (index + 1) * limit), total_record_count: items.length, has_next_page: (index + 1) * limit < items.length, current_page: currentPage, items_per_page: limit };
  }
  const dateKey = (time: string | Date) => new Date(time).toLocaleDateString("en-CA");
  function stats(rows: Listen[]) {
    const dates = new Set(rows.map(l => dateKey(l.time)));
    let longest = 0, streak = 0;
    for (let d = 450; d >= 0; d--) {
      const at = new Date(now); at.setDate(at.getDate() - d);
      streak = dates.has(dateKey(at)) ? streak + 1 : 0;
      longest = Math.max(longest, streak);
    }
    const a = ranked("artists", rows).length, b = ranked("albums", rows).length, t = ranked("tracks", rows).length;
    return { listen_count: rows.length, track_count: t, album_count: b, artist_count: a, minutes_listened: Math.floor(rows.reduce((sum, l) => sum + duration(l.track), 0) / 60), days_active: dates.size, avg_daily_plays: rows.length / (dates.size || 1), tracks_per_artist: t / (a || 1), albums_per_artist: b / (a || 1), longest_streak: longest };
  }
  // Partition the existing history so combined scopes count each event once.
  const sourceByListen = new Map(history.map((listen, index) => {
    const group = (listen.track.id + index % 5) % 12;
    const source: AnalyticsSource = group < 7 ? "navidrome" : group < 11 ? "spotify" : "unknown";
    return [listen, source] as const;
  }));
  const eventByListen = new Map(history.map((listen, index) => [listen, String(history.length - index)]));
  function durationSummary(rows: Listen[], mode: DurationMode) {
    let estimated = 0, measured = 0, fallback = 0, measuredEvents = 0, estimatedEvents = 0, fallbackEvents = 0;
    for (const listen of rows) {
      const estimate = duration(listen.track) * 1000;
      const pattern = Number(eventByListen.get(listen)) % 5;
      const playback = sourceByListen.get(listen) === "spotify"
        ? [0, duration(listen.track) * 500 + 375, duration(listen.track) * 1000 + 34_120,
           Math.max(0, duration(listen.track) * 1000 - 750), duration(listen.track) * 1250 + 41][pattern]
        : null;
      estimated += estimate;
      if (estimate > 0) estimatedEvents++;
      if (playback !== null) {
        measuredEvents++;
        measured += playback;
      } else if (estimate > 0) {
        fallbackEvents++;
        fallback += estimate;
      }
    }
    const totals = {
      estimated: estimatedEvents ? String(estimated) : null,
      measured: measuredEvents ? String(measured) : null,
      hybrid: measuredEvents || fallbackEvents ? String(measured + fallback) : null,
    };
    return {
        mode: mode, events: rows.length, measured_events: measuredEvents,
        unmeasured_events: rows.length - measuredEvents, estimated_events: estimatedEvents, fallback_events: fallbackEvents,
        measured_coverage_percent: rows.length ? 100 * measuredEvents / rows.length : null,
        measured_ms: totals.measured, estimated_ms: totals.estimated, fallback_ms: fallbackEvents ? String(fallback) : null,
        hybrid_ms: totals.hybrid, selected_ms: totals[mode],
    };
  }
  function validCivilDate(value: string) {
    const parsed = Date.parse(value);
    return /^\d{4}-\d{2}-\d{2}$/.test(value) && !value.startsWith("0000") &&
      Number.isFinite(parsed) && new Date(parsed).toISOString().slice(0, 10) === value;
  }
  function demoCivilStart(at: number, dateFor: (at: number) => number) {
    let low = Math.floor((at - 2 * day) / 1000), high = Math.floor((at + 2 * day) / 1000);
    while (low < high) {
      const mid = Math.floor((low + high) / 2);
      if (dateFor(mid * 1000) < at) low = mid + 1;
      else high = mid;
    }
    return low;
  }
  function analyticsReport(report: string, p: URLSearchParams, cookie: string | undefined) {
    const sources = [...new Set(p.getAll("source"))].sort();
    const allowed = new Set(["source", "period", "from", "to", "tz", "year", "month", "week"]);
    const ytd = report === "trends" && p.get("period") === "ytd";
    const step = p.get("step") ?? "month";
    if (report === "trends") {
      allowed.add("step");
      if (!["day", "week", "month", "year"].includes(step)) return null;
    }
    if (["overview", "hourly", "rankings", "entity", "trends"].includes(report)) allowed.add("duration_mode");
    const mode = readDurationMode(p.get("duration_mode"));
    if (p.has("duration_mode") && !mode) return null;
    const kind = p.get("kind");
    const metric = p.get("rank_by") ?? "plays";
    const kinds = ["tracks", "albums", "artists"] as const;
    const rankingPage = Number(p.get("page") ?? "1"), rankingLimit = Number(p.get("limit") ?? "10");
    if (report === "rankings") {
      for (const key of ["kind", "rank_by", "page", "limit"]) allowed.add(key);
      if ((kind !== null && kind !== "tracks,albums" && !kinds.some(k => k === kind)) || !["plays", "time"].includes(metric) ||
          !Number.isInteger(rankingPage) || rankingPage < 1 || rankingPage > 2147483647 ||
          !Number.isInteger(rankingLimit) || rankingLimit < 1 || rankingLimit > 100) return null;
    }
    const entityFields = ["track_id", "album_id", "artist_id"];
    const entityField = entityFields.find(key => p.has(key));
    if (["entity", "activity", "rankings"].includes(report)) {
      for (const key of entityFields) allowed.add(key);
      if ((report === "entity" && !entityField) || entityFields.filter(key => p.has(key)).length > 1 ||
          (entityField && (!/^\+?\d+$/.test(p.get(entityField)!) ||
            Number(p.get(entityField)) < 1 || Number(p.get(entityField)) > 2147483647))) return null;
    }
    const historyFields = [...entityFields, "page", "limit"];
    if (report === "history") {
      for (const key of historyFields) {
        allowed.add(key);
        if (p.has(key) && (!/^\d+$/.test(p.get(key)!) || Number(p.get(key)) < 1 || Number(p.get(key)) > 2147483647)) return null;
      }
      allowed.add("order");
      if (Number(p.get("limit")) > 500 || (p.has("order") && !["asc", "desc"].includes(p.get("order")!))) return null;
    }
    if (p.getAll("source").length > 8 || sources.some(source => !analyticsSources.some(id => id === source)) ||
        [...p.keys()].some(key => !allowed.has(key) || (key !== "source" && p.getAll(key).length !== 1)) ||
        (p.has("period") && !ytd && !analyticsPeriods.some(period => period === p.get("period")))) return null;

    let start = new Date(now), end = now.getTime();
    if (p.has("from") || p.has("to")) {
      const from = p.get("from"), to = p.get("to");
      if (!from || !to || !/^[+-]?\d+$/.test(from) || !/^[+-]?\d+$/.test(to) ||
          Number(from) > Number(to) || Number(from) < -62135596800 || Number(to) > 253402300799 ||
          p.has("period")) return null;
      start = new Date(Number(from) * 1000);
      end = Number(to) * 1000 + 999;
    } else {
      switch (p.get("period")) {
        case "day": start.setDate(start.getDate() - 1); break;
        case "week": start.setDate(start.getDate() - 7); break;
        case "month": start.setMonth(start.getMonth() - 1); break;
        case "year": start.setFullYear(start.getFullYear() - 1); break;
        default: start = new Date(-62135596800000);
      }
    }
    let format: Intl.DateTimeFormat;
    try {
      format = new Intl.DateTimeFormat("sv-SE", { timeZone: p.get("tz") ?? /(?:^|;\s*)tz=([^;]+)/.exec(cookie ?? "")?.[1] ?? "UTC", dateStyle: "short" });
    } catch {
      format = new Intl.DateTimeFormat("sv-SE", { timeZone: "UTC", dateStyle: "short" });
    }
    const dateFor = (at: string | number) => Date.parse(format.format(new Date(at)));
    const year = Number(p.get("year")), month = Number(p.get("month")), week = Number(p.get("week"));
    const calendar = p.has("year") || p.has("month") || p.has("week");
    if (calendar && (!Number.isInteger(year) || year < 1 || year > 9998 ||
        [month, week].some(v => !Number.isInteger(v) || v < 0) || month > 12 || week > 53 ||
        (p.has("month") && !month) || (p.has("week") && !week) || (month && week) ||
        p.has("period") || p.has("from") || p.has("to"))) return null;
    let firstCivil = -Infinity, lastCivil = dateFor(end);
    if (calendar) {
      const first = new Date(0);
      first.setUTCFullYear(year, month ? month - 1 : 0, week ? 4 : 1);
      if (week) {
        first.setUTCDate(first.getUTCDate() - (first.getUTCDay() + 6) % 7 + (week - 1) * 7);
        const lastISODate = new Date(0);
        lastISODate.setUTCFullYear(year, 11, 28);
        lastISODate.setUTCDate(lastISODate.getUTCDate() - (lastISODate.getUTCDay() + 6) % 7);
        if (first > lastISODate) return null;
      }
      const next = new Date(first);
      if (week) next.setUTCDate(next.getUTCDate() + 7);
      else if (month) next.setUTCMonth(next.getUTCMonth() + 1);
      else next.setUTCFullYear(year + 1);
      firstCivil = first.getTime();
      lastCivil = next.getTime() - day;
    }
    const civilStart = (at: number) => demoCivilStart(at, dateFor);
    if (ytd) {
      const first = new Date(lastCivil);
      first.setUTCMonth(0, 1);
      start = new Date(civilStart(first.getTime()) * 1000);
    }
    const entityId = Number(entityField && p.get(entityField));
    const rows = history.filter(l => {
      if (entityField === "track_id" && l.track.id !== entityId) return false;
      if (entityField === "album_id" && l.track.album_id !== entityId) return false;
      if (entityField === "artist_id" && !l.track.artists.some(a => a.id === entityId)) return false;
      if (sources.length && !sources.includes(sourceByListen.get(l)!)) return false;
      if (calendar) {
        const date = dateFor(l.time);
        return date >= firstCivil && date <= lastCivil;
      }
      const time = Math.floor(Date.parse(l.time) / 1000) * 1000;
      return time >= Math.floor(start.getTime() / 1000) * 1000 && time <= end;
    });
    if (report === "trends") {
      const from = calendar ? civilStart(firstCivil) : Math.floor(start.getTime() / 1000);
      const to = calendar ? civilStart(lastCivil + day) - 1 : Math.floor(end / 1000);
      const lowerCivil = calendar ? firstCivil : dateFor(from * 1000);
      const groups = new Map<string, Listen[]>();
      for (const row of rows) {
        const date = new Date(dateFor(row.time));
        if (step === "week") date.setUTCDate(date.getUTCDate() - (date.getUTCDay() + 6) % 7);
        if (step === "month") date.setUTCDate(1);
        if (step === "year") date.setUTCMonth(0, 1);
        const key = date.toISOString().slice(0, 10);
        if (!groups.has(key)) groups.set(key, []);
        groups.get(key)!.push(row);
      }
      const entities = (input: Listen[]) => ({
        tracks: new Set(input.map(row => row.track.id)),
        albums: new Set(input.map(row => row.track.album_id)),
        artists: new Set(input.flatMap(row => row.track.artists.map(artist => artist.id))),
      });
      const current = entities(rows);
      const prior = entities(history.filter(row => (!sources.length || sources.includes(sourceByListen.get(row)!)) &&
        Math.floor(Date.parse(row.time) / 1000) < from));
      const countNew = (kind: typeof kinds[number]) => [...current[kind]].filter(id => !prior[kind].has(id)).length;
      return {
        sources, step, timezone: format.resolvedOptions().timeZone, from, to,
        from_date: new Date(lowerCivil).toISOString().slice(0, 10),
        to_date: new Date(lastCivil).toISOString().slice(0, 10),
        calendar_days: Math.max(1, (lastCivil - lowerCivil) / day + 1),
        duration: durationSummary(rows, mode ?? "estimated"),
        unique: { tracks: current.tracks.size, albums: current.albums.size, artists: current.artists.size },
        first_recorded: { tracks: countNew("tracks"), albums: countNew("albums"), artists: countNew("artists") },
        buckets: [...groups.keys()].sort().map(start => ({ start, duration: durationSummary(groups.get(start)!, mode ?? "estimated") })),
      };
    }
    if (report === "rankings") {
      const durationMode = mode ?? "estimated";
      const rankings = Object.fromEntries(kinds.filter(k => kind === null || kind === k || (kind === "tracks,albums" && k !== "artists")).map(k => {
        const entities = k === "tracks" ? tracks : k === "albums" ? albums : artists;
        const byId = new Map(entities.map(entity => [entity.id, entity] as const));
        const groups = new Map<number, Listen[]>();
        for (const listen of rows) {
          const ids = k === "tracks" ? [listen.track.id] : k === "albums" ? [listen.track.album_id] : listen.track.artists.map(artist => artist.id);
          for (const id of new Set(ids)) {
            if (!groups.has(id)) groups.set(id, []);
            groups.get(id)!.push(listen);
          }
        }
        const items = Array.from(groups, ([id, group]) => {
          const entity = byId.get(id)!;
          const d = durationSummary(group, durationMode);
          return { rank: 0, item: {
            ...entity, name: "name" in entity ? entity.name : "", title: "title" in entity ? entity.title : "",
            artists: "artists" in entity ? entity.artists : [], is_various_artists: "is_various_artists" in entity && entity.is_various_artists,
            listen_count: group.length, time_listened: Number(d.estimated_ms ?? 0) / 1000, duration: d,
          } };
        });
        const value = (entry: typeof items[number]) => metric === "plays" ? BigInt(entry.item.listen_count)
          : BigInt(entry.item.duration.selected_ms ?? "-1");
        items.sort((a, b) => value(a) === value(b) ? a.item.id - b.item.id : value(a) > value(b) ? -1 : 1);
        let rank = 0;
        for (let i = 0; i < items.length; i++) {
          if (i === 0 || value(items[i]) !== value(items[i - 1])) rank = i + 1;
          items[i].rank = rank;
        }
        const current = Math.min(rankingPage, Math.max(1, Math.ceil(items.length / rankingLimit)));
        const offset = (current - 1) * rankingLimit;
        return [k, { items: items.slice(offset, offset + rankingLimit), current_page: current,
          total_record_count: items.length, items_per_page: rankingLimit, has_next_page: offset + rankingLimit < items.length }];
      }));
      return { sources, rank_by: metric, duration_mode: durationMode, rankings,
        from: calendar ? civilStart(firstCivil) : Math.floor(start.getTime() / 1000),
        to: calendar ? civilStart(lastCivil + day) - 1 : Math.floor(end / 1000) };
    }
    if (report === "history") {
      const filtered = rows;
      if (p.get("order") === "asc") filtered.reverse();
      const limit = Number(p.get("limit")) || 100;
      const current = Math.min(Number(p.get("page")) || 1, Math.max(1, Math.ceil(filtered.length / limit)));
      const offset = (current - 1) * limit;
      return { sources, total_record_count: filtered.length, items_per_page: limit, current_page: current,
        has_next_page: offset + limit < filtered.length,
        items: filtered.slice(offset, offset + limit).map(l => ({ ...l, source: sourceByListen.get(l), event_id: eventByListen.get(l) })) };
    }
    if (report === "hourly") {
      const timezone = format.resolvedOptions().timeZone;
      const hourFormat = new Intl.DateTimeFormat("en-GB", { timeZone: timezone, hour: "2-digit", hourCycle: "h23" });
      const groups: Listen[][] = Array.from({ length: 24 }, () => []);
      for (const listen of rows) groups[Number(hourFormat.format(new Date(listen.time)))].push(listen);
      return {
        sources, timezone, hours: groups.map((group, hour) => ({
          hour, plays: group.length, duration: durationSummary(group, mode ?? "estimated"),
        })),
      };
    }
    const counts = new Map<number, number>();
    for (const listen of rows) {
      const date = dateFor(listen.time);
      counts.set(date, (counts.get(date) ?? 0) + 1);
    }
    if (report === "activity" || report === "entity") {
      let date = counts.has(lastCivil) ? lastCivil : lastCivil - day;
      let streak = 0;
      for (; counts.has(date); date -= day) streak++;
      const iso = (value: number) => new Date(value).toISOString().slice(0, 10);
      const activity = { sources, total: rows.length, end_date: iso(lastCivil), streak,
        activity: Array.from({ length: 252 }, (_, i) => {
          const at = lastCivil - (251 - i) * day;
          return { date: iso(at), listens: counts.get(at) ?? 0 };
        }) };
      if (report === "activity") return activity;
      const from = calendar ? civilStart(firstCivil) : Math.floor(start.getTime() / 1000);
      const to = calendar ? civilStart(lastCivil + day) - 1 : Math.floor(end / 1000);
      const first = rows.at(-1)?.time ?? null, last = rows[0]?.time ?? null;
      const firstSecond = first ? Math.floor(Date.parse(first) / 1000) : 0;
      const span = to - firstSecond + 1;
      const interest = first ? Array.from({ length: 16 }, (_, i) => ({
        bucket_start: new Date((firstSecond + Math.ceil(i * span / 16)) * 1000),
        bucket_end: new Date((firstSecond + Math.ceil((i + 1) * span / 16)) * 1000),
        listen_count: 0,
      })) : [];
      for (const row of rows) interest[Math.floor((Math.floor(Date.parse(row.time) / 1000) - firstSecond) * 16 / span)].listen_count++;
      return { sources, entity: { kind: entityField!.slice(0, -3), id: entityId },
        from, to, first_listen: first, last_listen: last,
        duration: durationSummary(rows, mode ?? "estimated"), activity, interest };
    }
    const days = new Set(counts.keys());

    let longest = 0;
    for (const date of days) {
      if (days.has(date - day)) continue;
      let count = 1;
      while (days.has(date + count * day)) count++;
      longest = Math.max(longest, count);
    }
    const uniqueTracks = new Set(rows.map(l => l.track.id)).size;
    const uniqueAlbums = new Set(rows.map(l => l.track.album_id)).size;
    const uniqueArtists = new Set(rows.flatMap(l => l.track.artists.map(artist => artist.id))).size;
    const playback = durationSummary(rows, mode ?? "estimated");
    return {
      sources, listen_count: rows.length, track_count: uniqueTracks, album_count: uniqueAlbums, artist_count: uniqueArtists,
      estimated_seconds: Number(playback.estimated_ms ?? 0) / 1000, minutes_listened: Math.floor(Number(playback.estimated_ms ?? 0) / 60_000),
      measured_events: playback.measured_events,
      duration: playback,
      days_active: days.size, longest_streak: longest, avg_daily_plays: days.size ? rows.length / days.size : 0,
      tracks_per_artist: uniqueArtists ? uniqueTracks / uniqueArtists : 0, albums_per_artist: uniqueArtists ? uniqueAlbums / uniqueArtists : 0,
    };
  }
  function awardAt(plays: number, time = ""): Certification {
    const threshold = Math.floor(plays / 200) * 200;
    const tier = threshold % 1000 === 0 ? "diamond" : threshold % 400 === 0 ? "platinum" : "gold";
    return { tier, multiple: threshold / (tier === "diamond" ? 1000 : tier === "platinum" ? 400 : 200), plays: threshold, reached_at: time };
  }
  function trackCertifications(track: Track, metric: CertificationMetric, end = Infinity, grouped = listensByTrack): TrackCertifications {
    const all = grouped.get(track.id) ?? [];
    const listens = end === Infinity ? all : all.filter(at => Date.parse(at) < end);
    if (metric === "time") {
      const length = duration(track);
      const seconds = listens.length * length;
      const diamondStep = 2500 * 60;
      const targets = ([["gold", 500], ["platinum", 1000]] as const)
        .map(([tier, minutes]) => ({ tier, multiple: 1, plays: 0, seconds: minutes * 60 }));
      const diamonds = Array.from({ length: Math.floor(seconds / diamondStep) + 1 }, (_, i) => ({
        tier: "diamond" as const, multiple: i + 1, plays: 0, seconds: (i + 1) * diamondStep,
      }));
      const ladder = [...targets, ...diamonds];
      const awards = ladder.filter(target => seconds >= target.seconds).map(target => ({
        ...target, reached_at: listens[Math.ceil(target.seconds / length) - 1],
      }));
      return {
        track_id: track.id, title: track.title, plays: listens.length, seconds,
        current: awards.at(-1) ?? null, next: ladder[awards.length], history: awards,
      };
    }
    const awards = listens.flatMap((at, index) => (index + 1) % 200 === 0 ? [awardAt(index + 1, at)] : []);
    return { track_id: track.id, title: track.title, plays: listens.length, current: awards.at(-1) ?? null, next: awardAt((Math.floor(listens.length / 200) + 1) * 200), history: awards };
  }
  function milestoneHistory(rows = history): MilestoneHistory {
    const plays = playMilestones.map(target => ({ target, reached_at: null as string | null }));
    const minutes = minuteMilestones.map(target => ({ target, reached_at: null as string | null }));
    let count = 0, seconds = 0, playIndex = 0, minuteIndex = 0;
    for (const listen of [...rows].sort((a, b) => a.time.localeCompare(b.time) || a.track.id - b.track.id)) {
      count++;
      seconds += duration(listen.track);
      while (playIndex < plays.length && count >= plays[playIndex].target) plays[playIndex++].reached_at = listen.time;
      while (minuteIndex < minutes.length && seconds >= minutes[minuteIndex].target * 60) minutes[minuteIndex++].reached_at = listen.time;
    }
    return { plays: count, minutes: Math.floor(seconds / 60), play_milestones: plays, minute_milestones: minutes };
  }
  const archiveDemo = syntheticWrappedArchive(wrapped, (report) => {
    const start = Date.parse(report.period.start);
    const cutoff = Date.parse(report.generation!.cutoff_exclusive);
    const rows = history.filter(row => Date.parse(row.time) >= start && Date.parse(row.time) < cutoff);
    return (["navidrome", "spotify", "unknown"] as const).flatMap(source => {
      if (report.sources?.length && !report.sources.includes(source)) return [];
      const sourceRows = rows.filter(row => sourceByListen.get(row) === source);
      return sourceRows.length ? [{ source, duration: durationSummary(sourceRows, report.generation!.duration_mode) }] : [];
    });
  });
  const chartsDemo = personalChartsDemo(now, history, albums, artists, duration);
  const sourcesDemo = syntheticListeningSources();
  const spotifyPlansDemo = syntheticSpotifyPlans();
  const portableRestoreDemo = syntheticPortableRestore();
  return {
    name: "koito-synthetic-history", apply: "serve",
    configureServer(server) {
      server.middlewares.use((req, res, next) => {
        const url = new URL(req.url ?? "/", "http://localhost");
        const send = (body: unknown, status = 200, headers?: Record<string, string>) => {
          res.statusCode = status;
          res.setHeader("Content-Type", "application/json");
          res.setHeader("Cache-Control", "no-store");
          for (const [name, value] of Object.entries(headers ?? {})) res.setHeader(name, value);
          res.end(JSON.stringify(body));
        };
        if (url.pathname === "/apis/spotify-history/accounts") {
          return req.method === "GET" ? send(spotifyDemoAccounts) : send({ error: "Synthetic demo is read-only." }, 403);
        }
        if (/^\/apis\/spotify-history\/plans(?:\/|$)/.test(url.pathname)) {
          if (req.headers["x-koito-spotify-preview"] !== "1") return send({ error: "Preview header required." }, 400);
          void (async () => {
            try {
              let data = "";
              if (req.method === "POST") {
                for await (const chunk of req) {
                  data += String(chunk);
                  if (data.length > 4096) return send({ error: "Invalid fictional review request." }, 400);
                }
              }
              const result = spotifyPlansDemo.route(url.pathname.slice("/apis/spotify-history/plans".length), req.method,
                data ? JSON.parse(data) : undefined);
              send(result.value, result.status);
            } catch {
              send({ error: "Invalid fictional review request." }, 400);
            }
          })();
          return;
        }
        if (url.pathname === "/apis/spotify-history/preview") {
          const account = spotifyDemoAccounts.find(item => item.id === url.searchParams.get("account"));
          const policy = url.searchParams.get("policy") as SpotifyPolicy;
          const minimum = Number(url.searchParams.get("minimum_ms") ?? 0);
          const groups: SpotifyPlanGroup[] = [];
          const report = demoSpotifyHistory(policy, minimum, url.searchParams.getAll("demo_file"), account?.id === spotifyDemoAccounts[0].id, groups);
          if (req.method !== "POST" || req.headers["x-koito-spotify-preview"] !== "1" || !report || !account) {
            return send({ error: "Select fictional history files and a valid policy." }, 400);
          }
          res.setHeader("Content-Type", "application/x-ndjson");
          res.setHeader("Cache-Control", "no-store");
          res.write(JSON.stringify({ progress: { analyzed: 0, eligible: report.eligible } }) + "\n");
          const pending = setTimeout(() => {
            report.plan_id = spotifyPlansDemo.create(account.id, policy, minimum, { ...report }, groups);
            res.end(JSON.stringify({ progress: { analyzed: report.eligible, eligible: report.eligible } }) + "\n" + JSON.stringify({ report }) + "\n");
          }, 850);
          res.on("close", () => clearTimeout(pending));
          return;
        }
        if (url.pathname.startsWith("/apis/portable-restore/")) {
          if (req.method === "POST" && url.pathname === "/apis/portable-restore/") req.resume();
          const result = portableRestoreDemo(url.pathname.slice("/apis/portable-restore".length), req.method,
            String(req.headers["x-koito-history-preview"] ?? ""));
          return send(result.body, result.status);
        }
        if (url.pathname.startsWith("/apis/portable-history/")) return send({ error: "Portable history preview and restore are unavailable in synthetic demo mode." }, 403);
        if (!url.pathname.startsWith("/apis/web/v1/")) return next();
        const path = url.pathname.slice("/apis/web/v1/".length), p = url.searchParams;
        if (/^wrapped\/(?:editions|personal-editions)(?:\/[^/]+){0,2}$/.test(path)) {
          void archiveDemo(path, p, req, send);
          return;
        }
        if (path === "listening-sources" || path.startsWith("listening-sources/")) {
          void sourcesDemo(path, p, req, send);
          return;
        }
        if (req.method !== "GET") return send({ error: "Synthetic demo is read-only. Disable demo mode to edit local data." }, 403);
        if (path === "charts" || path === "analytics/charts") {
          try {
            return send(chartsDemo(p, path === "analytics/charts"
              ? { source: row => sourceByListen.get(row), summarize: durationSummary } : undefined));
          } catch (error) {
            return send({ error: error instanceof Error ? error.message : "Invalid chart filters" }, 400);
          }
        }
        if (/^analytics\/(overview|activity|history|hourly|rankings|entity|trends)$/.test(path)) {
          const result = analyticsReport(path.split("/")[1], p, req.headers.cookie);
          res.setHeader("Cache-Control", "private, no-store");
          return result ? send(result) : send({ error: "invalid analytics filters" }, 400);
        }
        if (path === "wrapped/premiere") return send({ year: new Date().getFullYear(), server_time: new Date().toISOString(), locked: false, can_override: false });
        if (path === "wrapped/soundtrack") { res.statusCode = 204; return res.end(); }
        const soundtrackID = /^wrapped\/soundtrack\/([0-9]+)$/.exec(path);
        if (soundtrackID) {
          const track = tracks.find(track => track.id === Number(soundtrackID[1]));
          if (!track || track.id === 1) return send({ error: "No demo recording" }, 404);
          const wave = wrappedDemoAudio(track.id);
          res.setHeader("Content-Type", "audio/wav");
          res.setHeader("Content-Length", wave.length);
          res.setHeader("Cache-Control", "no-store");
          return res.end(wave);
        }
        if (path === "wrapped") {
          const report = wrapped(p);
          return report ? send(report) : send({ error: "invalid calendar year or ranking metric" }, 400);
        }
        const selectedSources = [...new Set(p.getAll("source"))].sort();
        const albumScoreID = /^(?:analytics\/)?album\/([0-9]+)\/score$/.exec(path);
        const profileRequest = path === "musical-profile" || path === "analytics/musical-profile";
        const milestoneRequest = path === "milestones" || path === "analytics/milestones";
        if (profileRequest || albumScoreID || milestoneRequest) {
          const personal = path.startsWith("analytics/");
          const fields = profileRequest ? ["range", "year", "month", "from", "to", "tz", "rank_by", "credit", "section", "category"] : [];
          if (personal && (p.getAll("source").length > 8 || selectedSources.some(source => !analyticsSources.some(id => id === source)) ||
            [...p.keys()].some(key => key !== "source" && (!fields.includes(key) || p.getAll(key).length !== 1)))) {
            return send({ error: "invalid analytics filters" }, 400);
          }
          const rows = personal && selectedSources.length ? history.filter(row => selectedSources.includes(sourceByListen.get(row)!)) : history;
          const scope = personal ? { sources: selectedSources } : {};
          if (milestoneRequest) return send({ ...milestoneHistory(rows), ...scope });
          if (profileRequest) {
            if (personal && p.get("tz")) {
              try { new Intl.DateTimeFormat(undefined, { timeZone: p.get("tz")! }); }
              catch { return send({ error: "invalid timezone" }, 400); }
            }
            const section = p.get("section");
            const report = (!section || ["genres", "moods", "decades", "tempo"].includes(section)) &&
              (p.get("category")?.length ?? 0) <= 1024 && buildDemoProfile(rows, p, duration, now);
            return report ? send({ ...report, ...scope }) : send({ error: "Invalid profile calendar or ranking filters." }, 400);
          }
          const id = Number(albumScoreID?.[1]);
          if (!albums.some(album => album.id === id)) return send({ error: "Album not found" }, 404);
          const score = demoAlbumScores(rows.filter(row => row.track.album_id === id), id)[0] ?? null;
          return send(personal ? { ...scope, score } : score);
        }
        const personalEvolution = path === "analytics/daily-loops" || path === "analytics/repeat-sessions";
        const evolutionFields = ["source", "from", "to", "page", "q", "order", "sort", "tz"];
        if (personalEvolution && (p.getAll("source").length > 8 || selectedSources.some(source => !analyticsSources.some(id => id === source)) ||
          [...p.keys()].some(key => !evolutionFields.includes(key) || (key !== "source" && p.getAll(key).length !== 1)))) {
          return send({ error: "invalid evolution filters" }, 400);
        }
        const evolutionRows = personalEvolution && selectedSources.length
          ? history.filter(row => selectedSources.includes(sourceByListen.get(row)!)) : history;
        const evolutionScope = personalEvolution ? { sources: selectedSources } : {};
        if (personalEvolution) res.setHeader("Cache-Control", "private, no-store");
        if (path === "daily-loops" || path === "analytics/daily-loops") {
          const minimum = 50;
          let format: Intl.DateTimeFormat;
          try {
            format = new Intl.DateTimeFormat("sv-SE", { dateStyle: "short", timeZone: p.get("tz") || "UTC" });
          } catch {
            format = new Intl.DateTimeFormat("sv-SE", { dateStyle: "short", timeZone: "UTC" });
          }
          const timezone = format.resolvedOptions().timeZone;
          const all = dailyLoopCounts(evolutionRows, timezone, format);
          const overview = { total_loops: all.length, unique_songs: new Set(all.map(loop => loop.track.id)).size, record: all[0] ?? null };
          const query = p.get("q")?.trim().toLowerCase() || "";
          const from = p.get("from") || "", to = p.get("to") || "";
          const sort = p.get("sort") || "plays", order = p.get("order") || "desc";
          if (!["plays", "date"].includes(sort) || !["asc", "desc"].includes(order) || [...query].length > 200) {
            return send({ error: "invalid daily loop filters" }, 400);
          }
          if ([from, to].some(date => date && !validCivilDate(date)) || (from && to && from > to)) {
            return send({ error: "invalid date range" }, 400);
          }
          const loops = all.filter(loop => (!from || loop.date >= from) && (!to || loop.date <= to) &&
            [loop.track.title, ...loop.track.artists.map(artist => artist.name)].some(name => name.toLowerCase().includes(query)));
          const direction = order === "asc" ? -1 : 1;
          loops.sort((a, b) => {
            const byDate = b.date.localeCompare(a.date), byPlays = b.play_count - a.play_count;
            return direction * (sort === "date" ? byDate : byPlays) || byDate || byPlays || a.track.id - b.track.id;
          });
          const requested = Number(p.get("page") || 1);
          if (!Number.isInteger(requested) || requested < 1 || requested > 1_000_000) return send({ error: "invalid page" }, 400);
          const params = new URLSearchParams({ limit: "20", page: String(Math.min(requested, Math.max(1, Math.ceil(loops.length / 20)))) });
          return send({ ...page(loops, params), minimum_plays: minimum, timezone, overview, ...evolutionScope } satisfies DailyLoopPage);
        }
        if (path === "repeat-sessions" || path === "analytics/repeat-sessions") {
          const query = p.get("q")?.trim().toLowerCase() || "";
          let from = p.has("from") ? Number(p.get("from")) * 1000 : -Infinity;
          let to = p.has("to") ? Number(p.get("to")) * 1000 : Infinity;
          if (personalEvolution) {
            let format: Intl.DateTimeFormat;
            try {
              format = new Intl.DateTimeFormat("sv-SE", { timeZone: p.get("tz") ?? "UTC", dateStyle: "short" });
            } catch { format = new Intl.DateTimeFormat("sv-SE", { timeZone: "UTC", dateStyle: "short" }); }
            const dateFor = (at: number) => Date.parse(format.format(new Date(at)));
            [from, to] = ["from", "to"].map((key, i) => {
              const value = p.get(key);
              if (!value) return i ? Infinity : -Infinity;
              if (!validCivilDate(value)) return NaN;
              return demoCivilStart(Date.parse(value) + i * day, dateFor) * 1000;
            });
            const first = p.get("from"), last = p.get("to");
            if (Number.isNaN(from) || Number.isNaN(to) || (first && last && first > last) || !["plays", "date", "time"].includes(p.get("sort") || "plays") ||
                !["asc", "desc"].includes(p.get("order") || "desc") || [...query].length > 200 ||
                !/^[1-9]\d{0,6}$/.test(p.get("page") || "1") || Number(p.get("page")) > 1_000_000) {
              return send({ error: "invalid repeat session filters" }, 400);
            }
          }
          const sort = p.get("sort");
          const direction = p.get("order") === "asc" ? 1 : -1;
          const sessions = personalEvolution ? wrappedRepeats(evolutionRows) : repeatSessions;
          const items = sessions.filter(row => {
            const start = Date.parse(row.started_at);
            return start >= from && start < to &&
              [row.track.title, ...row.track.artists.map(artist => artist.name)]
                .some(name => name.toLowerCase().includes(query));
          }).sort((a, b) => {
            const date = Date.parse(a.started_at) - Date.parse(b.started_at);
            const difference = sort === "date" ? date : sort === "time"
              ? (a.estimated_seconds ?? 0) - (b.estimated_seconds ?? 0) : a.play_count - b.play_count;
            return direction * difference || -date || a.track.id - b.track.id;
          });
          const params = new URLSearchParams(p);
          params.set("limit", "20");
          params.set("page", String(Math.min(Math.max(1, Math.ceil(items.length / 20)), Number(p.get("page")) || 1)));
          return send({ ...page(items, params), minimum_plays: 3, overview: summarizeDemoRepeats(sessions), ...evolutionScope } satisfies RepeatSessionPage);
        }
        const rows = select(p);
        const metric = p.get("metric") === "time" ? "time" : "plays";
        const scopedAwards = path === "analytics/hall-of-fame" || path === "analytics/hall-of-fame/history" ||
          path.startsWith("analytics/certifications/");
        const certification = scopedAwards
          ? path.match(/^analytics\/certifications\/(track|album|artist)\/([^/]+)$/)
          : path.match(/^(track|artist)\/([^/]+)\/certifications$/);
        const awardPath = scopedAwards ? path.slice("analytics/".length) : path;
        let awardGrouped = listensByTrack;
        const awardScope = scopedAwards ? { sources: selectedSources } : {};
        if (scopedAwards) {
          const allowed = certification ? ["metric"]
            : awardPath.endsWith("/history") ? ["metric", "month", "page", "tz"]
            : ["metric", "view", "q", "tier", "sort", "order", "page"];
          if (p.getAll("source").length > 8 || selectedSources.some(source => !analyticsSources.some(id => id === source)) ||
              [...p.keys()].some(key => key !== "source" && (!allowed.includes(key) || p.getAll(key).length !== 1)) ||
              !["", "plays", "time"].includes(p.get("metric") ?? "")) {
            return send({ error: "Invalid certification filters" }, 400);
          }
          res.setHeader("Cache-Control", "private, no-store");
          if (selectedSources.length) {
            awardGrouped = new Map<number, string[]>();
            for (const listen of history) {
              if (!selectedSources.includes(sourceByListen.get(listen)!)) continue;
              const bucket = awardGrouped.get(listen.track.id) ?? [];
              bucket.push(listen.time);
              awardGrouped.set(listen.track.id, bucket);
            }
            for (const listens of awardGrouped.values()) listens.sort();
          }
        }
        if (awardPath === "hall-of-fame/history") {
          const period = demoAchievementPeriod(p, new Date());
          if (!period) return send({ error: "Invalid certification history filters" }, 400);
          const { start, end, history: fields } = period;
          const snapshots = tracks.map(track => trackCertifications(track, fields.metric, end.getTime(), awardGrouped));
          const { result, events } = demoAchievements(snapshots, tracks, artists, start, fields.timezone, fields.metric);
          const offset = (fields.page - 1) * fields.items_per_page;
          return send({ ...result, ...fields, ...awardScope, timeline: events.slice(offset, offset + fields.items_per_page),
            has_next_page: events.length > offset + fields.items_per_page });
        }
        if (awardPath === "hall-of-fame") {
          if (scopedAwards && (!["", "songs", "artists"].includes(p.get("view") ?? "") ||
              !["", "gold", "platinum", "diamond"].includes(p.get("tier") ?? "") ||
              !["", "count", "name", "date"].includes(p.get("sort") ?? "") ||
              !["", "asc", "desc"].includes(p.get("order") ?? "") ||
              [...(p.get("q") ?? "").trim()].length > 200 ||
              (p.get("page") && (!/^\+?\d+$/.test(p.get("page")!) || Number(p.get("page")) < 1 || Number(p.get("page")) > 1_000_000)))) {
            return send({ error: "Invalid Hall of Fame filters" }, 400);
          }
          const songs = tracks.flatMap(track => {
            const certificate = trackCertifications(track, metric, Infinity, awardGrouped);
            return certificate.current ? [{ track_id: track.id, title: track.title, artists: track.artists.map(a => ({ ...a, image: artists.find(artist => artist.id === a.id)!.image })), image: track.image, plays: certificate.plays, seconds: certificate.seconds, current: certificate.current }] : [];
          });
          return send({ ...demoHallOfFame(songs, p), ...awardScope });
        }
        if (certification) {
          const id = Number(certification[2]);
          if (!/^\+?\d+$/.test(certification[2]) || !Number.isInteger(id) || id <= 0 || id > 2147483647) return send({ error: "invalid ID" }, 400);
          if (certification[1] === "track") {
            const track = tracks.find(track => track.id === id);
            return track ? send({ ...trackCertifications(track, metric, Infinity, awardGrouped), ...awardScope }) : send({ error: "item not found" }, 404);
          }
          const isAlbum = certification[1] === "album";
          if (!(isAlbum ? albums : artists).some(item => item.id === id)) return send({ error: "item not found" }, 404);
          const certified = tracks.filter(track => isAlbum ? track.album_id === id : track.artists.some(artist => artist.id === id))
            .map(track => trackCertifications(track, metric, Infinity, awardGrouped)).filter(track => track.current !== null);
          const counts = { gold: 0, platinum: 0, diamond: 0 };
          certified.forEach(track => { if (track.current) counts[track.current.tier]++; });
          return send({ counts, tracks: certified, ...awardScope });
        }
        if (path === "health") return send({ demo: true });
        if (path === "config") return send({ default_theme: "yuu" });
        if (path === "user") return send({ error: "Read-only demo" }, 401);
        if (path === "first-activity") return send({ time: history[history.length - 1].time });
        if (path === "now-playing") return send({ currently_playing: false });
        if (path === "listens") return send(page(rows, p));
        if (path === "stats") return send(stats(rows));
        if (path.startsWith("top/")) return send(page(ranked(path.slice(4), rows, p.get("rank_by") === "time"), p));
        if (path === "listening-by-hour") {
          if (!["day", "week", "month", "year", "all_time"].includes(p.get("period") ?? "")) {
            return send({ error: "period must be day, week, month, year, or all_time" }, 400);
          }
          let timezone = p.get("tz") || "UTC";
          let formatter: Intl.DateTimeFormat;
          try {
            formatter = new Intl.DateTimeFormat("en-GB", { timeZone: timezone, hour: "2-digit", hourCycle: "h23" });
          } catch {
            timezone = "UTC";
            formatter = new Intl.DateTimeFormat("en-GB", { timeZone: timezone, hour: "2-digit", hourCycle: "h23" });
          }
          const hours = Array.from({ length: 24 }, (_, hour) => ({ hour, plays: 0, seconds: 0 }));
          for (const listen of rows) {
            const hour = Number(formatter.format(new Date(listen.time)));
            hours[hour].plays++;
            hours[hour].seconds += duration(listen.track);
          }
          return send({ timezone, hours });
        }
        if (path === "listen-activity") {
          const counts = new Map<string, number>();
          rows.forEach(l => counts.set(dateKey(l.time), (counts.get(dateKey(l.time)) ?? 0) + 1));
          const activity = Array.from({ length: Math.min(451, Number(p.get("range")) || 252) }, (_, i) => {
            const at = new Date(now); at.setHours(0, 0, 0, 0); at.setDate(at.getDate() - i);
            return { start_time: at.toISOString(), listens: counts.get(dateKey(at)) ?? 0 };
          }).reverse();
          let streak = 0;
          for (const item of [...activity].reverse()) { if (!item.listens) break; streak++; }
          return send({ activity, streak });
        }
        const detail = path.match(/^(artist|album|track)\/(\d+)(?:\/(interest|artists|aliases))?$/);
        if (detail) {
          const [, kind, id, suffix] = detail;
          const filtered = history.filter(l => entityId(l, `${kind}s`) === Number(id));
          const item = ranked(`${kind}s`, history).find(r => r.item.id === Number(id))?.item;
          if (!item) return send({ error: "Demo item not found" }, 404);
          if (suffix === "aliases") return send([]);
          if (suffix === "artists") return send(artists.filter(a => filtered.some(l => l.track.artists[0].id === a.id)));
          if (suffix === "interest") {
            const count = Math.max(1, Math.min(100, Number(p.get("buckets")) || 16));
            return send(Array.from({ length: count }, (_, i) => {
              const start = now.getTime() - 451 * day + i * 451 * day / count, end = start + 451 * day / count;
              return { bucket_start: new Date(start), bucket_end: new Date(end), listen_count: filtered.filter(l => Date.parse(l.time) >= start && Date.parse(l.time) < end).length };
            }));
          }
          return send(item);
        }
        if (path === "search") {
          const q = (p.get("q") ?? "").toLowerCase();
          return send(Object.fromEntries(["artists", "albums", "tracks"].map(kind => [kind, ranked(kind, history).map(r => r.item).filter(item => ("name" in item ? item.name : item.title).toLowerCase().includes(q))])));
        }
        if (path === "summary") {
          const s = stats(rows);
          const prior = history.filter(l => rows.length && l.time < rows[rows.length - 1].time);
          const discovered = (kind: string) => ranked(kind, rows).filter(r => !prior.some(l => entityId(l, kind) === r.item.id)).length;
          return send({ title: "Synthetic listening rewind", top_artists: ranked("artists", rows, p.get("rank_by") === "time").slice(0, 5), top_albums: ranked("albums", rows, p.get("rank_by") === "time").slice(0, 5), top_tracks: ranked("tracks", rows, p.get("rank_by") === "time").slice(0, 5), minutes_listened: s.minutes_listened, avg_minutes_listened_per_day: s.minutes_listened / (s.days_active || 1), plays: rows.length, avg_plays_per_day: s.avg_daily_plays, unique_tracks: s.track_count, unique_albums: s.album_count, unique_artists: s.artist_count, new_tracks: discovered("tracks"), new_albums: discovered("albums"), new_artists: discovered("artists") });
        }
        return send({ error: "This endpoint is unavailable in synthetic demo mode." }, 404);
      });
    },
  };
}
