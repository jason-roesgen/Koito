import { durationLabels, type DurationBreakdown } from "api/analytics";
import { formatListeningDuration } from "~/utils/formatListeningDuration";

export function rankingLabel(item: { listen_count: number; time_listened: number; duration?: DurationBreakdown }, rankBy: string) {
  if (rankBy === "time" && item.duration) {
    const d = item.duration;
    const coverage = d.measured_coverage_percent?.toLocaleString(undefined, { maximumFractionDigits: 1 });
    return `${durationLabels[d.mode]} ${formatListeningDuration(d.selected_ms)} · ${coverage ?? "0"}% measured`;
  }
  return rankBy === "time"
    ? `${Math.floor(item.time_listened / 60).toLocaleString()} min (${item.listen_count.toLocaleString()} plays)`
    : `${item.listen_count.toLocaleString()} plays`;
}
