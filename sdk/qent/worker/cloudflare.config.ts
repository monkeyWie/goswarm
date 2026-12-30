import { bindings, defineConfig, exports } from "cf/config";

export default defineConfig({
  worker: {
    name: "qent-local",
    entrypoint: "./index.ts",
    compatibilityDate: "2026-09-01",
    env: {
      ROOMS: bindings.durableObject({
        worker: "qent-local",
        exportName: "QentRoom",
      }),
    },
    exports: {
      QentRoom: exports.durableObject({ storage: "sqlite" }),
    },
  },
});
