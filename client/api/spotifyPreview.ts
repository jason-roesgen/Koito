export type SpotifyPolicy = "completed" | "minimum" | "positive";

export interface SpotifyReport {
  plan_id?: string;
  files: number;
  detected: number;
  earliest: string | null;
  latest: string | null;
  eligible: number;
  excluded: Record<string, number>;
  eligible_skipped: number;
  measured_events: number;
  measured_ms: number;
  new: number;
  recognized: number;
  repeated: number;
  review: number;
  evidence_ambiguity: number;
  legacy_matches: number;
  cross_source: number;
  same_second: number;
  recordings: { matched: number; unmatched: number; ambiguous: number };
}

export interface SpotifyAccount { id: string; label: string }

export const spotifyDemoAccounts: SpotifyAccount[] = [
  { id: "00000000000000000000000000000001", label: "Fictional primary account" },
  { id: "00000000000000000000000000000002", label: "Fictional second account" },
];

const accountsEndpoint = "/apis/spotify-history/accounts";
export async function listSpotifyAccounts(signal: AbortSignal): Promise<SpotifyAccount[]> {
  const response = await fetch(accountsEndpoint, { signal });
  if (!response.ok) throw new Error("Could not load Spotify account scopes.");
  return response.json();
}

export async function createSpotifyAccount(label: string): Promise<SpotifyAccount> {
  const response = await fetch(accountsEndpoint, {
    method: "POST",
    headers: { "Content-Type": "application/json", "X-Koito-Spotify-Preview": "1" },
    body: JSON.stringify({ label }),
  });
  const result = await response.json();
  if (!response.ok) throw new Error(result.error ?? "Could not save Spotify account scope.");
  return result;
}

export interface SpotifyProgress {
  analyzed: number;
  eligible: number;
}

interface PreviewMessage {
  progress?: SpotifyProgress;
  report?: SpotifyReport;
  error?: string;
}

export const spotifyDemoFiles = [
  { id: "early", name: "Fictional history · 2019–2020" },
  { id: "recent", name: "Fictional history · 2024–2026" },
  { id: "overlap", name: "Fictional overlapping export · 2025–2026" },
] as const;

export const spotifyDraftMaxFiles = 128;
export const spotifyDraftMaxFileBytes = 16 * 1024 * 1024;

const previewHeaders = { "X-Koito-Spotify-Preview": "1" };
const draftEndpoint = "/apis/spotify-history/drafts";
export interface SpotifyUploadProgress { staged: number; repeated: number }

async function requirePreviewResponse(response: Response): Promise<Response> {
  if (!response.ok) {
    const data = await response.json().catch(() => undefined) as PreviewMessage | undefined;
    throw new Error(data?.error ?? "Could not preview the selected history.");
  }
  return response;
}

export async function previewSpotify(
  account: string, files: File[], demoFiles: string[] | undefined, policy: SpotifyPolicy, minimumMS: number,
  signal: AbortSignal, onProgress: (value: SpotifyProgress) => void,
  onUpload: (value: SpotifyUploadProgress) => void,
): Promise<SpotifyReport> {
  const minimum = policy === "minimum" ? minimumMS : 0;
  if (demoFiles) {
    const query = new URLSearchParams({ policy, account });
    if (minimum) query.set("minimum_ms", String(minimum));
    for (const value of demoFiles) query.append("demo_file", value);
    const response = await fetch("/apis/spotify-history/preview?" + query, {
      method: "POST", headers: previewHeaders, body: new FormData(), signal,
    });
    return readSpotifyPreview(await requirePreviewResponse(response), onProgress);
  }
  const created = await fetch(draftEndpoint, {
    method: "POST", headers: { ...previewHeaders, "Content-Type": "application/json" },
    body: JSON.stringify({ account, policy: { mode: policy, minimum_ms: minimum } }), signal,
  });
  const { id } = await (await requirePreviewResponse(created)).json() as { id: string };
  const url = draftEndpoint + "/" + encodeURIComponent(id);
  let repeated = 0;
  try {
    for (const [index, file] of files.entries()) {
      const response = await fetch(url + "/files", {
        method: "POST", headers: { ...previewHeaders, "Content-Type": "application/json" },
        body: file, signal,
      });
      const receipt = await (await requirePreviewResponse(response)).json() as { repeated: boolean };
      if (receipt.repeated) repeated++;
      onUpload({ staged: index + 1, repeated });
    }
    const response = await fetch(url + "/plan", { method: "POST", headers: previewHeaders, signal });
    return await readSpotifyPreview(await requirePreviewResponse(response), onProgress);
  } finally {
    // Cancel can race with the server unwinding its current operation.
    // Expiration also cleans up if the tab closes or deletion cannot be sent.
    void discardSpotifyDraft(url);
  }
}

async function discardSpotifyDraft(url: string) {
  try {
    const options = { method: "DELETE", headers: previewHeaders, signal: AbortSignal.timeout(8000), keepalive: true };
    const response = await fetch(url, options);
    if (response.status === 429) {
      await new Promise(resolve => setTimeout(resolve, 250));
      await fetch(url, options);
    }
  } catch {
    // The server will expire the draft.
  }
}

