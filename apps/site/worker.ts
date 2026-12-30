import type { ExecutionContext } from "@cloudflare/workers-types";
import { handleReleaseCatalog } from "./lib/release-cache";
import { withSiteLanguage } from "./lib/language-routing";
import { handleConsole } from "./lib/console-route";
import { serveSite } from "./lib/site-server";
import { handleCore, RelayRoom, type CoreEnv } from "@goswarm/worker-core";
export { RelayRoom };
export default {
  async fetch(
    request: Request,
    env: CoreEnv & { ASSETS: Fetcher },
    ctx: ExecutionContext,
  ) {
    const console = await handleConsole(request, env);
    if (console) return console;
    return withSiteLanguage(
      request,
      async () =>
        (await handleReleaseCatalog(request, env, ctx)) ??
        (await handleCore(request, env)) ??
        serveSite(request, env, ctx),
    );
  },
  async scheduled(_event: ScheduledController, env: CoreEnv) {
    await env.DB.prepare("DELETE FROM pairings WHERE expires < ?")
      .bind(Math.floor(Date.now() / 1000) - 86400)
      .run();
  },
};
