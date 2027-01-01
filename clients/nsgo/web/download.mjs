// This file shares the generated loader's module scope. Never replace window.fetch.
const request = (...args) => globalThis.fetch(...args);
export let fetch = request;

function waitForDownload(attempt, signal) {
  signal.throwIfAborted();
  return new Promise((resolve) => {
    const timer = setTimeout(done, Math.min(30, 2 ** attempt) * 1000);
    function done() {
      clearTimeout(timer);
      signal.removeEventListener("abort", done);
      globalThis.removeEventListener?.("online", done);
      resolve();
    }
    signal.addEventListener("abort", done);
    globalThis.addEventListener?.("online", done);
  });
}

// Keep one compressed stream open to NSGo, including across short reads. Only
// the interrupted file retries. The other boot modules can finish compiling.
function startupDownload(url, init, { size, resume }, parent, advance) {
  const controller = new AbortController();
  const signal = AbortSignal.any([parent, controller.signal]);
  let offset = 0;
  let attempt = 0;
  let reader;
  let connection;

  async function open() {
    const options = {
      ...init,
      signal: AbortSignal.any([signal, connection.signal]),
    };
    if (offset) {
      // The primary module's preload uses no-cors, which can strip Range.
      options.mode = "same-origin";
      options.headers = { Range: `bytes=${offset}-` };
      options.cache = "no-store";
    } else if (attempt) {
      options.cache = "reload";
    }
    const response = await request(offset ? resume : url, options);
    // Never append a whole file or the wrong range to a gzip stream.
    const valid = offset
      ? response.status === 206 &&
        response.headers.get("Content-Range") ===
          `bytes ${offset}-${size - 1}/${size}`
      : response.status === 200;
    if (!valid || !response.body) {
      await response.body?.cancel();
      return;
    }
    return response.body.getReader();
  }

  async function nextChunk() {
    if (!reader) connection = new AbortController();
    // Limit idle time, not total transfer time on a slow connection.
    const timer = setTimeout(() => connection.abort(), 30000);
    try {
      reader ??= await open();
      if (reader) return (await reader.read()).value;
    } catch {
      // A failed fetch and a broken response body use the same checkpoint.
      signal.throwIfAborted();
    } finally {
      clearTimeout(timer);
    }
  }

  const stream = new ReadableStream(
    {
      async pull(output) {
        for (;;) {
          signal.throwIfAborted();
          const chunk = await nextChunk();
          signal.throwIfAborted();
          if (chunk?.byteLength) {
            offset += chunk.byteLength;
            attempt = 0;
            advance(offset > size ? null : chunk.byteLength);
            output.enqueue(chunk);
            return;
          }
          if (offset >= size) {
            output.close();
            return;
          }
          reader = undefined;
          await waitForDownload(attempt++, signal);
        }
      },
      cancel: () => controller.abort(),
    },
    { highWaterMark: 0 },
  );
  return new Response(stream, {
    headers: { "Content-Type": "application/gzip" },
  });
}

export function trackDownloads(sizes, report, base = document.baseURI) {
  const pending = new Map(
    Object.entries(sizes).map(([name, size]) => [
      new URL(name, base).href,
      { size, resume: new URL("resume/" + name, base).href },
    ]),
  );
  const total = Object.values(sizes).reduce((a, b) => a + b, 0);
  const controller = new AbortController();
  let loaded = 0;
  let measurable = true;

  fetch = async (url, init) => {
    const file = pending.get(url);
    if (!file) return request(url, init);
    pending.delete(url);
    return startupDownload(url, init, file, controller.signal, (bytes) => {
      if (!measurable) return;
      if (bytes === null) {
        measurable = false;
        report(null);
      } else {
        loaded += bytes;
        report(loaded / total);
      }
    });
  };
  return () => {
    measurable = false;
    fetch = request;
    controller.abort();
  };
}
