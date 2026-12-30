import { defineWranglerConfig } from "wrangler/experimental-config";

export default defineWranglerConfig({
  keepNames: false,
  assetsDirectory: "./build/self-hosted-assets",
});
