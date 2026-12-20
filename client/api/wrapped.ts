import type { AnalyticsSource, DurationBreakdown, DurationMode } from "./analytics";
import type { MusicalProfile } from "./musicalProfile";
import type { WrappedAlbumScores } from "./albumScore";
import type { AchievementSummary } from "./achievements";
import type { WrappedIdentity } from "./wrappedIdentity";
import type { WrappedMemories } from "./wrappedMemories";
import type { WrappedCharts, WrappedSongDetail, WrappedTrackMoment } from "./wrappedCharts";
import type { Certification, CertificationMetric } from "./certifications";
import type { DailyLoop, DailyLoopPage, RepeatSession, RepeatSessionPage } from "./repeatSessions";

export type WrappedAwardTier = Certification["tier"];
export type WrappedFastestAward = {
  track_id: number;
  title: string;
  elapsed_seconds: number;
  award: Certification;
};
export type WrappedAwards = {
  achievements?: AchievementSummary;
  representative?: { track_id: number; title: string; award: Certification };
  months: ({ month: number } & Record<WrappedAwardTier, number>)[];
  fastest: Record<WrappedAwardTier, WrappedFastestAward[]>;
};

export type WrappedRanking = {
  id: number;
  name: string;
  image: string;
  plays: number;
  estimated_seconds: number;
  duration?: DurationBreakdown;
};

export type WrappedYear = {
  schema_version: 1;
  sources?: AnalyticsSource[];
  duration?: DurationBreakdown;
  hourly_duration?: DurationBreakdown[];
  generation?: {
    scope: "personal";
    cutoff_exclusive: string;
    duration_mode: DurationMode;
    chapter_time_basis: string;
    methodologies: Record<string, number>;
  };
  musical_identity: WrappedIdentity;
  musical_profile?: MusicalProfile;
  album_scores?: WrappedAlbumScores;
  memories: WrappedMemories;
  dataset: "recorded" | "synthetic";
  history_coverage: "unknown";
  duration_basis: "catalog_duration_estimate";
  rank_by: "plays" | "time";
  period: {
    year: number;
    current_year: number;
    timezone: string;
    start: string;
    end_exclusive: string;
    as_of: string;
    calendar_year_complete: boolean;
  };
  totals: {
    plays: number;
    estimated_seconds: number;
    plays_with_known_duration: number;
    active_days: number;
    unique_tracks: number;
    unique_artists: number;
    unique_albums: number;
  };
  top_tracks: WrappedRanking[];
  top_artists: WrappedRanking[];
  top_albums: WrappedRanking[];
  listening_evolution: {
    repeat_minimum_plays: number;
    daily_minimum_plays: number;
    repeat_overview: RepeatSessionPage["overview"];
    daily_overview: DailyLoopPage["overview"];
    top_repeat_sessions: RepeatSession[];
    top_daily_loops: DailyLoop[];
  };
  certifications: Record<CertificationMetric, WrappedAwards>;
  historical_charts: WrappedCharts;
  bookends: { first: WrappedTrackMoment | null; last: WrappedTrackMoment | null };
  song_details: Record<number, WrappedSongDetail>;
};
