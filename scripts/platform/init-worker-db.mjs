// Vite's Miniflare scopes unpinned D1 bindings to the Worker. Wrangler uses the binding name.
import { readFileSync, existsSync } from "node:fs";
import { execFileSync } from "node:child_process";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";

const [file, scope, ...args] = process.argv.slice(2);
if (!file || !["--local", "--remote"].includes(scope))
  throw Error("Specify the schema and --local or --remote");
const vite = scope === "--local" && args[0] === "--vite";
if (vite) args.shift();
if (
  args.length &&
  !(scope === "--local" && args.length === 2 && args[0] === "--persist-to")
)
  throw Error("Unexpected D1 argument");
const sql = readFileSync(file, "utf8");
const run = (...argv) =>
  execFileSync("cf", argv, {
    encoding: "utf8",
    stdio: ["ignore", "pipe", "inherit"],
    timeout: 120000,
    maxBuffer: 8 * 1024 * 1024,
  });
const config = resolve("cloudflare.config.ts");
const worker = existsSync(config)
  ? (await import(pathToFileURL(config))).default.worker
  : JSON.parse(
      readFileSync(
        ".cloudflare/output/v1/workers/default/worker.config.json",
        "utf8",
      ),
    );
let id = worker.env.DB.id;
if (scope === "--local") id ??= vite ? `DB-${worker.name}` : "DB";
else {
  if (!id) {
    // A newly provisioned database must come from this Worker's active version.
    const result = JSON.parse(
      run("workers", "deployments", "list", "--worker", worker.name),
    );
    const versions = (result.deployments ?? result)[0]?.versions;
    if (versions?.length !== 1 || versions[0].percentage !== 100)
      throw Error("Cannot resolve DB for a split or missing deployment");
    const version = JSON.parse(
      run(
        "workers",
        "versions",
        "get",
        versions[0].version_id,
        "--worker",
        worker.name,
      ),
    );
    id = version.bindings.find((b) => b.name === "DB" && b.type === "d1")?.id;
  }
  if (!/^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/i.test(id))
    throw Error("Missing D1 binding DB");
}
const query = (text) =>
  JSON.parse(
    run(
      "d1",
      "raw",
      id,
      ...(scope === "--local" ? ["--local", ...args] : []),
      "--sql=" + text,
    ),
  );
if (scope === "--remote") {
  const check = query(
    "SELECT count(*) FROM sqlite_schema WHERE type='table' AND name='devices'",
  );
  const count = check[0]?.results?.rows?.[0]?.[0];
  if (count === 1) {
    console.log("D1 already initialized. Existing data preserved.");
    process.exit(0);
  }
  if (count !== 0) throw Error("Could not verify D1 initialization state");
}
const written = query(sql);
if (!written.length || written.some((r) => !r.success))
  throw Error("D1 initialization failed");
query(
  "SELECT count(*) FROM devices; SELECT count(*) FROM pairings; SELECT count(*) FROM metadata;",
);
if (worker.env.ACCOUNT_QUOTAS) query("SELECT count(*) FROM plans");
console.log("D1 schema initialized");
