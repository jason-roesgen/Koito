import assert from "node:assert/strict";
import { test } from "node:test";
import { chartStart, formatChartCutoff, stepPersonalChart } from "./personalChartDates.ts";

test("chart period keys use full Monday weeks across year boundaries", () => {
  assert.equal(chartStart("2025-01-01", "weekly"), "2024-12-30");
  assert.equal(chartStart("2025-01-05", "weekly"), "2024-12-30");
  assert.equal(stepPersonalChart("2024-12-30", "weekly", 1), "2025-01-06");
});

test("month and year keys work through leap day and reject invalid input", () => {
  assert.equal(chartStart("2024-02-29", "monthly"), "2024-02-01");
  assert.equal(chartStart("2024-02-29", "yearly"), "2024-01-01");
  assert.equal(stepPersonalChart("2024-02-01", "monthly", 1), "2024-03-01");
  assert.equal(chartStart("2024-02-30", "monthly"), "");
  assert.equal(chartStart("", "monthly"), "");
});

test("a Local cutoff uses the server wall time and offset across midnight", () => {
  const format = (cutoff, zone) => formatChartCutoff(cutoff, zone, "en-GB");
  assert.equal(format("2024-12-30T00:15:08.123+05:45", "Local"), "30 Dec 2024, 00:15 UTC+05:45");
  assert.equal(format("2024-12-29T23:30:00-03:30", "Local"), "29 Dec 2024, 23:30 UTC-03:30");
  assert.equal(format("2024-12-29T18:30:00Z", "Local"), "29 Dec 2024, 18:30 UTC+00:00");
  assert.equal(format("2024-12-29T18:30:00Z", "Asia/Kathmandu"), "30 Dec 2024, 00:15");
});
