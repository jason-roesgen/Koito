import assert from "node:assert/strict";
import { Readable } from "node:stream";
import test from "node:test";
import { syntheticListeningSources } from "./listeningSourcesDemo.ts";

function session() {
  const handler = syntheticListeningSources();
  return async (method = "GET", suffix = "", body, search = "") => {
    const request = Readable.from(body === undefined ? [] : [Buffer.from(JSON.stringify(body))]);
    request.method = method;
    let result;
    await handler("listening-sources" + suffix, new URLSearchParams(search), request,
      (value, status = 200) => { result = { value, status }; });
    return result;
  };
}

test("a preview groups raw labels and changes nothing before explicit confirmation", async () => {
  const send = session();
  const { value: initial } = await send();
  assert.equal(initial.sources.find(s => s.source === "navidrome").plays, 0);
  assert(initial.groups.some(g => g.client === ""));
  assert.equal(initial.groups.filter(g => g.client === "Shared player").length, 2);
  const { value: pending } = await send("POST", "/preview", {
    mode: "groups", destination: "navidrome", groups: [initial.groups.find(g => g.client === "Shared player" && g.source === "unknown").id],
  });
  assert.equal(pending.plays, 6);
  assert.deepEqual((await send()).value, initial);
  assert.equal((await send("POST", "/confirm", { preview_id: pending.preview_id, confirm: false })).status, 400);
  assert.deepEqual((await send("POST", "/confirm", { preview_id: pending.preview_id, confirm: true })).value, { updated: 6 });
  assert.equal((await send("POST", "/confirm", { preview_id: pending.preview_id, confirm: true })).status, 409);
  const { value: after } = await send();
  assert.equal(after.total, initial.total);
  assert(after.groups.some(g => g.client === "Shared player" && g.source === "spotify" && g.plays === 18));
  const { value: correction } = await send("POST", "/preview", {
    mode: "groups", destination: "unknown", groups: [after.groups.find(g => g.client === "Shared player" && g.source === "navidrome").id],
  });
  assert.equal((await send("POST", "/confirm", { preview_id: correction.preview_id, confirm: true })).status, 200);
  assert.deepEqual((await send()).value, initial);
  assert.deepEqual((await session()()).value, initial);
});

test("demo validates source identifiers, connection values, request scope and pages", async () => {
  const send = session();
  assert.equal((await send("GET", "", undefined, "page=0")).status, 400);
  assert.equal((await send("POST", "/preview", { mode: "unclassified", destination: "unknown" })).status, 400);
  assert.equal((await send("POST", "/preview", { mode: "unclassified", destination: "spotify", user_id: 23 })).status, 400);
  const revision = (await send()).value.connections[0].revision;
  assert.equal((await send("PATCH", "/connections/1", { source: "spotify", revision })).status, 400);
  assert.equal((await send("PATCH", "/connections/32", { source: "navidrome", revision })).status, 404);
  assert.equal((await send("PATCH", "/connections/1", { source: "navidrome", revision })).status, 204);
  assert.equal((await send("PATCH", "/connections/1", { source: "unknown", revision })).status, 409);
  const { value: overview } = await send();
  assert.equal(overview.sources.find(s => s.source === "navidrome").configured_keys, 1);
  assert.equal(overview.sources.find(s => s.source === "navidrome").plays, 0);
  const { value: bulk } = await send("POST", "/preview", { mode: "unclassified", destination: "navidrome" });
  assert.equal(bulk.plays, 260);
  assert.equal((await send("POST", "/confirm", { preview_id: bulk.preview_id, confirm: true })).status, 200);
  assert.equal((await send()).value.sources.find(s => s.source === "spotify").plays, 82);
});

test("demo rejects malformed pagination, connection IDs and group references", async () => {
  const send = session();
  for (const page of ["1.0", "1e1", "0x1", " 1", "100001"]) {
    assert.equal((await send("GET", "", undefined, new URLSearchParams({ page }).toString())).status, 400);
  }
  for (const id of ["0", "-1", "1.0", "2147483648", "abc"]) {
    assert.equal((await send("PATCH", "/connections/" + id, { source: "navidrome", revision: "a".repeat(64) })).status, 400);
  }
  for (const group of ["01:unknown", "9223372036854775808:unknown", "1:bogus", { client: "Navidrome", source: "unknown" }]) {
    assert.equal((await send("POST", "/preview", { mode: "groups", destination: "navidrome", groups: [group] })).status, 400);
  }
  assert.equal((await send("POST", "/preview", { mode: "groups", destination: "navidrome", groups: ["100:unknown"] })).status, 409);
});
