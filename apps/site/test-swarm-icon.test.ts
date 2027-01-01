import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import paths from "../../internal/brandicons/paths.json";

test("both standalone architecture diagrams use the shared Agent Swarm mark", () => {
  for (const locale of ["en", "zh-CN"]) {
    const diagram = new URL(
      `./public/studio/architecture.${locale}.svg`,
      import.meta.url,
    );
    assert.ok(
      readFileSync(diagram, "utf8").includes(`d="${paths.swarm}"`),
      `Update the Agent Swarm mark in ${diagram.pathname}`,
    );
  }
});
