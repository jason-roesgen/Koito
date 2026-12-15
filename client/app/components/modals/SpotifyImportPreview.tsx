import { useEffect, useRef, useState, type FormEvent } from "react";
import { createSpotifyAccount, listSpotifyAccounts, previewSpotify, spotifyDemoAccounts, spotifyDemoFiles, spotifyPlans, spotifyDraftMaxFileBytes, spotifyDraftMaxFiles, type SpotifyAccount, type SpotifyPolicy, type SpotifyProgress, type SpotifyReport, type SpotifyUploadProgress } from "api/spotifyPreview";

import { SpotifyPlanReview } from "./SpotifyPlanReview";

const exclusionLabels: Record<string, string> = {
  not_completed: "Ended before completion",
  missing_duration: "Missing measurement",
  zero_duration: "Zero milliseconds",
  below_minimum: "Below the minimum duration",
  invalid_duration: "Invalid measurement",
  missing_metadata: "Missing track or artist name",
  unsupported_media: "Unsupported media",
  invalid_timestamp: "Invalid timestamp",
  invalid_fields: "Invalid record fields",
};
const number = new Intl.NumberFormat(undefined, { maximumFractionDigits: 2 });
const date = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeZone: "UTC" });

export function SpotifyImportPreview({ demo }: { demo: boolean }) {
  const [accounts, setAccounts] = useState<SpotifyAccount[]>(demo ? spotifyDemoAccounts : []);
  const [account, setAccount] = useState(demo ? spotifyDemoAccounts[0].id : "");
  const [label, setLabel] = useState("");
  const [savingAccount, setSavingAccount] = useState(false);
  const [accountError, setAccountError] = useState("");
  const [files, setFiles] = useState<File[]>([]);
  const [demoFiles, setDemoFiles] = useState<string[]>(spotifyDemoFiles.map(file => file.id));
  const [policy, setPolicy] = useState<SpotifyPolicy>("completed");
  const [minimum, setMinimum] = useState("30");
  const [busy, setBusy] = useState(false);
  const [progress, setProgress] = useState<SpotifyProgress>();
  const [upload, setUpload] = useState<SpotifyUploadProgress>();
  const [result, setResult] = useState<SpotifyReport>();
  const [planID, setPlanID] = useState("");
  const [savedPlans, setSavedPlans] = useState<string[]>([]);
  const [feedback, setFeedback] = useState("");
  const controller = useRef<AbortController | undefined>(undefined);
  const analyzeButton = useRef<HTMLButtonElement>(null);
  const restoreFocus = useRef(false);
  useEffect(() => () => { controller.current?.abort(); }, []);
  useEffect(() => {
    if (busy || !restoreFocus.current) return;
    restoreFocus.current = false;
    analyzeButton.current?.focus();
  }, [busy]);
  useEffect(() => {
    if (demo) return;
    const request = new AbortController();
    listSpotifyAccounts(request.signal).then(setAccounts).catch(error => {
      if (!request.signal.aborted) setAccountError(error instanceof Error ? error.message : "Could not load Spotify account scopes.");
    });
    return () => request.abort();
  }, [demo]);

  useEffect(() => {
    let current = true;
    spotifyPlans.list().then(ids => { if (current) setSavedPlans(ids); }).catch(() => undefined);
    return () => { current = false; };
  }, []);

  const clear = () => { setResult(undefined); setUpload(undefined); setProgress(undefined); setFeedback(""); };
  const selectionCount = demo ? demoFiles.length : files.length;
  const maxFiles = demo ? spotifyDemoFiles.length : spotifyDraftMaxFiles;
  const oversized = !demo && files.some(file => file.size > spotifyDraftMaxFileBytes);
  const validSelection = selectionCount > 0 && selectionCount <= maxFiles && !oversized;
  const validMinimum = /^[1-9]\d*$/.test(minimum) && Number(minimum) <= 604800;

  async function saveAccount() {
    if (!label.trim() || savingAccount || controller.current) return;
    setSavingAccount(true);
    setAccountError("");
    try {
      const created = await createSpotifyAccount(label);
      setAccounts(current => [...current.filter(item => item.id !== created.id), created]);
      setAccount(created.id);
      setLabel("");
      clear();
    } catch (error) {
      setAccountError(error instanceof Error ? error.message : "Could not save Spotify account scope.");
    } finally {
      setSavingAccount(false);
    }
  }

  async function analyze(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!account || savingAccount || controller.current || !validSelection || policy === "minimum" && !validMinimum) return;
    const request = new AbortController();
    controller.current = request;
    clear();
    setBusy(true);
    try {
      const report = await previewSpotify(account, files, demo ? demoFiles : undefined, policy, Number(minimum) * 1000, request.signal, setProgress, setUpload);
      setResult(report);
      if (report.plan_id) {
        const id = report.plan_id;
        setPlanID(id);
        setSavedPlans(current => [id, ...current.filter(saved => saved !== id)]);
      }
    } catch (error) {
      setFeedback(request.signal.aborted ? "Preview canceled." : error instanceof Error ? error.message : "The preview failed.");
    } finally {
      controller.current = undefined;
      setBusy(false);
    }
  }

  return (
    <section className="space-y-4" aria-labelledby="spotify-preview">
      <header>
        <h2 id="spotify-preview" className="text-xl font-semibold">Spotify Import Manager</h2>
        <p className="mt-1 text-(--color-fg-tertiary)">Preview Extended Streaming History to see which plays qualify and which need review. Analysis saves a temporary review plan. Your catalog and listening history stay untouched.</p>
      </header>
      <form onSubmit={analyze} className="space-y-3 rounded-md border bg p-3">
        <fieldset disabled={busy || savingAccount} className="space-y-3">
          <label className="block">
            <span className="mb-1 block font-medium">Spotify account scope</span>
            <select className="max-w-full rounded-md border bg px-2 py-2" value={account} onChange={event => {
              setAccount(event.target.value);
              clear();
            }}>
              <option value="">Select an account scope</option>
              {accounts.map(item => <option key={item.id} value={item.id}>{item.label}</option>)}
            </select>
          </label>
          {!demo && <div className="flex flex-wrap items-end gap-2">
            <label>
              <span className="mb-1 block">New account label</span>
              <input className="max-w-full rounded-md border bg px-2 py-2" type="text" maxLength={80}
                value={label} onChange={event => setLabel(event.target.value)} />
            </label>
            <button type="button" className="default" disabled={!label.trim()} onClick={() => void saveAccount()}>Add account scope</button>
          </div>}
          {accountError && <p role="alert">{accountError}</p>}
          <p className="text-(--color-fg-tertiary)">Use the same scope for exports from the same Spotify account. A label is for your reference; no Spotify login or token is needed.</p>
          {demo ? <div className="space-y-1">
            <p className="font-medium">Fictional history files</p>
            {spotifyDemoFiles.map(file => <label key={file.id} className="flex items-center gap-2">
              <input type="checkbox" checked={demoFiles.includes(file.id)} onChange={e => {
                setDemoFiles(current => e.target.checked ? [...current, file.id] : current.filter(id => id !== file.id));
                clear();
              }} />
              {file.name}
            </label>)}
          </div> : <label className="block">
            <span className="block font-medium">Extended Streaming History JSON files</span>
            <input className="mt-2 block w-full max-w-full" type="file" accept=".json,application/json" multiple onChange={e => {
              setFiles(Array.from(e.target.files ?? []));
              clear();
            }} />
          </label>}
          <p className="text-(--color-fg-tertiary)">{number.format(selectionCount)} of {maxFiles} files selected</p>
          {oversized && <p role="alert">Each JSON file must be at most 16 MiB.</p>}
          <div className="flex flex-wrap gap-3">
            <label className="min-w-0">
              <span className="mb-1 block font-medium">Eligible plays</span>
              <select className="max-w-full rounded-md border bg px-2 py-2" value={policy} onChange={e => {
                setPolicy(e.target.value as SpotifyPolicy);
                clear();
              }}>
                <option value="completed">Completed tracks only</option>
                <option value="minimum">Minimum listening duration</option>
                <option value="positive">All positive-duration music plays</option>
              </select>
            </label>
            {policy === "minimum" && <label>
              <span className="mb-1 block font-medium">Minimum seconds</span>
              <input className="w-32 rounded-md border bg px-2 py-2" type="number" min="1" max="604800" step="1" value={minimum} onChange={e => {
                setMinimum(e.target.value);
                clear();
              }} />
            </label>}
          </div>
          <p className="text-(--color-fg-tertiary)">
            {policy === "completed"
              ? "Counts plays Spotify marked as completed, including records with zero or missing measured time."
              : policy === "minimum"
                ? "Counts plays with a known duration at or above the minimum, including skipped tracks that reach it."
                : "Counts all music plays with a known duration above zero, including skipped tracks."}
          </p>
        </fieldset>
        <div className="flex flex-wrap gap-2">
          <button ref={analyzeButton} className="default" disabled={busy || savingAccount || !account || !validSelection || policy === "minimum" && !validMinimum}>Analyze files</button>
          {busy && <button type="button" className="default" onClick={() => {
            restoreFocus.current = true;
            controller.current?.abort();
          }}>Cancel analysis</button>}
        </div>
        {busy && <div role="status">
          <p>{progress ? `Analyzed ${number.format(progress.analyzed)} of ${number.format(progress.eligible)} eligible plays` : upload ? `Validated ${upload.staged} of ${selectionCount} files` : "Reading and validating history files…"}</p>
          {progress && progress.eligible > 0
            ? <progress className="mt-1 w-full" aria-label="Analysis progress" value={progress.analyzed} max={progress.eligible} />
            : <progress className="mt-1 w-full" aria-label="Reading history files" />}
        </div>}
        {feedback && <p role={feedback === "Preview canceled." ? "status" : "alert"}>{feedback}</p>}
      </form>
      {!!savedPlans.length && <label className="grid max-w-sm gap-1">Open saved import plan
        <select className="rounded border bg p-2" disabled={busy} value={planID} onChange={event => setPlanID(event.target.value)}>
          <option value="">Select a plan</option>
          {savedPlans.map(id => <option key={id} value={id}>{id.slice(0, 8)}</option>)}
        </select>
      </label>}
      {planID && <SpotifyPlanReview key={planID} id={planID} accounts={accounts}
        onDiscard={() => { setSavedPlans(current => current.filter(id => id !== planID)); setPlanID(""); }} />}
      {result && <>
        {!!upload?.repeated && <p>{upload.repeated} byte-identical files already staged. The report counts each exact file once.</p>}
        <SpotifyPreviewReport report={result} />
      </>}
    </section>
  );
}

