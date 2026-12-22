import { formatListeningDuration } from "./formatListeningDuration";
import { wrappedDurationCoverage, wrappedDurationLabel, wrappedRankingMethod, wrappedWholeMinutes } from "./wrappedMetric";
import { measure, profileNumber, profileShare, type ProfileSection } from "api/musicalProfile";
import { profileChapterSelection, profileWorldKeys, type ProfileChapter } from "../components/wrapped/MusicalWorld";
import { identityMonth, identityPercent, identityValue, type IdentityPattern } from "../components/wrapped/Identity";
import { durationLabel, listeningMinutesLabel } from "../components/wrapped/Highlights";
import { certificationLabel, type CertificationMetric } from "api/certifications";
import type { WrappedRanking, WrappedYear } from "api/wrapped";
import { albumScoreLabel } from "api/albumScore";
import { achievementAmount, achievementCards, achievementDate, achievementDuration, achievementKey, achievementMonth, tierTotal, type AchievementSummary } from "api/achievements";
import type { WrappedArtistCard } from "api/wrappedMemories";
import type { SongStory } from "./wrappedStories";

export const exportSizes = { portrait: [1080, 1920], landscape: [1920, 1080], square: [1080, 1080] } as const;
export type ExportShape = keyof typeof exportSizes;
export type ExportChapter = { name: string; theme: string; title?: string };
export type ExportSelection = { profileSection?: ProfileSection; profileCategory?: string; identityPart?: number; identityPattern?: IdentityPattern; artistID?: number; back?: boolean; year?: number; metric?: CertificationMetric; tier?: "gold" | "platinum" | "diamond"; chartStart?: string; chartKind?: "tracks" | "artists"; chartFrequency?: "monthly" | "weekly"; memoryView?: "encounters" | "favorites"; memoryKind?: "track" | "artist"; memoryCategory?: "rediscovered" | "evergreens" | "in_rotation" | "forgotten"; achievementMonth?: number; achievementCard?: number; achievementTrack?: number };
type Line = { label: string; value: string; image?: string };
type MonthSeries = { label: string; values: number[] };
export type ExportScene = { theme: string; title: string; lead?: string; note?: string; artwork?: string; lines: Line[]; name: string; monthly?: MonthSeries[] };
const number = (value: number) => value.toLocaleString();
const plays = (value: number) => `${number(value)} plays`;
const duration = (value: number) => value > 0 ? durationLabel(value) : "Unavailable";

function rankingDuration(item: WrappedRanking, defaultLabel = "Estimated listening"): Line {
  return item.duration
    ? { label: wrappedDurationLabel(item.duration), value: `${formatListeningDuration(item.duration.selected_ms)} · ${wrappedDurationCoverage(item.duration)}` }
    : { label: defaultLabel, value: duration(item.estimated_seconds) };
}

export function awardTrack(report: WrappedYear, metric: CertificationMetric, tier?: "gold" | "platinum" | "diamond") {
  const best = report.certifications[metric].fastest;
  if (tier) {
    const award = best[tier][0];
    return award ? { id: award.track_id, name: award.title } : undefined;
  }
  const featured = report.certifications[metric].representative;
  if (featured) return { id: featured.track_id, name: featured.title };
  const award = best.diamond[0] ?? best.platinum[0] ?? best.gold[0];
  return award ? { id: award.track_id, name: award.title } : undefined;
}

function artistScene(report: WrappedYear, card: WrappedArtistCard, back: boolean): ExportScene {
  const artist = report.top_artists.find(item => item.id === card.artist_id)!;
  const zone = report.period.timezone;
  const date = (timestamp: string) => new Intl.DateTimeFormat(undefined, { dateStyle: "long", timeZone: zone }).format(new Date(timestamp));
  const counts = (metric: CertificationMetric) => {
    const { gold, platinum, diamond } = card.certified_songs[metric];
    return `${gold} Gold · ${platinum} Platinum · ${diamond} Diamond`;
  };
  const top = card.favorite_track;
  const palette = Object.values(card.certified_songs);
  const finish = palette.some(awards => awards.diamond) ? "diamond" : palette.some(awards => awards.platinum) ? "platinum"
    : palette.some(awards => awards.gold) ? "gold" : "matte";
  const cutoff = new Date(Date.parse(report.memories.lifetime_end_exclusive) - 1000).toISOString();
  const lines: Line[] = back ? [
    { label: "Lifetime plays", value: number(card.lifetime_plays) },
    { label: "Lifetime estimated listening", value: duration(card.lifetime_estimated_seconds) },
    { label: "First recorded play", value: card.first_recorded_at ? date(card.first_recorded_at) : "Unavailable" },
    { label: "Peak month / biggest year", value: `${card.peak_month?.period ?? "—"} / ${card.peak_year?.period ?? "—"}` },
    { label: "Lifetime favorite song", value: top ? report.memories.track_catalog[top.id]?.name ?? "Unknown" : "Unavailable" },
    { label: "Play-count awards", value: counts("plays") },
    { label: "Listening-time awards", value: counts("time") },
  ] : [
    { label: "Recorded plays", value: number(artist.plays) },
    rankingDuration(artist, "Estimated listening time"),
  ];
  return {
    theme: `collectible-${finish}`, name: `artist-${card.rank}-${back ? "reverse" : "front"}`,
    title: artist.name, lead: back ? `Recorded through ${date(cutoff)}` : `Personal rank #${card.rank} by ${wrappedRankingMethod(report.rank_by, report.generation?.duration_mode)}`,
    artwork: back ? undefined : artist.image, lines,
  };
}

