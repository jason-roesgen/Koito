import { createHash, randomUUID } from "node:crypto";
import type { IncomingMessage } from "node:http";
import type {
  ListeningSource, SourceActivity, SourceConnection, SourceGroup,
  SourceOverview, SourceSelection,
} from "./api/listeningSources";

const sourceNames = ["navidrome", "spotify", "unknown"] as const;
const knownSource = (value: unknown): value is ListeningSource =>
  typeof value === "string" && sourceNames.some(source => value === source);

function mergeActivity(rows: SourceActivity[]): SourceActivity {
  return rows.reduce<SourceActivity>((a, b) => ({
    plays: a.plays + b.plays,
    measured: a.measured + b.measured,
    first: a.first === null ? b.first : b.first === null ? a.first : Math.min(a.first, b.first),
    latest: a.latest === null ? b.latest : b.latest === null ? a.latest : Math.max(a.latest, b.latest),
  }), { plays: 0, measured: 0, first: null, latest: null });
}

type FixtureGroup = Omit<SourceGroup, "id">;
const key = (item: FixtureGroup) => JSON.stringify([item.client, item.source]);

function combineGroups(rows: FixtureGroup[], fixtures: FixtureGroup[]): SourceGroup[] {
  const byKey = new Map<string, FixtureGroup[]>();
  for (const row of rows) {
    const id = key(row);
    const same = byKey.get(id);
    if (same) same.push(row);
    else byKey.set(id, [row]);
  }
  return [...byKey.values()].map(items => ({
    id: `${fixtures.indexOf(items[0]) + 1}:${items[0].source}`, client: items[0].client, source: items[0].source, ...mergeActivity(items),
  }));
}

function validSelection(body: Record<string, unknown>): body is SourceSelection & Record<string, unknown> {
  const { destination, mode, groups } = body;
  if (!knownSource(destination) || Object.keys(body).some(field => !["destination", "groups", "mode"].includes(field))) return false;
  if (mode === "unclassified") return destination !== "unknown" && (groups == null || Array.isArray(groups) && groups.length === 0);
  return mode === "groups" && Array.isArray(groups) && groups.length > 0 && groups.length <= 32 &&
    groups.every(group => typeof group === "string" && validGroupID(group, destination));
}

function validGroupID(group: string, destination: ListeningSource) {
  const match = /^([1-9][0-9]{0,18}):(navidrome|spotify|unknown)$/.exec(group);
  return !!match && match[2] !== destination && BigInt(match[1]) <= 9223372036854775807n;
}

