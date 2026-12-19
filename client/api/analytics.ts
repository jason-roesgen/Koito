import type { Stats } from "./api";

export const analyticsEndpoint = "/apis/web/v1/analytics/overview";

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

export async function getAnalyticsOverview(choice: AnalyticsChoice, period: string, signal: AbortSignal) {
  const params = new URLSearchParams({ period });
  for (const source of choice.sources) params.append("source", source);
  const response = await fetch(analyticsEndpoint + "?" + params, { signal, cache: "no-store" });
  if (!response.ok) {
    const body = await response.json().catch(() => null);
    throw new Error(body?.error || "Could not load analytics overview");
  }
  const overview: AnalyticsOverview = await response.json();
  if (!Array.isArray(overview.sources) || overview.sources.join(",") !== choice.sources.join(",")) {
    throw new Error("The returned analytics scope did not match the selection");
  }
  return overview;
}
