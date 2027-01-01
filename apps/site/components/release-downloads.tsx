import {
  ArrowUpRight,
  Cloud,
  Container,
  Download,
  Monitor,
  Server,
  Smartphone,
} from "lucide-react";
import { translate, type Locale } from "../lib/i18n";
import {
  formatAssetSize,
  releasesURL,
  serverPlatforms,
  type HostingAsset,
  type ReleaseAsset,
  type ReleaseCatalog,
} from "../lib/releases";
import { LocalizedLink as Link } from "./locale";
import { DockerCommand } from "./docker-command";
import { PlatformIcon } from "./platform-icon";

type Package = ReleaseAsset | HostingAsset;
const platforms = {
  macos: "macOS",
  windows: "Windows",
  linux: "Linux",
  android: "Android",
  ios: "iOS",
};
const formats = {
  dmg: "DMG",
  exe: "EXE",
  appimage: "AppImage",
  deb: "DEB",
  arch: "Arch",
  apk: "APK",
  ipa: "IPA",
  zip: "ZIP",
  "tar.gz": "TAR.GZ",
};

// Group Linux formats together. Put Apple Silicon first on Macs and x64 first elsewhere.
function packageOrder(file: Package) {
  const format = file.format === "arch" ? 2 : file.format === "deb" ? 1 : 0;
  const arm = file.architecture === "arm64";
  const first = file.platform === "macos" ? arm : !arm;
  return format * 2 + (first ? 0 : 1);
}

function PackageLink({ file, lang }: { file: Package; lang: Locale }) {
  const t = translate(lang);
  const format = formats[file.format];
  const isServer = file.format === "tar.gz" || file.format === "zip";
  let title: string;
  if (file.platform === "ios") title = t("未签名 IPA");
  else if (file.platform === "macos") {
    title =
      (file.architecture === "arm64" ? "Apple Silicon" : "Intel") +
      " · " +
      file.architecture;
  } else if (isServer) {
    title = file.architecture === "amd64" ? "amd64 (x64)" : "arm64";
  } else if (file.platform === "linux") {
    title = format + " · " + file.architecture;
  } else title = file.architecture + " · " + format;
  const size = formatAssetSize(file.size);
  return (
    <a
      className="package-link"
      href={file.url}
      title={file.name}
      aria-label={[
        isServer ? t("服务端下载") : t("下载"),
        platforms[file.platform],
        title,
        size,
      ].join(" ")}
    >
      <span>{title}</span>
      <span
        className="package-size"
        title={
          file.size.toLocaleString(lang) + (lang === "en" ? " bytes" : " 字节")
        }
      >
        {size}
      </span>
      <Download size={16} aria-hidden="true" />
    </a>
  );
}

