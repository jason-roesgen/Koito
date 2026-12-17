import { useEffect, useState } from "react";
import { AsyncButton } from "../AsyncButton";
import SubHeader from "../primitives/SubHeader";
import { pollPortableRestore } from "./portableRestorePolling";

const exportURL = "/apis/portable-history/v4/";
const jobsURL = "/apis/portable-restore/";
const restoreHeader = { "X-Koito-Portable-Restore": "1" };

type RestoreJob = {
  id: string;
  sha256: string;
  bytes: number;
  revision?: string;
  state: "staged" | "analyzing" | "review" | "restoring" | "completed" | "failed" | "cancelled";
  stage?: "validating" | "checking" | "committing";
  events: number;
  message?: string;
  result?: { inserted: number; replays: number; rejected: number; conflicts: number };
};

async function responseJSON(response: Response) {
  if (!response.ok) {
    const body = await response.json().catch(() => null);
    throw new Error(body?.error ?? "Portable restore request failed.");
  }
  return response.status === 204 || response.status === 202 && !response.headers.get("Content-Type")
    ? null : response.json();
}

export default function ExportModal({ username, userID, demo = false }: { username: string; userID: number; demo?: boolean }) {
  const [file, setFile] = useState<File>();
  const [job, setJob] = useState<RestoreJob | null>(null);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const active = job?.state === "analyzing" || job?.state === "restoring";

  const [statusError, setStatusError] = useState("");
  const [statusStopped, setStatusStopped] = useState(false);
  const [refreshStatus, setRefreshStatus] = useState(0);

  useEffect(() => {
    if (busy) return;
    setStatusError("");
    setStatusStopped(false);
    return pollPortableRestore<RestoreJob>(jobsURL, next => {
      setJob(next);
      setStatusError("");
      setStatusStopped(false);
    }, (message, stopped) => {
      setStatusError(message);
      setStatusStopped(stopped);
    });
  }, [busy, userID, refreshStatus]);

  const upload = async () => {
    if (!file) return;
    setBusy("upload");
    setError("");
    try {
      setJob(await responseJSON(await fetch(jobsURL, {
        method: "POST",
        headers: {
          ...restoreHeader,
          "Content-Type": "application/x-ndjson",
          "X-Koito-History-Destination": String(userID),
        },
        body: file,
      })));
      setFile(undefined);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Upload did not finish.");
    } finally {
      setBusy("");
    }
  };

  const command = async (action: "analyze" | "apply" | "cancel" | "discard") => {
    if (!job) return;
    setBusy(action);
    setError("");
    try {
      const path = jobsURL + job.id + (action === "discard" ? "" : "/" + action);
      const next = await responseJSON(await fetch(path, {
        method: action === "discard" ? "DELETE" : "POST",
        headers: action === "apply" ? {
          ...restoreHeader,
          "X-Koito-History-Preview": job.revision ?? "",
          "X-Koito-History-Digest": job.sha256,
        } : restoreHeader,
      }));
      if (action !== "cancel") setJob(next);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Restore request did not finish.");
    } finally {
      setBusy("");
    }
  };

  const stage = job?.stage === "validating" ? "Validating file"
    : job?.stage === "committing" ? "Committing restored history"
    : job?.state === "analyzing" ? "Checking destination history" : "Applying restoration";
  const terminal = job?.state === "completed" || job?.state === "cancelled";

  return (
    <div className="space-y-4">
      <SubHeader>Listening history</SubHeader>
      {demo ? <p>The demo uses a fictional staged file.</p> : <div className="space-y-2">
        <p>Portable v4 preserves independent plays, sources, measured time, and timestamp evidence. Use a SQLite backup to recover the complete instance.</p>
        <a className="default inline-block" href={exportURL}>Download portable history v4</a>
        <p>Legacy v1 supports older Koito versions and can omit event metadata.</p>
        <a className="default inline-block" href="/apis/web/v1/export">Download legacy history v1</a>
      </div>}
      <section className="space-y-3">
        <h3 className="text-lg font-semibold">Restore portable history</h3>
        <p>Restores into <strong>{username}</strong>. Analysis and restore continue after you close this window.</p>
        <p>Both steps can temporarily block scrobbles. Schedule a maintenance window for a large file.</p>
        {!demo && (!job || terminal) && <div className="flex flex-wrap items-end gap-2">
          <label className="block">
            <span className="block">Portable v2, v3, or v4 file</span>
            <input type="file" accept=".ndjson,application/x-ndjson" disabled={!!busy}
              onChange={e => { setFile(e.target.files?.[0]); setError(""); }} />
          </label>
          <AsyncButton loading={busy === "upload"} disabled={!file || !!busy} onClick={upload}>Stage file</AsyncButton>
        </div>}
        {job && <>
          <div role="status" aria-live="polite" className="space-y-1">
            <p>{active ? `${stage} · ${job.events.toLocaleString()} events`
              : job.state === "review" ? "Analysis complete. Review the expected result before restoring."
              : job.state === "completed" ? "Restore complete."
              : job.state === "staged" ? `File staged · ${(job.bytes / 1048576).toLocaleString(undefined, { maximumFractionDigits: 2 })} MiB`
              : null}</p>
            {job.message && <p>{job.message}</p>}
            {job.result && <p>
              {job.result.inserted.toLocaleString()} {job.state === "review" ? "would be inserted" : "inserted"} · {job.result.replays.toLocaleString()} replays · {job.result.rejected.toLocaleString()} rejected · {job.result.conflicts.toLocaleString()} conflicts
            </p>}
          </div>
          <div className="flex flex-wrap gap-2">
            {(job.state === "staged" || job.state === "failed" || job.state === "review") &&
              <AsyncButton loading={busy === "analyze"} disabled={!!busy} onClick={() => command("analyze")}>
                {job.state === "staged" ? "Analyze file" : "Analyze again"}
              </AsyncButton>}
            {job.state === "review" && <AsyncButton loading={busy === "apply"} disabled={!!busy} onClick={() => command("apply")}>
              Restore to {username}
            </AsyncButton>}
            {active && job.stage !== "committing" && <AsyncButton loading={busy === "cancel"} disabled={!!busy}
              onClick={() => command("cancel")}>Cancel operation</AsyncButton>}
            {!active && <AsyncButton loading={busy === "discard"} disabled={!!busy} onClick={() => command("discard")}>
              {terminal ? "Dismiss" : "Discard staged file"}
            </AsyncButton>}
          </div>
        </>}
        {error && <p role="alert">{error}</p>}
        {statusError && <p role="alert">{statusError}</p>}
        {statusStopped && <button type="button" className="default" disabled={!!busy}
          onClick={() => setRefreshStatus(value => value + 1)}>Refresh restore status</button>}
      </section>
    </div>
  );
}
