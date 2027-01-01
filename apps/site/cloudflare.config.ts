import { bindings, defineConfig, exports, triggers } from "cf/config";

export default defineConfig({
  worker: {
    name: "goswarm",
    entrypoint: "./worker.ts",
    compatibilityDate: "2026-03-17",
    compatibilityFlags: ["nodejs_compat", "global_fetch_strictly_public"],
    workersDev: true,
    assets: {
      runWorkerFirst: ["/web", "/web/", "/chat", "/chat/", "/p2p/*", "/api/*"],
      htmlHandling: "none",
    },
    triggers: [triggers.scheduled({ schedule: "17 * * * *" })],
    env: {
      ASSETS: bindings.assets(),
      ...(process.env.GOSWARM_RELEASE_BUCKET
        ? {
            RELEASES: bindings.r2({ name: process.env.GOSWARM_RELEASE_BUCKET }),
          }
        : {}),
      DB: bindings.d1(),
      ROOMS: bindings.durableObject({
        worker: "goswarm",
        exportName: "RelayRoom",
      }),
    },
    exports: {
      RelayRoom: exports.durableObject({ storage: "sqlite" }),
    },
  },
});
