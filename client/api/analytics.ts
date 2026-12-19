import type { Listen, PaginatedResponse, Stats } from "./api";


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

export type AnalyticsOverview = Stats & {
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

export type AnalyticsHistory = PaginatedResponse<Listen> & { sources: AnalyticsSource[] };

export async function fetchAnalytics<T extends { sources: AnalyticsSource[] }>(
  report: "overview" | "activity" | "history", choice: AnalyticsChoice, filters: URLSearchParams, signal: AbortSignal,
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

export function getAnalyticsOverview(choice: AnalyticsChoice, period: string, signal: AbortSignal) {
  return fetchAnalytics<AnalyticsOverview>("overview", choice, new URLSearchParams({ period }), signal);
}
