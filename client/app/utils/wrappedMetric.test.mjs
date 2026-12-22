import assert from "node:assert/strict";
import test from "node:test";
import { wrappedDurationCoverage, wrappedDurationLabel, wrappedRankingMethod, wrappedSourceLabel, wrappedWholeMinutes } from "./wrappedMetric.ts";

test("Wrapped distinguishes missing evidence from an observed zero and keeps exact minute rounding", () => {
  assert.equal(wrappedWholeMinutes(null), "Unavailable");
  assert.equal(wrappedWholeMinutes("0"), "0 min");
  assert.equal(wrappedWholeMinutes("59999"), "0 min");
  assert.equal(wrappedWholeMinutes("60000"), "1 min");
  assert.equal(wrappedWholeMinutes("1844674407370955160000"), `${(1844674407370955160000n / 60000n).toLocaleString()} min`);
});

test("Wrapped labels sources and distinguishes partial measurements from hybrid fallback", () => {
  const coverage = { events: 4, estimated_events: 3, measured_events: 1, fallback_events: 2 };
  assert.equal(wrappedSourceLabel([]), "Personal all-recorded");
  assert.equal(wrappedSourceLabel(["navidrome", "unknown"]), "Navidrome + Unclassified");
  assert.equal(wrappedDurationLabel({ mode: "hybrid" }), "Hybrid listening");
  assert.match(wrappedDurationCoverage({ ...coverage, mode: "estimated" }), /Catalog estimates for 3 of 4 plays/);
  assert.match(wrappedDurationCoverage({ ...coverage, mode: "measured" }), /Playback measured for 1 of 4 plays/);
  assert.match(wrappedDurationCoverage({ ...coverage, mode: "measured", measured_events: 0 }), /No measured playback/);
  assert.match(wrappedDurationCoverage({ ...coverage, mode: "hybrid" }), /1 measured · 2 estimated · 1 unavailable/);
});

test("annual rankings identify their selected time method while historical charts keep estimates", () => {
  assert.equal(wrappedRankingMethod("time", "measured"), "measured listening time");
  assert.equal(wrappedRankingMethod("time", "hybrid"), "hybrid listening time");
  assert.equal(wrappedRankingMethod("time"), "estimated listening time");
  assert.equal(wrappedRankingMethod("plays", "hybrid"), "plays");
});
