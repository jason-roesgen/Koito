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
    sources?: { scope: string; breakdown_basis: string; breakdown: { client: string; plays: number; estimated_seconds: number }[] };
    metadata: { navidrome_observed_at?: string; tracks: Record<number, unknown>; editions: Record<string, unknown> };
  };
};

export const editionPath = "/apis/web/v1/wrapped/editions";
export const browserTimezone = () => Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";

export async function loadWrappedView(request: Request): Promise<{ report: WrappedYear; saved?: WrappedEditionDetail }> {
  const params = new URL(request.url).searchParams;
  const edition = params.get("edition");
  if (edition) {
    const response = await fetch(`${editionPath}/${encodeURIComponent(edition)}`, { signal: request.signal });
    if (!response.ok) throw new Response("Couldn’t open this saved edition.", { status: response.status });
    const saved: WrappedEditionDetail = await response.json();
    if (saved.edition.archive_version !== 1 || saved.snapshot.report.schema_version !== 1) {
      throw new Response("This edition requires a newer Wrapped reader.", { status: 422 });
    }
    return { report: saved.snapshot.report, saved };
  }
  const query = new URLSearchParams({ tz: browserTimezone() });
  for (const key of ["year", "rank_by"]) {
    const value = params.get(key);
    if (value) query.set(key, value);
  }
  const response = await fetch(`/apis/web/v1/wrapped?${query}`, { signal: request.signal });
  if (!response.ok) throw new Response("Couldn’t load this Wrapped year.", { status: response.status });
  return { report: await response.json() as WrappedYear };
}

export function wrappedViewQuery(report: WrappedYear, saved?: WrappedEdition, chapter?: string) {
  const query = new URLSearchParams(saved ? { edition: saved.id } : { year: String(report.period.year), rank_by: report.rank_by });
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
