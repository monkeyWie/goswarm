import { BrandMark } from "@goswarm/account-ui";
import { type Locale, translate, localizeHref } from "../lib/i18n";

import { DocsProvider } from "../components/docs-provider";
import { DocsLayout } from "fumadocs-ui/layouts/docs";
import { source } from "../lib/source";
import type { ReactNode } from "react";
import "../components/docs.css";

export function DocsShell({
  lang,
  children,
}: {
  lang: Locale;
  children: ReactNode;
}) {
  const t = translate(lang);
  return (
    <DocsProvider locale={lang}>
      <DocsLayout
        tree={source.getPageTree(lang)}
        nav={{
          title: (
            <span className="brand">
              <BrandMark /> Goswarm{" "}
              <span className="docs-wordmark">/ {t("文档")}</span>
            </span>
          ),
          url: localizeHref("/", lang),
        }}
        githubUrl="https://github.com/monkeyWie/goswarm"
        links={[
          { text: t("特性"), url: localizeHref("/", lang) + "#swarm" },
          { text: t("技术栈"), url: localizeHref("/technology", lang) },
          { text: t("价格"), url: localizeHref("/pricing", lang) },
          { text: t("下载"), url: localizeHref("/download", lang) },
          { text: t("打开网页版"), url: "/web" },
        ]}
      >
        {children}
      </DocsLayout>
    </DocsProvider>
  );
}
