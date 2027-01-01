import type { ExecutionContext } from "@cloudflare/workers-types";
import { parseReleases, type ReleaseCatalog } from "./releases";

const cdn = "https://dl.goswarm.ai/releases/";
const manifest = "nsgo-update.yaml";
const versionLine =
  /^version:\s*["']?(\d+\.\d+\.\d+(?:-[a-zA-Z0-9]+(?:[.-][a-zA-Z0-9]+)*)?)["']?\s*$/m;

// The mirror job writes catalog.json last. Only link to a complete version,
// including when Inno opens the download page before the next GitHub refresh.
export async function mirroredCatalog(
  tag: string | null,
  bucket?: R2Bucket,
): Promise<ReleaseCatalog | null> {
  if (
    !bucket ||
    !tag ||
    tag.length > 128 ||
    !/^v\d+\.\d+\.\d+(?:-[a-zA-Z0-9]+(?:[.-][a-zA-Z0-9]+)*)?$/.test(tag)
  )
    return null;
  try {
    const stored = await bucket.get("releases/" + tag + "/catalog.json");
    if (!stored || stored.size > 65536) return null;
    const release = parseReleases([await stored.json()]);
    if (!release || "v" + release.version !== tag) return null;
    const base = cdn + tag + "/";
    for (const item of [...release.assets, ...release.hostingAssets])
      item.url = base + item.name;
    release.checksumsURL = base + "SHA256SUMS";
    return { release, checkedAt: stored.uploaded.toISOString(), stale: false };
  } catch {
    return null;
  }
}

async function latestMirroredCatalog(
  bucket: R2Bucket,
): Promise<ReleaseCatalog | null> {
  try {
    const feed = await bucket.get("releases/latest/" + manifest);
    if (!feed || feed.size > 1 << 20 || typeof feed.text !== "function")
      return null;
    const match = versionLine.exec(await feed.text());
    if (!match) return null;
    return await mirroredCatalog("v" + match[1], bucket);
  } catch {
    return null;
  }
}

// GitHub selects the current release. Keep its URLs if mirroring is incomplete.
// Fall back to the promoted R2 mirror when GitHub has no release or is stale.
export async function publicDownloads(
  catalog: ReleaseCatalog,
  bucket?: R2Bucket,
): Promise<ReleaseCatalog> {
  if (!bucket) return catalog;
  if (!catalog.release) {
    return (await latestMirroredCatalog(bucket)) ?? catalog;
  }
  if (catalog.stale) {
    const latest = await latestMirroredCatalog(bucket);
    if (latest?.release) {
      if (latest.release.version === catalog.release.version) {
        return { ...catalog, release: latest.release };
      }
      if (latest.release.publishedAt > catalog.release.publishedAt) {
        return latest;
      }
    }
  }
  const mirror = await mirroredCatalog("v" + catalog.release.version, bucket);
  return mirror?.release ? { ...catalog, release: mirror.release } : catalog;
}

function unavailable() {
  return new Response(null, {
    status: 503,
    headers: { "Retry-After": "60", "Cache-Control": "no-store" },
  });
}

// The website only serves the signed feed. All packages, including resumed
// downloads, go straight to the public R2 custom domain.
export async function handleUpdateMirror(
  request: Request,
  bucket: R2Bucket | undefined,
  ctx: ExecutionContext,
): Promise<Response | null> {
  const url = new URL(request.url);
  if (!url.pathname.startsWith("/api/updates/")) return null;
  if (url.pathname !== "/api/updates/" + manifest || url.search)
    return new Response(null, { status: 404 });
  if (request.method !== "GET" && request.method !== "HEAD")
    return new Response(null, { status: 405, headers: { Allow: "GET, HEAD" } });
  if (!bucket) return unavailable();

  try {
    const edge =
      typeof caches !== "undefined"
        ? (caches as CacheStorage & { default?: Cache }).default
        : undefined;
    let response = await edge?.match(url.href).catch(() => undefined);
    if (!response) {
      const feed = await bucket.get("releases/latest/" + manifest);
      if (!feed)
        return new Response(null, {
          status: 404,
          headers: { "Cache-Control": "no-store" },
        });
      if (feed.size > 1 << 20) return unavailable();
      response = new Response(feed.body, {
        headers: {
          "Cache-Control": "public, max-age=60, must-revalidate",
          "Content-Type": "application/yaml",
          "Content-Length": String(feed.size),
          "X-Content-Type-Options": "nosniff",
          ETag: feed.httpEtag,
        },
      });
      if (edge)
        ctx.waitUntil(edge.put(url.href, response.clone()).catch(() => {}));
    }
    if (request.headers.get("If-None-Match") === response.headers.get("ETag"))
      return new Response(null, { status: 304, headers: response.headers });
    return request.method === "HEAD" ? new Response(null, response) : response;
  } catch {
    return unavailable();
  }
}
