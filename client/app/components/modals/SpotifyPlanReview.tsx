import { useEffect, useState } from "react";
import { spotifyPlans, type SpotifyAccount, type SpotifyConfirmation, type SpotifyDecision, type SpotifyExecution, type SpotifyPlan, type SpotifyPlanGroup, type SpotifyTimestampSample } from "api/spotifyPreview";

const flags = ["Ambiguous catalog", "Unmatched recording", "Possible replay", "Legacy match",
  "Other listening source", "Competing recording IDs", "Ambiguous occurrences", "Inconsistent recording labels"];
const status = {
  review: "Unresolved", keep: "Keep as independent plays", new_recording: "Create a separate recording",
  replay: "Treat as replays", exclude: "Exclude",
};
const number = new Intl.NumberFormat();
const executionLabels: Record<SpotifyExecution["state"], string> = {
  ready: "Approved and ready",
  running: "Import running",
  cancel_requested: "Stopping after the current batch",
  paused: "Import paused",
  review_required: "Renewed review required",
  completed: "Import complete",
  failed: "Import paused after a batch failure",
};

function activeExecution(status?: SpotifyExecution) {
  return status?.state === "running" || status?.state === "cancel_requested";
}

export function SpotifyPlanReview({ id, accounts, onDiscard }: { id: string; accounts: SpotifyAccount[]; onDiscard: () => void }) {
  const [plan, setPlan] = useState<SpotifyPlan>();
  const [page, setPage] = useState<Awaited<ReturnType<typeof spotifyPlans.groups>>>();
  const [cursors, setCursors] = useState([0]);
  const [files, setFiles] = useState<Awaited<ReturnType<typeof spotifyPlans.files>>>();
  const [abandoning, setAbandoning] = useState(false);
  const [challenge, setChallenge] = useState<SpotifyConfirmation>();
  const [execution, setExecution] = useState<SpotifyExecution>();
  const [pollGeneration, refreshExecution] = useState(0);
  const [scenario, setScenario] = useState("success");
  const [retiring, setRetiring] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const cursor = cursors[cursors.length - 1];
  const message = (failure: unknown) => failure instanceof Error ? failure.message : "The plan request failed.";

  useEffect(() => {
    let current = true;
    Promise.all([spotifyPlans.get(id), spotifyPlans.files(id)]).then(([next, manifest]) => {
      if (current) { setPlan(next); setFiles(manifest); }
    }).catch(failure => { if (current) setError(message(failure)); });
    return () => { current = false; };
  }, [id]);

  useEffect(() => {
    let current = true;
    spotifyPlans.groups(id, cursor).then(next => { if (current) setPage(next); })
      .catch(failure => { if (current) setError(message(failure)); });
    return () => { current = false; };
  }, [id, cursor]);

  const approved = plan?.approved;
  useEffect(() => {
    if (!approved) return;
    let current = true;
    let timer: ReturnType<typeof setTimeout> | undefined;
    async function poll() {
      try {
        const status = await spotifyPlans.execution(id);
        if (!current) return;
        setExecution(status);
        if (activeExecution(status)) timer = setTimeout(() => void poll(), 1000);
      } catch (failure) {
        if (current) setError(message(failure));
      }
    }
    void poll();
    return () => {
      current = false;
      if (timer) clearTimeout(timer);
    };
  }, [id, approved, pollGeneration]);

  async function run(action: () => Promise<void>) {
    if (busy) return;
    setBusy(true);
    setError("");
    try { await action(); }
    catch (failure) {
      setError(message(failure));
      try { setPlan(await spotifyPlans.get(id)); setPage(await spotifyPlans.groups(id, cursor)); } catch { /* keep the original error */ }
    } finally { setBusy(false); }
  }

  const decide = (group: number, action: SpotifyDecision, track?: number) => run(async () => {
    if (!plan) return;
    setChallenge(undefined);
    const reviewed = await spotifyPlans.decide(id, group, plan.revision, action, track);
    setPlan(reviewed);
    setPage(await spotifyPlans.groups(id, cursor));
  });

  if (!plan) return <p role={error ? "alert" : "status"}>{error || "Loading import plan…"}</p>;

  const execute = (action: "start" | "cancel" | "retire") => run(async () => {
    try {
      const status = await spotifyPlans.execute(id, plan.revision, action,
        action === "start" && execution?.simulation ? scenario : undefined);
      setExecution(status);
      setRetiring(false);
    } finally {
      refreshExecution(value => value + 1);
    }
  });
  const accountLabel = accounts.find(account => account.id === plan.account)?.label;
  const locked = busy || plan.approved || plan.stale || !!challenge;
  return (
    <section className="space-y-4 rounded-md border bg p-3" aria-labelledby="spotify-plan-title">
      <h3 id="spotify-plan-title" className="font-semibold">Spotify import plan</h3>
      <p>{accountLabel || `Account scope ${plan.account.slice(0, 8)}`} · {plan.policy.mode === "minimum"
        ? `At least ${plan.policy.minimum_ms / 1000} seconds` : plan.policy.mode === "completed" ? "Completed tracks" : "Positive duration"} · Revision {plan.revision}</p>
      <p role="status">{plan.approved ? plan.stale ? "This approved plan is stale. Abandon it before confirming a replacement." :
          execution?.enabled ? "Plan confirmed and saved." : "Plan confirmed and saved. Spotify import execution is disabled." :
        plan.stale ? "The destination changed. Analyze the files again before confirming." :
        "Confirmation saves your decisions. This step creates no listens or catalog entries."}</p>
      <dl className="grid grid-cols-2 gap-2 sm:grid-cols-4" aria-label="Reviewed plan totals">
        {([["Unresolved", plan.unresolved], ["Keep", plan.keep], ["Replays", plan.replays], ["Excluded by review", plan.excluded]] as const)
          .map(([title, count]) => <div key={title} className="rounded border p-2"><dt>{title}</dt><dd className="font-semibold">{number.format(count)}</dd></div>)}
      </dl>
      <p>{number.format(plan.report.eligible)} eligible source rows · {number.format(plan.report.detected - plan.report.eligible)} excluded by policy or validation</p>
      <details>
        <summary className="cursor-pointer">{files?.length ?? 0} exact uploaded file digests</summary>
        <ul className="mt-2 max-h-48 overflow-auto text-sm">
          {files?.map(file => <li key={file.sha256} className="break-all"><code>{file.sha256}</code> · {number.format(file.records)} rows</li>)}
        </ul>
      </details>
      <ul className="space-y-2" aria-label="Recording review groups">
        {page?.groups.map(group => <GroupReview key={group.id} group={group} locked={locked} decide={decide} />)}
      </ul>
      {(cursors.length > 1 || page?.next) && <nav aria-label="Recording review pages" className="flex flex-wrap items-center gap-2">
        <button className="default" disabled={busy || cursors.length === 1} onClick={() => { setPage(undefined); setCursors(current => current.slice(0, -1)); }}>Previous page</button>
        <span>Page {cursors.length}</span>
        <button className="default" disabled={busy || !page?.next} onClick={() => {
          const next = page?.next;
          if (next) { setPage(undefined); setCursors(current => [...current, next]); }
        }}>Next page</button>
      </nav>}
      {error && <p role="alert">{error}</p>}
      {!plan.approved && <div className="flex flex-wrap gap-2">
        {challenge ? <>
          <button className="default" disabled={busy || plan.stale || challenge.revision !== plan.revision} onClick={() => void run(async () => {
            setPlan(await spotifyPlans.confirm(id, challenge));
            setChallenge(undefined);
          })}>Confirm and save plan</button>
          <button className="default" disabled={busy} onClick={() => setChallenge(undefined)}>Back to review</button>
        </> : <button className="default" disabled={locked || plan.unresolved > 0}
          onClick={() => void run(async () => setChallenge(await spotifyPlans.challenge(id, plan.revision)))}>Review confirmation</button>}
        <button className="default" disabled={busy} onClick={() => void run(async () => { await spotifyPlans.discard(id); onDiscard(); })}>Discard plan</button>
      </div>}
      {plan.approved && execution && <section aria-label="Import execution" className="space-y-3 rounded border p-3">
        <h4 className="font-semibold" role="status">{executionLabels[execution.state]}</h4>
        {execution.message && <p>{execution.message}</p>}
        {execution.retired && execution.state !== "completed" && <p>This job is closed. Analyze the files again to review pending work. Committed listens remain in history.</p>}
        <dl className="grid grid-cols-2 gap-2 sm:grid-cols-4">
          {([["Committed", execution.committed], ["Replayed", execution.replayed], ["Excluded", execution.excluded],
            ["Pending", execution.pending], ["Pending review", execution.conflicts], ["Batch failures", execution.failures]] as const)
            .map(([label, count]) => <div key={label}><dt>{label}</dt><dd className="font-semibold">{number.format(count)}</dd></div>)}
        </dl>
        {execution.enabled && !execution.retired && <div className="flex flex-wrap items-end gap-2">
          {!execution.started && execution.simulation && execution.state === "ready" && <label className="grid gap-1">Demo outcome
            <select className="rounded border bg p-1.5" value={scenario} onChange={event => setScenario(event.target.value)}>
              <option value="success">Complete</option>
              <option value="interrupted">Interrupt and resume</option>
              <option value="conflict">Require renewed review</option>
            </select>
          </label>}
          {(execution.state === "ready" || execution.state === "paused" || execution.state === "failed") &&
            <button className="default" disabled={busy} onClick={() => void execute("start")}>{execution.started ? "Resume import" : "Start import"}</button>}
          {execution.state === "running" && <button className="default" disabled={busy} onClick={() => void execute("cancel")}>Cancel import</button>}
          {execution.started && ["review_required", "paused", "failed"].includes(execution.state) &&
            (retiring ? <button className="default" disabled={busy} onClick={() => void execute("retire")}>Confirm closing job</button> :
              <button className="default" disabled={busy} onClick={() => setRetiring(true)}>Close job for renewed review</button>)}
          {!activeExecution(execution) && <button className="default" disabled={busy}
            onClick={() => refreshExecution(value => value + 1)}>Refresh progress</button>}
        </div>}
      </section>}
      {plan.approved && execution && !execution.started && <div className="space-y-2">
        {abandoning ? <>
          <p>Abandon this unexecuted plan? Its review decisions will be removed.</p>
          <button className="default" disabled={busy} onClick={() => void run(async () => {
            await spotifyPlans.abandon(id, plan.revision);
            onDiscard();
          })}>Confirm abandonment</button>
          <button className="default" disabled={busy} onClick={() => setAbandoning(false)}>Keep plan</button>
        </> : <button className="default" disabled={busy} onClick={() => setAbandoning(true)}>Abandon approved plan</button>}
      </div>}
      {challenge && <p role="status">Confirm revision {challenge.revision} for {number.format(plan.keep)} planned plays. Confirmation expires at {new Date(challenge.expires_at * 1000).toLocaleTimeString()}.</p>}
    </section>
  );
}

