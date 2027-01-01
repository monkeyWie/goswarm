import { test } from "node:test";
import assert from "node:assert/strict";
import { handleReleaseCatalog } from "./lib/release-cache";
import { mirroredCatalog, publicDownloads } from "./lib/update-mirror";
import { parseReleases, releasesURL } from "./lib/releases";

const base = "https://goswarm.ai/api/updates/";
const manifest = "nsgo-update.yaml";
const tag = "v1.3.0";
const file = "goswarm-1.3.0-windows-x64-setup.exe";
const path = tag + "/" + file;
const cdn = "https://dl.goswarm.ai/releases/";
const github = releasesURL + "/download/";

function fixture() {
  const bytes = new TextEncoder().encode("format: 1\r\n签名\n");
  const reads: string[] = [];
  let fail = false;
  const RELEASES = {
    async get(key: string) {
      reads.push(key);
      if (fail) throw new Error("offline");
      return {
        size: bytes.length,
        httpEtag: '"abc"',
        body: new Response(bytes).body,
      };
    },
  };
  return {
    bytes,
    reads,
    setFail(value: boolean) {
      fail = value;
    },
    fetch(file: string, init?: RequestInit) {
      return handleReleaseCatalog(
        new Request(base + file, init),
        { RELEASES },
        {},
      );
    },
  };
}

test("one R2 read returns the exact signed feed without GitHub or D1", async () => {
  const site = fixture();
  const result = await site.fetch(manifest);
  assert.equal(result.status, 200);
  assert.deepEqual(new Uint8Array(await result.arrayBuffer()), site.bytes);
  assert.equal(result.headers.get("etag"), '"abc"');
  assert.match(result.headers.get("Cache-Control"), /max-age=60/);
  assert.deepEqual(site.reads, ["releases/latest/nsgo-update.yaml"]);
  const cached = await site.fetch(manifest, {
    headers: { "If-None-Match": '"abc"' },
  });
  assert.equal(cached.status, 304);
  const head = await site.fetch(manifest, { method: "HEAD" });
  assert.equal(head.body, null);
  assert.equal(head.headers.get("Content-Length"), String(site.bytes.length));
});

test("the site never proxies binaries or arbitrary objects and recovers after R2 errors", async () => {
  const site = fixture();
  for (const file of [
    path,
    "v1.0.0/private.pem",
    "latest/private",
    "v1.0.0/%2Fsecret",
    "https://example.com/",
    manifest + "?url=https://example.com",
  ]) {
    assert.equal((await site.fetch(file)).status, 404);
  }
  assert.equal((await site.fetch(manifest, { method: "POST" })).status, 405);
  assert.deepEqual(site.reads, []);
  site.setFail(true);
  assert.equal((await site.fetch(manifest)).status, 503);
  site.setFail(false);
  assert.equal((await site.fetch(manifest)).status, 200);
  for (const [RELEASES, status] of [
    [undefined, 503],
    [{ get: async () => null }, 404],
    [{ get: async () => ({ size: (1 << 20) + 1 }) }, 503],
  ]) {
    const response = await handleReleaseCatalog(
      new Request(base + manifest),
      { RELEASES },
      {},
    );
    assert.equal(response.status, status);
    assert.equal(response.headers.get("Cache-Control"), "no-store");
  }
});

