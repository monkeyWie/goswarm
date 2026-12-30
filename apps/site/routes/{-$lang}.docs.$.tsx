import { createFileRoute, notFound } from "@tanstack/react-router";
import { pageMetadata } from "../lib/seo";
import { routeLocale } from "../lib/route";
import { source } from "../lib/source";
import { DocsShell } from "../app/docs-shell";
import { Doc } from "../app/doc";

function resolvePage(params: { lang?: string; _splat?: string }) {
  const lang = routeLocale(params.lang);
  const page = source.getPage(
    params._splat?.split("/").filter(Boolean) ?? [],
    lang,
  );
  if (!page) throw notFound();
  return { lang, page };
}
export const Route = createFileRoute("/{-$lang}/docs/$")({
  loader: async ({ params }) => {
    await resolvePage(params).page.data.preload();
  },
  head: ({ params }) => {
    const { lang, page } = resolvePage(params);
    return pageMetadata(
      lang,
      page.url.replace(/^\/zh-CN(?=\/|$)/, ""),
      `${page.data.title} · Goswarm ${lang === "en" ? "Docs" : "文档"}`,
      page.data.description ?? "",
    );
  },
  component: Docs,
});
function Docs() {
  const { page, lang } = resolvePage(Route.useParams());
  return (
    <DocsShell lang={lang}>
      <Doc lang={lang} page={page} />
    </DocsShell>
  );
}
