import assert from "node:assert/strict";
import test from "node:test";
import { buildWrappedDemoMemories } from "../../wrappedDemoMemories.ts";

const artist = { id: 101, name: "Fictional artist", image: { large: "" } };
const lateArtist = { id: 102, name: "Fictional newcomer", image: { large: "" } };
const tracks = [1, 2, 3].map(id => ({
  id, title: `Fictional song ${id}`, image: { large: "" }, album_id: 21, artists: [id === 3 ? lateArtist : artist],
}));
const album = { id: 21, title: "Fictional album", image: { large: "" } };
const localDates = new Intl.DateTimeFormat("sv-SE", { timeZone: "UTC", dateStyle: "short" });
const listen = (id, times) => times.map(time => ({ track: tracks[id - 1], time }));
const rows = [
  ...listen(1, ["2023-02-28T22:00:00Z", "2024-02-29T22:00:00Z", "2024-03-01T04:00:00Z", "2025-01-11T04:00:00Z"]),
  ...listen(2, ["2024-01-01T14:00:00Z", "2024-09-10T18:00:00Z", "2024-09-11T18:00:00Z"]),
  ...listen(3, ["2024-09-12T10:00:00Z", "2024-12-30T14:00:00Z"]),
].sort((a, b) => b.time.localeCompare(a.time));
const create = asOf => buildWrappedDemoMemories({
  rows, tracks, artists: [artist, lateArtist], albums: [album], year: 2024,
  start: new Date("2024-01-01T00:00:00Z"), end: new Date("2025-01-01T00:00:00Z"), asOf: new Date(asOf),
  localDates, rankBy: "plays", duration: () => 180, topTracks: [{id: 1},{id: 2}],
  topArtists: [{id: 101}],
});

test("timeline includes later observed years while artist cards stop at the recap cutoff", () => {
  const result = create("2025-03-01T12:00:00Z");
  assert.deepEqual(result.years.map(year => year.year), [2023, 2024, 2025]);
  assert.equal(result.artist_cards[0].lifetime_plays, 6);
  assert.equal(result.artist_cards[0].favorite_track.id, 1);
  assert.equal(result.artist_cards[0].peak_year.period, "2024");
  assert.equal(result.artist_cards[0].first_recorded_at, "2023-02-28T22:00:00Z");
  assert.equal(result.rediscovered[0].id, 2);
  assert.equal(result.rediscovered[0].gap_days, 253);
  assert.deepEqual(result.first_recorded_artists.map(row => row.id), [lateArtist.id]);
});

test("partial comparisons exclude today and align leap years by completed day count", () => {
  const result = create("2024-03-01T12:00:00Z");
  assert.equal(result.comparison.selected.end_exclusive, "2024-03-01");
  assert.equal(result.comparison.previous.end_exclusive, "2023-03-02");
  assert.equal(result.comparison.selected.totals.plays, 2);
  assert.equal(result.years.at(-1).totals.plays, 3);
  assert.equal(result.lifetime_end_exclusive, "2024-03-01T12:00:01.000Z");
});
