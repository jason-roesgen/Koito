import { randomUUID } from "node:crypto";
import type { IncomingMessage } from "node:http";
import type { WrappedEditionDetail, WrappedEdition } from "./api/wrappedArchive";
import type { WrappedYear } from "./api/wrapped";

export function syntheticWrappedArchive(wrapped: (params: URLSearchParams) => WrappedYear | null) {
  const editions = new Map<string, WrappedEditionDetail>();
  return async (path: string, params: URLSearchParams, request: IncomingMessage, send: (value: unknown, status?: number) => void) => {
    const id = path.split("/")[2];
    const current = id ? editions.get(id) : undefined;
    if (id && !current) return send({ error: "Edition not found" }, 404);
    if (request.method === "GET") {
      return send(current ?? [...editions.values()].reverse().map(entry => entry.edition));
    }
    if (request.method === "DELETE" && current) {
      editions.delete(current.edition.id);
      return send(null, 204);
    }
    if (request.method !== (id ? "PATCH" : "POST")) return send({ error: "Unsupported archive request" }, 405);
    let raw = "";
    try {
      for await (const chunk of request) {
        raw += chunk.toString();
        if (raw.length > 2048) return send({ error: "Edition request too large" }, 413);
      }
      const body = JSON.parse(raw);
      const name = typeof body.name === "string" ? body.name.trim() : "";
      if (!name || Array.from(name).length > 100 || /[\u0000-\u001f\u007f]/.test(name)) return send({ error: "Invalid edition name" }, 400);
      if (current) {
        current.edition.name = name;
        return send(null, 204);
      }
      if (editions.size >= 32) return send({ error: "The synthetic archive is full" }, 409);
      const report = wrapped(new URLSearchParams({ year: String(body.year), rank_by: body.rank_by, tz: params.get("tz") || "UTC" }));
      if (!report) return send({ error: "Invalid year or ranking metric" }, 400);
      const generated = new Date();
      const cutoff = new Date(Math.min(Date.parse(report.period.end_exclusive), Math.floor(Date.parse(report.period.as_of) / 1000) * 1000 + 1000));
      const edition: WrappedEdition = {
        id: randomUUID(), name, generated_at: generated.toISOString(), archive_version: 1,
        annual_schema_version: report.schema_version, application_version: "dev", year: report.period.year, timezone: report.period.timezone,
        cutoff_exclusive: cutoff.toISOString(), observed_through: report.period.as_of, calendar_year_complete: report.period.calendar_year_complete,
        rank_by: report.rank_by, source_scope: "legacy_instance_all_recorded", totals: report.totals, storage_bytes: 0,
      };
      const snapshot: WrappedEditionDetail["snapshot"] = {
        report, methodologies: { wrapped_annual: 1, certification_analytics: 1, album_score: 1 },
        thresholds: { play_step: 200, platinum_play_step: 400, diamond_play_step: 1000,
          gold_time_seconds: 500 * 60, platinum_time_seconds: 1000 * 60, diamond_time_step_seconds: 2500 * 60,
          repeat_minimum_plays: report.listening_evolution.repeat_minimum_plays, daily_minimum_plays: report.listening_evolution.daily_minimum_plays },
        sources: { scope: "legacy_instance_all_recorded", breakdown_basis: "raw_recorded_client", breakdown: [
          { client: "synthetic", plays: report.totals.plays, estimated_seconds: report.totals.estimated_seconds },
        ] },
        metadata: { tracks: {}, editions: {} },
      };
      edition.storage_bytes = Buffer.byteLength(JSON.stringify(snapshot));
      editions.set(edition.id, { edition, snapshot: structuredClone(snapshot) });
      send(edition, 201);
    } catch {
      send({ error: "Invalid Wrapped edition request" }, 400);
    }
  };
}
