import { tierTotal, type AchievementEvent, type AchievementHistory, type AchievementProgress, type AchievementSummary, type AchievementUpgrade, type TierTotals } from "./api/achievements";
import type { Artist, Track } from "./api/api";
import type { Certification, CertificationMetric, TrackCertifications } from "./api/certifications";

export const demoMonthFormatter = (timezone: string) => new Intl.DateTimeFormat("sv-SE", { timeZone: timezone, year: "numeric", month: "2-digit" });
const totals = (): TierTotals => ({ gold: 0, platinum: 0, diamond: 0 });
const calendarKey = (format: Intl.DateTimeFormat, time: string | number) => format.format(new Date(time));
const threshold = (award: Pick<Certification, "plays" | "seconds">) => award.seconds ?? award.plays;

function timeOrder(a: AchievementEvent, b: AchievementEvent) {
  return a.award.reached_at.localeCompare(b.award.reached_at) || a.track_id - b.track_id || threshold(a.award) - threshold(b.award);
}

export function demoAchievements(snapshots: TrackCertifications[], tracks: Track[], artists: Artist[],
  start: Date, timezone: string, metric: CertificationMetric) {
  const result: AchievementSummary = {
    methodology: "certification_analytics", revision: 1,
    earned: totals(), held_at_start: totals(), upgrades: { platinum: [], diamond: [] },
    artists: [], upcoming: [], road_to_diamond: [], diamonds: [],
    months: Array.from({ length: 12 }, (_, i) => ({ month: i + 1, counts: totals(), events: [] })),
    track_catalog: {}, artist_catalog: {},
  };
  const format = demoMonthFormatter(timezone);
  const byArtist = new Map<number, AchievementSummary["artists"][number]>();
  const events: AchievementEvent[] = [];
  const diamond: AchievementProgress["target"] = { tier: "diamond", multiple: 1, plays: metric === "plays" ? 1000 : 0,
    seconds: metric === "time" ? 2500 * 60 : undefined };
  for (const snapshot of snapshots) {
    const first = new Map<Certification["tier"], Certification>();
    let held: Certification | undefined;
    let peakDiamond: AchievementEvent | undefined;
    let earned = 0;
    for (const award of snapshot.history) {
      const unseen = !first.has(award.tier);
      if (unseen) first.set(award.tier, award);
      const at = Date.parse(award.reached_at);
      if (at < start.getTime()) { held = award; continue; }
      earned++;
      result.earned[award.tier]++;
      const event = { track_id: snapshot.track_id, award };
      events.push(event);
      const month = result.months[Number(calendarKey(format, at).slice(-2)) - 1];
      month.counts[award.tier]++;
      month.events.push(event);
      if (!result.first || timeOrder(event, result.first) < 0) result.first = event;
      if (award.tier === "diamond" && (!peakDiamond || award.multiple > peakDiamond.award.multiple ||
        (award.multiple === peakDiamond.award.multiple && timeOrder(event, peakDiamond) < 0))) peakDiamond = event;
      if (!unseen || award.tier === "gold") continue;
      const from = first.get(award.tier === "platinum" ? "gold" : "platinum");
      if (from) result.upgrades[award.tier].push({ ...event, from, elapsed_seconds: Math.floor((at - Date.parse(from.reached_at)) / 1000) });
    }
    if (held) result.held_at_start[held.tier]++;
    if (peakDiamond) result.diamonds.push(peakDiamond);
    const track = tracks.find(track => track.id === snapshot.track_id);
    if (track && earned) {
      for (const id of new Set(track.artists.map(item => item.id))) {
        const artist = byArtist.get(id) ?? { artist_id: id, songs: 0, events: 0 };
        artist.songs++;
        artist.events += earned;
        byArtist.set(id, artist);
      }
    }
    const current = metric === "plays" ? snapshot.plays : snapshot.seconds ?? 0;
    for (const [target, list] of [[snapshot.next, result.upcoming], [diamond, result.road_to_diamond]] as const) {
      if (target && current > 0 && current < threshold(target)) {
        const { tier, multiple, plays, seconds } = target;
        list.push({ track_id: snapshot.track_id, current, target: { tier, multiple, plays, seconds }, ratio: current / threshold(target) });
      }
    }
  }
  let strongest = 0;
  for (const month of result.months) {
    if (tierTotal(month.counts) > strongest) {
      strongest = tierTotal(month.counts);
      result.gold_rush_month = month.month;
    }
    month.events = month.events.sort(timeOrder).slice(0, 3);
  }
  const compareUpgrade = (a: AchievementUpgrade, b: AchievementUpgrade) => a.elapsed_seconds - b.elapsed_seconds || a.track_id - b.track_id;
  result.upgrades.platinum = result.upgrades.platinum.sort(compareUpgrade).slice(0, 5);
  result.upgrades.diamond = result.upgrades.diamond.sort(compareUpgrade).slice(0, 5);
  const compareProgress = (a: AchievementProgress, b: AchievementProgress) => b.ratio - a.ratio || a.track_id - b.track_id;
  result.upcoming = result.upcoming.sort(compareProgress).slice(0, 5);
  result.road_to_diamond = result.road_to_diamond.sort(compareProgress).slice(0, 5);
  result.artists = [...byArtist.values()].sort((a, b) => b.songs - a.songs || b.events - a.events || a.artist_id - b.artist_id).slice(0, 5);
  result.diamonds = result.diamonds.sort((a, b) => b.award.multiple - a.award.multiple || timeOrder(a, b)).slice(0, 5);
  result.highest_diamond = result.diamonds[0];
  result.track_catalog = Object.fromEntries(tracks.map(track => [track.id, { name: track.title, image: track.image.large }]));
  result.artist_catalog = Object.fromEntries(artists.map(artist => [artist.id, { name: artist.name, image: artist.image.large }]));
  events.sort((a, b) => b.award.reached_at.localeCompare(a.award.reached_at) || timeOrder(a, b));
  return { result, events };
}

export function demoAchievementPeriod(params: URLSearchParams, now: Date) {
  const timezone = params.get("tz") || "UTC";
  let format: Intl.DateTimeFormat;
  try { format = demoMonthFormatter(timezone); } catch { return null; }
  const current = calendarKey(format, now.getTime());
  const month = params.get("month") ?? current;
  const metric = params.get("metric") ?? "plays";
  const page = Number(params.get("page") ?? 1);
  if (!/^\d{4}-(0[1-9]|1[0-2])$/.test(month) || month.startsWith("0000") || month > current ||
    (metric !== "plays" && metric !== "time") || !Number.isInteger(page) || page < 1 || page > 1000000) return null;
  const boundary = (pivot: Date) => {
    const key = pivot.toISOString().slice(0, 7);
    let low = pivot.getTime() / 1000 - 172800, high = low + 345600;
    while (low < high) {
      const mid = Math.floor((low + high) / 2);
      if (calendarKey(format, mid * 1000) >= key) high = mid;
      else low = mid + 1;
    }
    return new Date(low * 1000);
  };
  const pivot = new Date(`${month}-01T00:00:00Z`);
  const start = boundary(pivot);
  pivot.setUTCMonth(pivot.getUTCMonth() + 1);
  const end = new Date(Math.min(boundary(pivot).getTime(), Math.floor(now.getTime() / 1000) * 1000 + 1000));
  const history = {
    month, current_month: current, metric, timezone, page, end_exclusive: end.toISOString(), items_per_page: 20,
  } satisfies Partial<AchievementHistory>;
  return { start, end, history };
}