function achievementScene(report: WrappedYear, scene: ExportScene, data: AchievementSummary, metric: CertificationMetric, selection: ExportSelection): ExportScene {
  const song = (id: number) => data.track_catalog[id];
  const label = metric === "plays" ? "Play-count awards" : "Listening-time awards";
  if (scene.theme === "achievement-collectible") {
    const card = achievementCards(data)[selection.achievementCard ?? 0];
    if (!card) return { ...scene, lead: "No new awards to collect" };
    const { event } = card;
    const award = certificationLabel(event.award);
    return { ...scene, theme: `collectible-${event.award.tier}`, title: song(event.track_id)?.name ?? "Song collectible",
      name: `${metric}-${selection.back ? "achievement" : "song"}-${achievementKey(event).replaceAll(":", "-")}`,
      lead: `${card.story} · ${award}`, artwork: song(event.track_id)?.image,
      lines: selection.back ? [
        { label: label, value: achievementAmount(metric === "plays" ? event.award.plays : event.award.seconds ?? 0, metric) },
        { label: "Reached", value: achievementDate(event.award.reached_at, report.period.timezone) },
        ...(card.elapsed === undefined ? [] : [{ label: "Upgrade time", value: achievementDuration(card.elapsed) }]),
      ] : [{ label: "Recap", value: String(report.period.year) }],
    };
  }
  if (scene.theme === "award-progress") {
    return { ...scene, lead: label, lines: [
      ...data.road_to_diamond.slice(0, 3).map(item => ({
        label: song(item.track_id)?.name ?? "Track",
        value: `${achievementAmount((metric === "plays" ? item.target.plays : item.target.seconds ?? 0) - item.current, metric)} to Diamond`,
      })),
      ...data.upcoming.slice(0, 2).map(item => ({
        label: song(item.track_id)?.name ?? "Track",
        value: `${certificationLabel(item.target)} · ${(100 * item.ratio).toFixed(1)}%`,
      })),
    ] };
  }
  const month = data.months[(selection.achievementMonth ?? data.gold_rush_month ?? 1) - 1];
  const artist = data.artists[0];
  const highlight = data.highest_diamond ?? data.first;
  return { ...scene, lead: `${label} · ${achievementMonth(month.month)}`, artwork: highlight && song(highlight.track_id)?.image,
    lines: [
      { label: "Earned this year", value: `${data.earned.gold} Gold · ${data.earned.platinum} Platinum · ${data.earned.diamond} Diamond` },
      ...(data.gold_rush_month ? [{ label: "Gold Rush", value: achievementMonth(data.gold_rush_month) }] : []),
      ...(artist ? [{ label: "Most decorated artist", value: data.artist_catalog[artist.artist_id]?.name ?? "Unknown artist" }] : []),
      ...month.events.map(event => ({ label: song(event.track_id)?.name ?? "Track", value: certificationLabel(event.award) })),
    ], monthly: [{ label, values: data.months.map(row => tierTotal(row.counts)) }] };
}

