import { type Locale } from "../lib/i18n";
import {
  DocsBody,
  DocsDescription,
  DocsPage,
  DocsTitle,
  EditOnGitHub,
} from "fumadocs-ui/layouts/docs/page";
import type { source } from "../lib/source";
import { getMDXComponents } from "../components/mdx";
import { DocsFooter } from "../components/docs-footer";

import { use } from "react";
export function Doc({
  page,
  lang,
}: {
  page: NonNullable<ReturnType<typeof source.getPage>>;
  lang: Locale;
}) {
  const { toc } = use(page.data.load());
  const MDX = page.data.body;
  return (
    <DocsPage toc={toc} full={page.data.full} slots={{ footer: DocsFooter }}>
      <DocsTitle>{page.data.title}</DocsTitle>
      <DocsDescription>{page.data.description}</DocsDescription>
      <DocsBody>
        <MDX components={getMDXComponents(undefined, lang)} />
      </DocsBody>
      <EditOnGitHub
        href={`https://github.com/monkeyWie/goswarm/edit/main/apps/site/content/docs/${page.path}`}
      >
        {lang === "en" ? "Edit this page on GitHub" : "在 GitHub 上编辑此页"}
      </EditOnGitHub>
    </DocsPage>
  );
}
