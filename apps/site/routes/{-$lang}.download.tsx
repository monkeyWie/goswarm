import { createFileRoute } from "@tanstack/react-router";
import { marketingHead } from "../lib/seo";
import { routeLocale } from "../lib/route";
import { readReleases } from "../lib/catalog";
import Download from "../app/download";
export const Route = createFileRoute("/{-$lang}/download")({
  loader: ({ params }) => {
    routeLocale(params.lang);
    return readReleases();
  },
  head: ({ params }) => marketingHead(routeLocale(params.lang), "/download"),
  component: () => (
    <Download
      lang={routeLocale(Route.useParams().lang)}
      catalog={Route.useLoaderData()}
    />
  ),
});