export function wrappedScene(report: WrappedYear, chapter: ExportChapter, stories: Map<number, SongStory>, selection: ExportSelection = {}): ExportScene {
  const scene: ExportScene = { name: chapter.name.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/-$/, ""), theme: chapter.theme,
    title: chapter.title ?? chapter.name, lines: [] };
  const tracks = report.top_tracks, artists = report.top_artists, albums = report.top_albums;
  const trackCatalog = report.historical_charts.track_catalog;
  const { totals, period, memories } = report;
  const ranking = (items: WrappedRanking[]) => items.map((item, index) => ({
    label: `#${index + 1}  ${item.name}`, value: report.rank_by === "time" ? rankingDuration(item).value : plays(item.plays), image: item.image,
  }));
  const counts: Line[] = [
    { label: "Recorded plays", value: number(totals.plays) },
    report.duration ? { label: wrappedDurationLabel(report.duration), value: wrappedWholeMinutes(report.duration.selected_ms) }
      : { label: "Estimated listening", value: totals.plays_with_known_duration ? listeningMinutesLabel(totals.estimated_seconds) : "Unavailable" },
    { label: "Active days", value: number(totals.active_days) }, { label: "Unique songs", value: number(totals.unique_tracks) },
    { label: "Unique artists", value: number(totals.unique_artists) }, { label: "Unique albums", value: number(totals.unique_albums) },
  ];
  if (["achievement-timeline", "achievement-collectible", "award-progress"].includes(chapter.theme)) {
    const metric = selection.metric ?? (chapter.theme === "achievement-collectible" && !report.certifications.plays.achievements?.first ? "time" : "plays");
    const data = report.certifications[metric].achievements;
    if (data) return achievementScene(report, scene, data, metric, selection);
  }
  const awardLines = (metric: CertificationMetric) => (["gold", "platinum", "diamond"] as const).map(tier => ({
    label: `${certificationLabel({ tier, multiple: 1 })} · ${metric === "plays" ? "play count" : "listening time"}`,
    value: number(report.certifications[metric].months.reduce((sum, month) => sum + month[tier], 0)),
  }));
  const monthlyAwards = (metric: CertificationMetric): MonthSeries => ({
    label: metric === "plays" ? "Play-count awards" : "Listening-time awards",
    values: report.certifications[metric].months.map(month => month.gold + month.platinum + month.diamond),
  });
  if (chapter.theme.startsWith("song-")) {
    const rank = Number(chapter.theme.slice(5)), track = tracks[rank - 1], story = stories.get(track.id);
    const months = report.song_details[track.id]?.months;
    return { ...scene, title: track.name, artwork: track.image, lead: `#${rank} · ${story?.headline ?? plays(track.plays)}`,
      monthly: months && [{ label: report.rank_by === "time" ? "Monthly estimated listening" : "Monthly plays",
        values: months.map(month => report.rank_by === "time" ? month.estimated_seconds : month.plays) }],
      note: story?.evidence, lines: [{ label: "Recorded plays", value: number(track.plays) }, rankingDuration(track)] };
  }
  if (chapter.theme === "album-score" && report.album_scores?.top.length) {
    const { top, eligible_albums } = report.album_scores;
    return { ...scene, artwork: top[0].image,
      lines: top.map(item => ({ label: item.name, value: albumScoreLabel(item.score), image: item.image })),
      note: `${number(eligible_albums)} of ${number(totals.unique_albums)} listened albums scored · Methodology revision ${top[0].revision}`,
    };
  }
  if (chapter.theme.startsWith("profile-") && report.musical_profile) {
    const profile = report.musical_profile;
    const chosen = profileChapterSelection(profile,chapter.theme as ProfileChapter,selection);
    if (chosen) {
      const metric = report.rank_by;
      const covered = measure(metric,chosen.dimension.coverage.covered);
      const average = chosen.section === "decades" ? profile.release_age[metric] : chosen.section === "tempo" ? profile.tempo[metric] : null;
      const label = chosen.section === "decades" ? "Average music age at play" : "Average tempo";
      const lines = chapter.theme === "profile-world"
        ? profileWorldKeys(profile).map(section=>({label:section, value:profile.dimensions[section].categories[0].label}))
        : chosen.rows.map(row=>({label:row.label,value:profileShare(measure(metric,row.fractional),covered)}));
      if (average != null && chapter.theme !== "profile-world") {
        lines.unshift({label,value:`${profileNumber(average)} ${chosen.section === "decades" ? "years" : "BPM"}`});
      }
      const monthly = chapter.theme === "profile-evolution" && chosen.current ? [{
        label: `${chosen.current.label} · share of covered listening (%)`,
        values: chosen.dimension.months.map(month=>{
          const total = measure(metric,month.covered);
          return total ? 100*measure(metric,month.categories[chosen.current!.key])/total : 0;
        }),
      }] : undefined;
      return { ...scene, lead:chosen.current?.label, artwork:chapter.theme === "profile-evolution" ? undefined : chosen.track?.image,
        note:`Usable ${chosen.section} coverage · ${profileShare(covered,measure(metric,profile.totals))}`,
        lines:monthly ? [] : lines,monthly };
    }
  }
  switch (chapter.theme) {
    case "intro":
      return { ...scene, artwork: tracks[0]?.image, lead: totals.plays ? "Your recorded listening, in review" : "No recorded plays for this year" };
    case "totals":
      return { ...scene, lead: `${totals.active_days} active days`, note: report.duration && wrappedDurationCoverage(report.duration), lines: counts };
    case "bookends": {
      const moments = [report.bookends.first, report.bookends.last];
      return { ...scene, lines: moments.flatMap((moment, i) => {
        if (!moment) return [];
        const entity = trackCatalog[moment.track_id];
        return [{ label: i === 0 ? "First recorded song" : "Last recorded song",
          value: `${entity?.name ?? "Unknown"} · ${new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeZone: period.timezone }).format(new Date(moment.played_at))}`, image: entity?.image }];
      }) };
    }
    case "track":
    case "artist":
    case "album":
      return { ...scene, lead: `Ranked by ${wrappedRankingMethod(report.rank_by, report.generation?.duration_mode)}`,
        lines: ranking(chapter.theme === "track" ? tracks : chapter.theme === "artist" ? artists : albums) };
    case "artist-collection": {
      const card = memories.artist_cards.find(row => row.artist_id === selection.artistID) ?? memories.artist_cards.at(-1);
      return card ? artistScene(report, card, Boolean(selection.back)) : scene;
    }
    case "time-machine": {
      const year = memories.years.find(item => item.year === (selection.year ?? period.year)) ?? memories.years.at(-1);
      if (!year) return scene;
      return { ...scene, lead: `${year.year} · ${plays(year.totals.plays)}`, lines: [
        { label: "Defining song", value: memories.track_catalog[year.top_track?.id ?? 0]?.name ?? "Unavailable", image: memories.track_catalog[year.top_track?.id ?? 0]?.image },
        { label: "Defining artist", value: memories.artist_catalog[year.top_artist?.id ?? 0]?.name ?? "Unavailable", image: memories.artist_catalog[year.top_artist?.id ?? 0]?.image },
        { label: "Defining album", value: memories.album_catalog[year.top_album?.id ?? 0]?.name ?? "Unavailable", image: memories.album_catalog[year.top_album?.id ?? 0]?.image },
      ] };
    }
    case "chart-race": {
      const frequency = selection.chartFrequency ?? "monthly";
      const charts = report.historical_charts[frequency];
      const frame = charts.periods.find(item => item.start === selection.chartStart) ?? [...charts.periods].reverse().find(item => item.tracks.length || item.artists.length);
      const kind = selection.chartKind ?? "tracks";
      const catalog = kind === "tracks" ? trackCatalog : report.historical_charts.artist_catalog;
      return { ...scene, lead: frame ? `${frequency === "monthly" ? "Month" : "Week"} of ${frame.start} · ${kind === "tracks" ? "Songs" : "Artists"}${frame.partial ? " · in progress" : ""} · ${wrappedRankingMethod(report.rank_by)}` : "No chart", lines: frame?.[kind].map((row, i) => ({
        label: `#${i + 1} ${catalog[row.id]?.name ?? "Unknown"}`, value: report.rank_by === "time" ? duration(row.estimated_seconds) : plays(row.plays), image: catalog[row.id]?.image,
      })) ?? [] };
    }
    case "evolution": {
      const repeat = report.listening_evolution.repeat_overview.longest_session;
      const loop = report.listening_evolution.daily_overview.record;
      return { ...scene, artwork: (repeat ?? loop)?.track.image.large, lines: [
        { label: "Longest repeat", value: repeat ? `${repeat.track.title} · ${plays(repeat.play_count)}` : "Unavailable" },
        { label: "Biggest Daily Loop", value: loop ? `${loop.track.title} · ${plays(loop.play_count)}` : "Unavailable" },
        { label: "Qualifying sessions", value: number(report.listening_evolution.repeat_overview.session_count) },
        { label: "Qualifying daily loops", value: number(report.listening_evolution.daily_overview.total_loops) },
      ] };
    }
    case "awards":
      return { ...scene, lines: awardLines(selection.metric ?? "plays"), monthly: [monthlyAwards(selection.metric ?? "plays")] };
    case "speed": {
      const fastest = report.certifications[selection.metric ?? "plays"].fastest;
      return { ...scene, lines: (selection.tier ? [selection.tier] : ["gold", "platinum", "diamond"] as const).flatMap(tier => fastest[tier].slice(0, selection.tier ? 5 : 1)
        .map(row => ({ label: certificationLabel(row.award), value: `${row.title} · ${row.elapsed_seconds >= 86400 ? Math.floor(row.elapsed_seconds / 86400) + "d" : durationLabel(row.elapsed_seconds)}` }))) };
    }
    case "memories": {
      if (selection.memoryView === "favorites") {
        const category = selection.memoryCategory ?? "rediscovered";
        const label = { rediscovered: "Rediscovered", evergreens: "Evergreens", in_rotation: "Still in rotation", forgotten: "Forgotten favorites" }[category];
        return { ...scene, lead: label, lines: memories[category].map(row => ({
          label: memories.track_catalog[row.id]?.name ?? "Unknown", value: row.gap_days ? `Returned after ${row.gap_days} days` : plays(row.plays),
          image: memories.track_catalog[row.id]?.image,
        })) };
      }
      const artist = selection.memoryKind === "artist";
      const catalog = artist ? memories.artist_catalog : memories.track_catalog;
      const first = artist ? memories.first_recorded_artists : memories.first_recorded_tracks;
      const favorites = artist ? memories.favorite_artists : memories.favorite_tracks;
      const date = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeZone: period.timezone });
      return { ...scene, lead: artist ? "First recorded artists" : "First recorded songs", lines: [...first.slice(0, 3), ...favorites.slice(0, 3)].map(row => ({
        label: catalog[row.id]?.name ?? "Unknown", value: `First recorded ${date.format(new Date(row.first_recorded_at))}`, image: catalog[row.id]?.image,
      })) };
    }
    case "past-you":
      return { ...scene, lines: memories.comparison ? [memories.comparison.previous, memories.comparison.selected].map(side => ({
        label: String(side.year), value: `${plays(side.totals.plays)} · ${number(side.totals.active_days)} active days`,
        image: memories.artist_catalog[side.top_artists[0]]?.image,
      })) : [], note: memories.comparison?.matched_days ? "Compared over the same number of completed calendar days." : undefined };
    case "identity": {
      const identity = report.musical_identity;
      return { ...scene, name: "listener-identity-card", title: identity.dominant?.label ?? "No dominant pattern",
        lead: identity.dominant ? `${identity.dominant.measure} · ${identityValue(identity.dominant)}` : "Musical Identity",
        artwork: tracks[0]?.image, note: "First recorded plays reflect available history.",
        lines: [
          { label: "First recorded plays", value: identityPercent(identity.first_share) },
          { label: "Repeat plays", value: identityPercent(identity.repeat_share) },
          { label: "Returning artist credits", value: identityPercent(identity.returning_artist_share) },
          { label: "Leading artist’s share", value: identityPercent(identity.leading_artist_share) },
          { label: "Plays of top five songs", value: identityPercent(identity.top_five_track_share) },
          { label: "Effective songs / artists", value: `${identity.effective_tracks.toFixed(1)} / ${identity.effective_artists.toFixed(1)}` },
          ...(identity.characteristics.length ? [{ label: "Also qualifies", value: identity.characteristics.map(signal => signal.label).join(" · ") }] : []),
        ] };
    }
    case "rhythm": {
      const identity = report.musical_identity, selected = identity.dayparts[selection.identityPart ?? 0];
      const song = selected.top_track ? identity.track_catalog[selected.top_track.id] : undefined;
      const artist = selected.top_artist ? identity.artist_catalog[selected.top_artist.id] : undefined;
      return { ...scene, lead: `${selected.key[0].toUpperCase()}${selected.key.slice(1)} listening`, artwork: song?.image, lines: [
        { label: "Top song", value: song?.name ?? "Unavailable" },
        { label: "Top artist", value: artist?.name ?? "Unavailable" },
        { label: "Plays / estimated listening", value: `${plays(selected.plays)} · ${duration(selected.estimated_seconds)}` },
        ...(identity.longest_streak ? [{ label: "Longest streak", value: `${identity.longest_streak.days} days` }] : []),
        ...(identity.busiest_month ? [{ label: "Most active month", value: identityMonth(identity.busiest_month.month) }] : []),
      ] };
    }
    case "patterns": {
      const identity = report.musical_identity;
      const pattern = selection.identityPattern ?? 0;
      const rows = [
        identity.obsessions.map(row => ({ id: row.track_id, value: `${row.days} days · ${plays(row.plays)}` })),
        identity.most_days.map(row => ({ id: row.id, value: `${row.days} distinct days` })),
        identity.emerging.map(row => ({ id: row.id, value: `${row.recent_plays} recent vs ${row.previous_plays} previous plays` })),
        identity.rediscovery_candidates.map(row => ({ id: row.id, value: `${row.plays} earlier plays` })),
      ][pattern];
      return { ...scene, lead: ["Obsession periods", "Most distinct days", "Emerging favorites", "Songs to revisit"][pattern],
        note: pattern === 0 && identity.most_obsessive_month ? `Most obsessive month · ${identityMonth(identity.most_obsessive_month.month)}` : undefined,
        lines: rows.map(row => ({ label: identity.track_catalog[row.id]?.name ?? "Unknown track", value: row.value, image: identity.track_catalog[row.id]?.image })) };
    }
    case "finale":
    case "summary-rankings":
      return { ...scene, title: `Your ${period.year} highlights`, artwork: tracks[0]?.image, note: report.duration && wrappedDurationCoverage(report.duration), lines: [
        { label: "Top song", value: tracks[0]?.name ?? "Unavailable", image: tracks[0]?.image },
        { label: "Top artist", value: artists[0]?.name ?? "Unavailable", image: artists[0]?.image },
        { label: "Top album", value: albums[0]?.name ?? "Unavailable", image: albums[0]?.image },
        ...counts.slice(0, 3),
      ] };
    case "summary-awards":
      return { ...scene, title: `Your ${period.year} awards`, lead: `${plays(totals.plays)} · ${report.duration ? `${counts[1].value} (${counts[1].label.toLowerCase()})` : `${duration(totals.estimated_seconds)} estimated`}`,
        artwork: tracks[0]?.image, note: report.duration && wrappedDurationCoverage(report.duration),
        lines: [...awardLines("plays"), ...awardLines("time")], monthly: [monthlyAwards("plays"), monthlyAwards("time")] };
    default:
      return scene;
  }
}

