import { copyFile, writeFile } from "node:fs/promises";
import { createServer } from "vite";
import { fumadocsMdx } from "fumadocs-mdx/vite";
await copyFile("app/icon.png", "public/icon.png");
const server = await createServer({
  configFile: false,
  logLevel: "silent",
  define: {
    "import.meta.env.VITE_SITE_URL": JSON.stringify(process.env.SITE_URL || ""),
  },
  plugins: [fumadocsMdx({ index: false })],
  server: { middlewareMode: true, watch: null, hmr: false, ws: false },
  optimizeDeps: { noDiscovery: true },
});
try {
  const { resource, staticPages } =
    await server.ssrLoadModule("/lib/resources.ts");
  for (const file of ["search.json", "sitemap.xml", "robots.txt"]) {
    const response = await resource(file);
    await writeFile("public/" + file, await response.text());
  }
  process.stdout.write(JSON.stringify(staticPages()));
} finally {
  await server.close();
}
