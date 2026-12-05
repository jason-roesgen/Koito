import type { WrappedChartEntity, WrappedChartEntry } from "./wrappedCharts";
import type { WrappedMemoryFavorite } from "./wrappedMemories";

export type IdentitySignal = { label: string; measure: string; value: number; threshold: number; unit: "share" | "ratio" };
export type IdentityDay = { date: string; plays: number; estimated_seconds: number };
export type IdentityMonth = { month: number; plays: number; estimated_seconds: number; obsession_days: number };
export type IdentityDaypart = {
  key: "morning" | "afternoon" | "evening" | "night";
  plays: number; estimated_seconds: number;
  top_track: WrappedChartEntry | null; top_artist: WrappedChartEntry | null;
};
export type WrappedIdentity = {
  dominant: IdentitySignal | null;
  average_estimated_seconds_per_day: number;
  characteristics: IdentitySignal[];
  first_plays: number; repeat_plays: number;
  first_share: number; repeat_share: number;
  returning_artist_share: number;
  leading_artist_share: number; top_five_track_share: number;
  effective_tracks: number; effective_artists: number;
  repeat_session_plays: number;
  dayparts: IdentityDaypart[];
  hourly_plays: number[];
  days: IdentityDay[];
  months: IdentityMonth[];
  longest_streak: { start: string; end: string; days: number } | null;
  most_played_day: IdentityDay | null;
  longest_listening_day: IdentityDay | null;
  busiest_month: IdentityMonth | null;
  obsession_count: number;
  obsessions: { track_id: number; start: string; end: string; days: number; plays: number }[];
  most_obsessive_month: IdentityMonth | null;
  most_days: { id: number; days: number; plays: number }[];
  emerging_window_days: number;
  emerging: { id: number; recent_plays: number; previous_plays: number }[];
  rediscovery_candidates: WrappedMemoryFavorite[];
  track_catalog: Record<number, WrappedChartEntity>;
  artist_catalog: Record<number, WrappedChartEntity>;
};
