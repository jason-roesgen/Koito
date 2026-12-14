import test from "node:test";
import assert from "node:assert/strict";
import { demoSpotifyHistory } from "./spotifyHistoryDemo.ts";

test("fictional files demonstrate multi-year observations, repeats, and review signals", () => {
  const report = demoSpotifyHistory("completed", 0, ["early", "recent", "overlap"]);
  assert.equal(report.earliest, "2019-04-02T10:00:00Z");
  assert.match(report.latest, /^2026/);
  assert.equal(report.eligible, 7);
  assert.equal(report.repeated, 2);
  assert.equal(report.recognized, 1);
  assert.equal(report.cross_source, 1);
  assert.equal(report.same_second, 2);
  assert.equal(report.eligible, report.repeated + report.recognized + report.new + report.review);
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