export function wrappedCollection(report: WrappedYear, chapters: ExportChapter[], stories: Map<number, SongStory>) {
  return chapters.flatMap(chapter => {
    if (chapter.theme === "artist-collection") return [...report.memories.artist_cards].reverse()
      .flatMap(card => [artistScene(report, card, false), artistScene(report, card, true)]);
    if (chapter.theme === "achievement-collectible") {
      return achievementExportCards(report, chapter, stories);
    }
    return [wrappedScene(report, chapter, stories)];
  });
}

function achievementExportCards(report: WrappedYear, chapter: ExportChapter, stories: Map<number, SongStory>) {
  return (["plays", "time"] as const).flatMap(metric => {
    const data = report.certifications[metric].achievements;
    return data ? achievementCards(data).flatMap((_, achievementCard) => [false, true].map(back =>
      wrappedScene(report, chapter, stories, { metric, achievementCard, back }))) : [];
  });
}

export function wrappedStudioGallery(report: WrappedYear, chapters: ExportChapter[], stories: Map<number, SongStory>) {
  const awards = chapters.find(chapter => chapter.theme === "achievement-collectible");
  const scenes = (themes: string[]) => chapters.filter(chapter => themes.includes(chapter.theme)).map(chapter => wrappedScene(report, chapter, stories));
  return {
    songs: chapters.filter(chapter => chapter.theme.startsWith("song-")).map(chapter => wrappedScene(report, chapter, stories)),
    artists: [...report.memories.artist_cards].reverse().flatMap(card => [artistScene(report, card, false), artistScene(report, card, true)]),
    achievements: awards ? achievementExportCards(report, awards, stories) : [],
    identity: scenes(["identity"]),
    summaries: [{ theme: "summary-rankings", name: "Summary rankings" }, { theme: "summary-awards", name: "Summary awards" }]
      .map(chapter => wrappedScene(report, chapter, stories)),
  };
}

