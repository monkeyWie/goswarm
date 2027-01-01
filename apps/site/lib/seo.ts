import { localizeHref, locales, type Locale } from "./i18n";
import { homeFaq } from "./home-faq";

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
  const imageAlt =
    locale === "en"
      ? "Goswarm, a lightweight Agent IDE"
      : "Goswarm，开箱即用的轻量级 Agent IDE";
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
              content: imageAlt,
            },
            { name: "twitter:image", content: image },
            { name: "twitter:image:alt", content: imageAlt },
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
  const head = pageMetadata(lang, path, title, desc);
  if (path !== "/") return head;
  const url = siteOrigin && siteOrigin + localizeHref("/", lang);
  const structured = [
    {
      "@type": "SoftwareApplication",
      name: "Goswarm",
      applicationCategory: "DeveloperApplication",
      operatingSystem: ["macOS", "Windows", "Linux", "Android", "iOS"],
      description: desc,
      ...(url && {
        url,
        downloadUrl: siteOrigin + localizeHref("/download", lang),
        image: siteOrigin + "/og/" + lang + ".png",
      }),
    },
    {
      "@type": "FAQPage",
      ...(url && { "@id": url + "#faq" }),
      mainEntity: homeFaq(lang).map(([name, text]) => ({
        "@type": "Question",
        name,
        acceptedAnswer: { "@type": "Answer", text },
      })),
    },
  ];
  return {
    ...head,
    scripts: structured.map((item) => ({
      type: "application/ld+json",
      children: JSON.stringify({
        "@context": "https://schema.org",
        inLanguage: lang,
        ...item,
      }).replaceAll("<", "\\u003c"),
    })),
  };
}
export const marketingMeta = {
  "/": {
    en: [
      "Goswarm · Lightweight Agent IDE for Codex, Claude Code and Gemini",
      "Use Codex, Claude Code, Gemini CLI and Pi together in one lightweight Agent IDE. Pair devices, resume chats and open a remote terminal from another computer or phone.",
    ],
    "zh-CN": [
      "Goswarm · 开箱即用的轻量级 Agent IDE",
      "Goswarm 是开箱即用的轻量级 Agent IDE，支持 Codex、Claude Code、Gemini CLI 和 Pi。让多个 Agent 协同工作，通过设备互联跨平台验收，在另一台电脑、手机或浏览器上远程访问会话和终端。",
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
      "Download Goswarm for macOS, Windows, Linux, Android and iOS. Deploy to Cloudflare in one click, run Docker or download a standalone server.",
    ],
    "zh-CN": [
      "下载 · Goswarm",
      "下载 Goswarm 的 macOS、Windows、Linux、Android 和 iOS 客户端，一键部署到 Cloudflare、使用 Docker 或下载独立服务端。",
    ],
  },
} as const;
