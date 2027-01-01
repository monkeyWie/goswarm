import type { ReleaseCatalog } from "../lib/releases";
import { translate, type Locale } from "../lib/i18n";
import { LocalizedLink as Link } from "../components/locale";
import { ReleaseDownloads } from "../components/release-downloads";
import { SiteShell } from "../components/site";
import "./download.css";

export default function DownloadPage({
  lang,
  catalog,
}: {
  lang: Locale;
  catalog: ReleaseCatalog;
}) {
  const t = translate(lang);
  return (
    <SiteShell>
      <main id="main" className="downloads site-width">
        <ReleaseDownloads lang={lang} catalog={catalog} />
        <div className="download-help">
          <Link href="/docs/quick-start">{t("快速开始")}</Link>
          <Link href="/docs/architecture/performance">{t("性能说明")}</Link>
          <Link href="/docs/contributing/development">{t("从源码构建")}</Link>
        </div>
      </main>
    </SiteShell>
  );
}
