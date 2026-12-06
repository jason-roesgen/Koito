import type { WrappedRanking } from "./wrapped";

export const profileSections = { genres: "Genres", moods: "Moods", decades: "Release decades", tempo: "Tempo / BPM" } as const;
export type ProfileSection = keyof typeof profileSections;
export type ProfileMetric = "plays" | "time";
export type ProfileWeight = { plays: number; estimated_seconds: number };
export type ProfileCoverage = Record<"covered" | "unknown" | "missing" | "uninformative", ProfileWeight>;
export type ProfileCategory = { key: string; label: string; fractional: ProfileWeight; full?: ProfileWeight; track_id?: number };
export type ProfileMonth = { month: string; categories: Record<string, ProfileWeight>; covered: ProfileWeight };
export type ProfileDimension = {
  coverage: ProfileCoverage;
  categories: ProfileCategory[];
  category_count: number;
  effective_categories: ProfileWeight;
  months: ProfileMonth[];
  dayparts: { key: string; covered: ProfileWeight; leaders: ProfileCategory[] }[];
};
export type MusicalProfile = {
  source_available: boolean;
  timezone: string;
  rank_by: ProfileMetric;
  credit: "fractional" | "full";
  totals: ProfileWeight;
  dimensions: Record<ProfileSection, ProfileDimension>;
  release_age: Record<ProfileMetric, number | null>;
  tempo: Record<ProfileMetric, number | null>;
  top_tracks: WrappedRanking[];
  top_artists: WrappedRanking[];
  track_catalog: Record<number, { name: string; image: string }>;
};

export const measure = (metric: ProfileMetric, weight?: ProfileWeight) =>
  metric === "time" ? weight?.estimated_seconds ?? 0 : weight?.plays ?? 0;
export const profileNumber = (value: number) => value.toLocaleString(undefined, { maximumFractionDigits: 1 });
export const profileShare = (value: number, total: number) =>
  total > 0 ? (value / total).toLocaleString(undefined, { style: "percent", maximumFractionDigits: 1 }) : "—";
