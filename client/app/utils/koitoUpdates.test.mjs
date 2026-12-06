import assert from "node:assert/strict";
import test from "node:test";
import { checkKoitoUpdate, stableUpdate } from "./koitoUpdates.ts";

const release = (tag) => ({ tag_name: tag, draft: false, prerelease: false });

test("uses SemVer precedence for JR builds and historical image-tag versions", () => {
  const update = stableUpdate("jr-v0.4.9", release("v0.4.10"));
  assert.deepEqual(update, {
    version: "v0.4.10",
    url: "https://github.com/jason-roesgen/Koito/releases/tag/v0.4.10",
  });
  assert.equal(stableUpdate("v0.5.0-rc.2", release("v0.5.0"))?.version, "v0.5.0");
  assert.equal(stableUpdate("v0.5.0-rc.2", release("v0.4.10")), null);
  assert.equal(stableUpdate("v0.5.0+local", release("v0.5.0")), null);
});

test("ignores drafts, prereleases, bad data and non-release development builds", () => {
  for (const result of [null, {}, release("v0.5.0-rc.1"), release("v0.05.0"),
    { ...release("v0.5.0"), prerelease: true }, { ...release("v0.5.0"), draft: true }]) {
    assert.equal(stableUpdate("v0.4.0", result), null);
  }
  assert.equal(stableUpdate("dev", release("v0.5.0")), null);
});

test("requests the fork's stable channel and handles unavailable or malformed responses", async () => {
  const { signal } = new AbortController();
  const found = await checkKoitoUpdate("v0.4.0", signal, async (url, options) => {
    assert.equal(url, "https://api.github.com/repos/jason-roesgen/Koito/releases/latest");
    assert.equal(options.signal, signal);
    assert.equal(options.credentials, "omit");
    return Response.json({ ...release("v0.5.0"), html_url: "https://example.test" });
  });
  assert.equal(found?.url, "https://github.com/jason-roesgen/Koito/releases/tag/v0.5.0");
  for (const request of [async () => new Response(null, { status: 404 }),
    async () => new Response("not JSON"), async () => { throw new Error("offline"); }]) {
    assert.equal(await checkKoitoUpdate("v0.4.0", signal, request), null);
  }
  let requests = 0;
  await checkKoitoUpdate("dev", signal, async () => { requests++; return Response.json({}); });
  assert.equal(requests, 0);
});
