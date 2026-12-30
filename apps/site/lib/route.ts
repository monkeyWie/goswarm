import { notFound } from "@tanstack/react-router";
import type { Locale } from "./i18n";

export function routeLocale(lang?: string): Locale {
  if (lang === undefined) return "en";
  if (lang === "zh-CN") return lang;
  throw notFound();
}
export const systemHead = () => ({
  meta: [
    { title: "Goswarm" },
    { name: "robots", content: "noindex, nofollow" },
  ],
});
