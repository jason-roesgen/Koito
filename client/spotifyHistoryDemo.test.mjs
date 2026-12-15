import test from "node:test";
import assert from "node:assert/strict";
import { demoSpotifyHistory } from "./spotifyHistoryDemo.ts";

test("fictional files demonstrate multi-year observations, repeats, and review signals", () => {
  const report = demoSpotifyHistory("completed", 0, ["early", "recent", "overlap"]);
  assert.equal(report.earliest, "2019-04-02T10:00:00Z");
  assert.match(report.latest, /^2026/);
  assert.equal(report.eligible, 9);
  assert.equal(report.repeated, 2);
  assert.equal(report.recognized, 0);
  assert.equal(demoSpotifyHistory("completed", 0, ["recent"]).recognized, 1);
  assert.equal(demoSpotifyHistory("completed", 0, ["recent"], false).recognized, 0);
  assert.equal(report.cross_source, 2);
  assert.equal(report.same_second, 5);
  assert.equal(report.eligible, report.repeated + report.recognized + report.new + report.review);
});

test("fictional offline observations surface the timestamp and conflict evidence", () => {
  const groups = [];
  demoSpotifyHistory("completed", 0, ["recent"], true, groups);
  const offline = groups.filter(group => group.title === "Offline Signals");
  assert.equal(offline.length, 2);
  assert.equal(offline[0].flags & 16, 16);
  assert.equal(offline[0].timestamp_samples[0].offline_unix_ms, Date.parse("2026-09-07T21:04:22.250Z"));
  assert.equal(offline[1].timestamp_samples[0].offline_status, "malformed");
});

test("minimum and positive policies react to duration without crediting unsupported media", () => {
  const selection = ["early", "recent"];
  const positive = demoSpotifyHistory("positive", 0, selection);
  const minimum = demoSpotifyHistory("minimum", 30000, selection);
  assert.equal(positive.excluded.unsupported_media, 1);
  assert.equal(positive.excluded.zero_duration, 1);
  assert.equal(positive.excluded.missing_duration, 1);
  assert.equal(positive.eligible_skipped, 2);
  assert.equal(minimum.eligible_skipped, 1);
  assert.equal(minimum.excluded.below_minimum, 1);
  assert.equal(demoSpotifyHistory("minimum", 0, selection), undefined);
  assert.equal(demoSpotifyHistory("completed", 0, ["unknown-file"]), undefined);
});

test("preview requires a complete terminal report and propagates server errors", async () => {
  const { readSpotifyPreview } = await import("./api/spotifyPreview.ts");
  const progress = { analyzed: 1, eligible: 1 };
  const report = demoSpotifyHistory("completed", 0, ["recent"]);
  const lines = JSON.stringify({ progress }) + "\n";
  const terminal = JSON.stringify({ report }) + "\n";
  const observed = [];
  assert.deepEqual(await readSpotifyPreview(new Response(lines + terminal), value => observed.push(value)), report);
  assert.deepEqual(observed, [progress]);
  await assert.rejects(readSpotifyPreview(new Response(lines), () => {}), /before a report/);
  await assert.rejects(readSpotifyPreview(new Response(lines + terminal.slice(0, -2)), () => {}), /before a report/);
  await assert.rejects(readSpotifyPreview(new Response(lines + '{"error":"failed"}\n'), () => {}), /failed/);
  await assert.rejects(readSpotifyPreview(new Response(terminal + lines), () => {}), /after the preview report/);
  const closed = new ReadableStream({
    start(controller) { controller.enqueue(new TextEncoder().encode(lines)); },
    pull(controller) { controller.error(new Error("disconnected")); },
  });
  await assert.rejects(readSpotifyPreview(new Response(closed), () => {}), /disconnected/);
});
