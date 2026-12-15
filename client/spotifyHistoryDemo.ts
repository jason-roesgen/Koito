import type { SpotifyConfirmation, SpotifyExecution, SpotifyPlan, SpotifyPlanGroup, SpotifyPolicy, SpotifyReport } from "./api/spotifyPreview";

type DemoEvent = {
  key: string;
  offline?: NonNullable<SpotifyPlanGroup["timestamp_samples"]>[number];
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
    { ...recent, key: "offline-early", recording: "Offline Signals", match: "matched", suggestion: "overlap",
      offline: { exported_at: recent.date, offline: true, offline_status: "milliseconds", offline_unix_ms: Date.parse("2026-09-07T21:04:22.250Z") } },
    { ...recent, key: "offline-invalid", recording: "Offline Signals", match: "matched",
      offline: { exported_at: recent.date, offline: true, offline_status: "malformed" } },
    { ...repeating, key: "alternate", date: "2025-02-01T20:00:00.650Z", recording: "Signals (Live)", ms: 45000, suggestion: "overlap", match: "ambiguous" },
    { ...recent, key: "skip", date: "2026-09-09T12:00:00Z", ms: 35000, completed: false, skipped: true },
    { ...recent, key: "short", date: "2026-09-09T12:04:00Z", ms: 5000, completed: false, skipped: true },
    { ...recent, key: "podcast", date: "2025-11-14T17:50:00Z", excluded: "unsupported_media" },
  ],
  overlap: [repeating, recent],
};