const offlineDateTime = new Intl.DateTimeFormat(undefined, {
  dateStyle: "medium", timeStyle: "long",
});

const timestampWarnings: Record<string, string> = {
  missing: "Offline timestamp missing",
  null: "Offline timestamp unavailable",
  zero: "Offline timestamp set to zero",
  malformed: "Malformed offline timestamp",
  overflow: "Offline timestamp exceeds the supported integer range",
  negative: "Negative offline timestamp",
  out_of_range: "Offline timestamp outside the supported range",
};

function TimestampSample({ sample }: { sample: SpotifyTimestampSample }) {
  const exported = new Date(sample.exported_at);
  const offline = sample.offline_unix_ms === undefined ? undefined : new Date(sample.offline_unix_ms);
  const differsInUTC = offline && exported.toISOString().slice(0, 10) !== offline.toISOString().slice(0, 10);
  const differsLocally = offline && exported.toLocaleDateString() !== offline.toLocaleDateString();
  const difference = offline && Math.abs(offline.getTime() - exported.getTime()) / 1000;
  const warning = sample.offline === true || !["missing", "null", "zero"].includes(sample.offline_status);
  return <li className="space-y-1 break-words">
    <div>Exported time <time dateTime={sample.exported_at}>{sample.exported_at}</time></div>
    {offline ? <>
      <div>Offline time <time dateTime={offline.toISOString()}>{offlineDateTime.format(offline)}</time></div>
      {!!difference && <div>{number.format(difference)} seconds apart{differsInUTC && " · Different UTC date"}{differsLocally && " · Different local date"}</div>}
    </> : warning && timestampWarnings[sample.offline_status] && <div>{timestampWarnings[sample.offline_status]}</div>}
  </li>;
}

