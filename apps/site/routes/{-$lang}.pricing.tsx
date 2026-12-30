import { createFileRoute } from "@tanstack/react-router";
import { marketingHead } from "../lib/seo";
import { routeLocale } from "../lib/route";
import { readPricing } from "../lib/catalog";
import Pricing from "../app/pricing";
export const Route = createFileRoute("/{-$lang}/pricing")({
  loader: ({ params }) => {
    routeLocale(params.lang);
    return readPricing();
  },
  headers: () => ({ "Cache-Control": "private, no-store" }),
  head: ({ params }) => marketingHead(routeLocale(params.lang), "/pricing"),
  component: () => (
    <Pricing
      lang={routeLocale(Route.useParams().lang)}
      pricing={Route.useLoaderData()}
    />
  ),
});
