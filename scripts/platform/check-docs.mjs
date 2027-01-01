// Fail CI for missing bilingual user documentation or mismatched sidebar navigation.
import assert from "node:assert/strict";
import { existsSync, readFileSync, readdirSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const docsRoot = resolve(dirname(fileURLToPath(import.meta.url)), "../../docs/user");

function walk(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) =>
    entry.isDirectory()
      ? walk(resolve(dir, entry.name))
      : [resolve(dir, entry.name)],
  );
}

const files = walk(docsRoot).filter(
  (file) => file.endsWith(".mdx") || file.endsWith(".json"),
);
for (const file of files) {
  const twin = file.includes(".zh-CN.")
    ? file.replace(".zh-CN.", ".")
    : file.replace(/\.(mdx|json)$/, ".zh-CN.$1");
  assert.ok(existsSync(twin), `Missing language variant: ${twin}`);
  if (file.endsWith(".json") && !file.includes(".zh-CN.")) {
    assert.deepEqual(
      JSON.parse(readFileSync(file, "utf8")).pages,
      JSON.parse(readFileSync(twin, "utf8")).pages,
      `Sidebar slugs differ: ${file}`,
    );
  }
}
console.log("Bilingual documentation coverage passed");
