import { createFromSource } from "fumadocs-core/search/server";
import { source } from "./source";
import { locales, localizeHref } from "./i18n";
import { siteOrigin, languageAlternates } from "./seo";

const search = createFromSource(source);
export async function resource(path: string) {
  if (path === "search.json") return search.staticGET();
  if (path === "robots.txt") {
    const lines = [
      "User-agent: *",
      "Allow: /",
      ...["/web", "/chat", "/account", "/admin", "/api/", "/p2p/"].map(
        (p) => "Disallow: " + p,
      ),
    ];
    if (siteOrigin) lines.push("Sitemap: " + siteOrigin + "/sitemap.xml");
    return new Response(lines.join("\n") + "\n");
  }
  const urls = siteOrigin
    ? locales
        .flatMap((lang) => [
          ...["/", "/technology", "/pricing", "/download"].map((path) =>
            localizeHref(path, lang),
          ),
          ...source.getPages(lang).map((p) => p.url),
        ])
        .map((url) => {
          const links = languageAlternates(
            url.replace(/^\/zh-CN(?=\/|$)/, "") || "/",
          )!;
          return `<url><loc>${siteOrigin}${url}</loc>${Object.entries(links)
            .map(
              ([lang, href]) =>
                `<xhtml:link rel="alternate" hreflang="${lang}" href="${href}"/>`,
            )
            .join("")}</url>`;
        })
        .join("\n")
    : "";
  return new Response(
    `<?xml version="1.0" encoding="UTF-8"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">${urls}</urlset>`,
    { headers: { "Content-Type": "application/xml;charset=utf-8" } },
  );
}

export function staticPages() {
  return locales.flatMap((lang) => [
    localizeHref("/", lang),
    localizeHref("/technology", lang),
    ...source.getPages(lang).map((page) => page.url),
  ]);
}