function palette(theme: string) {
  const node = document.createElement("div");
  node.className = "wrapped-stage";
  node.dataset.theme = theme === "summary-awards" ? "awards" : theme === "summary-rankings" ? "finale" : theme.startsWith("collectible") ? "artist-collection" : theme;
  node.hidden = true;
  document.body.append(node);
  const computed = getComputedStyle(node);
  const finish = ({ "collectible-diamond": "#a7f9ed", "collectible-platinum": "#e2d9fc", "collectible-gold": "#f3cb7c" })[theme as "collectible-diamond"];
  const colors = {
    base: computed.getPropertyValue("--wrapped-base").trim() || "#191629",
    glow: computed.getPropertyValue("--wrapped-halo").trim() || "#574575",
    ink: computed.getPropertyValue("--wrapped-ink").trim() || "#f5eff9",
    accent: finish || computed.getPropertyValue("--wrapped-accent").trim() || "#ffd091",
  };
  node.remove();
  return colors;
}

async function artwork(source: string | undefined, signal: AbortSignal) {
  if (!source) return null;
  try {
    const url = new URL(source, location.href);
    if (url.origin !== location.origin && !source.startsWith("data:image/")) return null;
    const response = await fetch(url, { redirect: "error", signal: AbortSignal.any([signal, AbortSignal.timeout(5000)]) });
    if (!response.ok || !response.headers.get("content-type")?.startsWith("image/")) return null;
    const blob = await response.blob();
    if (blob.type !== "image/svg+xml" && typeof createImageBitmap === "function") {
      return await createImageBitmap(blob);
    }
    const local = URL.createObjectURL(blob);
    try {
      const image = new Image();
      image.src = local;
      await image.decode();
      return image;
    } finally {
      URL.revokeObjectURL(local);
    }
  } catch {
    return null;
  }
}

