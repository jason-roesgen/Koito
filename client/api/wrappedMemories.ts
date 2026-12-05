import type { CertificationMetric } from "./certifications";
import type { WrappedChartEntity, WrappedChartEntry } from "./wrappedCharts";

export type WrappedMemoryTotals = {
  plays: number;
  estimated_seconds: number;
  plays_with_known_duration: number;
  active_days: number;
  unique_tracks: number;
  unique_artists: number;
};

export type WrappedMemoryYear = {
  year: number;
  partial: boolean;
  totals: WrappedMemoryTotals;
  top_track: WrappedChartEntry | null;
  top_artist: WrappedChartEntry | null;
  top_album: WrappedChartEntry | null;
};

export type WrappedEncounter = WrappedChartEntry & { first_recorded_at: string };
export type WrappedMemoryFavorite = {
  id: number;
  plays: number;
  years?: number;
  gap_days?: number;
  last_played_at?: string;
  returned_at?: string;
};

export type WrappedComparisonSide = {
  year: number;
  end_exclusive: string;
  totals: WrappedMemoryTotals;
  top_tracks: number[];
  top_artists: number[];
};
export type WrappedComparison = {
  matched_days: boolean;
  selected: WrappedComparisonSide;
  previous: WrappedComparisonSide;
  shared_tracks: number[];
  shared_artists: number[];
};

export type WrappedArtistPeak = { period: string; plays: number; estimated_seconds: number };
export type WrappedArtistAwards = { gold: number; platinum: number; diamond: number };

export type WrappedArtistCard = {
  artist_id: number;
  rank: number;
  lifetime_plays: number;
  lifetime_estimated_seconds: number;
  first_recorded_at: string | null;
  peak_month: WrappedArtistPeak | null;
  peak_year: WrappedArtistPeak | null;
  favorite_track: WrappedChartEntry | null;
  certified_songs: Record<CertificationMetric, WrappedArtistAwards>;
};

export type WrappedMemories = {
  lifetime_end_exclusive: string;
  years: WrappedMemoryYear[];
  favorite_tracks: WrappedEncounter[];
  favorite_artists: WrappedEncounter[];
  first_recorded_tracks: WrappedEncounter[];
  first_recorded_artists: WrappedEncounter[];
  evergreens: WrappedMemoryFavorite[];
  in_rotation: WrappedMemoryFavorite[];
  forgotten: WrappedMemoryFavorite[];
  rediscovered: WrappedMemoryFavorite[];
  comparison: WrappedComparison | null;
  artist_cards: WrappedArtistCard[];
  track_catalog: Record<number, WrappedChartEntity>;
  artist_catalog: Record<number, WrappedChartEntity>;
  album_catalog: Record<number, WrappedChartEntity>;
};
