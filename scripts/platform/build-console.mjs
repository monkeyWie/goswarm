import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
  cpSync,
  existsSync,
  mkdirSync,
  readFileSync,
  readdirSync,
  rmSync,
  statSync,
  writeFileSync,
} from "node:fs";
import { fileURLToPath } from "node:url";
import { join, resolve } from "node:path";

const root = fileURLToPath(new URL("../../", import.meta.url));
const output = join(root, "build/nsgo-console");
const selfHosted = process.argv.includes("--self-hosted");
const outIndex = process.argv.indexOf("--out");
const outArg = outIndex >= 0 ? process.argv[outIndex + 1] : undefined;
if (outIndex >= 0 && !outArg) throw new Error("--out requires a directory");
const publicDir = outArg
  ? resolve(process.cwd(), outArg)
  : join(root, "build/self-hosted-assets");
const siteConsole = !selfHosted && Boolean(outArg);
if (!siteConsole) rmSync(publicDir, { recursive: true, force: true });
const assets = join(publicDir, "assets/chat");
const version =
  process.env.VERSION ||
  readFileSync(join(root, "clients/nsgo/nsgo.yaml"), "utf8").match(
    /^version:\s*([0-9.]+)\s*$/m,
  )[1];
mkdirSync(output, { recursive: true });
const result = spawnSync(
  "sh",
  ["scripts/build.sh", "web", "-output", output, "-version", version],
  {
    cwd: root,
    stdio: "inherit",
    env: { ...process.env, GOSWARM_SITE_CONSOLE: String(siteConsole) },
  },
);
if (result.status !== 0) process.exit(result.status ?? 1);
const built = join(output, `Goswarm-${version}-web`);
if (!existsSync(join(built, "nsgo.json")))
  throw new Error("NSGo did not produce the Web manifest");
const config = JSON.parse(readFileSync(join(built, "nsgo.json"), "utf8"));
rmSync(assets, { recursive: true, force: true });
mkdirSync(assets, { recursive: true });
// NSGo owns the manifest, splitting, compression and loader. Static hosts
// serve its client-decoded gzip copies only. Raw data can exceed CF's 25 MiB.
const { boot, data, lazy } = config.wasmChunks;
const modules = [config, ...boot, ...Object.values(lazy ?? {})];
const chunks = [...modules.map((m) => m.wasmGzip), ...data.map((d) => d.gzip)];
for (const file of [
  config.exec,
  config.worker,
  ...Object.values(config.resources ?? {}),
  ...chunks,
  "sqlite-worker.mjs",
  "wa-sqlite-async.wasm",
  "wa-sqlite-LICENSE.txt",
]) {
  cpSync(join(built, file), join(assets, file));
}
// Keep the observer module-local, leaving fetch for the rest of the app untouched.
// The loader and its observation code share one content-addressed URL.
const loader = [
  readFileSync(join(root, "clients/nsgo/web/download.mjs"), "utf8"),
  readFileSync(join(built, config.loader), "utf8"),
].join("\n");
config.loader =
  "nsgo." +
  createHash("sha256").update(loader).digest("hex").slice(0, 10) +
  ".js";
writeFileSync(join(assets, config.loader), loader);
writeFileSync(join(assets, "nsgo.json"), JSON.stringify(config));
// Lazy modules load after startup and must not be included in the denominator.
const downloads = Object.fromEntries(
  [
    config.wasmGzip,
    ...boot.map((m) => m.wasmGzip),
    ...data.map((d) => d.gzip),
  ].map((name) => [name, statSync(join(assets, name)).size]),
);
const webAssets = join(root, "clients/nsgo/web");
const mark = readFileSync(join(webAssets, "mark.svg"));
const css = [
  ':root{--goswarm-mark:url("data:image/svg+xml;base64,' +
    mark.toString("base64") +
    '")}',
  ...["loading-mark.css", "console-loading.css"].map((name) =>
    readFileSync(join(webAssets, name), "utf8"),
  ),
].join("\n");
cpSync(join(webAssets, "icon.png"), join(assets, "icon.png"));
const html = readFileSync(join(root, "clients/nsgo/web/index.html"), "utf8")
  .replace("__LOADER__", config.loader)
  .replace("__PRIMARY__", config.wasmGzip)
  .replace("__LOADING_CSS__", () => css)
  .replace("__DOWNLOAD_SIZES__", JSON.stringify(downloads))
  .replace(
    "__NSGO_CONFIG__",
    JSON.stringify(config).replaceAll("<", "\\u003c"),
  );
writeFileSync(join(assets, "index.html"), html);
const headers = readdirSync(assets)
  .filter((file) => /\.[0-9a-f]{10}\./.test(file))
  .map((file) => {
    // The Worker's ASSETS binding can omit Content-Length on streamed files.
    const size = downloads[file]
      ? `  X-Goswarm-Size: ${downloads[file]}\n`
      : "";
    return `/assets/chat/${file}\n  Cache-Control: public, max-age=31536000, immutable\n${size}`;
  })
  .join("\n");
writeFileSync(
  join(publicDir, "_headers"),
  headers +
    "\n/assets/chat/nsgo.json\n  Cache-Control: no-cache\n\n/assets/chat/index.html\n  Cache-Control: no-cache\n",
);
for (const file of readdirSync(assets)) {
  if (statSync(join(assets, file)).size > 25 * 1024 * 1024)
    throw new Error(`CF asset exceeds 25 MiB: ${file}`);
}
const bytes = chunks.reduce(
  (sum, file) => sum + statSync(join(assets, file)).size,
  0,
);
console.log(
  `NSGo console: ${modules.length} modules, ${data.length} data chunks, ${(bytes / 1048576).toFixed(2)} MiB gzip`,
);
