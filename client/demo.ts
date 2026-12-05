import { demoHallOfFame } from "./app/utils/hallOfFame";
import type { Plugin } from "vite";
import type { DailyLoop, DailyLoopPage, RepeatSession, RepeatSessionPage } from "./api/repeatSessions";
import type { Album, Artist, Track, ImageList } from "./api/api";
import type { WrappedYear, WrappedRanking } from "./api/wrapped";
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
  const duration = (track: Track) => 150 + (track.id * 37) % 210;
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
  const repeatSessions: RepeatSession[] = Array.from({ length: 42 }, (_, index) => {
    const track = tracks[showcase.length + (29 + index * 17) % (tracks.length - showcase.length)];
    const playCount = [58, 32, 24, 19][index] ?? 3 + (index * 7) % 15;
    const start = now.getTime() - (493 - index) * day;
    const step = duration(track);
    for (let play = 0; play < playCount; play++) {
      history.push({ time: new Date(start + play * step * 1000).toISOString(), track });
    }
    const elapsed = (playCount - 1) * step;
    return {
      track, started_at: new Date(start).toISOString(), ended_at: new Date(start + elapsed * 1000).toISOString(),
      play_count: playCount, estimated_seconds: playCount * step, elapsed_seconds: elapsed,
    };
  });
  const repeatOverview = repeatSessions.reduce<RepeatSessionPage["overview"]>((overview, session) => {
    overview.session_count++;
    if (session.estimated_seconds !== null) {
      overview.estimated_seconds += session.estimated_seconds;
      overview.sessions_with_estimates++;
    }
    const longest = overview.longest_session;
    if (!longest || session.play_count > longest.play_count ||
      (session.play_count === longest.play_count && session.started_at > longest.started_at)) {
      overview.longest_session = session;
    }
    return overview;
  }, { session_count: 0, estimated_seconds: 0, sessions_with_estimates: 0, longest_session: null });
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
  history.sort((a, b) => b.time.localeCompare(a.time) || a.track.id - b.track.id);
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
  function wrapped(params: URLSearchParams): WrappedYear | null {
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
    const rows = history.filter(row => {
      const at = Date.parse(row.time);
      return at >= start.getTime() && at < end.getTime() && at <= now.getTime();
    });
    const byTime = rankBy === "time";
    const top = (kind: string): WrappedRanking[] => ranked(kind, rows, byTime).slice(0, 5).map(({ item }) => ({
      id: item.id, name: "name" in item ? item.name : item.title, image: item.image.large,
      plays: item.listen_count, estimated_seconds: item.time_listened,
    }));
    const dateFormat = new Intl.DateTimeFormat("sv-SE", { timeZone: timezone, dateStyle: "short" });
    return {
      schema_version: 1, dataset: "synthetic", history_coverage: "unknown", duration_basis: "catalog_duration_estimate",
      rank_by: byTime ? "time" : "plays",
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
      top_tracks: top("tracks"), top_artists: top("artists"), top_albums: top("albums"),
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
  function awardAt(plays: number, time = ""): Certification {
    const threshold = Math.floor(plays / 200) * 200;
    const tier = threshold % 1000 === 0 ? "diamond" : threshold % 400 === 0 ? "platinum" : "gold";
    return { tier, multiple: threshold / (tier === "diamond" ? 1000 : tier === "platinum" ? 400 : 200), plays: threshold, reached_at: time };
  }
  function trackCertifications(track: Track, metric: CertificationMetric): TrackCertifications {
    const listens = history.filter(listen => listen.track.id === track.id).sort((a, b) => a.time.localeCompare(b.time));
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
        ...target, reached_at: listens[Math.ceil(target.seconds / length) - 1].time,
      }));
      return {
        track_id: track.id, title: track.title, plays: listens.length, seconds,
        current: awards.at(-1) ?? null, next: ladder[awards.length], history: awards,
      };
    }
    const awards = listens.flatMap((listen, index) => (index + 1) % 200 === 0 ? [awardAt(index + 1, listen.time)] : []);
    return { track_id: track.id, title: track.title, plays: listens.length, current: awards.at(-1) ?? null, next: awardAt((Math.floor(listens.length / 200) + 1) * 200), history: awards };
  }
  function milestoneHistory(): MilestoneHistory {
    const plays = playMilestones.map(target => ({ target, reached_at: null as string | null }));
    const minutes = minuteMilestones.map(target => ({ target, reached_at: null as string | null }));
    let count = 0, seconds = 0, playIndex = 0, minuteIndex = 0;
    for (const listen of [...history].sort((a, b) => a.time.localeCompare(b.time) || a.track.id - b.track.id)) {
      count++;
      seconds += duration(listen.track);
      while (playIndex < plays.length && count >= plays[playIndex].target) plays[playIndex++].reached_at = listen.time;
      while (minuteIndex < minutes.length && seconds >= minutes[minuteIndex].target * 60) minutes[minuteIndex++].reached_at = listen.time;
    }
    return { plays: count, minutes: Math.floor(seconds / 60), play_milestones: plays, minute_milestones: minutes };
  }
  return {
    name: "koito-synthetic-history", apply: "serve",
    configureServer(server) {
      server.middlewares.use((req, res, next) => {
        const url = new URL(req.url ?? "/", "http://localhost");
        if (!url.pathname.startsWith("/apis/web/v1/")) return next();
        const send = (body: unknown, status = 200) => { res.statusCode = status; res.setHeader("Content-Type", "application/json"); res.setHeader("Cache-Control", "no-store"); res.end(JSON.stringify(body)); };
        if (req.method !== "GET") return send({ error: "Synthetic demo is read-only. Disable demo mode to edit local data." }, 403);
        const path = url.pathname.slice("/apis/web/v1/".length), p = url.searchParams;
        if (path === "wrapped") {
          const report = wrapped(p);
          return report ? send(report) : send({ error: "invalid calendar year or ranking metric" }, 400);
        }
        if (path === "daily-loops") {
          const minimum = 50;
          let format: Intl.DateTimeFormat;
          try {
            format = new Intl.DateTimeFormat("sv-SE", { dateStyle: "short", timeZone: p.get("tz") || "UTC" });
          } catch {
            format = new Intl.DateTimeFormat("sv-SE", { dateStyle: "short", timeZone: "UTC" });
          }
          const timezone = format.resolvedOptions().timeZone;
          const hourFormat = new Intl.DateTimeFormat("en-GB", { timeZone: timezone, hour: "2-digit", hourCycle: "h23" });
          const counts = new Map<string, DailyLoop>();
          for (const { track, time } of history) {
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
          const all = [...counts.values()].filter(loop => loop.play_count >= minimum)
            .sort((a, b) => b.play_count - a.play_count || b.date.localeCompare(a.date) || a.track.id - b.track.id);
          const overview = { total_loops: all.length, unique_songs: new Set(all.map(loop => loop.track.id)).size, record: all[0] ?? null };
          const query = p.get("q")?.trim().toLowerCase() || "";
          const from = p.get("from") || "", to = p.get("to") || "";
          const sort = p.get("sort") || "plays", order = p.get("order") || "desc";
          if (!["plays", "date"].includes(sort) || !["asc", "desc"].includes(order) || [...query].length > 200) {
            return send({ error: "invalid daily loop filters" }, 400);
          }
          if ([from, to].some(date => date && !/^\d{4}-\d{2}-\d{2}$/.test(date)) || (from && to && from > to)) {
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
          return send({ ...page(loops, params), minimum_plays: minimum, timezone, overview } satisfies DailyLoopPage);
        }
        if (path === "repeat-sessions") {
          const query = p.get("q")?.trim().toLowerCase() || "";
          const from = p.has("from") ? Number(p.get("from")) * 1000 : -Infinity;
          const to = p.has("to") ? Number(p.get("to")) * 1000 : Infinity;
          const sort = p.get("sort");
          const direction = p.get("order") === "asc" ? 1 : -1;
          const items = repeatSessions.filter(row => {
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
          return send({ ...page(items, params), minimum_plays: 3, overview: repeatOverview } satisfies RepeatSessionPage);
        }
        const rows = select(p);
        const metric = p.get("metric") === "time" ? "time" : "plays";
        if (path === "hall-of-fame") {
          const songs = tracks.flatMap(track => {
            const certificate = trackCertifications(track, metric);
            return certificate.current ? [{ track_id: track.id, title: track.title, artists: track.artists.map(a => ({ ...a, image: artists.find(artist => artist.id === a.id)!.image })), image: track.image, plays: certificate.plays, seconds: certificate.seconds, current: certificate.current }] : [];
          });
          return send(demoHallOfFame(songs, p));
        }
        if (path === "milestones") return send(milestoneHistory());
        const certification = path.match(/^(track|artist)\/([^/]+)\/certifications$/);
        if (certification) {
          const id = Number(certification[2]);
          if (!Number.isInteger(id) || id <= 0 || id > 2147483647) return send({ error: "invalid ID" }, 400);
          if (certification[1] === "track") {
            const track = tracks.find(track => track.id === id);
            return track ? send(trackCertifications(track, metric)) : send({ error: "item not found" }, 404);
          }
          if (!artists.some(artist => artist.id === id)) return send({ error: "item not found" }, 404);
          const certified = tracks.filter(track => track.artists.some(artist => artist.id === id)).map(track => trackCertifications(track, metric)).filter(track => track.current !== null);
          const counts = { gold: 0, platinum: 0, diamond: 0 };
          certified.forEach(track => { if (track.current) counts[track.current.tier]++; });
          return send({ counts, tracks: certified });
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