function SpotifyPreviewReport({ report }: { report: SpotifyReport }) {
  const excluded = Object.values(report.excluded).reduce((sum, value) => sum + value, 0);
  const cards = [
    ["Eligible observations", report.eligible],
    ["Estimated new", report.new],
    ["Possible replays", report.recognized],
    ["Needs review", report.review],
  ] as const;
  const details = [
    ["Repeated across files", report.repeated],
    ["Ambiguous event evidence", report.evidence_ambiguity],
    ["Possible legacy Spotify matches", report.legacy_matches],
    ["Potential overlaps with other or unknown ingestion", report.cross_source],
    ["Candidates sharing a stored second", report.same_second],
    ["Eligible skips", report.eligible_skipped],
  ] as const;
  return <section className="space-y-3" aria-labelledby="spotify-preview-results">
    <h3 id="spotify-preview-results" className="font-semibold">Preview results</h3>
    <p role="status">{number.format(report.detected)} observations in {number.format(report.files)} files
      {report.earliest && report.latest && <> · {date.format(new Date(report.earliest))} – {date.format(new Date(report.latest))} UTC</>}
    </p>
    <dl className="grid grid-cols-2 gap-2 lg:grid-cols-4">
      {cards.map(([label, value]) => <div key={label} className="min-w-0 rounded-md border bg p-3">
        <dt>{label}</dt><dd className="mt-1 text-xl font-semibold">{number.format(value)}</dd>
      </div>)}
    </dl>
    <p>{number.format(report.measured_events)} of {number.format(report.eligible)} eligible observations have measured time, including zero. Their total measured time is {number.format(report.measured_ms / 60000)} minutes.</p>
    <p className="text-(--color-fg-tertiary)">Eligible observations include repeated rows. Estimated new, recognized replays and needs review describe the candidates after accounting for repeated rows across files.</p>
    <h4 className="font-medium">Recording matches</h4>
    <p>{number.format(report.recordings.matched)} unique catalog matches · {number.format(report.recordings.unmatched)} unmatched · {number.format(report.recordings.ambiguous)} requiring review</p>
    <details>
      <summary className="cursor-pointer">{number.format(excluded)} exclusions and review details</summary>
      <dl className="mt-2 space-y-1">
        {[...Object.entries(report.excluded).map(([key, value]) => [exclusionLabels[key] ?? key, value] as const), ...details]
          .map(([label, value]) => <div className="flex justify-between gap-3" key={label}>
            <dt>{label}</dt><dd>{number.format(value)}</dd>
          </div>)}
      </dl>
      <p className="mt-2 text-(--color-fg-tertiary)">Review signals can overlap. Similar scrobbles from other sources stay separate.</p>
    </details>
  </section>;
}
