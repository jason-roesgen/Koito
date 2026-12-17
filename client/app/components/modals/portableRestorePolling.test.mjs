import assert from "node:assert/strict";
import { test } from "node:test";
import { pollPortableRestore } from "./portableRestorePolling.ts";

const settle = () => new Promise(resolve => setImmediate(resolve));
const ok = state => ({ ok: true, json: async () => state === null ? null : { state } });

test("retries a failed initial request, then follows one job to completion", async t => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const replies = [{ ok: false, status: 503 }, ok("analyzing"), ok("restoring"), ok("completed")];
  const fetch = t.mock.method(globalThis, "fetch", async () => replies.shift());
  const states = [];
  const errors = [];
  const stop = pollPortableRestore("/fixture", job => states.push(job.state), (msg, stopped) => errors.push(stopped));
  await settle();
  assert.deepEqual(errors, [false]);
  for (const delay of [1000, 2500, 2500]) {
    t.mock.timers.tick(delay);
    await settle();
  }
  assert.deepEqual(states, ["analyzing", "restoring", "completed"]);
  t.mock.timers.tick(10000);
  assert.equal(fetch.mock.callCount(), 4);
  stop();
});

test("stops after bounded server failures and does not retry an expired session", async t => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  let status = 500;
  const fetch = t.mock.method(globalThis, "fetch", async () => ({ ok: false, status }));
  const errors = [];
  const failure = (message, stopped) => errors.push([message, stopped]);
  const stop = pollPortableRestore("/fixture", assert.fail, failure);
  await settle();
  for (const delay of [1000, 2000, 4000, 8000, 10000]) {
    t.mock.timers.tick(delay);
    await settle();
  }
  assert.equal(fetch.mock.callCount(), 5);
  assert.equal(errors.at(-1)[1], true);
  stop();
  status = 401;
  const close = pollPortableRestore("/fixture", assert.fail, failure);
  await settle();
  t.mock.timers.tick(10000);
  assert.equal(fetch.mock.callCount(), 6);
  assert.deepEqual(errors.at(-1), ["Sign in to view restore status.", true]);
  close();
});

test("closing cancels scheduled polling and ignores an outstanding response", async t => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  let reply;
  let signal;
  const fetch = t.mock.method(globalThis, "fetch", async (_, options) => {
    signal = options.signal;
    return new Promise(resolve => { reply = resolve; });
  });
  const close = pollPortableRestore("/fixture", assert.fail, assert.fail);
  close();
  assert.equal(signal.aborted, true);
  reply(ok("restoring"));
  await settle();
  t.mock.timers.tick(10000);
  assert.equal(fetch.mock.callCount(), 1);

  const stop = pollPortableRestore("/fixture", () => {}, assert.fail);
  reply(ok("restoring"));
  await settle();
  stop();
  t.mock.timers.tick(10000);
  assert.equal(fetch.mock.callCount(), 2);
});

test("reopening discovers a completed job with a single request", async t => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const fetch = t.mock.method(globalThis, "fetch", async () => ok("completed"));
  const states = [];
  const stop = pollPortableRestore("/fixture", job => states.push(job.state), assert.fail);
  await settle();
  assert.deepEqual(states, ["completed"]);
  t.mock.timers.tick(10000);
  assert.equal(fetch.mock.callCount(), 1);
  stop();
});
