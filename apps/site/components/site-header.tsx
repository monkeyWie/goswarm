"use client";
import { BrandMark } from "@goswarm/account-ui";
import { useT, useLocale } from "./locale";
import { LocalizedLink as Link } from "./locale";
import { locales, localizeHref, switchLocale, type Locale } from "../lib/i18n";

import { useLocation } from "@tanstack/react-router";
import { ThemeButton } from "./site-theme";
import { useEffect, useRef, type ReactNode } from "react";
import { Check, ChevronDown, Github, Languages, Menu } from "lucide-react";

const languageNames: Record<Locale, string> = {
  en: "English",
  "zh-CN": "简体中文",
};

function HeaderMenu({
  className,
  children,
}: {
  className: string;
  children: ReactNode;
}) {
  const menu = useRef<HTMLDetailsElement>(null);
  useEffect(() => {
    const outside = (event: PointerEvent) => {
      if (menu.current?.open && !menu.current.contains(event.target as Node))
        menu.current.open = false;
    };
    document.addEventListener("pointerdown", outside);
    return () => document.removeEventListener("pointerdown", outside);
  }, []);
  return (
    <details
      className={className}
      name="site-header-menu"
      ref={menu}
      onClick={(event) => {
        if ((event.target as Element).closest("a"))
          event.currentTarget.open = false;
      }}
      onBlur={(event) => {
        // WebKit can blur the summary with no focus target before a link click.
        if (
          event.relatedTarget &&
          !event.currentTarget.contains(event.relatedTarget)
        )
          event.currentTarget.open = false;
      }}
      onKeyDown={(event) => {
        if (event.key === "Escape" && event.currentTarget.open) {
          event.currentTarget.open = false;
          event.currentTarget.querySelector("summary")?.focus();
        }
      }}
    >
      {children}
    </details>
  );
}

function LanguageMenu({ pathname }: { pathname: string }) {
  const current = useLocale();
  const t = useT();
  return (
    <HeaderMenu className="site-language">
      <summary aria-label={t("选择语言")} title={t("选择语言")}>
        <Languages size={19} />
      </summary>
      <div>
        {locales.map((next) => (
          <a
            key={next}
            className="site-language-link"
            lang={next}
            hrefLang={next}
            aria-current={current === next ? "true" : undefined}
            href={switchLocale(pathname, next) + "?lang=" + next}
            onClick={(event) => {
              if (next === current) {
                event.preventDefault();
                event.currentTarget
                  .closest("details")
                  ?.querySelector("summary")
                  ?.focus();
                return;
              }
              const url = new URL(location.href);
              url.pathname = switchLocale(url.pathname, next);
              url.searchParams.set("lang", next);
              event.currentTarget.href = url.href;
            }}
          >
            {languageNames[next]}
            {current === next && <Check size={16} aria-hidden="true" />}
          </a>
        ))}
      </div>
    </HeaderMenu>
  );
}

export function SiteHeader() {
  const t = useT();
  const locale = useLocale();
  const pathname = useLocation({ select: (l) => l.pathname });
  const home = localizeHref("/", locale);
  const en = locale === "en";
  const features = [
    [home + "#swarm", en ? "Agent Swarm" : "Agent 协同"],
    [home + "#link", en ? "Device Link" : "设备互联"],
    [home + "#remote", en ? "Remote Access" : "远程访问"],
    [home + "#usage", en ? "Plans and usage" : "套餐与用量"],
    [home + "#terminal", t("远程终端")],
    [home + "#tools", en ? "Workspace tools" : "工作区工具"],
    [home + "#hosting", t("自托管")],
    [home + "#architecture", en ? "Architecture" : "技术架构"],
  ];
  const links = [
    ["/download", t("下载")],
    ["/pricing", t("价格")],
    ["/docs", t("文档")],
  ];
  function navItem([href, title]: string[]) {
    // Native fragment navigation also reveals targets inside closed details.
    if (href.startsWith(home + "#"))
      return (
        <a key={href} href={href}>
          {title}
        </a>
      );
    return (
      <Link
        key={href}
        href={href}
        aria-current={
          pathname === localizeHref(href, locale) ? "page" : undefined
        }
      >
        {title}
      </Link>
    );
  }
  return (
    <header className="site-header">
      <div className="site-header-inner">
        <Link href="/" className="brand" aria-label={t("Goswarm 首页")}>
          <BrandMark size={36} /> Goswarm
        </Link>
        <nav className="site-nav" aria-label={t("主导航")}>
          <HeaderMenu key={pathname} className="site-features">
            <summary>
              {t("特性")}
              <ChevronDown size={15} />
            </summary>
            <div>{features.map(navItem)}</div>
          </HeaderMenu>
          {links.map(navItem)}
        </nav>
        <div className="site-header-actions">
          <a
            className="site-github"
            aria-label="GitHub"
            href="https://github.com/monkeyWie/goswarm"
          >
            <Github size={19} />
          </a>
          <LanguageMenu key={pathname} pathname={pathname} />
          <ThemeButton />
        </div>
        <HeaderMenu key={pathname} className="site-mobile-menu">
          <summary aria-label={t("展开导航")}>
            <Menu size={22} />
          </summary>
          <nav aria-label={t("移动导航")}>
            <details>
              <summary>
                {t("特性")}
                <ChevronDown size={15} />
              </summary>
              <div>{features.map(navItem)}</div>
            </details>
            {links.map(navItem)}
          </nav>
        </HeaderMenu>
      </div>
    </header>
  );
}
