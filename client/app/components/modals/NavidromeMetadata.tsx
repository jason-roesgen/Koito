import { useEffect, useRef, useState } from "react";
import { AsyncButton } from "../AsyncButton";

const endpoint = "/apis/web/v1/navidrome-metadata";
const fields = {
  genre: "Genres", mood: "Moods", bpm: "Tempo (BPM)", release_date: "Release date",
  original_release_date: "Original release date", release_type: "Release type",
  album_track_count: "Reported album track count", album_tracklist: "Verified album tracklist",
  recording_mbid: "Recording MusicBrainz ID", release_mbid: "Release MusicBrainz ID",
  artist_mbid: "Artist MusicBrainz ID", isrc: "ISRC", navidrome_id: "Navidrome song ID",
};

type Coverage = { tracks: number; plays: number; estimated_seconds: number; generic_tracks: number };
type Report = {
  observed_at: string;
  discovered: number;
  matched: number;
  unmatched: number;
  ambiguous: number;
  koito_tracks: number;
  total_plays: number;
  total_estimated_seconds: number;
  fields: Record<keyof typeof fields, Coverage>;
  issues: { title: string; artist: string; status: string; reason: string }[];
};
type Status = { enabled: boolean; report: Report | null };
type Preview = { preview_id: string; expires_at: string; report: Report };

const count = (n: number) => n.toLocaleString();
const percent = (n: number, total: number) => total > 0
  ? new Intl.NumberFormat(undefined, { style: "percent", maximumFractionDigits: 1 }).format(n / total)
  : "—";

async function request<T>(path: string, signal: AbortSignal, method = "GET"): Promise<T> {
  const response = await fetch(endpoint + path, { method, signal, credentials: "same-origin" });
  if (!response.ok) {
    const body = await response.json().catch(() => null);
    throw new Error(typeof body?.error === "string" ? body.error : "The metadata request failed.");
  }
  return response.json();
}

export default function NavidromeMetadata() {
  const [status, setStatus] = useState<Status>();
  const [preview, setPreview] = useState<Preview>();
  const [busy, setBusy] = useState<"preview" | "apply">();
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const controller = useRef<AbortController>(null);

  useEffect(() => {
    const active = new AbortController();
    controller.current = active;
    request<Status>("", active.signal).then(setStatus).catch(err => {
      if (!active.signal.aborted) setError(err.message);
    });
    return () => active.abort();
  }, []);

  async function run(action: "preview" | "apply") {
    const signal = controller.current?.signal;
    if (!signal || signal.aborted) return;
    setBusy(action);
    setError("");
    setNotice("");
    try {
      if (action === "preview") {
        setPreview(undefined);
        setPreview(await request<Preview>("/preview", signal, "POST"));
      } else if (preview) {
        const report = await request<Report>("/apply/" + encodeURIComponent(preview.preview_id), signal, "POST");
        setStatus({ enabled: true, report });
        setPreview(undefined);
        setNotice("Metadata snapshot saved.");
      }
    } catch (err) {
      if (!signal.aborted) setError(err instanceof Error ? err.message : "The metadata request failed.");
    } finally {
      if (!signal.aborted) setBusy(undefined);
    }
  }

  const report = preview?.report ?? status?.report;
  return <section className="space-y-4 pb-4 text-sm">
    <h2 className="text-2xl font-semibold">Navidrome metadata</h2>
    <p>Preview how Navidrome’s tags match the Koito catalog before saving them.</p>
    {!status && !error && <p role="status">Loading metadata settings…</p>}
    {status && !status.enabled && <p>Enable <code className="break-all">KOITO_NAVIDROME_METADATA</code> on the server to start.</p>}
    {status?.enabled && <div className="flex flex-wrap items-center gap-2">
      <AsyncButton loading={busy === "preview"} disabled={Boolean(busy)} onClick={() => run("preview")}>Preview sync</AsyncButton>
      {preview && <AsyncButton loading={busy === "apply"} disabled={Boolean(busy)} onClick={() => run("apply")}>Apply reviewed preview</AsyncButton>}
    </div>}
    {error && <p role="alert">{error}</p>}
    <p role="status">{busy === "preview" ? "Reading the Navidrome library…" : busy === "apply" ? "Saving metadata…" : notice}</p>
    {report && <>
      <h3 className="text-lg font-semibold">{preview ? "Dry-run results" : "Last saved report"}</h3>
      <p>Observed {new Date(report.observed_at).toLocaleString()}{preview && <> · Preview expires at {new Date(preview.expires_at).toLocaleTimeString()}</>}</p>
      <dl className="grid grid-cols-2 gap-2 sm:grid-cols-4">
        {([["Library tracks", report.discovered], ["Matched", report.matched], ["Unmatched", report.unmatched], ["Ambiguous", report.ambiguous]] as const)
          .map(([label, n]) => <div className="rounded-md border p-2" key={label}><dt>{label}</dt><dd className="text-xl font-semibold">{count(n)}</dd></div>)}
      </dl>
      <p>{count(report.matched)} of {count(report.koito_tracks)} Koito tracks have a proposed or saved link in this snapshot. Coverage uses the full Koito catalog and its recorded listening history. Time is estimated from stored track durations.</p>
      <div className="overflow-x-auto rounded-md border" tabIndex={0} role="region" aria-label="Metadata coverage">
        <table className="w-full text-start">
          <thead><tr className="border-b">
            {["Field", "Tracks", "Missing among matched", "Generic tags", "Plays", "Est. time"].map(label =>
              <th scope="col" className="p-2 text-start" key={label}>{label}</th>)}
          </tr></thead>
          <tbody>{(Object.keys(fields) as (keyof typeof fields)[]).map(key => {
            const field = report.fields[key];
            return <tr className="border-b last:border-0" key={key}>
              <th scope="row" className="p-2 text-start font-medium">{fields[key]}</th>
              <td className="p-2 whitespace-nowrap">{count(field.tracks)} · {percent(field.tracks, report.koito_tracks)}</td>
              <td className="p-2">{count(report.matched - field.tracks)}</td>
              <td className="p-2">{key === "genre" || key === "mood" ? count(field.generic_tracks) : "—"}</td>
              <td className="p-2">{percent(field.plays, report.total_plays)}</td>
              <td className="p-2">{percent(field.estimated_seconds, report.total_estimated_seconds)}</td>
            </tr>;
          })}</tbody>
        </table>
      </div>
      {report.issues.length > 0 && <details>
        <summary className="cursor-pointer font-semibold">Review unmatched and ambiguous examples</summary>
        <ul className="space-y-2 pt-2">{report.issues.map((issue, index) =>
          <li className="break-words" key={index}><strong>{issue.title || "Untitled"}{issue.artist && ` · ${issue.artist}`}</strong>
            <span className="block capitalize">{issue.status} · {issue.reason}</span></li>)}</ul>
      </details>}
    </>}
  </section>;
}
