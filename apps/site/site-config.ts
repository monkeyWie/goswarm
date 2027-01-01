import tailwind from "@tailwindcss/vite";
import { resolve, relative } from "node:path";
import { cloudflare } from "@cloudflare/vite-plugin";
import { tanstackStart } from "@tanstack/react-start/plugin/vite";
import { fumadocsMdx } from "fumadocs-mdx/vite";
import react from "@vitejs/plugin-react";
import { execFile } from "node:child_process";
import { promisify } from "node:util";
import { defineConfig } from "vite";

import { siteIntegrations } from "./lib/site-integrations.ts";

const docsUI = [
  "fumadocs-ui/components/card",
  "fumadocs-ui/components/dialog/search",
  "fumadocs-ui/i18n",
  "fumadocs-ui/layouts/docs",
  "fumadocs-ui/layouts/docs/page",
  "fumadocs-ui/mdx",
  "fumadocs-ui/provider/base",
  "fumadocs-ui/provider/tanstack",
];

export function siteConfig(
  options: {
    collection?: string;
    envDir?: string;
    stateDirectory?: string;
    origin?: string;
    supportEmail?: string;
    legal?: boolean;
  } = {},
) {
  const site = import.meta.dirname;
  const srcDirectory = relative(process.cwd(), site) || ".";
  const publicSettings = {
    ...siteIntegrations(process.env),
    SITE_URL: process.env.SITE_URL || options.origin,
    SUPPORT_EMAIL: options.supportEmail,
    TERMS_URL: options.legal ? "{localePrefix}/terms" : undefined,
    PRIVACY_URL: options.legal ? "{localePrefix}/privacy" : undefined,
    GOOGLE_LOGIN: String(process.env.GOSWARM_GOOGLE_LOGIN === "true"),
    GITHUB_LOGIN: String(process.env.GOSWARM_GITHUB_LOGIN === "true"),
  };
  const define = Object.fromEntries(
    Object.entries(publicSettings).map(([key, value]) => [
      "import.meta.env.VITE_" + key,
      JSON.stringify(value || ""),
    ]),
  );
  return defineConfig(async ({ command, isPreview }) => {
    const paths = isPreview
      ? []
      : await buildResources(site, publicSettings.SITE_URL);
    return {
      // Optimize the same Fumadocs entry points on both sides so its icons
      // resolve from the same package during server rendering and hydration.
      environments: {
        client: { optimizeDeps: { include: docsUI } },
        ssr: {
          optimizeDeps: { include: ["fumadocs-mdx/runtime/macro", ...docsUI] },
        },
      },
      envDir: options.envDir,
      publicDir: resolve(site, "public"),
      define,

      resolve: {
        alias: options.collection
          ? [{ find: /^\.\/collection$/, replacement: options.collection }]
          : [],
      },
      plugins: [
        cloudflare({
          viteEnvironment: { name: "ssr" },
          remoteBindings: false,
          persistState: options.stateDirectory
            ? { path: options.stateDirectory }
            : true,
        }),
        tailwind(),
        fumadocsMdx({ index: false }),
        tanstackStart({
          srcDirectory,
          pages: paths.map((path) => ({ path })),
          prerender: {
            enabled: command === "build",
            autoStaticPathsDiscovery: false,
            crawlLinks: false,
            failOnError: true,
            concurrency: 4,
          },
        }),
        react(),
      ],
    };
  });
}

// Fumadocs renders the full-text index in Node. Neither the browser nor a
// request Worker needs to render every document to answer a search.
async function buildResources(
  site: string,
  origin?: string,
): Promise<string[]> {
  // The MDX compiler runs in a Vite development server. Isolate its JSX
  // runtime from the production React build and keep its assets local.
  const { stdout } = await promisify(execFile)(
    process.execPath,
    ["build-resources.mjs"],
    {
      cwd: site,
      timeout: 120000,
      env: { ...process.env, NODE_ENV: "development", SITE_URL: origin ?? "" },
    },
  );
  return JSON.parse(stdout);
}
