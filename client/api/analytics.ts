import type { ImageList, InterestBucket, Listen, PaginatedResponse, Ranked, Stats } from "./api";


export const analyticsSources = ["navidrome", "spotify", "unknown"] as const;
export type AnalyticsSource = (typeof analyticsSources)[number];

export const analyticsChoices = [
  { id: "legacy", label: "All recorded · instance-wide", sources: [] },
  { id: "personal", label: "All recorded · my listens", sources: [] },
  { id: "navidrome", label: "My Navidrome listens", sources: ["navidrome"] },
  { id: "spotify", label: "My Spotify listens", sources: ["spotify"] },
  { id: "unknown", label: "My unclassified listens", sources: ["unknown"] },
  { id: "navidrome+spotify", label: "My Navidrome + Spotify listens", sources: ["navidrome", "spotify"] },
  { id: "navidrome+unknown", label: "My Navidrome + unclassified listens", sources: ["navidrome", "unknown"] },
  { id: "spotify+unknown", label: "My Spotify + unclassified listens", sources: ["spotify", "unknown"] },
] as const satisfies readonly { id: string; label: string; sources: readonly AnalyticsSource[] }[];

export type AnalyticsChoice = (typeof analyticsChoices)[number];

export function analyticsChoice(id: string | null | undefined): AnalyticsChoice | undefined {
  return analyticsChoices.find(choice => choice.id === id);
}

export const analyticsPeriods = ["all_time", "day", "week", "month", "year"] as const;

export const durationModes = ["estimated", "measured", "hybrid"] as const;
export type DurationMode = (typeof durationModes)[number];
export function readDurationMode(value: string | null): DurationMode | undefined {
  return durationModes.find(mode => value === mode);
}

export const durationLabels: Record<DurationMode, string> = {
  estimated: "Estimated", measured: "Measured", hybrid: "Hybrid",
};

export type DurationBreakdown = {
  mode: DurationMode;
  events: number;
  measured_events: number;
  unmeasured_events: number;
  estimated_events: number;
  fallback_events: number;
  measured_coverage_percent: number | null;
  measured_ms: string | null;
  estimated_ms: string | null;
  fallback_ms: string | null;
  hybrid_ms: string | null;
  selected_ms: string | null;
};

export function selectedDurationMS(duration: DurationBreakdown, mode: DurationMode): string | null {
  return duration[`${mode}_ms`];
}

export type AnalyticsRankingItem = {
  id: number;
  name: string;
  title: string;
  image: ImageList;
  artists: { id: number; name: string }[];
  is_various_artists: boolean;
  listen_count: number;
  time_listened: number;
  duration: DurationBreakdown;
};
export type AnalyticsRankPage = PaginatedResponse<Ranked<AnalyticsRankingItem>>;
export type RankingCardQuery = { chartHref?: string; data: AnalyticsRankPage | undefined; isPending: boolean; isError: boolean; error: Error | null };
export type AnalyticsRankings = {
  from: number;
  to: number;
  sources: AnalyticsSource[];
  rank_by: "plays" | "time";
  duration_mode: DurationMode;
  rankings: Partial<Record<"artists" | "albums" | "tracks", AnalyticsRankPage>>;
};

export type AnalyticsHourly = {
  sources: AnalyticsSource[];
  timezone: string;
  hours: { hour: number; plays: number; duration: DurationBreakdown }[];
};

export type AnalyticsOverview = Stats & {
  duration: DurationBreakdown;
  sources: AnalyticsSource[];
  estimated_seconds: number;
  measured_events: number;
};

export type AnalyticsActivity = {
  activity: { date: string; listens: number }[];
  end_date: string;
  streak: number;
  total: number;
  sources: AnalyticsSource[];
};

export type AnalyticsEntityKind = "track" | "album" | "artist";
export type AnalyticsEntityReport = {
  entity: { kind: AnalyticsEntityKind; id: number };
  sources: AnalyticsSource[];
  from: number;
  to: number;
  first_listen: string | null;
  last_listen: string | null;
  duration: DurationBreakdown;
  activity: AnalyticsActivity;
  interest: InterestBucket[];
};

type TrendEntities = { tracks: number; albums: number; artists: number };

export type AnalyticsTrends = {
  sources: AnalyticsSource[];
  timezone: string;
  step: "day" | "week" | "month" | "year";
  from: number;
  to: number;
  from_date: string;
  to_date: string;
  calendar_days: number;
  duration: DurationBreakdown;
  buckets: { start: string; duration: DurationBreakdown }[];
  unique: TrendEntities;
  first_recorded: TrendEntities;
};

export type AnalyticsHistory = PaginatedResponse<Listen> & { sources: AnalyticsSource[] };

export async function fetchAnalytics<T extends { sources: AnalyticsSource[] }>(
  report: "overview" | "activity" | "history" | "hourly" | "rankings" | "entity" | "trends" | "repeat-sessions" | "daily-loops" | "hall-of-fame" | "hall-of-fame/history" | "milestones" | "musical-profile" | `album/${number}/score` | `certifications/${AnalyticsEntityKind}/${number}`, choice: AnalyticsChoice, filters: URLSearchParams, signal: AbortSignal,
): Promise<T> {
  const params = new URLSearchParams(filters);
  params.delete("source");
  for (const source of choice.sources) params.append("source", source);
  const response = await fetch(`/apis/web/v1/analytics/${report}?${params}`, { signal, cache: "no-store" });
  if (!response.ok) {
    const body = await response.json().catch(() => null);
    throw new Error(body?.error || "Could not load listening analytics");
  }
  const result: T = await response.json();
  if (!Array.isArray(result.sources) || result.sources.join(",") !== choice.sources.join(",")) {
    throw new Error("The returned analytics scope did not match the selection");
  }
  return result;
}

export async function getAnalyticsOverview(choice: AnalyticsChoice, period: string, mode: DurationMode, signal: AbortSignal) {
  const overview = await fetchAnalytics<AnalyticsOverview>("overview", choice,
    new URLSearchParams({ period, duration_mode: mode }), signal);
  if (overview.duration?.mode !== mode) throw new Error("The returned duration mode did not match the selection");
  return overview;
}
