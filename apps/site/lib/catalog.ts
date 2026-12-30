import { createServerFn, getGlobalStartContext } from "@tanstack/react-start";
import { setResponseHeader } from "@tanstack/react-start/server";
import type { PricingBinding, PricingData } from "./pricing";
import type { ReleaseCatalog } from "./releases";

export type SiteContext = Partial<PricingBinding> & {
  loadReleases: () => Promise<ReleaseCatalog>;
};
declare module "@tanstack/react-router" {
  interface Register {
    server: { requestContext: SiteContext };
  }
}

export const readPricing = createServerFn({ method: "GET" }).handler(
  async (): Promise<PricingData | null> => {
    const context = getGlobalStartContext() as SiteContext | undefined;
    setResponseHeader("Cache-Control", "private, no-store");
    if (!context?.loadSitePricing) return { deployment: "self-hosted" };
    try {
      return { deployment: "saas", ...(await context.loadSitePricing()) };
    } catch {
      console.warn("site_pricing_unavailable");
      return null;
    }
  },
);
export const readReleases = createServerFn({ method: "GET" }).handler(
  async (): Promise<ReleaseCatalog> => {
    const context = getGlobalStartContext() as SiteContext | undefined;
    try {
      if (!context) throw Error("Missing request context");
      return await context.loadReleases();
    } catch {
      console.warn("release_catalog_unavailable");
      return { release: null, checkedAt: null, stale: true };
    }
  },
);
