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

test("resumes a broken stream twice while parallel files finish, counting each byte once", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const calls: [string, string | undefined, string | null][] = [];
  const prefix = new TextEncoder().encode("ab");
  t.mock.method(globalThis, "fetch", async (url: string, init: RequestInit) => {
    const range = new Headers(init.headers).get("Range");
    calls.push([url, init.mode, range]);
    if (url.endsWith("boot")) return new Response("xy");
    if (!range) {
      return new Response(
        new ReadableStream({
          start(c) {
            c.enqueue(prefix);
          },
          pull(c) {
            c.error(new TypeError("disconnected"));
          },
        }),
      );
    }
    const start = range === "bytes=2-" ? 2 : 4;
    return new Response(start === 2 ? "cd" : "ef", {
      status: 206,
      headers: { "Content-Range": `bytes ${start}-5/6` },
    });
  });
  const readings: number[] = [];
  t.after(
    trackDownloads({ data: 6, boot: 2 }, (n: number) => readings.push(n), base),
  );
  const result = (await load(base + "data", { mode: "no-cors" })).text();
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(await (await load(base + "boot")).text(), "xy");
  assert.deepEqual(readings, [0.25, 0.5]);
  t.mock.timers.tick(1000);
  await new Promise((resolve) => setImmediate(resolve));
  assert.deepEqual(readings, [0.25, 0.5, 0.75]);
  t.mock.timers.tick(1000);
  assert.equal(await result, "abcdef");
  assert.deepEqual(readings, [0.25, 0.5, 0.75, 1]);
  assert.deepEqual(calls, [
    [base + "data", "no-cors", null],
    [base + "boot", undefined, null],
    [base + "resume/data", "same-origin", "bytes=2-"],
    [base + "resume/data", "same-origin", "bytes=4-"],
  ]);
});

test("rejects full or mismatched responses at a checkpoint and retries without double counting", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const responses = [
    new Response(null, { status: 503 }),
    new Response("ab"),
    new Response("abcd"),
    new Response("bc", {
      status: 206,
      headers: { "Content-Range": "bytes 1-2/4" },
    }),
    new Response("cd", {
      status: 206,
      headers: { "Content-Range": "bytes 2-3/4" },
    }),
  ];
  const ranges: (string | null)[] = [];
  t.mock.method(
    globalThis,
    "fetch",
    async (_url: string, init: RequestInit) => {
      ranges.push(new Headers(init.headers).get("Range"));
      return responses.shift();
    },
  );
  const readings: number[] = [];
  t.after(trackDownloads({ data: 4 }, (n: number) => readings.push(n), base));
  const result = (await load(base + "data")).text();
  for (const delay of [1000, 1000, 2000, 4000]) {
    await new Promise((resolve) => setImmediate(resolve));
    t.mock.timers.tick(delay);
  }
  assert.equal(await result, "abcd");
  assert.deepEqual(readings, [0.5, 1]);
  assert.deepEqual(ranges, [null, null, "bytes=2-", "bytes=2-", "bytes=2-"]);
});

test("a stalled request times out and stopping during backoff cancels retries", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const signals: AbortSignal[] = [];
  t.mock.method(
    globalThis,
    "fetch",
    (_url: string, init: RequestInit) =>
      new Promise((_, reject) => {
        const signal = init.signal!;
        signals.push(signal);
        signal.addEventListener("abort", () => reject(signal.reason));
      }),
  );
  const stop = trackDownloads(
    { data: 4 },
    () => assert.fail("unexpected progress"),
    base,
  );
  t.after(stop);
  const result = (await load(base + "data")).text();
  await new Promise((resolve) => setImmediate(resolve));
  t.mock.timers.tick(30000);
  await new Promise((resolve) => setImmediate(resolve));
  assert.ok(signals[0].aborted);
  stop();
  await assert.rejects(result, { name: "AbortError" });
  t.mock.timers.tick(30000);
  assert.equal(signals.length, 1);
});
