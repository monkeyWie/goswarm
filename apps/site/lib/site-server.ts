import { nativeCheckoutPage } from "./native-checkout";
import type { SiteContext } from "./catalog";
import handler from "@tanstack/react-start/server-entry";
import { getReleaseCatalog, type ReleaseEnv } from "./release-cache";
import { mirroredCatalog } from "./update-mirror";
import type { ExecutionContext } from "@cloudflare/workers-types";
import type { PricingBinding } from "./pricing";
import { sitePage } from "./language-routing";

export async function serveSite(
  request: Request,
  env: ReleaseEnv & { ASSETS: { fetch(request: Request): Promise<Response> } },
  ctx: ExecutionContext,
  pricing?: PricingBinding,
) {
  const url = new URL(request.url);
  const path = url.pathname;
  if (pricing && path === "/checkout") return nativeCheckoutPage(request);
  if (/^\/(?:zh-CN\/)?features\/?$/.test(path)) {
    url.pathname = path.startsWith("/zh-CN") ? "/zh-CN" : "/";
    url.hash = "tools";
    return Response.redirect(url.href, 308);
  }
  if (/^\/(?:zh-CN\/)?docs\/agents\/codex-(app|cli)\/?$/.test(path)) {
    url.pathname = path.replace(/-(app|cli)\/?$/, "");
    return Response.redirect(url.href, 308);
  }
  if (path === "/api/search") {
    if (!["GET", "HEAD"].includes(request.method))
      return new Response(null, {
        status: 405,
        headers: { Allow: "GET, HEAD" },
      });
    url.pathname = "/search.json";
    return env.ASSETS.fetch(new Request(url, request));
  }
  if (sitePage(path) && path.length > 1 && path.endsWith("/")) {
    url.pathname = path.slice(0, -1);
    return Response.redirect(url.href, 308);
  }
  // HTML asset handling is disabled so language negotiation always runs first.
  // Only these public routes receive prerendered files. The rest go to Start.
  if (
    import.meta.env.PROD &&
    ["GET", "HEAD"].includes(request.method) &&
    /^\/(?:zh-CN(?:\/|$))?(?:$|technology$|docs(?:\/|$))/.test(path) &&
    !path.endsWith(".html")
  ) {
    const asset = new URL(url);
    asset.pathname = (path === "/" ? "" : path) + "/index.html";
    const response = await env.ASSETS.fetch(new Request(asset, request));
    if (response.status !== 404) return response;
  }
  return handler.fetch(request, {
    context: {
      ...pricing,
      loadReleases: async () =>
        (await mirroredCatalog(
          url.searchParams.get("release"),
          env.RELEASES,
        )) ?? getReleaseCatalog(env, (task) => ctx.waitUntil(task)),
    } satisfies SiteContext,
  });
}
