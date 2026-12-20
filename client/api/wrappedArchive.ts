import { wrappedViewFailure } from "./wrappedPremiere";
import { personalEditionURL, personalPreviewURL, type PersonalWrappedEdition, type PersonalWrappedPreview } from "./wrappedPersonalArchive";
import type { AnalyticsSource, DurationBreakdown } from "./analytics";
import type { WrappedYear } from "./wrapped";

export type WrappedEdition = {
  id: string; name: string; generated_at: string; archive_version: number;
  annual_schema_version: number; application_version: string; year: number; timezone: string;
  cutoff_exclusive: string; observed_through: string; calendar_year_complete: boolean;
  rank_by: WrappedYear["rank_by"]; source_scope?: string; totals: WrappedYear["totals"]; storage_bytes: number;
};

export type WrappedEditionDetail = {
  edition: WrappedEdition;
  snapshot: {
    report: WrappedYear; methodologies: Record<string, number>; thresholds: Record<string, number>;
    sources?: {
      scope: string; breakdown_basis: string; breakdown: { client: string; plays: number; estimated_seconds: number }[];
      selected_sources?: AnalyticsSource[]; classified_breakdown?: { source: AnalyticsSource; duration: DurationBreakdown }[];
    };
    metadata: { navidrome_observed_at?: string; tracks: Record<number, unknown>; editions: Record<string, unknown> };
  };
};

export const editionPath = "/apis/web/v1/wrapped/editions";
export const browserTimezone = () => Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";

export type WrappedView = { report: WrappedYear; edition?: WrappedEdition; saved?: WrappedEditionDetail; preview?: PersonalWrappedPreview };

export const isPersonalEdition = (edition: WrappedEdition): edition is PersonalWrappedEdition =>
  edition.archive_version === 2;

export async function loadWrappedView(request: Request, includeArchive = false): Promise<WrappedView> {
  const params = new URL(request.url).searchParams;
  const edition = params.get("edition");
  const previewID = params.get("preview");
  const archiveVersion = params.get("archive");
  const options = { signal: request.signal, cache: "no-store" } as const;
  if ((edition && previewID) || (archiveVersion !== null && (archiveVersion !== "2" || !edition))) {
    throw new Response("Invalid Wrapped edition link.", { status: 400 });
  }
  if (previewID) {
    const response = await fetch(personalPreviewURL(previewID), options);
    if (!response.ok) return wrappedViewFailure(response, response.status === 404
      ? "This preview is unavailable. Open its saved edition or generate a new preview in Studio."
      : "Couldn’t open this Wrapped preview.");
    const preview: PersonalWrappedPreview = await response.json();
    if (preview.report.schema_version !== 1 || preview.report.generation?.scope !== "personal") {
      throw new Response("This preview requires a newer Wrapped reader.", { status: 422 });
    }
    return { report: preview.report, preview };
  }
  if (edition) {
    const personal = archiveVersion === "2";
    const reportOnly = personal && !includeArchive;
    const path = personal ? personalEditionURL(edition) + (reportOnly ? "?view=report" : "")
      : `${editionPath}/${encodeURIComponent(edition)}`;
    const response = await fetch(path, options);
    if (!response.ok) return wrappedViewFailure(response, "Couldn’t open this saved edition.");
    const value: WrappedEditionDetail | { edition: WrappedEdition; report: WrappedYear } = await response.json();
    const report = "snapshot" in value ? value.snapshot.report : value.report;
    if (value.edition.archive_version !== (personal ? 2 : 1) || report?.schema_version !== 1 ||
        (personal && report.generation?.scope !== "personal")) {
      throw new Response("This edition requires a newer Wrapped reader.", { status: 422 });
    }
    return { report, edition: value.edition, saved: includeArchive && "snapshot" in value ? value : undefined };
  }
  const query = new URLSearchParams({ tz: browserTimezone() });
  for (const key of ["year", "rank_by"]) {
    const value = params.get(key);
    if (value) query.set(key, value);
  }
  const response = await fetch(`/apis/web/v1/wrapped?${query}`, options);
  if (!response.ok) return wrappedViewFailure(response, "Couldn’t load this Wrapped year.");
  return { report: await response.json() as WrappedYear };
}

export function wrappedEditionQuery(edition: Pick<WrappedEdition, "id" | "archive_version">) {
  const query = new URLSearchParams({ edition: edition.id });
  if (edition.archive_version === 2) query.set("archive", "2");
  return `?${query}`;
}

export function wrappedViewQuery(report: WrappedYear, saved?: WrappedEdition, chapter?: string, preview?: PersonalWrappedPreview) {
  const query = new URLSearchParams(saved ? wrappedEditionQuery(saved)
    : preview ? { preview: preview.reference } : { year: String(report.period.year), rank_by: report.rank_by });
  if (chapter) query.set("chapter", chapter);
  return `?${query}`;
}

export function downloadWrappedJSON(value: WrappedYear | WrappedEditionDetail, filename: string) {
  const url = URL.createObjectURL(new Blob([JSON.stringify(value, null, 2)], { type: "application/json" }));
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  link.click();
  window.setTimeout(() => URL.revokeObjectURL(url), 3000);
}

export const wrappedJSONName = (report: WrappedYear, edition?: WrappedEdition) =>
  `koito-wrapped-${report.period.year}-${report.rank_by}${edition ? `-${edition.id}` : ""}.json`;
