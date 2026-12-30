import assert from "node:assert/strict";
import { test } from "node:test";
import {
  fetch as load,
  trackDownloads,
} from "../../clients/nsgo/web/download.mjs";

const base = "https://example.org/assets/chat/";
test("counts only startup bytes as NSGo consumes parallel streams, without duplicate requests", async (t) => {
  const calls: string[] = [];
  const signals: AbortSignal[] = [];
  t.mock.method(
    globalThis,
    "fetch",
    async (url: string, init?: RequestInit) => {
      calls.push(url);
      if (init?.signal) signals.push(init.signal);
      return new Response(url.endsWith("data") ? "abcdef" : "ab");
    },
  );
  const readings: number[] = [];
  const stop = trackDownloads(
    { boot: 2, data: 6 },
    (v: number) => readings.push(v),
    base,
  );
  t.after(stop);
  const boot = await load(base + "boot");
  const data = await load(base + "data");
  assert.equal(await (await load(base + "lazy")).text(), "ab");
  assert.equal(await data.text(), "abcdef");
  assert.deepEqual(readings, [0.75]);
  assert.equal(await boot.text(), "ab");
  assert.deepEqual(readings, [0.75, 1]);
  assert.equal(calls.length, 3);
  assert.equal(signals.length, 2);
  stop();
  assert.ok(signals.every((s) => s.aborted));
});

test("falls back to indeterminate progress on an unexpected response size", async (t) => {
  t.mock.method(globalThis, "fetch", async () => new Response("longer"));
  const readings: (number | null)[] = [];
  t.after(
    trackDownloads({ data: 2 }, (v: number | null) => readings.push(v), base),
  );
  assert.equal(await (await load(base + "data")).text(), "longer");
  assert.deepEqual(readings, [null]);
});
