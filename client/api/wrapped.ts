export type WrappedRanking = {
  id: number;
  name: string;
  image: string;
  plays: number;
  estimated_seconds: number;
};

export type WrappedYear = {
  schema_version: 1;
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
};
