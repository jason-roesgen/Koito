import type { AnalyticsSource, DurationBreakdown, DurationMode } from "./analytics";
import type { WrappedYear } from "./wrapped";
import type { WrappedEdition } from "./wrappedArchive";

export type PersonalWrappedEdition = WrappedEdition & {
  archive_version: 2;
  source_scope: "personal";
  selected_sources: AnalyticsSource[];
  duration_mode: DurationMode;
  duration: DurationBreakdown;
  saved_at: string;
  start: string;
  end_exclusive: string;
};

export type PersonalWrappedPreview = {
  reference: string;
  expires_at: string;
  report: WrappedYear & {
    sources: AnalyticsSource[];
    duration: DurationBreakdown;
    generation: { scope: "personal"; cutoff_exclusive: string };
  };
};

export type PersonalWrappedOptions = {
  year: number;
  rank_by: WrappedYear["rank_by"];
  duration_mode: DurationMode;
  sources: AnalyticsSource[];
};

export const personalEditionPath = "/apis/web/v1/wrapped/personal-editions";
export const personalEditionURL = (id: string) => `${personalEditionPath}/${encodeURIComponent(id)}`;

async function request<T>(url: string, options: RequestInit = {}): Promise<T> {
  const result = await fetch(url, { ...options, cache: "no-store" });
  if (!result.ok) {
    const body = await result.json().catch(() => null);
    throw new Error(body?.error || "Wrapped archive request failed.");
  }
  return result.status === 204 ? undefined as T : await result.json() as T;
}

function post<T>(url: string, payload: object) {
  return request<T>(url, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
}

export function previewPersonalWrapped(options: PersonalWrappedOptions, timezone: string) {
  return post<PersonalWrappedPreview>(`${personalEditionPath}/preview?${new URLSearchParams({ tz: timezone })}`, options);
}

export function savePersonalWrapped(reference: string, name: string) {
  return post<PersonalWrappedEdition>(personalEditionPath, { reference, name });
}

export const listPersonalWrapped = (signal: AbortSignal) =>
  request<PersonalWrappedEdition[]>(personalEditionPath, { signal });

export const deletePersonalWrapped = (id: string) =>
  request<void>(personalEditionURL(id), { method: "DELETE" });

export const discardPersonalWrappedPreview = (id: string) =>
  request<void>(`${personalEditionPath}/preview/${encodeURIComponent(id)}`, { method: "DELETE" });
