import type { Certification, CertificationMetric } from "./certifications";

export type WrappedChartEntry = { id: number; plays: number; estimated_seconds: number };
export type WrappedChartEntity = { name: string; image: string };
export type WrappedChartPeriod = {
  start: string;
  end_exclusive: string;
  partial: boolean;
  tracks: WrappedChartEntry[];
  artists: WrappedChartEntry[];
};
export type WrappedChartPeak = { rank: number; period_start: string };
export type WrappedChartHighlights = {
  peaks: Record<number, WrappedChartPeak>;
  longest_reign: { id: number; periods: number; first_period_start: string; last_period_start: string } | null;
  top_climbs: { id: number; from_rank: number; to_rank: number; period_start: string }[];
  leader_changes: { previous_id: number; new_id: number; period_start: string }[];
};
export type WrappedChartSeries = {
  periods: WrappedChartPeriod[];
  track_highlights: WrappedChartHighlights;
  artist_highlights: WrappedChartHighlights;
};
export type WrappedCharts = {
  limit: number;
  monthly: WrappedChartSeries;
  weekly: WrappedChartSeries;
  track_catalog: Record<number, WrappedChartEntity>;
  artist_catalog: Record<number, WrappedChartEntity>;
};
export type WrappedSongMonth = { month: number; plays: number; estimated_seconds: number };
export type WrappedSongDetail = {
  track_id: number;
  months: WrappedSongMonth[];
  first_recorded_at: string | null;
  longest_repeat: { plays: number; started_at: string } | null;
  biggest_day: { plays: number; date: string } | null;
  awards: Record<CertificationMetric, { count: number; latest: Certification | null; highest: Certification | null }>;
};
export type WrappedTrackMoment = { track_id: number; played_at: string };
