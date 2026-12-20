import assert from "node:assert/strict";
import { test } from "node:test";
import { personalChartsDemo } from "./personalChartsDemo.ts";

const track = (id) => ({ id, title: `Track ${id}`, image: {}, artists: [] });
const report = personalChartsDemo(new Date("2024-12-30T12:00:00Z"), [
  { time: "2024-12-30T02:00:00Z", track: track(1) },
  { time: "2024-06-24T02:00:00Z", track: track(2) },
], [], [], ({ id }) => id === 1 ? 0 : 200);

const request = (query) => report(new URLSearchParams(`tz=UTC&${query}`));

test("demo rejects unsupported rank_by values and accepts API ranking options", () => {
  for (const query of ["rank_by=measured", "rank_by=Time", "rank_by=%20plays"]) {
    assert.throws(() => request(query), { message: "invalid chart kind, period, metric or view" });
  }
  for (const query of ["", "rank_by=", "rank_by=plays"]) {
    assert.equal(request(query).frames[0].rows[0].id, 1);
  }
  assert.deepEqual(request("rank_by=time").frames[0].rows, []);
  assert.equal(request("rank_by=time&at=2024-06-24").frames[0].rows[0].id, 2);
});

test("provisional-only appearances are distinguishable from never charting on older pages", () => {
  const current = request("view=history&id=1");
  const older = request("view=history&id=1&page=2");
  assert.equal(current.frames.at(-1).rows[0].id, 1);
  assert.equal(older.page, 2);
  assert.equal(older.total, 28);
  assert.ok(older.frames.every(({ rows }) => rows.length === 0));
  assert.deepEqual(older.career, current.career);
  assert.equal(older.career.provisional_appearance, true);
  assert.equal(older.career.debut, undefined);
  assert.equal(request("view=history&id=3&page=2").career.provisional_appearance, undefined);
});
