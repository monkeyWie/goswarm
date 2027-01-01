type ConsoleAssets = { fetch(request: Request): Promise<Response> };

const resumePrefix = "/assets/chat/resume/";
const startupAsset =
  /^(?:(?:app|boot-\d+)\.[0-9a-f]{10}\.wasm|data-\d+\.[0-9a-f]{10}\.nsgd)\.gzip$/;

// Static Assets can ignore Range. Discard the prefix at the edge, without
// buffering the whole file or sending those bytes back across the network.
function remainingBytes(body: ReadableStream<Uint8Array>, skip: number) {
  const reader = body.getReader();
  return new ReadableStream<Uint8Array>({
    async pull(output) {
      for (;;) {
        const { done, value } = await reader.read();
        if (done) return output.close();
        if (skip < value.byteLength) {
          output.enqueue(value.subarray(skip));
          skip = 0;
          return;
        }
        skip -= value.byteLength;
      }
    },
    cancel: (reason) => reader.cancel(reason),
  });
}

async function resumeAsset(request: Request, url: URL, assets: ConsoleAssets) {
  const name = url.pathname.slice(resumePrefix.length);
  if (!startupAsset.test(name)) return new Response(null, { status: 404 });
  const range = /^bytes=(\d{1,10})-$/.exec(request.headers.get("Range") ?? "");
  if (!range) return new Response(null, { status: 416 });
  const start = Number(range[1]);
  const asset = await assets.fetch(
    new Request(new URL("/assets/chat/" + name, url)),
  );
  if (asset.status !== 200 || !asset.body) return asset;
  const size = Number(
    asset.headers.get("X-Goswarm-Size") ?? asset.headers.get("Content-Length"),
  );
  if (!Number.isSafeInteger(size) || size <= 0) {
    await asset.body.cancel();
    return new Response(null, { status: 502 });
  }
  if (start >= size) {
    await asset.body.cancel();
    return new Response(null, {
      status: 416,
      headers: { "Content-Range": `bytes */${size}` },
    });
  }
  const headers = {
    "Accept-Ranges": "bytes",
    "Cache-Control": "no-store",
    "Content-Type": "application/gzip",
    "Content-Range": `bytes ${start}-${size - 1}/${size}`,
    "Content-Length": String(size - start),
  };
  if (request.method === "HEAD") {
    await asset.body.cancel();
    return new Response(null, { status: 206, headers });
  }
  return new Response(remainingBytes(asset.body, start), {
    status: 206,
    headers,
  });
}

// The console is a standalone NSGo app. It loads its own WASM runtime.
export async function handleConsole(
  request: Request,
  env: { ASSETS?: ConsoleAssets },
): Promise<Response | undefined> {
  const url = new URL(request.url);
  const resume = url.pathname.startsWith(resumePrefix);
  if (!resume && !["/chat", "/chat/"].includes(url.pathname)) return;
  if (!["GET", "HEAD"].includes(request.method))
    return new Response("Method not allowed", {
      status: 405,
      headers: { Allow: "GET, HEAD" },
    });
  if (!env.ASSETS)
    return new Response("Workspace assets unavailable", { status: 503 });
  if (resume) return resumeAsset(request, url, env.ASSETS);
  url.pathname = "/assets/chat/index.html";
  url.search = "";
  const asset = await env.ASSETS.fetch(
    new Request(url, { method: request.method }),
  );
  const headers = new Headers(asset.headers);
  headers.set("Cache-Control", "no-cache");
  headers.set("X-Robots-Tag", "noindex, nofollow");
  return new Response(asset.body, { status: asset.status, headers });
}
