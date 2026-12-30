"use client";
import { BrandMark } from "@goswarm/account-ui";
import { useT, useLocale } from "./locale";
import { LocalizedLink as Link } from "./locale";
import { localizeHref, switchLocale } from "../lib/i18n";

import { useLocation } from "@tanstack/react-router";
import { ThemeButton } from "./site-theme";
import { ArrowUpRight, Languages, Menu } from "lucide-react";

export function SiteHeader() {
  const t = useT();
  const locale = useLocale();
  const pathname = useLocation({ select: (l) => l.pathname });
  const links = [
    [
      localizeHref("/", locale) + "#swarm",
      locale === "en" ? "Agent Swarm" : "Agent 协同",
    ],
    [
      localizeHref("/", locale) + "#link",
      locale === "en" ? "Device Link" : "设备互联",
    ],
    [localizeHref("/", locale) + "#tools", t("特性")],
    [localizeHref("/", locale) + "#hosting", t("自建服务")],
    ["/download", t("下载")],
    ["/pricing", t("价格")],
    ["https://github.com/monkeyWie/goswarm", "GitHub"],
    ["/docs", t("文档")],
  ];
  return (
    <header className="site-header">
      <div className="site-header-inner">
        <Link href="/" className="brand" aria-label={t("Goswarm 首页")}>
          <BrandMark size={36} /> goswarm
        </Link>
        <nav className="site-nav" aria-label={t("主导航")}>
          {links.map(([href, title]) => (
            <Link
              key={href}
              href={href}
              aria-current={
                pathname === localizeHref(href, locale) ? "page" : undefined
              }
            >
              {title}
            </Link>
          ))}
        </nav>
        <div className="site-header-actions">
          <a
            className="site-language-link"
            onClick={(event) => {
              const next = locale === "en" ? "zh-CN" : "en";
              const url = new URL(location.href);
              url.pathname = switchLocale(url.pathname, next);
              url.searchParams.set("lang", next);
              event.currentTarget.href = url.href;
            }}
            href={
              switchLocale(pathname, locale === "en" ? "zh-CN" : "en") +
              "?lang=" +
              (locale === "en" ? "zh-CN" : "en")
            }
            hrefLang={locale === "en" ? "zh-CN" : "en"}
            lang={locale === "en" ? "zh-CN" : "en"}
            aria-label={
              locale === "en"
                ? "Switch to Simplified Chinese"
                : "Switch to English"
            }
          >
            <Languages size={19} />
          </a>
          <ThemeButton />
          <a className="studio-web" href="/web">
            {t("网页版")} <ArrowUpRight size={16} />
          </a>
        </div>
        <details
          className="site-mobile-menu"
          key={pathname}
          onClick={(event) => {
            if ((event.target as Element).closest("a"))
              event.currentTarget.open = false;
          }}
        >
          <summary aria-label={t("展开导航")}>
            <Menu size={22} />
          </summary>
          <nav aria-label={t("移动导航")}>
            <a href="/web">{t("网页版")}</a>
            {links.map(([href, title]) => (
              <Link
                key={href}
                href={href}
                aria-current={
                  pathname === localizeHref(href, locale) ? "page" : undefined
                }
              >
                {title}
              </Link>
            ))}
          </nav>
        </details>
      </div>
    </header>
  );
}
