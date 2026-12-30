"use client";
import { SiteLink } from "./site-link";
import {
  createContext,
  useContext,
  type ComponentProps,
  type ReactNode,
} from "react";
import { localizeHref, translate, type Locale } from "../lib/i18n";
const LocaleContext = createContext<Locale>("en");
export function LocaleProvider({
  locale,
  children,
}: {
  locale: Locale;
  children: ReactNode;
}) {
  return (
    <LocaleContext.Provider value={locale}>{children}</LocaleContext.Provider>
  );
}
export function useLocale() {
  return useContext(LocaleContext);
}
export function useT() {
  return translate(useLocale());
}
export function LocalizedLink({
  href,
  ...props
}: ComponentProps<typeof SiteLink>) {
  const locale = useLocale();
  return <SiteLink {...props} href={localizeHref(href, locale)} />;
}
