import type { ReleaseCatalog } from "../lib/releases";
import { translate, type Locale } from "../lib/i18n";
import { LocalizedLink as Link } from "../components/locale";
import { ArrowUpRight, Globe } from "lucide-react";
import { ReleaseDownloads } from "../components/release-downloads";
import { SiteShell } from "../components/site";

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
      <main id="main">
        <header className="plan-intro site-width">
          <h1>{lang === "en" ? "Download goswarm" : "下载 goswarm"}</h1>
          <p>
            {lang === "en"
              ? "Run agents on your computer. Continue from your phone or browser."
              : "在电脑上运行 Agent，用手机或浏览器继续工作。"}
          </p>
        </header>
        <ReleaseDownloads lang={lang} catalog={catalog} />
        <section className="site-width download-web">
          <div>
            <Globe size={28} />
            <h2>{t("也可以，什么都不安装。")}</h2>
            <p>
              {t(
                "浏览器打开控制台，输入设备编号，配对后继续对话。被控电脑仍需运行 Goswarm 桌面端。",
              )}
            </p>
          </div>
          <Link className="button primary" href="/web">
            {t("打开 Web 控制台")}
            <ArrowUpRight size={16} />
          </Link>
        </section>

        <section className="site-width download-help">
          <h2>{t("第一次使用？")}</h2>
          <p>
            {t(
              "先在安装 Agent 的电脑上启动 Goswarm，按面板提示接入 Codex。然后在另一台设备输入编号，完成授权。",
            )}
          </p>
          <Link className="button" href="/docs/quick-start">
            {t("查看快速开始")}
            <ArrowUpRight size={15} />
          </Link>
          <p className="measurement-note">
            {t("安装包大小见上方各平台链接。macOS 预览构建的内存测量见")}{" "}
            <Link href="/docs/architecture/performance">{t("性能说明")}</Link>。
          </p>
        </section>
      </main>
    </SiteShell>
  );
}
