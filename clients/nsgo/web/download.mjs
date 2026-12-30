// This file shares the generated loader's module scope. Never replace window.fetch.
const request = (...args) => globalThis.fetch(...args);
export let fetch = request;

export function trackDownloads(sizes, report, base = document.baseURI) {
  const pending = new Map(
    Object.entries(sizes).map(([name, size]) => [
      new URL(name, base).href,
      size,
    ]),
  );
  const total = Object.values(sizes).reduce((a, b) => a + b, 0);
  const controller = new AbortController();
  let loaded = 0;
  let measurable = true;
  const unknown = () => {
    if (measurable) report(null);
    measurable = false;
  };

  fetch = async (url, init) => {
    const size = pending.get(url);
    if (!size) return request(url, init);
    pending.delete(url);
    const response = await request(url, { ...init, signal: controller.signal });
    if (
      !response.ok ||
      !response.body ||
      typeof TransformStream !== "function"
    ) {
      unknown();
      return response;
    }
    // Measure the bytes drained by NSGo before its gzip decompressor. Do not
    // clone the body or fetch a second copy to observe progress.
    let bytes = 0;
    const stream = response.body.pipeThrough(
      new TransformStream({
        transform(chunk, output) {
          output.enqueue(chunk);
          if (!measurable) return;
          bytes += chunk.byteLength;
          loaded += chunk.byteLength;
          if (bytes > size) unknown();
          else report(loaded / total);
        },
        flush() {
          if (bytes !== size) unknown();
        },
      }),
    );
    return new Response(stream, response);
  };
  return () => {
    measurable = false;
    fetch = request;
    // If one boot chunk failed, release the remaining parallel downloads.
    controller.abort();
  };
}