function cover(ctx: CanvasRenderingContext2D, image: ImageBitmap | HTMLImageElement | null, x: number, y: number, size: number, accent: string) {
  ctx.save();
  ctx.beginPath();
  ctx.roundRect(x, y, size, size, size * .08);
  ctx.clip();
  ctx.fillStyle = "#141222";
  ctx.fillRect(x, y, size, size);
  if (image) {
    const width = image instanceof HTMLImageElement ? image.naturalWidth : image.width;
    const height = image instanceof HTMLImageElement ? image.naturalHeight : image.height;
    const crop = Math.min(width, height);
    ctx.drawImage(image, (width - crop) / 2, (height - crop) / 2, crop, crop, x, y, size, size);
  } else {
    ctx.strokeStyle = accent;
    ctx.lineWidth = Math.max(2, size * .027);
    for (const radius of [.28, .2, .06]) {
      ctx.beginPath();
      ctx.arc(x + size / 2, y + size / 2, radius * size, 0, Math.PI * 2);
      ctx.stroke();
    }
  }
  ctx.restore();
}

function wrap(ctx: CanvasRenderingContext2D, value: string, width: number, maxLines: number) {
  const lines: string[] = [];
  let line = "";
  for (const token of (value.match(/\S+| +/gu) ?? [])) {
    if (ctx.measureText(line + token).width <= width) { line += token; continue; }
    if (line.trim()) lines.push(line.trim());
    line = "";
    if (ctx.measureText(token).width <= width) { line = token.trimStart(); continue; }
    for (const ch of token) {
      if (ctx.measureText(line + ch).width > width) { lines.push(line); line = ""; }
      line += ch;
    }
  }
  if (line.trim()) lines.push(line.trim());
  if (lines.length > maxLines) {
    const last = lines[maxLines - 1];
    let trimmed = last;
    while (trimmed && ctx.measureText(trimmed + "…").width > width) trimmed = [...trimmed].slice(0, -1).join("");
    return [...lines.slice(0, maxLines - 1), trimmed + "…"];
  }
  return lines;
}