export async function readSpotifyPreview(
  res: Response, onProgress: (value: SpotifyProgress) => void,
): Promise<SpotifyReport> {
  if (!res.body) throw new Error("The server did not return a preview.");
  const reader = res.body.pipeThrough(new TextDecoderStream()).getReader();
  let pending = "";
  let report: SpotifyReport | undefined;
  const handle = (line: string) => {
    if (!line.trim()) return;
    const message = JSON.parse(line) as PreviewMessage;
    if (report) throw new Error("Unexpected data after the preview report.");
    if (message.error) throw new Error(message.error);
    if (message.progress) onProgress(message.progress);
    if (message.report) report = message.report;
  };
  try {
    for (;;) {
      const { value, done } = await reader.read();
      if (done) break;
      pending += value;
      const lines = pending.split("\n");
      pending = lines.pop() ?? "";
      for (const line of lines) handle(line);
    }
    if (pending.trim() || !report) throw new Error("The preview ended before a report was available.");
    return report;
  } finally {
    await reader.cancel().catch(() => undefined);
    reader.releaseLock();
  }
}

export interface SpotifyPlan {
  id: string;
  account: string;
  policy: { mode: SpotifyPolicy; minimum_ms: number };
  revision: number;
  approved: boolean;
  stale: boolean;
  expires_at: number;
  unresolved: number;
  keep: number;
  replays: number;
  excluded: number;
  report: SpotifyReport;
}

export type SpotifyDecision = "review" | "keep" | "new_recording" | "replay" | "exclude";

export interface SpotifyTimestampSample {
  exported_at: string;
  offline?: boolean;
  offline_status: string;
  offline_unix_ms?: number;
}

export interface SpotifyPlanGroup {
  timestamp_samples?: SpotifyTimestampSample[];
  id: number;
  title: string;
  artist: string;
  album: string;
  flags: number;
  target_flags?: number;
  suggested_track: number | null;
  selected_track: number | null;
  observations: number;
  decision: SpotifyDecision;
}

interface SpotifyPlanPage { groups: SpotifyPlanGroup[]; next?: number }
interface SpotifyPlanFile { sha256: string; bytes: number; records: number }
export interface SpotifyConfirmation { token: string; revision: number; expires_at: number }

export interface SpotifyExecution {
  enabled: boolean;
  started: boolean;
  retired: boolean;
  state: "ready" | "running" | "cancel_requested" | "paused" | "review_required" | "completed" | "failed";
  committed: number;
  replayed: number;
  excluded: number;
  pending: number;
  conflicts: number;
  failures: number;
  message?: string;
  simulation?: boolean;
}

const plansEndpoint = "/apis/spotify-history/plans";

async function requestPlan<T>(path: string, body?: object, method?: string): Promise<T> {
  const response = await fetch(plansEndpoint + path, {
    method: method ?? (body ? "POST" : "GET"),
    headers: { ...previewHeaders, ...(body ? { "Content-Type": "application/json" } : {}) },
    body: body ? JSON.stringify(body) : undefined,
  });
  await requirePreviewResponse(response);
  return response.status === 204 ? undefined as T : response.json();
}

export const spotifyPlans = {
  list: () => requestPlan<string[]>(""),
  get: (id: string) => requestPlan<SpotifyPlan>("/" + encodeURIComponent(id)),
  files: (id: string) => requestPlan<SpotifyPlanFile[]>("/" + encodeURIComponent(id) + "/files"),
  groups: (id: string, after: number) => requestPlan<SpotifyPlanPage>("/" + encodeURIComponent(id) + "/groups?after=" + after),
  decide: (id: string, group: number, revision: number, action: SpotifyDecision, track?: number) =>
    requestPlan<SpotifyPlan>("/" + encodeURIComponent(id) + "/groups/" + group, { revision, action, track }),
  challenge: (id: string, revision: number) => requestPlan<SpotifyConfirmation>("/" + encodeURIComponent(id) + "/challenge", { revision }),
  confirm: (id: string, confirmation: SpotifyConfirmation) =>
    requestPlan<SpotifyPlan>("/" + encodeURIComponent(id) + "/confirm", { revision: confirmation.revision, token: confirmation.token }),
  abandon: (id: string, revision: number) => requestPlan<void>("/" + encodeURIComponent(id) + "/abandon", { revision }),
  execution: (id: string) => requestPlan<SpotifyExecution>("/" + encodeURIComponent(id) + "/execution"),
  execute: (id: string, revision: number, action: "start" | "cancel" | "retire", scenario?: string) =>
    requestPlan<SpotifyExecution>("/" + encodeURIComponent(id) + "/execution/" + action, { revision, scenario }),
  discard: (id: string) => requestPlan<void>("/" + encodeURIComponent(id), undefined, "DELETE"),
};
