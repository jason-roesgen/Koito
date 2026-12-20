import type { AnalyticsChoice, AnalyticsSource, DurationBreakdown, DurationMode } from "./analytics";

export type ChartKind = "songs" | "artists" | "albums";
export type ChartPeriod = "weekly" | "monthly" | "yearly";
export type ChartMetric = "plays" | "time";
export type ChartMovement = "up" | "down" | "same" | "new" | "reentry" | "exit";
export type ChartFilters = { kind: ChartKind; period: ChartPeriod; rank_by: ChartMetric };

export type ChartRow = {
  id: number; rank: number; previous?: number; movement: ChartMovement;
  duration?: DurationBreakdown;
  plays: number; estimated_seconds: number; peak: number; periods: number;
};
export type ChartFrame = {
  start: string; end_exclusive: string; provisional: boolean; rows: ChartRow[];
  exits?: ChartRow[]; reign?: number;
};
export type ChartPosition = { rank: number; period: string };
export type ChartCareer = {
  debut?: ChartPosition; peak?: ChartPosition; latest?: ChartPosition; first_number_one?: string;
  provisional_appearance?: boolean;
  periods: number; current_run: number; longest_run: number;
  number_ones: number; current_reign: number; longest_reign: number; reentries: number;
};
export type ChartRecord = {
  kind: string; id: number; value: number; period: string; from?: string; rank?: number; previous?: number;
};
export type ChartEntity = { name: string; image?: string; credit?: string };
export type ChartReport = {
  sources?: AnalyticsSource[]; duration_mode?: DurationMode;
  methodology_revision: 1; timezone: string; as_of: string; current: string; first?: string;
  page: number; total: number; frames: ChartFrame[]; records?: ChartRecord[];
  career?: ChartCareer; catalog: Record<number, ChartEntity>;
  highlights?: { leader?: ChartRow; climb?: ChartRow; fall?: ChartRow; debut?: ChartRow; return?: ChartRow;
    new: number; returning: number; exited: number };
};

export function chartQuery(filters: ChartFilters, at?: string) {
  return new URLSearchParams({ ...filters, ...(at ? { at } : {}) });
}

export async function fetchPersonalCharts(params: URLSearchParams, signal: AbortSignal, choice: AnalyticsChoice, duration: DurationMode): Promise<ChartReport> {
  const query = new URLSearchParams(params);
  query.set("tz", Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC");
  const personal = choice.id !== "legacy";
  query.delete("source");
  query.delete("duration_mode");
  if (personal) {
    for (const source of choice.sources) query.append("source", source);
    query.set("duration_mode", duration);
  }
  const url = `/apis/web/v1/${personal ? "analytics/charts" : "charts"}?${query}`;
  let response = await fetch(url, { signal });
  if (response.status === 429) {
    await response.body?.cancel();
    await new Promise<void>((resolve, reject) => {
      signal.throwIfAborted();
      const onAbort = () => {
        clearTimeout(timer);
        reject(signal.reason);
      };
      const timer = setTimeout(() => {
        signal.removeEventListener("abort", onAbort);
        resolve();
      }, 1000);
      signal.addEventListener("abort", onAbort, { once: true });
    });
    response = await fetch(url, { signal });
  }
  if (!response.ok) throw new Error((await response.json().catch(() => null))?.error ?? "Could not load the chart.");
  const result: ChartReport = await response.json();
  if (personal && (result.sources?.join(",") !== choice.sources.join(",") || result.duration_mode !== duration)) {
    throw new Error("The chart scope or duration mode did not match the selection.");
  }
  return result;
}

export const chartItemPath = (kind: ChartKind, id: number) =>
  `/${kind === "songs" ? "track" : kind === "artists" ? "artist" : "album"}/${id}`;