function GroupReview({ group, locked, decide }: {
  group: SpotifyPlanGroup;
  locked: boolean;
  decide: (id: number, action: SpotifyDecision, track?: number) => Promise<void>;
}) {
  const [track, setTrack] = useState(String(group.selected_track ?? group.suggested_track ?? ""));
  const [action, setAction] = useState(group.decision);
  const resolvedTrack = /^[1-9]\d*$/.test(track) && Number.isSafeInteger(Number(track)) ? Number(track) : undefined;
  return (
    <li className="rounded border p-3">
      <p className="font-medium break-words">{group.title} · {group.artist}</p>
      <p className="text-sm break-words">{group.album && `${group.album} · `}{number.format(group.observations)} observations · {status[group.decision]}{group.selected_track && ` · Track #${group.selected_track}`}</p>
      {!!group.flags && <p className="text-sm">{flags.filter((_, i) => group.flags & (1 << i)).join(" · ")}</p>}
      {group.decision === "review" && !!group.target_flags && <p role="status" className="text-sm">
        Review reopened after checking the selected track. Choose whether to keep these observations despite the conflicts, change the target, or exclude the group.
      </p>}
      {!!group.timestamp_samples?.length && <details className="mt-2 text-sm">
        <summary className="cursor-pointer">Timestamp samples ({group.timestamp_samples.length} of {group.observations})</summary>
        <p className="mt-2">Koito uses exported time for listening history. Offline time is supporting evidence for review.</p>
        <ul className="mt-2 space-y-2">
          {group.timestamp_samples.map((sample, index) => <TimestampSample key={index} sample={sample} />)}
        </ul>
      </details>}
      {!locked && <details className="mt-2">
        <summary className="cursor-pointer">Review group</summary>
        <div className="mt-2 flex flex-wrap items-end gap-2">
          <label className="grid gap-1">Decision
            <select className="max-w-full rounded border bg p-1.5" value={action} onChange={event => setAction(event.target.value as SpotifyDecision)}>
              <option value="review">Leave unresolved</option>
              {!(group.flags & 128) && <option value="keep">Keep as independent plays on an existing track</option>}
              {!!(group.flags & 2) && !(group.flags & 33) && <option value="new_recording">Create a separate recording</option>}
              {!!(group.flags & 4) && <option value="replay">Treat as replays</option>}
              <option value="exclude">Exclude group</option>
            </select>
          </label>
          {action === "keep" && <label className="grid gap-1">Track ID
            <input className="w-28 rounded border bg p-1.5" inputMode="numeric" value={track} onChange={event => setTrack(event.target.value)} />
          </label>}
          <button className="default" disabled={action === "keep" && !resolvedTrack}
            onClick={() => void decide(group.id, action, action === "keep" ? resolvedTrack : undefined)}>{
              action === "keep" && group.decision === "review" && !!group.target_flags && resolvedTrack === group.selected_track
                ? "Keep despite conflicts" : "Save decision"
            }</button>
        </div>
      </details>}
    </li>
  );
}
