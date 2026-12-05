import assert from "node:assert/strict";
import test from "node:test";
import { crc32, WrappedZip } from "./wrappedZip.ts";

test("wraps PNG blobs in stored ZIP entries with valid checksums and offsets", async () => {
  const bytes = new TextEncoder().encode("123456789");
  assert.equal(crc32(bytes), 0xcbf43926);
  const zip = new WrappedZip();
  await zip.add("01-first.png", new Blob([bytes]));
  await zip.add("02-artist.png", new Blob([bytes]));
  const view = new DataView(await zip.finish().arrayBuffer());
  const end = view.byteLength - 22;
  const directory = view.getUint32(end + 16, true);
  assert.equal(view.getUint32(end, true), 0x06054b50);
  assert.equal(view.getUint16(end + 10, true), 2);
  assert.equal(view.getUint32(0, true), 0x04034b50);
  assert.equal(view.getUint32(directory, true), 0x02014b50);
  const next = directory + 46 + view.getUint16(directory + 28, true);
  const secondFile = view.getUint32(next + 42, true);
  assert.equal(view.getUint32(secondFile, true), 0x04034b50);
  assert.equal(view.getUint32(secondFile + 14, true), 0xcbf43926);
  assert.equal(view.getUint32(secondFile + 18, true), bytes.length);
});
