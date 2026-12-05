import assert from "node:assert/strict";
import test from "node:test";
import { demoIdentity } from "../../wrappedDemoIdentity.ts";

test("identity uses civil dates, counts a first play once, and groups repeated DST hours", () => {
  const image = { large: "" };
  const artist = { id: 1, name: "One", image };
  const track = { id: 1, title: "Test", image, artists: [artist] };
  const dates = new Intl.DateTimeFormat("en-CA", { dateStyle: "short", timeZone: "Europe/Berlin" });
  const times = [
    "2024-10-25T22:00:00Z", "2024-10-26T00:00:00Z", "2024-10-26T07:00:00Z",
    "2024-10-27T00:00:00Z", "2024-10-27T01:00:00Z", "2024-10-27T11:00:00Z",
    "2024-10-27T23:00:00Z", "2024-10-28T00:00:00Z", "2024-10-28T04:00:00Z",
  ];
  const rows = times.toReversed().map(time => ({ track, time }));
  const result = demoIdentity(rows, [...rows, rows.at(-1)], [track], [artist], () => 180,
    2024, new Date("2025-01-02T00:00:00Z"), dates, "plays", [], { forgotten: [] });
  assert.equal(result.first_plays, 1);
  assert.equal(result.repeat_plays, 8);
  assert.equal(result.effective_tracks, 1);
  assert.equal(result.longest_streak.days, 3);
  assert.equal(result.days.length, 366);
  assert.equal(result.hourly_plays[2], 3);
  assert.equal(result.dayparts[0].plays, 2);
  assert.equal(result.dayparts[1].plays, 1);
  assert.deepEqual(result.obsessions, [{ track_id: 1, start: "2024-10-26", end: "2024-10-28", days: 3, plays: 9 }]);
  assert.equal(result.most_obsessive_month.obsession_days, 3);
  assert.equal(result.dominant, null);
});
