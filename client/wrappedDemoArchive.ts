import { randomUUID } from "node:crypto";
import type { IncomingMessage } from "node:http";
import { analyticsSources, readDurationMode, type AnalyticsSource, type DurationBreakdown } from "./api/analytics";
import type { WrappedEditionDetail, WrappedEdition } from "./api/wrappedArchive";
import type { WrappedYear } from "./api/wrapped";
import type { PersonalWrappedOptions } from "./api/wrappedPersonalArchive";

export function syntheticWrappedArchive(
  wrapped: (params: URLSearchParams, personal?: PersonalWrappedOptions) => WrappedYear | null,
  breakdown: (report: WrappedYear) => { source: AnalyticsSource; duration: DurationBreakdown }[],
) {
  const editions = new Map<string, WrappedEditionDetail>();
  const previews = new Map<string, { detail: WrappedEditionDetail; expires: number }>();

  function build(report: WrappedYear, name: string): WrappedEditionDetail {
    const personal = report.generation;
    const generated = new Date();
    const cutoff = new Date(Math.min(Date.parse(report.period.end_exclusive), Math.floor(Date.parse(report.period.as_of) / 1000) * 1000 + 1000));
    const edition: WrappedEdition = {
      id: randomUUID(), name, generated_at: generated.toISOString(), archive_version: personal ? 2 : 1,
      annual_schema_version: report.schema_version, application_version: "dev", year: report.period.year, timezone: report.period.timezone,
      cutoff_exclusive: personal?.cutoff_exclusive ?? cutoff.toISOString(),
      observed_through: report.period.as_of, calendar_year_complete: report.period.calendar_year_complete,
      rank_by: report.rank_by, source_scope: personal ? "personal" : "legacy_instance_all_recorded", totals: report.totals, storage_bytes: 0,
      ...(personal && {
        selected_sources: report.sources, duration_mode: personal.duration_mode, duration: report.duration,
        saved_at: generated.toISOString(), start: report.period.start, end_exclusive: report.period.end_exclusive,
      }),
    };
    const snapshot: WrappedEditionDetail["snapshot"] = {
      report, methodologies: personal?.methodologies ?? { wrapped_annual: 1, certification_analytics: 1, album_score: 1 },
      thresholds: { play_step: 200, platinum_play_step: 400, diamond_play_step: 1000,
        gold_time_seconds: 500 * 60, platinum_time_seconds: 1000 * 60, diamond_time_step_seconds: 2500 * 60,
        repeat_minimum_plays: report.listening_evolution.repeat_minimum_plays, daily_minimum_plays: report.listening_evolution.daily_minimum_plays },
      sources: personal ? { scope: "personal", breakdown_basis: "listening_event_source", selected_sources: report.sources,
        breakdown: [], classified_breakdown: breakdown(report) }
        : { scope: "legacy_instance_all_recorded", breakdown_basis: "raw_recorded_client", breakdown: [
          { client: "synthetic", plays: report.totals.plays, estimated_seconds: report.totals.estimated_seconds },
        ] },
      metadata: { tracks: {}, editions: {} },
    };
    edition.storage_bytes = Buffer.byteLength(JSON.stringify(snapshot));
    return structuredClone({ edition, snapshot });
  }

  let seeded = false;
  function seed() {
    if (seeded) return;
    seeded = true;
    const params = new URLSearchParams({ year: "2026", tz: "Europe/Berlin" });
    const legacy = wrapped(params);
    const personal = wrapped(params, { year: 2026, sources: ["navidrome", "spotify"], duration_mode: "hybrid", rank_by: "plays" });
    if (legacy) {
      const detail = build(legacy, "Fictional legacy recap");
      editions.set(detail.edition.id, detail);
    }
    if (personal) {
      const detail = build(personal, "Fictional Navidrome + Spotify recap");
      editions.set(detail.edition.id, detail);
    }
  }

  return async (path: string, params: URLSearchParams, request: IncomingMessage, send: (value: unknown, status?: number, headers?: Record<string, string>) => void) => {
    seed();
    for (const [id, staged] of previews) if (Date.now() >= staged.expires) previews.delete(id);
    const [, collection, operation, reference] = path.split("/");
    const personal = collection === "personal-editions";
    const preview = personal && operation === "preview";
    const saved = !preview && operation ? editions.get(operation) : undefined;
    const missing = () => send({ error: "Edition not found" }, 404);
    if (!preview && operation && (!saved || saved.edition.archive_version !== (personal ? 2 : 1))) return missing();

    const review = reference ? previews.get(reference) : undefined;
    const sendPreview = (staged: NonNullable<typeof review>, status?: number) =>
      send({ reference: staged.detail.edition.id, expires_at: new Date(staged.expires).toISOString(), report: staged.detail.snapshot.report }, status);
    if (request.method === "GET") {
      if (preview) return review ? sendPreview(review) : missing();
      if (personal && saved && params.get("view") === "report") {
        return send({ edition: saved.edition, report: saved.snapshot.report });
      }
      return send(saved ?? [...editions.values()].reverse().map(entry => entry.edition)
        .filter(edition => edition.archive_version === (personal ? 2 : 1)));
    }
    if (request.method === "DELETE") {
      if (preview && review && reference) previews.delete(reference);
      else if (saved) editions.delete(saved.edition.id);
      else return missing();
      return send(null, 204);
    }
    if (request.method !== (saved && !personal ? "PATCH" : "POST") || (preview && reference) || (personal && saved)) {
      return send({ error: "Unsupported archive request" }, 405);
    }
    let raw = "";
    try {
      for await (const chunk of request) {
        raw += chunk.toString();
        if (raw.length > 2048) return send({ error: "Edition request too large" }, 413);
      }
      const body = JSON.parse(raw);
      const filters = new URLSearchParams({ year: String(body.year), rank_by: body.rank_by ?? "plays", tz: params.get("tz") || "UTC" });
      if (preview) {
        const mode = readDurationMode(body.duration_mode ?? "estimated");
        const sources = body.sources ?? [];
        if (!mode || !Array.isArray(sources) || sources.some(source => !analyticsSources.includes(source))) {
          return send({ error: "Invalid source scope or duration method" }, 400);
        }
        if (previews.size >= 2) return send({ error: "Save or discard a preview, or wait for it to expire." }, 409);
        const report = wrapped(filters, { year: body.year, sources: analyticsSources.filter(source => sources.includes(source)),
          duration_mode: mode, rank_by: body.rank_by ?? "plays" });
        if (!report) return send({ error: "Invalid year or ranking metric" }, 400);
        const detail = build(report, "");
        const staged = { detail, expires: Date.now() + 600_000 };
        previews.set(detail.edition.id, staged);
        if (request.headers.prefer === "return=minimal") return send(undefined, 201, {
          Location: `/apis/web/v1/wrapped/personal-editions/preview/${detail.edition.id}`,
          "Preference-Applied": "return=minimal",
        });
        return sendPreview(staged, 201);
      }
      const name = typeof body.name === "string" ? body.name.trim() : "";
      if (!name || Array.from(name).length > 100 || /[\u0000-\u001f\u007f]/.test(name)) return send({ error: "Invalid edition name" }, 400);
      if (saved) {
        saved.edition.name = name;
        return send(null, 204);
      }
      if (personal) {
        const existing = editions.get(body.reference);
        if (existing?.edition.archive_version === 2) return send(existing.edition, 200);
        const staged = previews.get(body.reference);
        if (!staged) return missing();
        if (editions.size >= 32) return send({ error: "The synthetic archive is full" }, 409);
        const edition = { ...staged.detail.edition, name, saved_at: new Date().toISOString() };
        editions.set(edition.id, { ...staged.detail, edition });
        previews.delete(edition.id);
        return send(edition, 201);
      }
      if (editions.size >= 32) return send({ error: "The synthetic archive is full" }, 409);
      const report = wrapped(filters);
      if (!report) return send({ error: "Invalid year or ranking metric" }, 400);
      const detail = build(report, name);
      editions.set(detail.edition.id, detail);
      send(detail.edition, 201);
    } catch {
      send({ error: "Invalid Wrapped edition request" }, 400);
    }
  };
}
