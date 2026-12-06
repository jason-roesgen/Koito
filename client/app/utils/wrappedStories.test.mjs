import assert from "node:assert/strict";
import test from "node:test";
import { wrappedSongStories } from "./wrappedStories.ts";

const first = "2024-01-03T10:00:00Z";
const award = { tier: "diamond", plays: 1000, multiple: 1, reached_at: first };
const diamond = { count: 1, latest: award, highest: award };

function details(id, facts = {}) {
  const { awards, ...other } = facts;
  return { track_id: id, months: [], awards: { plays: awards ?? { count: 0, latest: null, highest: null }, time: { count: 0, latest: null, highest: null } }, ...other };
}

function report(songs) {
  return {
    rank_by: "plays",
    period: { start: "2024-01-01T00:00:00Z", timezone: "Europe/Berlin" },
    historical_charts: {
      monthly: { periods: [], track_highlights: { peaks: {}, top_climbs: [] } },
      weekly: { periods: [], track_highlights: { peaks: {}, top_climbs: [] } },
    },
    top_tracks: songs.map(song => ({ id: song.track_id, plays: 1000 })),
    song_details: Object.fromEntries(songs.map(song => [song.track_id, song])),
  };
}

test("reassigns an earlier story when that gives another song a distinct verified angle", () => {
  const input = report([
    details(1, { awards: diamond, longest_repeat: { plays: 6, started_at: first } }),
    details(2, { awards: diamond }),
    details(3, { first_recorded_at: first }),
    details(4, { biggest_day: { plays: 8, date: "2024-02-01" } }),
    details(5, { months: [{ month: 2, plays: 623 }] }),
  ]);
  const stories = wrappedSongStories(input);
  assert.deepEqual([...input.top_tracks.map(row => stories.get(row.id).kind)], ["repeat", "award", "discovery", "day", "trend"]);
  assert.match(stories.get(1).headline, /^6 plays in a row$/);
  assert.match(stories.get(2).headline, /Diamond/);
  assert.match(stories.get(5).evidence, /62%/);
  assert.deepEqual(wrappedSongStories(input), stories);
});

test("supports a chart lead and omits discovery for older listening history", () => {
  const input = report([details(1, { first_recorded_at: "2023-12-29T10:00:00Z" })]);
  input.historical_charts.monthly.periods.push({ tracks: [{ id: 1 }] });
  assert.equal(wrappedSongStories(input).get(1).kind, "chart");
  input.historical_charts.monthly.periods.length = 0;
  assert.equal(wrappedSongStories(input).get(1).kind, "plays");
});

test("uses a verified repeated category if the data cannot support a different story", () => {
  const input = report([details(1, { awards: diamond }), details(2, { awards: diamond })]);
  assert.deepEqual([...wrappedSongStories(input).values()].map(row => row.kind), ["award", "award"]);
});

test("can feature the highest actual award when a lower-tier award came later", () => {
  const laterGold = { tier: "gold", plays: 1400, multiple: 7, reached_at: "2024-02-01T10:00:00Z" };
  const input = report([details(1, { awards: { count: 2, latest: laterGold, highest: award } })]);
  assert.match(wrappedSongStories(input).get(1).headline, /Diamond/);
});