export function ReleaseDownloads({
  lang,
  catalog,
}: {
  lang: Locale;
  catalog: ReleaseCatalog;
}) {
  const t = translate(lang);
  const release = catalog.release;
  const hosting = release?.hostingAssets ?? [];

  function row(
    platform: ReleaseAsset["platform"],
    note: string,
    server = false,
  ) {
    const files = (server ? hosting : (release?.assets ?? []))
      .filter((file) => file.platform === platform)
      .sort((a, b) => packageOrder(a) - packageOrder(b));
    const id = server ? "server-" + platform : platform;
    return (
      <article key={id} id={id} className="platform-row">
        <div className="platform-title">
          <PlatformIcon platform={platform} size={26} />
          <div>
            <h3>{platforms[platform]}</h3>
            <p>{note}</p>
          </div>
        </div>
        <div className="package-links">
          {files.map((file) => (
            <PackageLink key={file.name} file={file} lang={lang} />
          ))}
          {!files.length && (
            <span className="package-missing">{t("此版本未提供安装包")}</span>
          )}
        </div>
      </article>
    );
  }

  return (
    <>
      <header className="plan-intro">
        <h1>{t("下载 Goswarm")}</h1>
        <div className="release-info">
          {release ? (
            <>
              <span>
                {release.prerelease && t("开发预览") + " "}v{release.version}
              </span>
              <time dateTime={release.publishedAt}>
                {new Intl.DateTimeFormat(lang, {
                  dateStyle: "medium",
                  timeZone: "UTC",
                }).format(new Date(release.publishedAt))}
              </time>
            </>
          ) : (
            <span>
              {catalog.checkedAt
                ? t("安装包发布后会自动显示在这里。")
                : t("暂时无法获取版本，请在 GitHub Releases 查看下载。")}
            </span>
          )}
          <a href={release?.url || releasesURL}>
            GitHub Releases <ArrowUpRight size={14} />
          </a>
          {release?.checksumsURL && (
            <a href={release.checksumsURL}>
              SHA256SUMS <ArrowUpRight size={14} />
            </a>
          )}
        </div>
        <nav className="download-nav" aria-label={t("下载分类")}>
          {release && (
            <a href="#desktop">
              <Monitor size={17} />
              {t("桌面端")}
            </a>
          )}
          <a href="#mobile">
            <Smartphone size={17} />
            {release ? t("移动端") : t("网页版")}
          </a>
          <a href="#server">
            <Server size={17} />
            {t("服务端")}
          </a>
        </nav>
      </header>

      {release && (
        <section id="desktop" className="download-section">
          <header>
            <h2>{t("桌面端")}</h2>
            <Link href="/docs/quick-start">
              {t("安装指南")} <ArrowUpRight size={15} />
            </Link>
          </header>
          <div className="package-panel">
            {row("macos", "macOS 13+")}
            {row("windows", "Windows 10+")}
            {row("linux", "GTK 4.14+")}
          </div>
        </section>
      )}

      <section id="mobile" className="download-section">
        <header>
          <h2>{release ? t("移动端与网页版") : t("网页版")}</h2>
          <Link href="/docs/guides/devices">
            {t("配对指南")} <ArrowUpRight size={15} />
          </Link>
        </header>
        <div className="package-panel mobile-packages">
          {release && row("android", "Android 9+")}
          {release && row("ios", "iOS 15+")}
          <article id="web" className="platform-row">
            <div className="platform-title">
              <PlatformIcon platform="web" size={26} />
              <div>
                <h3>{t("网页版")}</h3>
                <p>{t("支持 WebAssembly 的浏览器")}</p>
              </div>
            </div>
            <Link href="/web" className="package-link">
              {t("打开网页版")} <ArrowUpRight size={17} />
            </Link>
          </article>
        </div>
      </section>

      <section id="server" className="download-section">
        <header>
          <h2>{t("服务端下载")}</h2>
          <Link href="/docs/self-hosting">
            {t("自托管指南")} <ArrowUpRight size={15} />
          </Link>
        </header>
        <p className="server-intro">
          {lang === "en"
            ? "Pair devices, open the web console and relay encrypted traffic. Your agents and projects stay on your computer."
            : "服务端负责设备配对、Web 控制台和加密中继。Agent 和项目仍在你的电脑上。"}{" "}
          <Link href="/docs/self-hosting/connect">
            {t("部署后接入 Goswarm")}{" "}
            <ArrowUpRight size={14} aria-hidden="true" />
          </Link>
        </p>
        <div className="package-panel">
          <article id="worker" className="platform-row">
            <div className="platform-title">
              <Cloud size={26} aria-hidden="true" />
              <div>
                <h3>Cloudflare Worker</h3>
                <Link href="/docs/self-hosting/cloudflare">
                  {t("部署指南")} <ArrowUpRight size={14} />
                </Link>
              </div>
            </div>
            <div className="package-links">
              <a
                className="package-link deploy-link"
                href="https://deploy.workers.cloudflare.com/?url=https://github.com/monkeyWie/goswarm"
              >
                {t("一键部署")} <ArrowUpRight size={17} />
              </a>
            </div>
          </article>
          <article className="platform-row docker-row" id="docker">
            <div className="platform-title">
              <Container size={26} aria-hidden="true" />
              <div>
                <h3>Docker</h3>
                <Link href="/docs/self-hosting/docker">
                  {lang === "en" ? "Setup and pairing" : "部署与接入指南"}{" "}
                  <ArrowUpRight size={14} />
                </Link>
              </div>
            </div>
            <div className="docker-details">
              <p>
                {lang === "en"
                  ? "One command on a trusted network"
                  : "可信网络内一行启动"}{" "}
                · amd64 / arm64 / 386 / ARMv7
              </p>
              <DockerCommand lang={lang} />
              <p>
                {lang === "en"
                  ? "For public access, protect port 26330 with HTTPS and WSS."
                  : "公网使用时，请为 26330 端口配置 HTTPS 和 WSS 反向代理。"}
              </p>
            </div>
          </article>
          <div className="server-guides">
            <span>{t("独立服务端")}</span>
            <Link href="/docs/self-hosting/go">
              {t("VPS 部署")} <ArrowUpRight size={14} />
            </Link>
          </div>
          {hosting.length ? (
            serverPlatforms.map((platform) =>
              row(platform, platform === "windows" ? "ZIP" : "TAR.GZ", true),
            )
          ) : (
            <a className="package-fallback" href={release?.url || releasesURL}>
              {t("查看发布附件")} <ArrowUpRight size={15} />
            </a>
          )}
        </div>
      </section>
    </>
  );
}
