import type { AnalyticsSource, DurationBreakdown, DurationMode } from "api/analytics";

const sourceNames: Record<AnalyticsSource, string> = {
  navidrome: "Navidrome", spotify: "Spotify", unknown: "Unclassified",
};

export function wrappedSourceLabel(sources: readonly AnalyticsSource[]) {
  return sources.length ? sources.map(source => sourceNames[source]).join(" + ") : "Personal all-recorded";
}

export function wrappedDurationLabel(duration: DurationBreakdown) {
  if (duration.mode === "measured") return "Measured listening";
  return duration.mode === "hybrid" ? "Hybrid listening" : "Estimated listening";
}

export function wrappedDurationCoverage(duration: DurationBreakdown) {
  const events = duration.events.toLocaleString();
  const measured = duration.measured_events.toLocaleString();
  if (duration.events === 0) return "No recorded plays in this interval.";
  if (duration.mode === "estimated") return `Catalog estimates for ${duration.estimated_events.toLocaleString()} of ${events} plays.`;
  if (duration.mode === "measured") return duration.measured_events
    ? `Playback measured for ${measured} of ${events} plays.` : "No measured playback is available.";
  const unavailable = duration.events - duration.measured_events - duration.fallback_events;
  return `${measured} measured · ${duration.fallback_events.toLocaleString()} estimated · ${unavailable.toLocaleString()} unavailable (plays).`;
}

export function wrappedWholeMinutes(ms: string | null) {
  return ms === null ? "Unavailable" : `${(BigInt(ms) / 60_000n).toLocaleString()} min`;
}

export function wrappedRankingMethod(rank: "plays" | "time", mode?: DurationMode) {
  if (rank === "plays") return "plays";
  if (mode === "measured") return "measured listening time";
  return mode === "hybrid" ? "hybrid listening time" : "estimated listening time";
}
