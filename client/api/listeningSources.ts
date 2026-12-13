export type ListeningSource = "navidrome" | "spotify" | "unknown";

export interface SourceActivity {
  plays: number;
  measured: number;
  first: number | null;
  latest: number | null;
}
export interface SourceGroupKey {
  source: ListeningSource;
  client: string;
}
export type SourceGroup = SourceGroupKey & SourceActivity;
export type SourceSummary = SourceActivity & { source: ListeningSource; configured_keys: number };
export interface SourceConnection {
  id: number;
  label: string;
  revision: string;
  source: "navidrome" | "unknown";
}
export interface SourceOverview {
  sources: SourceSummary[];
  groups: SourceGroup[];
  groups_more: boolean;
  connections: SourceConnection[];
  total: number;
}
export interface SourceSelection {
  mode: "groups" | "unclassified";
  destination: ListeningSource;
  groups?: SourceGroupKey[];
}
export type SourcePreview = SourceActivity & {
  preview_id: string;
  destination: ListeningSource;
  groups: SourceGroup[];
  groups_more: boolean;
};

const endpoint = "/apis/web/v1/listening-sources";

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(endpoint + path, { credentials: "same-origin", ...init });
  if (!res.ok) {
    const body = await res.json().catch(() => undefined);
    throw new Error(body?.error || "The listening sources request failed.");
  }
  return res.status === 204 ? undefined as T : res.json();
}

function send<T>(path: string, method: "POST" | "PATCH", body: unknown) {
  return request<T>(path, {
    method,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
}

export const loadListeningSources = (page: number, signal?: AbortSignal) =>
  request<SourceOverview>("?page=" + page, { signal });
export const previewListeningSources = (selection: SourceSelection) =>
  send<SourcePreview>("/preview", "POST", selection);
export const confirmListeningSources = (preview_id: string) =>
  send<{ updated: number }>("/confirm", "POST", { preview_id, confirm: true });
export const saveListeningConnection = (id: number, source: SourceConnection["source"], revision: string) =>
  send<void>("/connections/" + id, "PATCH", { source, revision });
