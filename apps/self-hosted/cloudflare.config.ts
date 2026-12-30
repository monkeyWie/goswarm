import { bindings, defineConfig, exports, triggers } from "cf/config";

export default defineConfig({
  worker: {
    name: "goswarm-self-hosted",
    entrypoint: "./src/index.ts",
    compatibilityDate: "2026-11-13",
    workersDev: true,
    assets: {
      runWorkerFirst: ["/", "/healthz", "/chat", "/chat/", "/p2p/*", "/api/*"],
      htmlHandling: "none",
    },
    triggers: [triggers.scheduled({ schedule: "17 * * * *" })],
    env: {
      ASSETS: bindings.assets(),
      DB: bindings.d1({ name: "goswarm" }),
      ROOMS: bindings.durableObject({
        worker: "goswarm-self-hosted",
        exportName: "RelayRoom",
      }),
      RATE_LIMIT_20: bindings.rateLimit({
        namespace: "40522",
        simple: { limit: 20, period: 60 },
      }),
      RATE_LIMIT_60: bindings.rateLimit({
        namespace: "40523",
        simple: { limit: 60, period: 60 },
      }),
    },
    exports: {
      RelayRoom: exports.durableObject({ storage: "sqlite" }),
    },
  },
});
