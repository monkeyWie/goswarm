import { createFileRoute } from "@tanstack/react-router";
import { marketingHead } from "../lib/seo";
import { routeLocale } from "../lib/route";
import Technology from "../app/technology";
export const Route = createFileRoute("/{-$lang}/technology")({
  beforeLoad: ({ params }) => {
    routeLocale(params.lang);
  },
  head: ({ params }) => marketingHead(routeLocale(params.lang), "/technology"),
  component: () => <Technology lang={routeLocale(Route.useParams().lang)} />,
});
