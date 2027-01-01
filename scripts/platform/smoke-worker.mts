// Run against an isolated Worker or Go server (--go-server).
// The spawned host only exposes a fake Agent, never real local sessions.
import assert from "node:assert/strict";
import { execFile, spawn } from "node:child_process";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { promisify } from "node:util";
import { fileURLToPath } from "node:url";
import { gunzipSync } from "node:zlib";
import { Service } from "../../packages/client-sdk/src/service";
import { Connection } from "../../packages/client-sdk/src/connection";
import type { GoswarmCache } from "../../packages/client-sdk/src/cache";

type WasmModule = { wasmGzip: string; wasmSize: number };

async function smokeConsole(origin: string, html: string) {
  const base = origin + "/assets/chat/";
  const manifest = await fetch(base + "nsgo.json");
  assert.equal(manifest.status, 200);
  const config = (await manifest.json()) as WasmModule & {
    loader: string;
    wasmChunks: {
      boot: WasmModule[];
      data: { gzip: string; size: number }[];
      lazy?: Record<string, WasmModule>;
    };
  };
  assert.deepEqual(
    JSON.parse(html.match(/const config = (\{[^;]+\});/)![1]),
    config,
  );
  assert.ok(html.includes("/assets/chat/" + config.loader));
  const { boot, data, lazy } = config.wasmChunks;
  assert.ok(boot.length && data.length);
  const check = async (file: string, size: number, magic: string) => {
    const response = await fetch(base + file);
    assert.equal(response.status, 200, file);
    assert.match(
      response.headers.get("Cache-Control") || "",
      /immutable/,
      file,
    );
    const compressed = Buffer.from(await response.arrayBuffer());
    assert.ok(compressed.length <= 25 * 1024 * 1024, file);
    const decoded = gunzipSync(compressed);
    assert.equal(decoded.length, size, file);
    assert.equal(decoded.toString("latin1", 0, 4), magic, file);
  };
  for (const m of [config, ...boot, ...Object.values(lazy ?? {})])
    await check(m.wasmGzip, m.wasmSize, "\0asm");
  for (const d of data) await check(d.gzip, d.size, "NSGD");
}

const origin = process.argv[2] || "http://127.0.0.1:8787";
const table = () => {
  const rows = new Map<string, unknown>();
  return {
    get: async (key: unknown) => rows.get(JSON.stringify(key)),
    put: async (row: Record<string, unknown>) => {
      rows.set(
        JSON.stringify(row.id ? [row.service, row.id] : row.service),
        row,
      );
      // Identity tables use the service key.
      if (row.token) rows.set(JSON.stringify(row.service), row);
    },
  };
};
const cache = {
  identities: table(),
  devices: table(),
} as unknown as GoswarmCache;
// Compile separately so cold dependency downloads do not consume the service
// readiness budget. The actual fixture still has to become ready in 60 seconds.
const fixtureDir = await mkdtemp(join(tmpdir(), "goswarm-service-smoke-"));
const fixture = join(fixtureDir, "host");
try {
  await promisify(execFile)(
    "go",
    ["build", "-o", fixture, "./testsupport/workerfixture"],
    {
      cwd: fileURLToPath(new URL("../../clients/nsgo", import.meta.url)),
      timeout: 180000,
    },
  );
} catch (error) {
  await rm(fixtureDir, { recursive: true, force: true });
  throw error;
}
const child = spawn(fixture, [origin], {
  detached: true,
  stdio: ["ignore", "pipe", "pipe"],
});
let stderr = "";
child.stderr.on("data", (b) => (stderr += b));
let client: Connection | undefined;
try {
  const code = await new Promise<string>((resolve, reject) => {
    const timer = setTimeout(
      () => reject(Error("Fixture timed out: " + stderr)),
      60000,
    );
    let out = "";
    child.stdout.on("data", (b) => {
      out += b;
      const m = out.match(/"connectionId":"(\d{6})"/);
      if (m) {
        clearTimeout(timer);
        resolve(m[1]);
      }
    });
    child.on("exit", (n) => {
      clearTimeout(timer);
      reject(Error(`Fixture exited ${n}: ${stderr}`));
    });
    child.on("error", (error) => {
      clearTimeout(timer);
      reject(error);
    });
  });
  const root = await fetch(origin + "/", { redirect: "manual" });
  assert.ok(
    [302, 307].includes(root.status),
    `root redirect: ${root.status}`,
  );
  assert.equal(
    new URL(root.headers.get("location")!, origin).pathname,
    "/chat/",
  );
  for (const path of [
    "/healthz",
    "/chat/",
    "/assets/chat/nsgo.json",
    "/assets/chat/sqlite-worker.mjs",
    "/assets/chat/wa-sqlite-async.wasm",
    "/assets/chat/wa-sqlite-LICENSE.txt",
    "/api/account",
  ]) {
    assert.equal((await fetch(origin + path)).status, 200, path);
  }
  for (const path of [
    "/docs",
    "/zh-CN/docs",
    "/download",
    "/assets/missing.js",
    "/api/releases",
  ]) {
    assert.equal((await fetch(origin + path)).status, 404, path);
  }
  const shell = await (await fetch(origin + "/chat/")).text();
  assert.match(shell, /assets\/chat\/icon\.png/);
  assert.doesNotMatch(shell, /_next\//);
  assert.equal((await fetch(origin + "/assets/chat/icon.png")).status, 200);
  await smokeConsole(origin, shell);
  const service = new Service(origin, cache);
  const config = await service.config();
  assert.equal(config.deployment, "self-hosted");
  assert.ok(config.serviceId);
  const saved = await service.pair(code);
  client = await new Connection(
    saved,
    await service.identity(),
    config,
  ).connect();
  if (process.argv[3] === "--go-server")
    assert.equal(client.path, "Relay · WebSocket");
  const providers = await client.call<{ id: string }[]>({
    method: "providers",
  });
  assert.ok(providers.some((p) => p.id === "fixture"));
  const page = await client.call<{ sessions: { id: string }[] }>({
    method: "sessions",
    provider: "fixture",
  });
  assert.equal(page.sessions[0].id, "isolated");
  await client.call({
    method: "send",
    provider: "fixture",
    session: "isolated",
    text: "Worker ↔ Go signed-lease smoke test",
  });
  const transcript = await client.call({
    method: "transcript",
    provider: "fixture",
    session: "isolated",
  });
  assert.match(JSON.stringify(transcript), /signed-lease smoke test/);
  console.log(
    "Service HTTP, encrypted consent pairing, signed host access, sessions and send passed",
  );
} finally {
  client?.close();
  if (child.pid) {
    try {
      process.kill(-child.pid, "SIGTERM");
    } catch {}
  }
  child.stdout.destroy();
  child.stderr.destroy();
  await rm(fixtureDir, { recursive: true, force: true });
}