export function syntheticListeningSources() {
  const base = 1735689600;
  const groups: FixtureGroup[] = [
    { client: "Navidrome", source: "unknown", plays: 236, measured: 0, first: base, latest: base + 45 * 86400 },
    { client: "Shared player", source: "spotify", plays: 18, measured: 0, first: base + 3 * 86400, latest: base + 40 * 86400 },
    { client: "spotify", source: "spotify", plays: 64, measured: 60, first: base, latest: base + 22 * 86400 },
    { client: "Shared player", source: "unknown", plays: 6, measured: 0, first: base, latest: base + 2 * 86400 },
    { client: "", source: "unknown", plays: 11, measured: 0, first: base + 8 * 86400, latest: base + 30 * 86400 },
    { client: "Fictional-ListenBrainz-Client-With-An-Unusually-Long-Label-For-Testing-Responsive-Wrapping", source: "unknown",
      plays: 7, measured: 1, first: base + 20 * 86400, latest: base + 24 * 86400 },
  ];
  const connections: SourceConnection[] = [
    { id: 1, label: "Fictional home server", revision: "a".repeat(64), source: "unknown" },
    { id: 2, label: "Fictional desktop", revision: "b".repeat(64), source: "unknown" },
  ];
  let pending: { id: string; destination: ListeningSource; groups: FixtureGroup[]; expires: number } | undefined;
  return async (path: string, params: URLSearchParams, req: IncomingMessage, send: (body: unknown, status?: number) => void) => {
    if (path === "listening-sources" && req.method === "GET") {
      const rawPage = params.get("page") || "1";
      const page = Number(rawPage);
      if (!/^[+-]?[0-9]+$/.test(rawPage) || page < 1 || page > 100000) return send({ error: "Invalid client group page." }, 400);
      const combined = combineGroups(groups, groups)
        .sort((a, b) => b.plays - a.plays || a.client.localeCompare(b.client) || a.source.localeCompare(b.source));
      return send({
        total: mergeActivity(groups).plays,
        sources: sourceNames.map(source => ({
          source, configured_keys: source === "unknown" ? 0 : connections.filter(item => item.source === source).length,
          ...mergeActivity(groups.filter(group => group.source === source)),
        })),
        groups: combined.slice((page - 1) * 24, page * 24),
        groups_more: combined.length > page * 24, connections,
      } satisfies SourceOverview);
    }
    const suffix = path.slice("listening-sources/".length);
    const connectionID = /^connections\/([^/]+)$/.exec(suffix);
    if ((suffix === "preview" || suffix === "confirm") ? req.method !== "POST" : !connectionID || req.method !== "PATCH") {
      return send({ error: "Unsupported listening sources request." }, 405);
    }
    const chunks: Buffer[] = [];
    let size = 0;
    let body: Record<string, unknown>;
    try {
      for await (const chunk of req) {
        const buffer = Buffer.from(chunk);
        size += buffer.length;
        if (size > (64 << 10)) return send({ error: "Request too large." }, 400);
        chunks.push(buffer);
      }
      const parsed = JSON.parse(Buffer.concat(chunks).toString());
      if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) throw new Error();
      body = parsed;
    } catch {
      return send({ error: "Invalid listening sources request." }, 400);
    }

    if (connectionID) {
      const id = Number(connectionID[1]);
      if (!/^[+-]?[0-9]+$/.test(connectionID[1]) || id < 1 || id > 2147483647) {
        return send({ error: "Invalid listening connection." }, 400);
      }
      const item = connections.find(c => c.id === id);
      if (Object.keys(body).length !== 2 || typeof body.revision !== "string" || !/^[a-f0-9]{64}$/.test(body.revision) || body.source !== "unknown" && body.source !== "navidrome") {
        return send({ error: "Invalid listening connection." }, 400);
      }
      if (!item) return send({ error: "Connection not found." }, 404);
      if (item.revision !== body.revision) return send({ error: "Connection changed. Review the current attribution before saving." }, 409);
      if (item.source !== body.source) item.revision = createHash("sha256").update(item.revision).digest("hex");
      item.source = body.source;
      return send(null, 204);
    }
    if (suffix === "preview") {
      if (!validSelection(body)) return send({ error: "Invalid source selection." }, 400);
      const selected = new Set<string>();
      for (const id of body.groups ?? []) {
        const [index, source] = id.split(":");
        const group = groups[Number(index) - 1];
        if (!group || group.source !== source) return send({ error: "Client groups changed or are unavailable." }, 409);
        selected.add(key(group));
      }
      const targets = groups.filter(group => body.mode === "unclassified"
        ? group.source === "unknown" : selected.has(key(group)));
      if (!targets.length) return send({ error: "No eligible events match this selection." }, 409);
      pending = { id: randomUUID(), destination: body.destination, groups: targets, expires: Date.now() + 5 * 60_000 };
      const combined = combineGroups(targets, groups);
      return send({ preview_id: pending.id, destination: pending.destination, ...mergeActivity(targets),
        groups: combined.slice(0, 32), groups_more: combined.length > 32 });
    }
    if (body.confirm !== true || Object.keys(body).length !== 2 || typeof body.preview_id !== "string" ||
      !/^[\da-f]{8}-(?:[\da-f]{4}-){3}[\da-f]{12}$/i.test(body.preview_id)) {
      return send({ error: "Explicit confirmation and a preview are required." }, 400);
    }
    if (!pending || pending.id !== body.preview_id || pending.expires <= Date.now()) {
      return send({ error: "Preview unavailable. Review the selection again." }, 409);
    }
    const updated = mergeActivity(pending.groups).plays;
    for (const group of pending.groups) group.source = pending.destination;
    pending = undefined;
    return send({ updated });
  };
}
