import assert from "node:assert/strict";
import { test } from "node:test";
import { handleConsole } from "./lib/console-route";

test("console uses the static NSGo shell at both entry paths, with no SSR or locale redirect", async () => {
  for (const path of ["/web", "/web/?demo=1"]) {
    const result = await handleConsole(
      new Request("https://example.com" + path),
      {
        ASSETS: {
          async fetch(r) {
            assert.equal(r.url, "https://example.com/assets/chat/index.html");
            return new Response("NSGo workspace", {
              headers: {
                "Content-Type": "text/html",
                "Cache-Control": "max-age=3600",
              },
            });
          },
        },
      },
    );
    assert.equal(result?.status, 200);
    assert.equal(result?.headers.get("Cache-Control"), "no-cache");
    assert.equal(result?.headers.get("X-Robots-Tag"), "noindex, nofollow");
    assert.equal(await result?.text(), "NSGo workspace");
  }
  assert.equal(
    await handleConsole(new Request("https://example.com/docs"), {}),
    undefined,
  );
  assert.equal(
    (
      await handleConsole(
        new Request("https://example.com/web", { method: "POST" }),
        {},
      )
    )?.status,
    405,
  );
});

test("old hosted links retain their device query", async () => {
  const response = await handleConsole(
    new Request("https://example.com/chat/?device=123456"),
    {},
  );
  assert.equal(response?.status, 308);
  assert.equal(
    response.headers.get("location"),
    "https://example.com/web?device=123456",
  );
});

test("returns only the missing compressed bytes when Static Assets serves a whole file", async () => {
  const name = "data-0.0123456789.nsgd.gzip";
  const result = await handleConsole(
    new Request(`https://example.com/assets/chat/resume/${name}?unused=1`, {
      headers: { Range: "bytes=4-", Cookie: "test=1" },
    }),
    {
      ASSETS: {
        async fetch(req) {
          assert.equal(req.url, "https://example.com/assets/chat/" + name);
          assert.equal(req.headers.get("Cookie"), null);
          return new Response(
            new ReadableStream({
              start(c) {
                for (const part of ["abc", "def", "gh"])
                  c.enqueue(new TextEncoder().encode(part));
                c.close();
              },
            }),
            { headers: { "X-Goswarm-Size": "8" } },
          );
        },
      },
    },
  );
  assert.equal(result?.status, 206);
  assert.equal(result?.headers.get("Content-Range"), "bytes 4-7/8");
  assert.equal(result?.headers.get("Cache-Control"), "no-store");
  assert.equal(result?.headers.get("Content-Type"), "application/gzip");
  assert.equal(await result?.text(), "efgh");
});

test("resume accepts only single open ranges on hashed startup modules and data", async () => {
  const base = "https://example.com/assets/chat/resume/";
  const name = "boot-1.0123456789.wasm.gzip";
  let calls = 0;
  const env = {
    ASSETS: {
      async fetch() {
        calls++;
        return new Response("abc", { headers: { "Content-Length": "3" } });
      },
    },
  };
  for (const [asset, range, status] of [
    ["index.html", "bytes=1-", 404],
    ["dir/" + name, "bytes=1-", 404],
    [name, "", 416],
    [name, "bytes=0-1,2-", 416],
    [name, "bytes=3-", 416],
  ] as const) {
    const result = await handleConsole(
      new Request(base + asset, { headers: { Range: range } }),
      env,
    );
    assert.equal(result?.status, status);
    if (range === "bytes=3-")
      assert.equal(result?.headers.get("Content-Range"), "bytes */3");
  }
  assert.equal(calls, 1);
});
