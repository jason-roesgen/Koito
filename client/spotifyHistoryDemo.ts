import type { SpotifyPolicy, SpotifyReport } from "./api/spotifyPreview";

type DemoEvent = {
  key: string;
  date: string;
  recording: string;
  ms: number | null;
  completed: boolean;
  skipped?: boolean;
  excluded?: string;
  suggestion?: "recognized" | "legacy" | "overlap";
  match: keyof SpotifyReport["recordings"];
};

const repeating: DemoEvent = {
  key: "repeat", date: "2025-02-01T20:00:00.125Z", recording: "Signals", ms: 121231,
  completed: true, match: "matched", suggestion: "recognized",
};
const old: DemoEvent = {
  key: "old", date: "2019-04-02T10:00:00Z", recording: "Golden Hour", ms: null,
  completed: true, match: "matched", suggestion: "legacy",
};
const recent: DemoEvent = {
  key: "recent", date: "2026-09-08T23:05:18Z", recording: "Late Tide", ms: 199700,
  completed: true, match: "unmatched",
};
const files: Record<string, DemoEvent[]> = {
  early: [
    old,
    { ...old, key: "zero", date: "2020-01-02T00:00:00Z", ms: 0, suggestion: undefined },
  ],
  recent: [
    repeating, recent,
    { ...repeating, key: "alternate", date: "2025-02-01T20:00:00.650Z", recording: "Signals (Live)", ms: 45000, suggestion: "overlap", match: "ambiguous" },
    { ...recent, key: "skip", date: "2026-09-09T12:00:00Z", ms: 35000, completed: false, skipped: true },
    { ...recent, key: "short", date: "2026-09-09T12:04:00Z", ms: 5000, completed: false, skipped: true },
    { ...recent, key: "podcast", date: "2025-11-14T17:50:00Z", excluded: "unsupported_media" },
  ],
  overlap: [repeating, recent],
};

export function demoSpotifyHistory(policy: SpotifyPolicy, minimum: number, selection: string[], primaryAccount = true): SpotifyReport | undefined {
  if (!["completed", "minimum", "positive"].includes(policy) ||
      (policy === "minimum" ? !Number.isInteger(minimum) || minimum < 1 || minimum > 604800000 : minimum !== 0) ||
      !selection.length || selection.length > Object.keys(files).length ||
      selection.some(key => !Object.hasOwn(files, key)) || new Set(selection).size !== selection.length) return;
  const report: SpotifyReport = {
    files: selection.length, detected: 0, earliest: null, latest: null, eligible: 0,
    excluded: {}, eligible_skipped: 0, measured_events: 0, measured_ms: 0,
    new: 0, recognized: 0, repeated: 0, review: 0, evidence_ambiguity: 0, legacy_matches: 0,
    cross_source: 0, same_second: 0, recordings: { matched: 0, unmatched: 0, ambiguous: 0 },
  };
  const observations = new Map<string, { event: DemoEvent; count: number }>();
  for (const file of selection) {
    for (const event of files[file]) {
      report.detected++;
      if (!report.earliest || event.date < report.earliest) report.earliest = event.date;
      if (!report.latest || event.date > report.latest) report.latest = event.date;
      let reason = event.excluded;
      if (!reason) {
        if (policy === "completed" && !event.completed) reason = "not_completed";
        if (policy !== "completed") {
          if (event.ms === null) reason = "missing_duration";
          else if (event.ms === 0) reason = "zero_duration";
          else if (policy === "minimum" && event.ms < minimum) reason = "below_minimum";
        }
      }
      if (reason) {
        report.excluded[reason] = (report.excluded[reason] ?? 0) + 1;
        continue;
      }
      report.eligible++;
      if (event.skipped) report.eligible_skipped++;
      if (event.ms !== null) {
        report.measured_events++;
        report.measured_ms += event.ms;
      }
      const existing = observations.get(event.key);
      if (existing) existing.count++;
      else observations.set(event.key, { event, count: 1 });
    }
  }
  const recordings = new Set<string>();
  const seconds = new Map<string, number>();
  for (const { event } of observations.values()) {
    const second = event.date.slice(0, 19);
    seconds.set(second, (seconds.get(second) ?? 0) + 1);
  }
  for (const { event, count } of observations.values()) {
    if (!recordings.has(event.recording)) {
      recordings.add(event.recording);
      report.recordings[event.match]++;
    }
    if ((seconds.get(event.date.slice(0, 19)) ?? 0) > 1) report.same_second++;
    report.repeated += count - 1;
    const suggestion = event.suggestion === "recognized" && !primaryAccount ? undefined : event.suggestion;
    if (suggestion === "recognized" && count === 1) {
      report.recognized++;
      continue;
    }
    if (count > 1) report.evidence_ambiguity++;
    if (event.suggestion === "legacy") report.legacy_matches++;
    if (event.suggestion === "overlap") report.cross_source++;
    if (count > 1 || suggestion || event.match === "ambiguous") report.review++;
    else report.new++;
  }
  return report;
}
