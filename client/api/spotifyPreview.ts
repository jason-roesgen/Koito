export type SpotifyPolicy = "completed" | "minimum" | "positive";

export interface SpotifyReport {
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

export async function previewSpotify(
  account: string, files: File[], demoFiles: string[] | undefined, policy: SpotifyPolicy, minimumMS: number,
  signal: AbortSignal, onProgress: (value: SpotifyProgress) => void,
): Promise<SpotifyReport> {
  const query = new URLSearchParams({ policy, account });
  if (policy === "minimum") query.set("minimum_ms", String(minimumMS));
  const body = new FormData();
  if (demoFiles) {
    for (const value of demoFiles) query.append("demo_file", value);
  } else {
    for (const file of files) body.append("history", file);
  }
  const res = await fetch("/apis/spotify-history/preview?" + query, {
    method: "POST", credentials: "same-origin", headers: { "X-Koito-Spotify-Preview": "1" }, body, signal,
  });
  if (!res.ok) {
    const data = await res.json().catch(() => undefined) as PreviewMessage | undefined;
    throw new Error(data?.error ?? "Could not preview the selected history.");
  }
  return readSpotifyPreview(res, onProgress);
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
