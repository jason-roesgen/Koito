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
    generation: NonNullable<WrappedYear["generation"]>;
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

export const personalPreviewURL = (id: string) =>
  `${personalEditionPath}/preview/${encodeURIComponent(id)}`;

export class WrappedArchiveRequestError extends Error {
  constructor(message: string, readonly status: number) {
    super(message);
  }
}

async function throwArchiveFailure(response: Response): Promise<never> {
  const body = await response.json().catch(() => null);
  throw new WrappedArchiveRequestError(body?.error || "Wrapped archive request failed.", response.status);
}

async function request<T>(url: string, options: RequestInit = {}): Promise<T> {
  const result = await fetch(url, { ...options, cache: "no-store" });
  if (!result.ok) {
    await throwArchiveFailure(result);
  }
  return result.status === 204 ? undefined as T : await result.json() as T;
}

function post<T>(url: string, payload: object, signal?: AbortSignal) {
  return request<T>(url, {
    method: "POST", signal,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
}

export function previewPersonalWrapped(options: PersonalWrappedOptions, timezone: string, signal?: AbortSignal) {
  return post<PersonalWrappedPreview>(`${personalEditionPath}/preview?${new URLSearchParams({ tz: timezone })}`, options, signal);
}

// Studio loads the report once through the owner-bound preview URL.
export async function stagePersonalWrapped(options: PersonalWrappedOptions, timezone: string, signal?: AbortSignal) {
  const response = await fetch(`${personalEditionPath}/preview?${new URLSearchParams({ tz: timezone })}`, {
    method: "POST", signal, cache: "no-store",
    headers: { "Content-Type": "application/json", Prefer: "return=minimal" },
    body: JSON.stringify(options),
  });
  if (!response.ok) await throwArchiveFailure(response);
  const location = response.headers.get("Location");
  const reference = location?.split("/").at(-1);
  if (!reference || location !== personalPreviewURL(reference) ||
      !/^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i.test(reference)) {
    throw new WrappedArchiveRequestError("The server did not return a preview reference.", 502);
  }
  return reference;
}

export function savePersonalWrapped(reference: string, name: string, signal?: AbortSignal) {
  return post<PersonalWrappedEdition>(personalEditionPath, { reference, name }, signal);
}

export const listPersonalWrapped = (signal: AbortSignal) =>
  request<PersonalWrappedEdition[]>(personalEditionPath, { signal });

export const deletePersonalWrapped = (id: string, signal?: AbortSignal) =>
  request<void>(personalEditionURL(id), { method: "DELETE", signal });

export const discardPersonalWrappedPreview = (id: string, signal?: AbortSignal) =>
  request<void>(personalPreviewURL(id), { method: "DELETE", signal });
