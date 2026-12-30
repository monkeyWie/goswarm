import { localizeHref, locales, type Locale } from "./i18n";

// Set at build time. A self-hosted instance must never canonicalize to the SaaS site.
const configured = import.meta.env.VITE_SITE_URL;
export const siteOrigin = configured ? new URL(configured).origin : undefined;
export function languageAlternates(path: string) {
  if (!siteOrigin) return undefined;
  return {
    ...Object.fromEntries(
      locales.map((lang) => [lang, siteOrigin + localizeHref(path, lang)]),
    ),
    "x-default": siteOrigin + localizeHref(path, "en"),
  };
}
export function pageMetadata(
  locale: Locale,
  path: string,
  title: string,
  description: string,
) {
  const url = siteOrigin && siteOrigin + localizeHref(path, locale);
  const image = siteOrigin && siteOrigin + "/og/" + locale + ".png";
  return {
    meta: [
      { title },
      { name: "description", content: description },
      { property: "og:title", content: title },
      { property: "og:description", content: description },
      { property: "og:site_name", content: "Goswarm" },
      { property: "og:type", content: "website" },
      { property: "og:locale", content: locale === "en" ? "en_US" : "zh_CN" },
      {
        property: "og:locale:alternate",
        content: locale === "en" ? "zh_CN" : "en_US",
      },
      { name: "twitter:card", content: "summary_large_image" },
      { name: "twitter:title", content: title },
      { name: "twitter:description", content: description },
      ...(url && image
        ? [
            { property: "og:url", content: url },
            { property: "og:image", content: image },
            { property: "og:image:width", content: "1200" },
            { property: "og:image:height", content: "630" },
            {
              property: "og:image:alt",
              content: "Goswarm — Your agents. Anywhere.",
            },
            { name: "twitter:image", content: image },
          ]
        : []),
    ],
    links: url
      ? [
          { rel: "canonical", href: url },
          ...Object.entries(languageAlternates(path)!).map(
            ([hrefLang, href]) => ({ rel: "alternate", hrefLang, href }),
          ),
        ]
      : [],
  };
}
export function marketingHead(lang: Locale, path: keyof typeof marketingMeta) {
  const [title, desc] = marketingMeta[path][lang];
  return pageMetadata(lang, path, title, desc);
}
export const marketingMeta = {
  "/": {
    en: [
      "Goswarm · Cross-device agent collaboration",
      "One prompt. Multiple agents. Across devices. Coordinate Codex, Claude Code and Pi with Agent Swarm, transfer files with Device Link and follow the results from your phone.",
    ],
    "zh-CN": [
      "Goswarm · 跨设备 Agent 协同",
      "一句指令，调度多台设备上的 AI。通过 Agent 协同让 Codex、Claude Code 和 Pi 分工，用设备互联传输文件、执行命令，在手机上查看结果。",
    ],
  },
  "/features": {
    en: [
      "Features · Goswarm",
      "One workspace across six platforms. Manage agent sessions by project with native and Web clients, live output, encrypted files, direct connections and self-hosting.",
    ],
    "zh-CN": [
      "特性 · Goswarm",
      "六大平台，一个 Agent 工作空间。跨设备聚合项目会话、实时输出、图片附件、原生低内存、P2P 直连与端到端加密，支持自建服务。",
    ],
  },
  "/technology": {
    en: [
      "Technology · Goswarm",
      "Explore NSGo native UI, the Go core, NSGo WebAssembly, WebRTC/TCP, Cloudflare Workers, D1 and measured package size and memory.",
    ],
    "zh-CN": [
      "技术栈 · Goswarm",
      "了解 NSGo 原生 UI、Go 核心、NSGo WebAssembly、WebRTC／TCP、Cloudflare Worker、D1，以及包体积和内存实测。",
    ],
  },
  "/pricing": {
    en: [
      "Pricing · Goswarm",
      "Compare Goswarm official free, paid and self-hosted options, including host device limits, agent products and relay access.",
    ],
    "zh-CN": [
      "价格 · Goswarm",
      "比较 Goswarm 官方免费、付费与自建方案，了解设备额度、Agent 产品和中继权益。",
    ],
  },
  "/download": {
    en: [
      "Downloads · Goswarm",
      "Platform support, developer previews and installation notes for Goswarm desktop, Android, iOS and Web clients.",
    ],
    "zh-CN": [
      "下载 · Goswarm",
      "Goswarm 原生桌面、Android、iOS 与 Web 的平台支持、开发预览和安装说明。",
    ],
  },
} as const;