export function demoSpotifyHistory(policy: SpotifyPolicy, minimum: number, selection: string[], primaryAccount = true, groups?: SpotifyPlanGroup[]): SpotifyReport | undefined {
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
    if (groups) {
      const flags = (event.match === "unmatched" ? 2 : event.match === "ambiguous" ? 1 : 0) |
        (suggestion === "recognized" && count === 1 ? 4 : 0) | (suggestion === "legacy" ? 8 : suggestion === "overlap" ? 16 : 0) |
        (count > 1 ? 64 : 0);
      groups.push({ id: groups.length + 1, title: event.recording, artist: "Paper Satellites", album: "Fictional archive",
        flags, suggested_track: event.match === "matched" ? 8 : null, selected_track: flags ? null : 8,
        observations: count, decision: flags ? "review" : "keep",
        timestamp_samples: [event.offline ?? { exported_at: event.date, offline_status: "missing" }] });
    }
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

export function syntheticSpotifyPlans() {
  const plans = new Map<string, { plan: SpotifyPlan; groups: SpotifyPlanGroup[]; challenge?: SpotifyConfirmation; execution?: SpotifyExecution; scenario?: string; progressPolls?: number }>();
  const now = () => Math.floor(Date.now() / 1000);
  function totals(plan: SpotifyPlan, groups: SpotifyPlanGroup[]) {
    plan.unresolved = plan.keep = plan.replays = plan.excluded = 0;
    for (const group of groups) {
      const key = group.decision === "review" ? "unresolved" : group.decision === "replay" ? "replays" :
        group.decision === "exclude" ? "excluded" : "keep";
      plan[key] += group.observations;
    }
  }
  return {
    create(account: string, policy: SpotifyPolicy, minimum: number, report: SpotifyReport, groups: SpotifyPlanGroup[]) {
      const id = crypto.randomUUID();
      const plan = { id, account, policy: { mode: policy, minimum_ms: minimum }, revision: 1,
        expires_at: now() + 86400, approved: false, stale: false, report, unresolved: 0, keep: 0, excluded: 0, replays: 0 };
      totals(plan, groups);
      plans.set(id, { plan, groups });
      if (plans.size > 4) plans.delete(plans.keys().next().value!);
      return id;
    },
    route(path: string, method: string | undefined, body: Record<string, unknown> = {}) {
      const [id, command, groupID] = path.split("/").filter(Boolean);
      if (!id && method === "GET") return { value: [...plans.keys()].reverse() };
      const entry = plans.get(id);
      if (!entry) return { status: 404, value: { error: "Fictional import plan unavailable." } };
      const { plan, groups } = entry;
      if (command === "execution" && plan.approved) {
        const job = entry.execution ?? {
          enabled: true, simulation: true, state: plan.stale ? "review_required" : "ready", started: false, retired: false,
          pending: plan.keep + plan.replays, excluded: plan.report.detected - plan.report.eligible + plan.excluded,
          committed: 0, replayed: 0, conflicts: plan.stale ? plan.keep + plan.replays : 0, failures: 0,
        } satisfies SpotifyExecution;
        if (method === "GET") {
          if (job.state === "cancel_requested") job.state = "paused";
          if (job.state === "running") {
            entry.progressPolls = (entry.progressPolls ?? 0) + 1;
            if (entry.progressPolls === 2) {
              const count = Math.min(1, plan.keep - job.committed);
              job.committed += count;
              job.pending -= count;
              if (entry.scenario === "interrupted") job.state = "paused";
              if (entry.scenario === "conflict") {
                job.state = "review_required";
                job.conflicts = job.pending;
                job.message = "Destination evidence changed after a committed batch.";
              }
            } else if (entry.progressPolls >= 3) {
              job.committed = plan.keep;
              job.replayed = plan.replays;
              job.pending = 0;
              job.state = "completed";
              job.retired = true;
            }
          }
          return { value: job };
        }
        if (method === "POST" && body.revision === plan.revision && !job.retired) {
          if (groupID === "start" && ["ready", "paused", "failed"].includes(job.state)) {
            entry.scenario = job.started ? "success" : String(body.scenario ?? "success");
            entry.progressPolls = 0;
            job.started = true;
            job.state = "running";
            entry.execution = job;
            return { value: job };
          }
          if (groupID === "cancel" && job.state === "running") {
            job.state = "cancel_requested";
            return { value: job };
          }
          if (groupID === "retire" && job.started && ["paused", "failed", "review_required"].includes(job.state)) {
            job.retired = true;
            return { value: job };
          }
        }
        return { status: 409, value: { error: "The fictional job cannot perform this action." } };
      }
      if (method === "GET") {
        if (command === "groups") return { value: { groups } };
        if (command === "files") return { value: Array.from({ length: plan.report.files }, (_, i) => ({
          sha256: String(i + 1).padStart(64, "0"), records: i === 0 ? plan.report.detected : 0, bytes: 512,
        })) };
        if (!command) return { value: plan };
      }
      if (method === "DELETE" && !command && !plan.approved) {
        plans.delete(id);
        return { status: 204, value: undefined };
      }
      if (method === "POST" && command === "abandon" && plan.approved && !entry.execution?.started && body.revision === plan.revision) {
        plans.delete(id);
        return { status: 204, value: undefined };
      }
      if (method !== "POST" || plan.approved || body.revision !== plan.revision) {
        return { status: 409, value: { error: "Fictional plan revision or confirmation conflicts." } };
      }
      if (command === "groups") {
        const group = groups.find(group => group.id === Number(groupID));
        const action = body.action;
        if (!group || (action !== "review" && action !== "exclude" &&
          !(action === "keep" && typeof body.track === "number" && Number.isSafeInteger(body.track) && body.track > 0) &&
          !(action === "replay" && group.flags & 4) && !(action === "new_recording" && group.flags & 2))) {
          return { status: 400, value: { error: "Invalid fictional review decision." } };
        }
        const selectedTrack = action === "keep" ? body.track as number : null;
        const targetFlags = selectedTrack === 8 && (group.flags & 1) ? 16 : 0;
        const changedTarget = group.selected_track !== selectedTrack || (group.target_flags ?? 0) !== targetFlags;
        group.flags = (group.flags & ~(group.target_flags ?? 0)) | targetFlags;
        group.target_flags = targetFlags;
        group.selected_track = selectedTrack;
        group.decision = changedTarget && !!targetFlags ? "review" : action;
        plan.revision++;
        entry.challenge = undefined;
        totals(plan, groups);
        return { value: plan };
      }
      if (command === "challenge" && plan.unresolved === 0) {
        entry.challenge = { token: crypto.randomUUID(), revision: plan.revision, expires_at: now() + 300 };
        return { value: entry.challenge };
      }
      if (command === "confirm" && entry.challenge && entry.challenge.expires_at > now() && entry.challenge.token === body.token) {
        plan.approved = true;
        // The second fictional account illustrates a stale approved plan.
        plan.stale = plan.account.endsWith("02");
        entry.challenge = undefined;
        return { value: plan };
      }
      return { status: 409, value: { error: "Complete review and request a new confirmation." } };
    },
  };
}