type ExportArtworkLoader = (source: string | undefined) => ReturnType<typeof artwork>;

export function createWrappedArtworkCache(signal: AbortSignal) {
  const images = new Map<string, ReturnType<typeof artwork>>();
  const close = (value: ReturnType<typeof artwork>) => void value.then(image => {
    if (image && "close" in image) image.close();
  });
  return {
    load(source: string | undefined) {
      if (!source) return Promise.resolve(null);
      const image = images.get(source) ?? artwork(source, signal);
      images.delete(source);
      images.set(source, image);
      return image;
    },
    trim() {
      // Evict between renders so a bitmap stays valid until the current PNG is encoded.
      for (const [source, value] of images) {
        if (images.size <= 16) break;
        images.delete(source);
        close(value);
      }
    },
    dispose() {
      for (const value of images.values()) close(value);
      images.clear();
    },
  };
}

export async function renderWrappedPNG(scene: ExportScene, shape: ExportShape, year: number, signal: AbortSignal, synthetic = false,
  cachedArtwork?: ExportArtworkLoader, provenance?: string): Promise<Blob> {
  const [width, height] = exportSizes[shape];
  const canvas = document.createElement("canvas");
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext("2d");
  if (!ctx) throw new Error("Image rendering is unavailable.");
  const colors = palette(scene.theme);
  const family = getComputedStyle(document.body).fontFamily;
  const images = await Promise.all([scene.artwork, ...scene.lines.map(line => line.image)]
    .map(cachedArtwork ?? (image => artwork(image, signal))));
  try {
    await document.fonts.ready;
    signal.throwIfAborted();
    const gradient = ctx.createLinearGradient(0, height, width, 0);
    gradient.addColorStop(0, colors.base);
    gradient.addColorStop(.58, colors.base);
    gradient.addColorStop(1, colors.glow);
    ctx.fillStyle = gradient;
    ctx.fillRect(0, 0, width, height);
    const pad = 76;
    if (scene.theme.startsWith("collectible") || scene.theme === "identity") {
      ctx.save();
      const shine = ctx.createLinearGradient(0, 0, width, height);
      shine.addColorStop(0, colors.accent);
      shine.addColorStop(.4, "transparent");
      shine.addColorStop(.73, colors.accent);
      shine.addColorStop(1, "transparent");
      ctx.strokeStyle = shine;
      ctx.globalAlpha = .12;
      ctx.lineWidth = 3;
      for (let x = -height; x < width; x += 22) {
        ctx.beginPath();
        ctx.moveTo(x, height);
        ctx.lineTo(x + height, 0);
        ctx.stroke();
      }
      ctx.restore();
    }
    ctx.strokeStyle = colors.accent;
    ctx.globalAlpha = .35;
    ctx.lineWidth = 2;
    ctx.strokeRect(38, 38, width - 76, height - 76);
    ctx.globalAlpha = 1;
    ctx.textBaseline = "top";
    function text(value: string, x: number, y: number, maxWidth: number, size: number, weight: number, color: string, maxLines: number) {
      ctx!.font = `${weight} ${size}px ${family}`;
      ctx!.fillStyle = color;
      const rows = wrap(ctx!, value, maxWidth, maxLines);
      for (const [i, line] of rows.entries()) ctx!.fillText(line, x, y + i * size * 1.08);
      return y + rows.length * size * 1.08;
    }
    text(`KOITO WRAPPED · ${year}${synthetic ? " · SYNTHETIC" : ""}`, pad, pad, width - pad * 2, 28, 650, colors.accent, 1);
    const awardSummary = scene.theme === "summary-awards";
    const identityCard = scene.theme === "identity";
    const largeArt = !awardSummary && Boolean(scene.artwork) || identityCard
      || scene.name.startsWith("song-") || scene.name.endsWith("-front");
    const artSize = shape === "portrait" ? 525 : shape === "landscape" ? 575 : identityCard ? 335 : 390;
    const textWidth = width - pad * 2 - (largeArt && shape !== "portrait" ? artSize + 48 : 0);
    let y = pad + 65;
    if (provenance) y = text(provenance, pad, pad + 40, width - pad * 2 - (awardSummary ? 145 : 0), 23, 500, colors.ink, 2) + 26;
    y = text(scene.title, pad, y, textWidth, shape === "square" ? 70 : 83, 850, colors.ink, 3) + 18;
    if (scene.lead) y = text(scene.lead, pad, y, textWidth, 37, 720, colors.accent, identityCard ? 3 : 2) + 14;
    if (scene.note) y = text(scene.note, pad, y, textWidth, 25, 500, colors.ink, 2) + 14;
    if (awardSummary) {
      cover(ctx, images[0], width - pad - 125, pad, 125, colors.accent);
      y = Math.max(y, pad + 162);
      ctx.strokeStyle = colors.accent;
      ctx.beginPath();
      ctx.moveTo(pad, y);
      ctx.lineTo(width - pad, y);
      ctx.stroke();
      y += 38;
    }
    if (largeArt) {
      const artX = shape === "portrait" ? (width - artSize) / 2 : width - pad - artSize;
      const artY = shape === "portrait" ? y + 20 : (height - artSize) / 2;
      if (identityCard) {
        ctx.save();
        ctx.beginPath();
        ctx.arc(artX + artSize / 2, artY + artSize / 2, artSize / 2, 0, Math.PI * 2);
        ctx.clip();
      }
      cover(ctx, images[0], artX, artY, artSize, colors.accent);
      if (identityCard) {
        ctx.lineWidth = 12;
        ctx.strokeStyle = colors.accent;
        ctx.beginPath();
        ctx.arc(artX + artSize / 2, artY + artSize / 2, artSize / 2 - 7, 0, Math.PI * 2);
        ctx.stroke();
        ctx.restore();
      }
      if (shape === "portrait") y += artSize + 62;
    }
    const columns = identityCard ? (shape === "square" ? 1 : 2) : awardSummary || (scene.lines.length > 5 && shape !== "portrait") ? 2 : 1;
    const rowCount = Math.ceil(scene.lines.length / columns);
    const maxSpacing = shape === "portrait" ? (identityCard ? 154 : 115) : 99;
    const spacing = Math.min(maxSpacing, (height - pad - y) / Math.max(1, rowCount));
    const colWidth = textWidth / columns;
    const rowFont = Math.max(19, Math.min(29, spacing * .33));
    for (const [i, line] of scene.lines.entries()) {
      const boxX = pad + (i % columns) * colWidth, boxY = y + Math.floor(i / columns) * spacing;
      const inset = identityCard ? 15 : 0;
      const x = boxX + inset, row = boxY + (identityCard ? 10 : 0);
      if (identityCard) {
        ctx.fillStyle = "#10172b93";
        ctx.beginPath();
        ctx.roundRect(boxX, boxY, colWidth - 12, spacing - 8, 12);
        ctx.fill();
      }
      const withArt = Boolean(line.image) && colWidth >= 350;
      const thumb = Math.min(51, spacing - 10);
      if (withArt) cover(ctx, images[i + 1], x, row + 4, thumb, colors.accent);
      const left = withArt ? thumb + 14 : 0;
      const labelWidth = colWidth - left - 12 - inset * 2;
      const labelEnd = text(line.label, x + left, row, labelWidth, rowFont - 3, 550, colors.accent, 1);
      text(line.value, x + left, labelEnd + 4, labelWidth, rowFont, 700, colors.ink, spacing >= 85 || !identityCard && spacing >= 72 ? 2 : 1);
    }
    if (scene.monthly) {
      const top = y + rowCount * spacing + 30;
      const chartHeight = Math.min(290, height - pad - top);
      if (chartHeight >= 145) {
        const keyColors = [colors.accent, colors.ink];
        let legend = pad;
        for (const [i, series] of scene.monthly.entries()) {
          ctx.fillStyle = keyColors[i];
          ctx.fillRect(legend, top + 5, 14, 14);
          const labelWidth = textWidth / scene.monthly.length;
          text(series.label, legend + 24, top, labelWidth - 26, 22, 650, colors.ink, 1);
          legend += labelWidth;
        }
        const barBottom = top + chartHeight - 24;
        const step = textWidth / 12;
        const barWidth = step * .69 / scene.monthly.length;
        const maximum = Math.max(1, ...scene.monthly.flatMap(series => series.values));
        const months = new Intl.DateTimeFormat(undefined, { month: "short", timeZone: "UTC" });
        for (let month = 0; month < 12; month++) {
          const x = pad + month * step;
          ctx.fillStyle = "#ffffff38";
          ctx.fillRect(x, barBottom, step * .8, 2);
          for (const [i, series] of scene.monthly.entries()) {
            const size = ((series.values[month] ?? 0) / maximum) * (chartHeight - 64);
            ctx.fillStyle = keyColors[i];
            ctx.fillRect(x + i * (barWidth + 3), barBottom - size, barWidth, size);
          }
          text(months.format(new Date(Date.UTC(year, month, 1))), x, barBottom + 6, step, 17, 550, colors.ink, 1);
        }
      }
    }
    const blob = await new Promise<Blob>((resolve, reject) => canvas.toBlob(value => value ? resolve(value) : reject(new Error("Couldn’t render this image.")), "image/png"));
    signal.throwIfAborted();
    return blob;
  } finally {
    if (!cachedArtwork) for (const image of images) if (image && "close" in image) image.close();
    canvas.width = 0;
  }
}