test("manual and automatic download links use the complete matching release on the public domain", async () => {
  const server = "goswarm-server-1.3.0-linux-arm64.tar.gz";
  const worker = "goswarm-web-worker-1.3.0.tar.gz";
  const version = {
    tag_name: tag,
    published_at: new Date().toISOString(),
    draft: false,
    prerelease: false,
    assets: [file, server, worker].map((name) => ({
      name,
      size: 123,
      browser_download_url: github + tag + "/" + name,
      mirror_url: "https://untrusted.example.com/",
    })),
  };
  const keys: string[] = [];
  const bucket = {
    async get(key: string) {
      keys.push(key);
      return { size: 200, uploaded: new Date(), json: async () => version };
    },
  };
  const exact = await mirroredCatalog(tag, bucket);
  assert.deepEqual(keys, ["releases/v1.3.0/catalog.json"]);
  assert.equal(exact?.release?.assets[0].url, cdn + path);
  assert.equal(exact?.release?.hostingAssets[0].url, cdn + tag + "/" + server);
  assert.equal(exact?.release?.hostingAssets.length, 1);
  assert.equal(exact?.release?.hostingAssets[0].size, 123);
  assert.equal(exact?.release?.checksumsURL, cdn + tag + "/SHA256SUMS");
  assert.equal(exact?.release?.url, releasesURL + "/tag/" + tag);
  assert.equal(await mirroredCatalog("../v1.3.0", bucket), null);
  assert.equal(await mirroredCatalog(null, bucket), null);
  assert.equal(keys.length, 1);
  assert.equal(await mirroredCatalog("v1.2.0", bucket), null);
  const original = {
    release: parseReleases([version]),
    stale: true,
    checkedAt: "last check",
  };
  const mirrored = await publicDownloads(original, bucket);
  assert.equal(mirrored.release?.assets[0].url, cdn + path);
  assert.equal(mirrored.stale, true);
  assert.equal(mirrored.checkedAt, original.checkedAt);
  for (const unavailable of [
    undefined,
    { get: async () => null },
    {
      get: async () => {
        throw Error("offline");
      },
    },
  ]) {
    assert.equal(await publicDownloads(original, unavailable), original);
  }
  assert.equal(original.release?.assets[0].url, github + path);
});

test("publicDownloads falls back to the promoted R2 mirror when GitHub data is missing or stale", async () => {
  const version = {
    tag_name: tag,
    published_at: "2027-01-02T00:00:00Z",
    draft: false,
    prerelease: false,
    assets: [
      {
        name: file,
        size: 123,
        browser_download_url: github + tag + "/" + file,
      },
    ],
  };
  const older = parseReleases([
    {
      tag_name: "v1.2.0",
      published_at: "2027-01-01T00:00:00Z",
      draft: false,
      prerelease: false,
      assets: [
        {
          name: "goswarm-1.2.0-windows-x64-setup.exe",
          size: 100,
          browser_download_url:
            github + "v1.2.0/goswarm-1.2.0-windows-x64-setup.exe",
        },
      ],
    },
  ]);
  const newer = parseReleases([
    {
      tag_name: "v1.4.0-rc.1",
      published_at: "2027-01-03T00:00:00Z",
      draft: false,
      prerelease: true,
      assets: [
        {
          name: "goswarm-1.4.0-rc.1-windows-x64-setup.exe",
          size: 140,
          browser_download_url:
            github + "v1.4.0-rc.1/goswarm-1.4.0-rc.1-windows-x64-setup.exe",
        },
      ],
    },
  ]);
  const uploaded = new Date("2027-01-02T00:05:00Z");
  const yaml = 'format: 1\nversion: "1.3.0"\n';
  const bucket = {
    async get(key: string) {
      if (key === "releases/latest/" + manifest) {
        return { size: yaml.length, text: async () => yaml };
      }
      if (key === "releases/" + tag + "/catalog.json") {
        return { size: 200, uploaded, json: async () => version };
      }
      return null;
    },
  };

  const fromEmpty = await publicDownloads(
    { release: null, checkedAt: "2027-01-01T00:00:00Z", stale: true },
    bucket,
  );
  assert.equal(fromEmpty.release?.version, "1.3.0");
  assert.equal(fromEmpty.release?.assets[0].url, cdn + path);
  assert.equal(fromEmpty.stale, false);

  const promoted = await publicDownloads(
    { release: older, checkedAt: "2027-01-01T00:00:00Z", stale: true },
    bucket,
  );
  assert.equal(promoted.release?.version, "1.3.0");
  assert.equal(promoted.release?.assets[0].url, cdn + path);
  assert.equal(promoted.stale, false);

  const keptNewer = await publicDownloads(
    { release: newer, checkedAt: "2027-01-03T00:00:00Z", stale: true },
    bucket,
  );
  assert.equal(keptNewer.release?.version, "1.4.0-rc.1");
});
