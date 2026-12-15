import { useState } from "react";
import { AsyncButton } from "../AsyncButton";
import SubHeader from "../primitives/SubHeader";

const endpoint = "/apis/portable-history/v4/";

type RestoreResult = {
  inserted: number;
  replays: number;
  rejected: number;
  conflicts: number;
  preview: boolean;
  preview_id?: string;
  error?: string;
};

export default function ExportModal({ username, userID }: { username: string; userID: number }) {
  const [file, setFile] = useState<File>();
  const [busy, setBusy] = useState<"preview" | "restore">();
  const [result, setResult] = useState<RestoreResult>();
  const [error, setError] = useState("");

  const restore = async (mode: "preview" | "restore") => {
    if (!file || mode === "restore" && !result?.preview_id) return;
    setBusy(mode);
    setError("");
    setResult(undefined);
    try {
      const response = await fetch(endpoint, {
        method: "POST",
        headers: {
          "Content-Type": "application/x-ndjson",
          "X-Koito-History-Mode": mode,
          "X-Koito-History-Destination": String(userID),
          ...(mode === "restore" && result?.preview_id ? { "X-Koito-History-Preview": result.preview_id } : {}),
        },
        body: file,
      });
      const data: RestoreResult = await response.json();
      if (typeof data.inserted === "number") setResult(data);
      if (!response.ok) setError(data.error || "Portable restore did not commit.");
    } catch {
      setError("The connection closed before the result was received. Preview the same file again to check which events are already present.");
    } finally {
      setBusy(undefined);
    }
  };

  return (
    <div className="space-y-4">
      <SubHeader>Listening history</SubHeader>
      <div className="space-y-2">
        <p>Portable v4 preserves independent plays, sources, measured time, fractional timestamps and Spotify timestamp evidence. Use a SQLite backup to recover the complete instance.</p>
        <a className="default inline-block" href={endpoint}>Download portable history v4</a>
        <p>Legacy v1 supports older Koito versions and can omit event metadata.</p>
        <a className="default inline-block" href="/apis/web/v1/export">Download legacy history v1</a>
      </div>
      <section className="space-y-3">
        <h3 className="text-lg font-semibold">Restore portable history</h3>
        <p>Restores into <strong>{username}</strong>, your signed-in account. Existing classifications are kept on repeat restores.</p>
        <p>Previewing or restoring a large file can temporarily block scrobbles. Use a maintenance window and verify any failed submissions before resuming.</p>
        <label className="block">
          <span className="block">Portable v2, v3 or v4 file</span>
          <input type="file" accept=".ndjson,application/x-ndjson" disabled={!!busy} onChange={e => {
            setFile(e.target.files?.[0]);
            setResult(undefined);
            setError("");
          }} />
        </label>
        <div className="flex flex-wrap gap-2">
          <AsyncButton loading={busy === "preview"} disabled={!file || !!busy} onClick={() => restore("preview")}>Preview restore</AsyncButton>
          <AsyncButton loading={busy === "restore"} disabled={!result?.preview_id || !!result.error || !!busy} onClick={() => restore("restore")}>
            Restore to {username}
          </AsyncButton>
        </div>
        {error && <p role="alert">{error}</p>}
        {result && <p role="status">
          {result.preview && !result.error ? "Preview only. Confirmation expires after five minutes. " : ""}
          {result.inserted.toLocaleString()} {result.preview ? "would be inserted" : "inserted"} · {result.replays.toLocaleString()} replays · {result.rejected.toLocaleString()} rejected · {result.conflicts.toLocaleString()} conflicts
        </p>}
      </section>
    </div>
  );
}
