/// <reference types="node" />
import { setTimeout as delay } from "node:timers/promises";
import { spawn } from "node:child_process";
import { URL, fileURLToPath } from "node:url";
import { once } from "node:events";
import { createServer } from "node:net";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
process.chdir(fileURLToPath(new URL(".", import.meta.url)));
async function localPort() {
  const listener = createServer();
  listener.listen(0, "127.0.0.1");
  await once(listener, "listening");
  const addr = listener.address();
  if (!addr || typeof addr === "string") throw Error("unavailable listener");
  const port = addr.port;
  listener.close();
  await once(listener, "close");
  return port;
}
const [port, workerPort] = await Promise.all([localPort(), localPort()]);
const dir = await mkdtemp(join(tmpdir(), "qent-"));
// Run the same config loader as production instead of recreating bindings here.
const worker = spawn(
  process.execPath,
  [
    fileURLToPath(import.meta.resolve("wrangler")),
    "dev",
    "--experimental-new-config",
    "--local",
    "--ip",
    "127.0.0.1",
    "--port",
    String(workerPort),
    "--inspector-port",
    "0",
    "--persist-to",
    dir,
    "--var",
    "ALLOWED_ORIGINS:http://127.0.0.1:" + port,
  ],
  { stdio: ["ignore", "inherit", "inherit"] },
);
const exit = once(worker, "exit");
try {
  const server = "http://127.0.0.1:" + workerPort;
  const deadline = Date.now() + 30000;
  while (true) {
    if (worker.exitCode !== null || worker.signalCode || Date.now() >= deadline)
      throw Error("Qent Worker failed to start");
    const res = await fetch(server + "/qent/" + "a".repeat(43), {
      signal: AbortSignal.timeout(1000),
    }).catch(() => null);
    if (res?.status === 426) break;
    await delay(150);
  }
  const child = spawn(
    "go",
    [
      "test",
      "-count=1",
      "-timeout=100s",
      "-v",
      "-run",
      "TestExternal|TestBrowser",
      ".",
    ],
    {
      cwd: "..",
      stdio: "inherit",
      env: {
        ...process.env,
        GOWORK: "off",
        QENT_TEST_SERVER: server,
        QENT_BROWSER_SERVER: server,
        QENT_BROWSER_PORT: String(port),
      },
    },
  );
  const [code] = await once(child, "exit");
  process.exitCode = code ?? 1;
} finally {
  worker.kill();
  const stop = setTimeout(() => worker.kill("SIGKILL"), 5000);
  await exit;
  clearTimeout(stop);
  await rm(dir, { recursive: true, force: true });
}
